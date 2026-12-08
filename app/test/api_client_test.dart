import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:ipolagao/api/client.dart';

http.Response json(int status, Object body, {Map<String, String> headers = const {}}) =>
    http.Response(jsonEncode(body), status, headers: {'content-type': 'application/json', ...headers});

Map<String, Object?> err(String code, {Object? details, String rid = 'rid-1'}) => {
  'error': {'code': code, 'message': 'msg', 'details': details, 'request_id': rid},
};

void main() {
  late List<String> logs;
  setUp(() => logs = []);

  ApiClient client(MockClientHandler h, {TokenSource? token, RefreshSession? refresh, Duration? timeout}) => ApiClient(
    baseUrl: 'https://api.example.com',
    client: MockClient(h),
    token: token,
    refresh: refresh,
    timeout: timeout ?? const Duration(seconds: 15),
    log: logs.add,
  );

  test('unwraps data and sends no token on public calls', () async {
    late http.Request seen;
    final c = client((r) async {
      seen = r;
      return json(200, {
        'data': {'ok': 1},
      });
    });
    final res = await c.get('/api/v1/ipos', query: {'status': 'open'});
    expect(res.map, {'ok': 1});
    expect(seen.url.toString(), 'https://api.example.com/api/v1/ipos?status=open');
    expect(seen.headers.containsKey('Authorization'), isFalse);
  });

  test('cursor is URL-encoded and comes back unchanged', () async {
    const cursor = 'eyJ2IjoxLCJyIjox+/a==';
    late Uri seen;
    final c = client((r) async {
      seen = r.url;
      return json(200, {
        'data': {'items': [], 'next_cursor': null},
      });
    });
    await c.get('/api/v1/ipos', query: {'cursor': cursor, 'limit': '20'});
    expect(seen.query, contains('cursor=eyJ2IjoxLCJyIjox%2B%2Fa%3D%3D'));
    expect(seen.queryParameters['cursor'], cursor);
  });

  test('protected call sends Bearer token; no token = 401 without a request', () async {
    var calls = 0;
    final c = client((r) async {
      calls++;
      expect(r.headers['Authorization'], 'Bearer tok-1');
      return json(200, {'data': {}});
    }, token: () async => 'tok-1');
    await c.get('/api/v1/me', auth: true);
    expect(calls, 1);

    final noTok = client((r) async => fail('must not send'), token: () async => null);
    await expectLater(noTok.get('/api/v1/me', auth: true), throwsA(isA<ApiException>().having((e) => e.status, 'status', 401)));
  });

  test('401 refreshes the session once and retries once', () async {
    var tok = 'old';
    var calls = 0, refreshes = 0;
    final c = client(
      (r) async {
        calls++;
        return r.headers['Authorization'] == 'Bearer new' ? json(200, {'data': {}}) : json(401, err('unauthorized'));
      },
      token: () async => tok,
      refresh: () async {
        refreshes++;
        tok = 'new';
        return true;
      },
    );
    await c.get('/api/v1/me', auth: true);
    expect((calls, refreshes), (2, 1));

    // Refresh ke baad bhi 401: sirf ek retry, phir needsLogin.
    calls = refreshes = 0;
    final c2 = client(
      (r) async {
        calls++;
        return json(401, err('unauthorized'));
      },
      token: () async => 'x',
      refresh: () async {
        refreshes++;
        return true;
      },
    );
    await expectLater(c2.get('/api/v1/me', auth: true), throwsA(isA<ApiException>().having((e) => e.needsLogin, 'needsLogin', true)));
    expect((calls, refreshes), (2, 1));
  });

  test('maps error envelope: code, request id and 422 fields', () async {
    final c = client(
      (r) async => json(
        422,
        err(
          'validation_error',
          details: [
            {'field': 'bids[0].price', 'code': 'outside_price_band'},
            {
              'loc': ['query', 'q'],
              'message': 'too short',
              'type': 'value_error',
            },
          ],
        ),
      ),
      token: () async => 't',
    );
    try {
      await c.post('/api/v1/applications', body: {'x': 1});
      fail('should throw');
    } on ApiException catch (e) {
      expect(e.status, 422);
      expect(e.code, 'validation_error');
      expect(e.requestId, 'rid-1');
      expect(e.fields.map((f) => f.toString()), ['bids[0].price:outside_price_band', 'q:value_error']);
    }
  });

  test('403/409/429/503 codes and try-later', () async {
    for (final (status, code, later) in [
      (403, 'sign_in_not_allowed', false),
      (403, 'apply_disabled', false),
      (409, 'application_exists', false),
      (429, 'rate_limited', true),
      (503, 'service_unavailable', true),
    ]) {
      final c = client((r) async => json(status, err(code)));
      await expectLater(
        c.get('/x'),
        throwsA(isA<ApiException>().having((e) => (e.status, e.code, e.tryLater), 'mapped', (status, code, later))),
      );
    }
  });

  test('non-JSON error body still maps by status', () async {
    final c = client((r) async => http.Response('<html>bad gateway</html>', 503, headers: {'x-request-id': 'r9'}));
    await expectLater(
      c.get('/x'),
      throwsA(isA<ApiException>().having((e) => (e.code, e.requestId), 'code', ('service_unavailable', 'r9'))),
    );
  });

  test('202 is returned, with the replay header', () async {
    final c = client(
      (r) async => json(
        202,
        {
          'data': {'status': 'queued'},
        },
        headers: {'idempotent-replayed': 'true'},
      ),
      token: () async => 't',
    );
    final res = await c.post('/api/v1/applications', body: {}, headers: {'Idempotency-Key': 'k' * 16});
    expect(res.status, 202);
    expect(res.map['status'], 'queued');
    expect(res.replayed, isTrue);
  });

  test('network error and timeout are status 0', () async {
    final down = client((r) async => throw http.ClientException('no route'));
    await expectLater(down.get('/x'), throwsA(isA<ApiException>().having((e) => (e.status, e.code), 's', (0, 'network'))));

    final slow = client((r) => Completer<http.Response>().future, timeout: const Duration(milliseconds: 20));
    await expectLater(slow.get('/x'), throwsA(isA<ApiException>().having((e) => (e.code, e.uncertain), 's', ('timeout', true))));
  });

  test('log has method, path, status and request id only: never body, query or token', () async {
    const pan = 'ABCPE1234F', upi = 'name@okhdfc';
    final c = client(
      (r) async => json(
        201,
        {
          'data': {'pan_masked': 'XXXXXX234F'},
        },
        headers: {'x-request-id': 'rid-7'},
      ),
      token: () async => 'secret-token',
    );
    await c.post(
      '/api/v1/applications',
      body: {
        'investor': {'pan': pan, 'upi': upi},
      },
    );
    await c.get('/api/v1/ipos', query: {'q': 'gujarat'});
    expect(logs, ['POST /api/v1/applications -> 201 rid=rid-7', 'GET /api/v1/ipos -> 201 rid=rid-7']);
    for (final l in logs) {
      for (final secret in [pan, upi, 'secret-token', 'gujarat', 'pan']) {
        expect(l.contains(secret), isFalse, reason: l);
      }
    }
  });
}
