import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/state.dart';

import 'features_test.dart' show real;

// Sirf nakli PAN/UPI.
const investor = InvestorInput(pan: 'ABCPE1234F', depository: 'CDSL', clientBenId: '1234567890123456', upi: 'a@ok', clientName: 'A B');

Future<AppState> pump(WidgetTester tester, {AuthService? auth, MockRepo? repo, String screen = 'allot'}) async {
  tester.view.physicalSize = const Size(390, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final s = AppState(cfg: real, auth: auth, repo: repo, startScreen: screen);
  await tester.pumpWidget(IpoLagaoApp(state: s));
  await tester.pumpAndSettle();
  return s;
}

Future<ApplyResult> applyTo(MockRepo r, String status, String key) async {
  final x = (await r.ipos(status: [status])).items.first;
  return r.apply(
    ApplyRequest(
      ipoId: x.id,
      bids: [BidInput(quantity: x.minBid!, atCutOff: true)],
      investor: investor,
    ),
    key,
  );
}

void main() {
  testWidgets('signed out: sign-in card, other-broker note and Coming soon; no sample demo in real mode', (tester) async {
    final auth = FakeAuth();
    final s = await pump(tester, auth: auth);
    expect(find.text('Sign in to see your applications'), findsOneWidget);
    expect(find.textContaining('another broker or bank'), findsOneWidget);
    expect(find.text('IPOs applied through another broker'), findsOneWidget);
    expect(find.text('Sample data (MOCK mode)'), findsNothing);

    await tester.tap(find.text('Continue with Google'));
    await tester.pumpAndSettle();
    expect(auth.signedIn, isTrue);
    expect(s.apps.data, isEmpty);
    expect(find.text('No applications yet'), findsOneWidget);
  });

  testWidgets('sign-in not allowed shows the clear message', (tester) async {
    final s = await pump(tester, auth: FakeAuth(signedIn: true));
    s.authNote = 'not_allowed';
    await s.signOut();
    s.authNote = 'not_allowed';
    s.set(() {});
    await tester.pumpAndSettle();
    expect(find.text(s.l.errSignInNotAllowed), findsOneWidget);
  });

  testWidgets('queued application: list, detail with 10 AM note, cancel with confirm', (tester) async {
    final repo = MockRepo(latency: Duration.zero);
    final q = await applyTo(repo, 'upcoming', 'k-queued-1');
    final s = await pump(tester, auth: FakeAuth(signedIn: true), repo: repo);
    expect(find.text('Queued'), findsOneWidget);

    await tester.tap(find.text('Queued'));
    await tester.pumpAndSettle();
    expect((s.screen, s.appId), ('app', q.application.id));
    expect(find.textContaining('Goes to NSE at 10 AM on'), findsOneWidget);
    expect(find.text('XXXXXX234F'), findsOneWidget);
    expect(find.text('ABCPE1234F'), findsNothing);

    await tester.tap(find.text('Cancel application'));
    await tester.pumpAndSettle();
    expect(find.text('Cancel this application? All its bids are withdrawn.'), findsOneWidget);
    await tester.tap(find.text('Cancel application').last);
    await tester.pumpAndSettle();
    expect(s.appOf(q.application.id).data!.status, 'cancelled');
    expect(s.apps.data!.single.status, 'cancelled');
    expect(find.text('Cancel application'), findsNothing);
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('submitted application: allotment check (not out yet while open)', (tester) async {
    final repo = MockRepo(latency: Duration.zero);
    final a = await applyTo(repo, 'open', 'k-open-1');
    final s = await pump(tester, auth: FakeAuth(signedIn: true), repo: repo);
    s.openApp(a.application.id);
    await tester.pumpAndSettle();
    expect(find.text('NSE has your application. Approve the UPI mandate in your UPI app.'), findsOneWidget);
    await tester.tap(find.text('Check allotment'));
    await tester.pumpAndSettle();
    expect(find.text('Result not out yet. Check again after the allotment date.'), findsOneWidget);

    // submitted par cancel server band rakhta hai: 403 ka saaf sandesh.
    await tester.tap(find.text('Cancel application'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel application').last);
    await tester.pumpAndSettle();
    expect(s.toastMsg, s.l.errCancelDisabled);
    await tester.pump(const Duration(seconds: 3));
  });
}
