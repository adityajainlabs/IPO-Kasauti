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
import 'package:ipolagao/state.dart';
import 'package:material_ui/material_ui.dart' show TextField;

import 'features_test.dart' show real;

// Sirf nakli PAN.
const asha = SavedPan('a', 'Asha Verma', 'ABCPE1234F', depository: 'CDSL', boId: '1234567890123456');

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
  test('draft: min lots, checks like the backend, request at cut-off has no price', () {
    final d = ApplyDraft('x')..lots = 1;
    expect(ApplyDraft.minLots(ipo(minBid: 300)), 3);
    expect(d.check(ipo(), const []).keys, containsAll(['pan', 'name', 'bo', 'upi']));
    d
      ..pick(asha)
      ..upi.text = 'asha@okbank';
    expect(d.check(ipo(), [asha]), isEmpty);
    expect(d.request(ipo(), [asha]).toJson()['bids'], [
      {'quantity': 148, 'at_cut_off': true},
    ]);
    d
      ..cutOff = false
      ..price.text = '120';
    expect(d.check(ipo(), [asha]), {'price': 'outside_price_band'});
    expect(d.check(ipo(), const [])['pan'], 'required');
    d.panId = 'b';
    expect(d.check(ipo(), [const SavedPan('b', 'Firm', 'ABCFE1234F')])['pan'], 'pan_not_individual');
    expect(d.amount(ipo()), 148 * 120);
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

  test('idempotency key: 32 hex, random; body fingerprint stable', () {
    expect(newIdemKey(Random(1)), matches(RegExp(r'^[0-9a-f]{32}$')));
    expect(newIdemKey(Random(1)), isNot(newIdemKey(Random(2))));
    expect(bodySig('{"a":1}'), bodySig('{"a":1}'));
    expect(bodySig('{"a":1}'), isNot(bodySig('{"a":2}')));
  });

  group('submit', () {
    Future<(AppState, KeyRepo, IpoSummary)> setup(String status, {LockResult lock = LockResult.ok}) async {
      final repo = KeyRepo();
      final s = AppState(cfg: real, repo: repo, auth: FakeAuth(signedIn: true), pans: MemoryPanStore([asha]), lock: FakeLock(lock));
      await Future<void>.delayed(Duration.zero);
      final x = (await repo.ipos(status: [status])).items.first;
      s
        ..ipoId = x.id
        ..openApply();
      s.draft!
        ..lots = ApplyDraft.minLots(x)
        ..pick(asha)
        ..upi.text = 'asha@okbank';
      return (s, repo, x);
    }

    test('timeout then retry reuses the same key; success clears it', () async {
      final (s, repo, x) = await setup('open');
      repo.failFirst = 1;
      await s.submitApply(x);
      expect((s.draft!.error as ApiException).code, 'timeout');
      await s.submitApply(x);
      expect(repo.keys, hasLength(2));
      expect(repo.keys[0], repo.keys[1]);
      expect(s.draft!.result!.httpStatus, 201);
      expect(s.apps.data, isNull); // list load nahi hui thi; detail me hai
      expect(s.appOf(s.draft!.result!.application.id).data!.status, 'submitted');
    });

    test('upcoming → 202 queued with queued_for', () async {
      final (s, _, x) = await setup('upcoming');
      await s.submitApply(x);
      final r = s.draft!.result!;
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
      final (s, repo, x) = await setup('open');
      s.draft!.upi.text = 'bad';
      await s.submitApply(x);
      expect(s.draft!.errs, {'upi': 'invalid_upi'});
      expect(((s.lock as FakeLock).asked, repo.keys.length), (0, 0));
    });
  });

  testWidgets('screen: sign in first, then pick PAN, fill UPI, apply; queued result shown', (tester) async {
    tester.view.physicalSize = const Size(390, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final auth = FakeAuth();
    final s = AppState(cfg: real, auth: auth, pans: MemoryPanStore([asha]));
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
    await tester.tap(find.text('Asha Verma · XXXXXX234F'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'asha@okbank');
    await tester.tap(find.textContaining('Apply for'));
    await tester.pumpAndSettle();
    expect(find.text('Application queued'), findsOneWidget);
    expect(find.textContaining('The UPI mandate comes then'), findsOneWidget);
    await tester.tap(find.text('View application'));
    await tester.pumpAndSettle();
    expect(s.screen, 'app');
  });
}
