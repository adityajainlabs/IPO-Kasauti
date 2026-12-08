import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/state.dart';

/// Calendar ke maange gaye range yaad rakhta hai aur tay events deta hai.
class CalRepo extends MockRepo {
  CalRepo() : super(latency: Duration.zero);
  final asked = <String>[];

  @override
  Future<CalendarRange> calendar(String from, String to) async {
    asked.add('$from|$to');
    CalendarEvent ev(String e) => CalendarEvent(event: e, ipoId: 'aarohan', companyName: 'Saffron Tiles Ltd', board: 'mainboard');
    return CalendarRange(from, to, [
      CalendarDay('2026-12-03', [ev('open')]),
      CalendarDay('2026-12-05', [ev('close'), ev('expected_allotment')]),
    ]);
  }
}

Future<(AppState, CalRepo)> pump(WidgetTester tester) async {
  tester.view.physicalSize = const Size(390, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final repo = CalRepo();
  final s = AppState(repo: repo, startScreen: 'calendar'); // MOCK ka din: 3 Dec 2026 (Guruvaar)
  await tester.pumpWidget(IpoLagaoApp(state: s));
  await tester.pumpAndSettle();
  return (s, repo);
}

void main() {
  testWidgets('month: loads the whole month, shows the picked day; tap opens detail', (tester) async {
    final (s, repo) = await pump(tester);
    expect(repo.asked, contains('2026-12-01|2026-12-31'));
    expect(find.text('Saffron Tiles Ltd'), findsOneWidget); // aaj: open

    await tester.tap(find.text('5'));
    await tester.pumpAndSettle();
    expect(find.text('Saffron Tiles Ltd'), findsNWidgets(2));
    expect(find.text('Est.'), findsOneWidget); // anumaanit allotment

    await tester.tap(find.bySemanticsLabel('Next month'));
    await tester.pumpAndSettle();
    expect(repo.asked.last, '2027-01-01|2027-01-31');
    expect(find.text('January 2027'), findsOneWidget);

    s.setCal(month: 0);
    await tester.pumpAndSettle();
    await tester.tap(find.text('3'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Saffron Tiles Ltd'));
    await tester.pumpAndSettle();
    expect((s.screen, s.ipoId), ('detail', 'aarohan'));
  });

  testWidgets('week: Monday to Sunday, only days with events (and today)', (tester) async {
    final (s, repo) = await pump(tester);
    await tester.tap(find.text('Week'));
    await tester.pumpAndSettle();
    expect(repo.asked.last, '2026-11-30|2026-12-06');
    expect(find.textContaining('Today'), findsOneWidget);
    expect(find.text('Saffron Tiles Ltd'), findsNWidgets(3));

    await tester.tap(find.bySemanticsLabel('Next week'));
    await tester.pumpAndSettle();
    expect((s.wOff, repo.asked.last), (1, '2026-12-07|2026-12-13'));
  });
}
