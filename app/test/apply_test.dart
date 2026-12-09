import 'dart:math';
import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/client.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/apply/apply_draft.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/lock.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/pans/pan_store.dart';
import 'package:ipolagao/screens/apply.dart';
import 'package:ipolagao/state.dart';
import 'package:material_ui/material_ui.dart' show TextField;

import 'features_test.dart' show real;

// Sirf nakli PAN.
const asha = SavedPan('a', 'Asha Verma', 'ABCPE1234F', depository: 'CDSL', boId: '1234567890123456', upi: 'asha@okbank');
const dev = SavedPan('d', 'Dev Verma', 'ABCPE5678G', depository: 'NSDL', dpId: 'IN301234', boId: '12345678', upi: 'dev@okbank');
const half = SavedPan('h', 'Half Done', 'ABCPE9999H'); // demat/UPI nahi: apply ke liye taiyaar nahi

/// Repo jo apply ki keys yaad rakhta hai aur pehli baar timeout de sakta hai.
class KeyRepo extends MockRepo {
  KeyRepo() : super(latency: Duration.zero);
  final keys = <String>[];
  int failFirst = 0;

  @override
  Future<ApplyResult> apply(ApplyRequest req, String key) async {
    keys.add(key);
    if (failFirst-- > 0) throw const ApiException(0, 'timeout');
    return super.apply(req, key);
  }
}

IpoSummary ipo({int minBid = 148}) => IpoSummary.fromJson({
  'id': 'x',
  'company_name': 'Saffron Tiles',
  'board': 'mainboard',
  'status': 'open',
  'price_min': 95,
  'price_max': 100,
  'lot_size': 148,
  'min_bid_quantity': minBid,
});

