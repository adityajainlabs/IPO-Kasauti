import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/config.dart';
import 'package:ipolagao/data/sample_data.dart';
import 'package:ipolagao/features.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/state.dart';

/// Asli mode ka config (network MockRepo se hi; yahan sirf UI ka niyam jaanchte hain).
const real = AppConfig(
  mock: false,
  apiBaseUrl: 'https://api.example.com',
  supabaseUrl: 'https://x.supabase.co',
  supabaseAnonKey: 'anon',
  googleWebClientId: 'web',
);

Future<void> pump(WidgetTester tester, AppState s) async {
  tester.view.physicalSize = const Size(390, 844);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(IpoLagaoApp(state: s));
  await tester.pumpAndSettle();
}

void main() {
  test('every flag is off until its backend exists', () {
    for (final f in Feature.values) {
      expect(isOn(f), isFalse, reason: '$f');
    }
  });

  testWidgets('real mode: no sample banner, no sample alerts, coming-soon cards instead', (tester) async {
    final s = AppState(cfg: real, startScreen: 'notifs');
    await pump(tester, s);
    expect(find.text('Sample data · for UI demonstration only'), findsNothing);
    expect(find.text('Alerts from IPOLagao'), findsOneWidget);
    for (final n in kNotifs) {
      expect(find.text(n.title[0]), findsNothing);
    }

    s.go('profile');
    await tester.pumpAndSettle();
    expect(find.text('हिन्दी'), findsNothing);
    expect(find.text('Coming soon'), findsWidgets);

    await tester.tap(find.text('Hindi'));
    await tester.pump();
    expect(s.toastMsg, 'This feature is coming soon.');
    await tester.pump(const Duration(seconds: 3));
  });

  testWidgets('mock mode keeps the sample banner', (tester) async {
    await pump(tester, AppState());
    expect(find.text('Sample data · for UI demonstration only'), findsOneWidget);
  });
}
