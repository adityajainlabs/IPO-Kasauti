import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:ipolagao/api/client.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/api/repo.dart';

String fixture(String name) => File('test/fixtures/$name.json').readAsStringSync();

const _investor = InvestorInput(
  pan: 'ABCPE1234F',
  depository: 'NSDL',
  dpId: 'IN301234',
  clientBenId: '12345678',
  upi: 'name@okhdfc',
  clientName: 'Asha Verma',
);

void main() {
  group('ApiRepo', () {
    late List<http.Request> seen;
    ApiRepo repo(Map<String, (int, String)> routes) {
      seen = [];
      return ApiRepo(
        ApiClient(
          baseUrl: 'https://api.example.com',
          token: () async => 'tok',
          log: (_) {},
          client: MockClient((r) async {
            seen.add(r);
            final hit = routes[r.url.path];
            if (hit == null) return http.Response('{"error":{"code":"not_found"}}', 404);
            return http.Response.bytes(utf8.encode(hit.$2), hit.$1, headers: {'content-type': 'application/json'});
          }),
        ),
      );
    }

    test('ipos builds status, board, q, cursor and limit', () async {
      final r = repo({'/api/v1/ipos': (200, fixture('ipo_list'))});
      final page = await r.ipos(status: ['open', 'upcoming'], board: 'sme', q: ' tiles ', cursor: 'c1', limit: 10);
      expect(page.items, hasLength(2));
      expect(seen.single.url.queryParameters, {'status': 'open,upcoming', 'board': 'sme', 'q': 'tiles', 'cursor': 'c1', 'limit': '10'});
      expect(seen.single.headers['Authorization'], isNull);

      await r.ipos(status: ['listed']);
      expect(seen.last.url.queryParameters, {'status': 'listed', 'limit': '20'});
    });

    test('detail, subscription and calendar paths', () async {
      const id = '7c9e6679-7425-40de-944b-e07fc1f90ae7';
      final r = repo({
        '/api/v1/ipos/$id': (200, fixture('ipo_detail')),
        '/api/v1/ipos/$id/subscription': (200, fixture('subscription')),
        '/api/v1/calendar': (200, fixture('calendar')),
      });
      expect((await r.ipo(id)).faceValue, 10);
      expect((await r.subscription(id)).totals, hasLength(2));
      expect((await r.calendar('2026-12-07', '2026-12-14')).days, hasLength(4));
      expect(seen.last.url.queryParameters, {'from': '2026-12-07', 'to': '2026-12-14'});
    });

    test('apply sends the Idempotency-Key and token; 202 queued comes back', () async {
      final r = repo({'/api/v1/applications': (202, fixture('application_queued'))});
      final res = await r.apply(
        const ApplyRequest(
          ipoId: 'a3f1b2c4-1d2e-4f50-8a9b-0c1d2e3f4a5b',
          bids: [BidInput(quantity: 3200, atCutOff: true)],
          investor: _investor,
        ),
        'key-12345678',
      );
      expect((res.httpStatus, res.application.status, res.application.queuedFor), (202, 'queued', '2026-12-09'));
      final req = seen.single;
      expect(req.method, 'POST');
      expect(req.headers['Idempotency-Key'], 'key-12345678');
      expect(req.headers['Authorization'], 'Bearer tok');
      expect((jsonDecode(req.body) as Map)['bids'], [
        {'quantity': 3200, 'at_cut_off': true},
      ]);
    });

    test('applications list is a bare array; allotment and cancel', () async {
      final one = (jsonDecode(fixture('application')) as Map)['data'];
      final r = repo({
        '/api/v1/applications': (
          200,
          jsonEncode({
            'data': [one],
          }),
        ),
        '/api/v1/applications/x/allotment': (
          200,
          jsonEncode({
            'data': {'status': 'not_allotted', 'allotted_quantity': 0, 'price': null, 'amount': null, 'checked_at': null, 'dry_run': false},
          }),
        ),
        '/api/v1/applications/x/cancel': (202, fixture('application')),
      });
      expect((await r.applications()).single.applicationNumber, 'KAS0000000000042');
      expect((await r.allotment('x')).status, 'not_allotted');
      expect((await r.cancel('x')).httpStatus, 202);
      expect(seen.every((q) => q.headers['Authorization'] == 'Bearer tok'), isTrue);
    });
  });

  group('MockRepo', () {
    final r = MockRepo(latency: Duration.zero);

    test('pages with a cursor, filters by board and search', () async {
      final p1 = await r.ipos(status: ['closed'], limit: 1);
      expect(p1.items, hasLength(1));
      expect(p1.nextCursor, isNotNull);
      final p2 = await r.ipos(status: ['closed'], limit: 1, cursor: p1.nextCursor);
      expect(p2.items.single.id, isNot(p1.items.single.id));

      final sme = await r.ipos(status: ['open', 'upcoming', 'closed', 'listed'], board: 'sme', limit: 100);
      expect(sme.items.every((i) => i.isSme), isTrue);
      final q = await r.ipos(q: 'cement', limit: 100);
      expect(q.items.single.companyName, 'Vindhya Cement Works');
    });

    test('apply: 201 open, 202 queued for upcoming, replay, 409, 422 fields', () async {
      final r = MockRepo(latency: Duration.zero);
      final open = (await r.ipos(status: ['open'])).items.first;
      final up = (await r.ipos(status: ['upcoming'])).items.first;
      ApplyRequest req(IpoSummary x, int qty) => ApplyRequest(
        ipoId: x.id,
        bids: [BidInput(quantity: qty, atCutOff: true)],
        investor: _investor,
      );

      final a = await r.apply(req(open, open.minBid!), 'k1-abcdefgh');
      expect((a.httpStatus, a.application.status, a.application.panMasked), (201, 'submitted', 'XXXXXX234F'));
      final again = await r.apply(req(open, open.minBid!), 'k1-abcdefgh');
      expect((again.httpStatus, again.replayed, again.application.id), (200, true, a.application.id));
      await expectLater(r.apply(req(open, open.minBid! * 2), 'k1-abcdefgh'), throwsA(isA<ApiException>()));
      await expectLater(
        r.apply(req(open, open.minBid!), 'k2-abcdefgh'),
        throwsA(isA<ApiException>().having((e) => e.code, 'code', 'application_exists')),
      );

      final q = await r.apply(req(up, up.minBid!), 'k3-abcdefgh');
      expect((q.httpStatus, q.application.status, q.application.queuedFor), (202, 'queued', up.openDate));
      final c = await r.cancel(q.application.id);
      expect(c.application.status, 'cancelled');

      try {
        await r.apply(req(up, up.lotSize! + 1), 'k4-abcdefgh');
        fail('should be 422');
      } on ApiException catch (e) {
        expect(e.fields.map((f) => f.code), containsAll(['not_multiple_of_lot']));
      }
    });
  });
}
