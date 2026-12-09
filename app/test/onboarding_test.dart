import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/kv.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/state.dart';

void main() {
  testWidgets('first launch shows three pages once; skip and later launches go straight in', (tester) async {
    tester.view.physicalSize = const Size(360, 560); // chhota phone: overflow nahi hona chahiye
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final kv = MemoryKv();
    var s = AppState(kv: kv, intro: true);
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pump();
    expect(find.text('Every IPO, before it opens'), findsOneWidget);
    expect(find.text('Home'), findsNothing); // bottom nav abhi nahi

    for (final next in ['Apply for the whole family in one tap', 'Follow it to allotment']) {
      await tester.tap(find.text('Next'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(find.text(next), findsOneWidget);
    }
    expect(find.text('Skip'), findsNothing);
    await tester.tap(find.text('Get started'));
    await tester.pump();
    expect((s.showIntro, find.text('Home').evaluate().isNotEmpty), (false, true));

    // Dobara kholne par nahi.
    s = AppState(kv: kv, intro: true);
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pump();
    expect(s.showIntro, false);

    // Skip bhi yaad rehta hai.
    final kv2 = MemoryKv();
    s = AppState(kv: kv2, intro: true);
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pump();
    await tester.tap(find.text('Skip'));
    await tester.pump();
    expect((s.showIntro, kv2.data.length), (false, 1));
  });
}
