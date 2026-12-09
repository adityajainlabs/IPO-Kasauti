import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/reminders/reminders.dart';
import 'package:ipolagao/state.dart';

import 'features_test.dart' show real;

Future<AppState> pump(WidgetTester tester, AppState s) async {
  tester.view.physicalSize = const Size(390, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(IpoLagaoApp(state: s));
  await tester.pumpAndSettle();
  return s;
}

void main() {
  testWidgets('signed out: sign-in card; PANs and reminder settings still work', (tester) async {
    await pump(tester, AppState(cfg: real, startScreen: 'profile'));
    expect(find.text('Continue with Google'), findsOneWidget);
    expect(find.text('Saved PANs'), findsOneWidget);
    expect(find.text('Reminders on this phone'), findsOneWidget);
    expect(find.textContaining('No account, no login'), findsNothing);
  });

  testWidgets('already signed in at start: name and email show without a ?, then log out', (tester) async {
    final auth = FakeAuth(signedIn: true);
    // App pehle se login ke saath khula: koi auth event nahi, phir bhi /me aata hai.
    final s = await pump(tester, AppState(cfg: real, auth: auth, startScreen: 'profile'));
    expect(find.text('Demo User'), findsOneWidget);
    expect(find.text('d***@example.com'), findsOneWidget);
    expect(find.text('?'), findsNothing);
    expect(find.text('D'), findsOneWidget); // photo nahi: naam ka pehla akshar
    await tester.tap(find.text('Log out'));
    await tester.pumpAndSettle();
    expect(auth.signedIn, true); // pehle poochhta hai
    await tester.tap(find.text('Log out').last);
    await tester.pumpAndSettle();
    expect((auth.signedIn, s.me.data), (false, null));
    expect(find.text('Continue with Google'), findsOneWidget);
  });

  testWidgets('master switch hides the kinds and cancels scheduled reminders', (tester) async {
    final n = FakeNotifier();
    final s = await pump(tester, AppState(notifier: n, startScreen: 'profile'));
    await s.toggleRemind((await s.repo.ipos(status: ['upcoming'])).items.first);
    expect(n.scheduled, isNotEmpty);
    await tester.tap(find.text('Reminders on this phone'));
    await tester.pumpAndSettle();
    expect((s.remindersOn, n.scheduled.isEmpty), (false, true));
    expect(find.text(s.l.cOpen), findsNothing);
    await tester.pump(const Duration(seconds: 3));
  });
}
