import 'dart:io';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:ipo_kasauti/data/sample_data.dart';
import 'package:ipo_kasauti/format.dart';
import 'package:ipo_kasauti/logic.dart';
import 'package:ipo_kasauti/main.dart';
import 'package:ipo_kasauti/motion.dart';
import 'package:ipo_kasauti/screens/home.dart';
import 'package:ipo_kasauti/state.dart';

/// Pumps the app at the prototype's 390×844 size.
Future<void> pumpApp(WidgetTester tester, AppState s, Future<void> Function() body) async {
  tester.view.physicalSize = const Size(390, 844);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(KasautiApp(state: s));
  await tester.pumpAndSettle();
  await body();
}

/// Loads the app's bundled fonts, so text has its real width and overflows are real.
Future<void> loadFonts() async {
  final families = <String, List<String>>{};
  for (final f in Directory('assets/fonts').listSync().whereType<File>()) {
    families.putIfAbsent(f.uri.pathSegments.last.split('-').first, () => []).add(f.path);
  }
  for (final MapEntry(key: family, value: paths) in families.entries) {
    final loader = FontLoader(family);
    for (final p in paths) {
      loader.addFont(File(p).readAsBytes().then((b) => ByteData.view(b.buffer)));
    }
    await loader.load();
  }
}