void main() {
  test('draft: min lots, all ready PANs by default, one request per PAN from its saved details', () {
    final d = ApplyDraft('x')..lots = 1;
    expect(ApplyDraft.minLots(ipo(minBid: 300)), 3);
    expect(d.check(ipo(), const []), {'pan': 'required'});
    expect(d.check(ipo(), [half]), {'pan': 'required'});
    expect(d.chosen([asha, dev, half]), [asha, dev]); // adhoora PAN kabhi nahi
    expect(d.check(ipo(), [asha, dev, half]), isEmpty);
    final j = d.request(ipo(), dev).toJson();
    expect(j['bids'], [
      {'quantity': 148, 'at_cut_off': true},
    ]);
    expect((j['investor'] as Map)['dp_id'], 'IN301234');
    expect((d.request(ipo(), asha).toJson()['investor'] as Map).containsKey('dp_id'), isFalse);
    d.toggle(dev, [asha, dev, half]);
    expect(d.chosen([asha, dev, half]), [asha]);
    d.toggle(asha, [asha, dev, half]);
    expect(d.check(ipo(), [asha, dev])['pan'], 'required');
    d
      ..cutOff = false
      ..price.text = '120';
    expect(d.check(ipo(), [asha])['price'], 'outside_price_band');
    expect(d.amount(ipo()), 148 * 120);
    expect(
      [half, const SavedPan('f', 'Firm', 'ABCFE1234F'), const SavedPan('n', 'Asha', 'ABCPE1234F', depository: 'CDSL', boId: '1234567890123456')].map(ApplyDraft.problem),
      ['no_demat', 'pan_not_individual', 'no_upi'],
    );
  });

  test('server 422 fields map to form keys', () {
    expect(
      ApplyDraft.fromServer(const [
        FieldError(field: 'bids[0].quantity', code: 'not_multiple_of_lot'),
        FieldError(field: 'investor.upi', code: 'invalid_upi'),
        FieldError(field: 'investor.client_ben_id', code: 'invalid_client_ben_id'),
      ]),
      {'qty': 'not_multiple_of_lot', 'upi': 'invalid_upi', 'bo': 'invalid_client_ben_id'},
    );
  });

  test('IPO-level server errors get their own message, never "check the highlighted fields"', () async {
    final s = AppState(cfg: real, auth: FakeAuth(signedIn: true));
    final m = ApplyDraft.fromServer(const [FieldError(field: 'ipo_id', code: 'bidding_closed')]);
    expect(m, {'general': 'bidding_closed'});
    expect(ApplyScreen.msg('bidding_closed', 'general', ipo(), s), s.l.fBidClosed);
    expect(ApplyScreen.msg('something_new', 'general', ipo(), s), s.l.fGeneral);
  });

  test('idempotency key: 32 hex, random; body fingerprint stable', () {
    expect(newIdemKey(Random(1)), matches(RegExp(r'^[0-9a-f]{32}$')));
    expect(newIdemKey(Random(1)), isNot(newIdemKey(Random(2))));
    expect(bodySig('{"a":1}'), bodySig('{"a":1}'));
    expect(bodySig('{"a":1}'), isNot(bodySig('{"a":2}')));
  });

  group('submit', () {
    Future<(AppState, KeyRepo, IpoSummary)> setup(String status, {LockResult lock = LockResult.ok, List<SavedPan> pans = const [asha, dev]}) async {
      final repo = KeyRepo();
      final s = AppState(cfg: real, repo: repo, auth: FakeAuth(signedIn: true), pans: MemoryPanStore(pans), lock: FakeLock(lock));
      await Future<void>.delayed(Duration.zero);
      final x = (await repo.ipos(status: [status])).items.first;
      s
        ..ipoId = x.id
        ..openApply();
      s.draft!.lots = ApplyDraft.minLots(x);
      return (s, repo, x);
    }

    test('every saved PAN gets its own application, one unlock', () async {
      final (s, repo, x) = await setup('open', pans: const [asha, dev, half]);
      await s.submitApply(x);
      final d = s.draft!;
      expect((repo.keys.length, repo.keys.toSet().length, (s.lock as FakeLock).asked), (2, 2, 1));
      expect([d.sent, d.results.keys.toList(), d.failed.keys.toList()], [
        ['a', 'd'],
        ['a', 'd'],
        <String>[],
      ]);
      expect(d.results.values.map((r) => r.application.panMasked), ['XXXXXX234F', 'XXXXXX678G']);
      expect(s.appOf(d.results['d']!.application.id).data!.status, 'submitted');
    });

    test('timeout stops the run; retry reuses that key and sends only what is left', () async {
      final (s, repo, x) = await setup('open');
      repo.failFirst = 1;
      await s.submitApply(x);
      final d = s.draft!;
      expect(((d.failed['a'] as ApiException).code, d.results.length), ('timeout', 0));
      expect(d.sent, ['a', 'd']);
      expect(repo.keys, hasLength(1)); // server tak nahi pahunche: doosra PAN bheja hi nahi
      await s.submitApply(x);
      expect(repo.keys, hasLength(3));
      expect(repo.keys[0], repo.keys[1]);
      expect((d.results.length, d.failed.length), (2, 0));
      await s.submitApply(x); // sab ho chuka: kuch nahi jaata
      expect(repo.keys, hasLength(3));
    });

    test('a PAN that already applied fails alone; the rest go through', () async {
      final (s, repo, x) = await setup('open');
      await repo.apply(s.draft!.request(x, asha), 'key-earlier-0001');
      await s.submitApply(x);
      final d = s.draft!;
      expect((d.failed['a'] as ApiException).code, 'application_exists');
      expect(d.results.keys, ['d']);
    });

    test('upcoming → 202 queued with queued_for', () async {
      final (s, _, x) = await setup('upcoming', pans: const [asha]);
      await s.submitApply(x);
      final r = s.draft!.results['a']!;
      expect((r.httpStatus, r.application.status, r.application.queuedFor), (202, 'queued', x.openDate));
    });

    test('lock cancelled or no lock: nothing sent', () async {
      final (s, repo, x) = await setup('open', lock: LockResult.cancelled);
      await s.submitApply(x);
      expect(repo.keys, isEmpty);
      (s.lock as FakeLock).result = LockResult.noLock;
      await s.submitApply(x);
      expect((repo.keys.isEmpty, s.toastMsg), (true, s.l.noLockSet));
    });

    test('client errors stop before the lock', () async {
      final (s, repo, x) = await setup('open', pans: const [half]);
      await s.submitApply(x);
      expect(s.draft!.errs, {'pan': 'required'});
      expect(((s.lock as FakeLock).asked, repo.keys.length), (0, 0));
    });
  });

  testWidgets('screen: sign in first, all PANs ticked, one tap applies for both; queued results shown', (tester) async {
    tester.view.physicalSize = const Size(390, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final auth = FakeAuth();
    final s = AppState(cfg: real, auth: auth, pans: MemoryPanStore([asha, dev, half]));
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pumpAndSettle();
    final up = s.upcomingIpos.data!.items.first;
    s.openIpo(up.id);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Apply'));
    await tester.pumpAndSettle();
    expect(find.text('Sign in to apply'), findsOneWidget);

    await tester.tap(find.text('Continue with Google'));
    await tester.pumpAndSettle();
    expect(find.textContaining('goes to NSE at 10 AM on'), findsOneWidget);
    expect(find.byType(TextField), findsNothing); // koi investor form nahi
    expect(find.textContaining('Add a demat account to apply'), findsOneWidget);
    await tester.tap(find.textContaining('Apply for 2 PANs'));
    await tester.pumpAndSettle();
    expect(find.text('2 applications queued'), findsOneWidget);
    expect(find.textContaining('The UPI mandate comes then'), findsNWidgets(2));
    await tester.tap(find.text('View applications'));
    await tester.pumpAndSettle();
    expect(s.screen, 'allot');
  });

  testWidgets('bottom nav: PANs tab instead of Calendar', (tester) async {
    final s = AppState(cfg: real, auth: FakeAuth(signedIn: true), pans: MemoryPanStore([asha]));
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pumpAndSettle();
    expect(find.text('Calendar'), findsNothing);
    await tester.tap(find.text('PANs'));
    await tester.pumpAndSettle();
    expect(s.screen, 'pans');
  });
}
