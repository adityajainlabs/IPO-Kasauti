import 'dart:convert';
import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/kv.dart';
import 'package:ipolagao/l10n/app_localizations.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/reminders/reminders.dart';
import 'package:ipolagao/state.dart';

final l = lookupAppLocalizations(const Locale('en'));
const x = RemindedIpo(id: 'x', name: 'Saffron Tiles', open: '2026-12-07', close: '2026-12-09', allot: '2026-12-10', list: '2026-12-14');
const all = {'open': true, 'closing': true, 'allot': true, 'listing': true};

void main() {
  test('plan: 9 AM IST open/close/listing, 6 PM allotment; past and switched-off kinds skipped', () {
    final now = DateTime.utc(2026, 12, 8); // khulne ke baad
    final r = planReminders(x, all, now, l);
    expect(r.map((e) => (e.kind, e.at)), [
      ('closing', DateTime.utc(2026, 12, 9, 3, 30)),
      ('allot', DateTime.utc(2026, 12, 10, 12, 30)),
      ('listing', DateTime.utc(2026, 12, 14, 3, 30)),
    ]);
    expect(r.first.title, 'Last day for Saffron Tiles');
    expect(r.first.ipoId, 'x');
    expect(planReminders(x, {...all, 'allot': false}, now, l).map((e) => e.kind), ['closing', 'listing']);
  });

  test('ids are stable and distinct per kind', () {
    final ids = {for (final k in kReminderKinds) reminderId('x', k)};
    expect(ids, hasLength(4));
    expect(reminderId('x', 'open'), reminderId('x', 'open'));
    expect(reminderId('x', 'open'), isNot(reminderId('y', 'open')));
    expect(ids.every((i) => i >= 0 && i < 1 << 31), isTrue);
  });

  test('toggle schedules and saves; prefs and master switch reschedule; reload keeps it', () async {
    final kv = MemoryKv(), n = FakeNotifier();
    final s = AppState(kv: kv, notifier: n); // MOCK ghadi: 3 Dec 2026
    await Future<void>.delayed(Duration.zero);
    final ipo = IpoSummary.fromJson({
      'id': 'x',
      'company_name': 'Saffron Tiles',
      'board': 'mainboard',
      'status': 'upcoming',
      'open_date': '2026-12-07',
      'close_date': '2026-12-09',
      'expected_allotment_date': '2026-12-10',
      'expected_listing_date': '2026-12-14',
    });
    await s.toggleRemind(ipo);
    expect(n.scheduled, hasLength(4));
    expect(s.toastMsg, l.remindSet);
    expect((jsonDecode(kv.data['reminders_v1']!) as Map)['ipos'], hasLength(1));

    await s.setPref('listing');
    expect(n.scheduled.values.map((r) => r.kind), isNot(contains('listing')));
    await s.setRemindersOn(false);
    expect(n.scheduled, isEmpty);
    await s.setRemindersOn(true);
    expect(n.scheduled, hasLength(3));

    final again = AppState(kv: kv, notifier: FakeNotifier());
    await Future<void>.delayed(Duration.zero);
    expect((again.isReminded('x'), again.prefs['listing']), (true, false));

    await s.toggleRemind(ipo);
    expect(n.scheduled, isEmpty);
    expect(s.isReminded('x'), isFalse);
  });

  test('permission denied: nothing scheduled, clear message', () async {
    final n = FakeNotifier(allow: false);
    final s = AppState(notifier: n);
    await Future<void>.delayed(Duration.zero);
    await s.toggleRemind((await s.repo.ipos(status: ['upcoming'])).items.first);
    expect((n.scheduled.isEmpty, s.toastMsg), (true, l.notifDenied));
  });

  testWidgets('detail button toggles the reminder; tapping a notification opens the IPO', (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final n = FakeNotifier();
    final s = AppState(notifier: n);
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pumpAndSettle();
    final id = s.upcomingIpos.data!.items.first.id;
    s.openIpo(id);
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsLabel('Remind me'));
    await tester.pumpAndSettle();
    expect(s.isReminded(id), isTrue);
    expect(find.bySemanticsLabel('Reminder on'), findsOneWidget);

    s.go('home');
    n.onTap!(id);
    await tester.pumpAndSettle();
    expect((s.screen, s.ipoId), ('detail', id));
    await tester.pump(const Duration(seconds: 3));
  });
}