void main() {
  setUpAll(loadFonts);

  test('formats numbers like the prototype', () {
    expect(localeIn(1240), '1,240');
    expect(localeIn(123456), '1,23,456');
    expect(localeIn(4.1), '4.1');
    expect(inr(328 * 45), '₹14,760');
    expect(pctS(540 / 1240 * 100), '43.5%');
    expect(mult(tot([3.42, 5.10, 2.85])), '3.47x');
    expect(gainL(-6.2), '-6.2%');
    expect(fd('2026-12-04', 0), '4 Dec');
  });

  test('scores the featured IPO', () {
    final s = AppState();
    final c = runChecks(kIpos.first, s);
    expect(c.map((r) => r.st), ['pass', 'pass', 'pass', 'pass', 'fail', 'pass', 'fail']);
    expect(scoreLabel(passedCount(kIpos.first, s), s), '5 of 7 checks passed');
  });

  testWidgets('navigates home → detail → back and switches theme', (tester) async {
    final s = AppState();
    await pumpApp(tester, s, () async {
      expect(find.text('Namaste, Rohan'), findsOneWidget);

      await tester.tap(find.bySemanticsLabel('View analysis'));
      await tester.pumpAndSettle();
      expect(s.screen, 'detail');
      expect(s.dtab, 'analysis');
      expect(find.text('5/7'), findsOneWidget);

      await tester.tap(find.bySemanticsLabel('Back'));
      await tester.pumpAndSettle();
      expect(s.screen, 'home');

      s.go('profile');
      await tester.pumpAndSettle();
      await tester.tap(find.text('Light'));
      await tester.pumpAndSettle();
      expect(s.theme, 'light');
    });
  });

  for (final theme in ['dark', 'light']) {
    for (final screen in ['home', 'ipos', 'detail', 'analysis', 'calendar', 'allot', 'notifs', 'profile']) {
      testWidgets('renders $screen ($theme)', (tester) async {
        await pumpApp(tester, AppState(theme: theme, startScreen: screen), () async {
          expect(tester.takeException(), isNull);
        });
      });
    }
  }

  for (final screen in ['home', 'ipos', 'detail', 'analysis', 'calendar', 'allot', 'notifs', 'profile']) {
    testWidgets('renders $screen in Hindi', (tester) async {
      await pumpApp(tester, AppState(startScreen: screen)..lang = 'hi', () async {
        expect(tester.takeException(), isNull);
      });
    });
  }

  testWidgets('demand tab and allotment check run', (tester) async {
    final s = AppState(startScreen: 'detail');
    await pumpApp(tester, s, () async {
      s.set(() => s.dtab = 'demand');
      await tester.pumpAndSettle();
      expect(find.text('3.47x'), findsWidgets);

      s.go('allot');
      await tester.pumpAndSettle();
      s.check();
      await tester.pump(const Duration(seconds: 3));
      await tester.pump(const Duration(milliseconds: 300));
      expect(s.run, {'orbit': 'done', 'vindhya': 'done', 'mithila': 'err'});
      expect(find.text('2 allotted · 3 PANs'), findsOneWidget);
      s.retry();
      await tester.pump(const Duration(seconds: 2));
      expect(s.run['mithila'], 'done');
    });
  });

  test('countdown and this-week summary', () {
    expect(countdownLabel(const Duration(days: 1, hours: 4, minutes: 32, seconds: 5)), '1d 04h 32m 05s');
    expect(countdownLabel(const Duration(minutes: 3)), '00h 03m 00s');
    expect(biddingCloses('2026-12-04'), DateTime(2026, 12, 4, 17));
    expect(weekCounts(), {'o': 2, 'c': 3, 'a': 5, 'l': 5});
  });

  testWidgets('home greets by name, shows the countdown and This week', (tester) async {
    await pumpApp(tester, AppState(), () async {
      expect(find.text('Namaste, Rohan'), findsOneWidget);
      expect(find.text('Closes in'), findsOneWidget);
      for (final unit in ['days', 'hrs', 'min', 'sec']) {
        expect(find.text(unit), findsOneWidget);
      }
      expect(find.text('5/7', findRichText: true), findsOneWidget);
      expect(find.text('2 opening · 3 closing · 5 allotments · 5 listings'), findsOneWidget);
    });
  });

  testWidgets('shows glowing placeholders until ready', (tester) async {
    final s = AppState(ready: false);
    await tester.pumpWidget(KasautiApp(state: s));
    await tester.pump();
    expect(find.bySemanticsLabel('Loading'), findsOneWidget);
    expect(find.text('Namaste, Rohan'), findsNothing);
    s.set(() => s.ready = true);
    await tester.pump();
    expect(find.text('Namaste, Rohan'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('an allotment fires the confetti', (tester) async {
    final s = AppState(startScreen: 'allot');
    await pumpApp(tester, s, () async {
      expect(s.celebrate, 0);
      s.check();
      await tester.pump(const Duration(seconds: 3));
      expect(s.celebrate, 2); // Orbit and Vindhya each have an allotted PAN
      await tester.pump(const Duration(seconds: 2));
    });
  });

  testWidgets('lazy list builds 10 first, then more on scroll', (tester) async {
    final s = AppState();
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    await tester.pumpWidget(
      App(
        state: s,
        child: MaterialApp(
          home: Scaffold(
            body: SingleChildScrollView(
              controller: scroll,
              child: LazyColumn(itemCount: 35, itemBuilder: (_, i) => SizedBox(height: 100, child: Text('item $i'))),
            ),
          ),
        ),
      ),
    );
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('item 9', skipOffstage: false), findsOneWidget);
    expect(find.text('item 10', skipOffstage: false), findsNothing);
    expect(find.byType(SkeletonCard, skipOffstage: false), findsOneWidget);

    scroll.jumpTo(scroll.position.maxScrollExtent);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('item 19', skipOffstage: false), findsOneWidget);
    for (var i = 0; i < 3; i++) {
      scroll.jumpTo(scroll.position.maxScrollExtent);
      await tester.pump(const Duration(seconds: 1));
    }
    expect(find.text('item 34', skipOffstage: false), findsOneWidget);
    expect(find.byType(SkeletonCard, skipOffstage: false), findsNothing);
  });

  testWidgets('home search shows results as you type', (tester) async {
    await pumpApp(tester, AppState(), () async {
      await tester.enterText(find.byType(TextField).first, 'cement');
      await tester.pumpAndSettle();
      expect(find.text('Vindhya Cement Works'), findsWidgets);
      expect(find.text('Results'), findsOneWidget);
    });
  });

  test('PAN form rejects bad, empty and duplicate PANs', () {
    final s = AppState();
    s.nName.text = 'Mother';
    s.nPan.text = 'ABC123';
    s.savePan();
    expect(s.nErr, s.t('errPan'));
    s.nPan.text = 'ABCPM1234K'; // already saved for Rohan
    s.savePan();
    expect(s.nErr, s.t('errDup'));
    s.nName.text = '  ';
    s.nPan.text = 'QWERT5678Z';
    s.savePan();
    expect(s.nErr, s.t('errName'));
    s.nName.text = 'Mother';
    s.savePan();
    expect(s.nErr, '');
    expect(s.pans.last.pan, 'QWERT5678Z');
    expect(s.pans.length, 4);
  });
}
