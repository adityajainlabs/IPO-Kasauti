import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/state.dart';

import 'features_test.dart' show real;
import 'profile_test.dart' show pump;
import 'widget_test.dart' show loadFonts;

void main() {
  setUpAll(loadFonts);

  test('admin models parse the API shape', () {
    final x = AdminIpo.fromJson({
      'id': 'i1',
      'company_name': 'Guj Victory Ltd',
      'symbol': 'GUJVICTORY',
      'status': 'open',
      'effective_prefix': 'KAS',
      'real_applications': 3,
      'series': {'start': 'JBL121690001', 'end': 'JBL121691001', 'next': null, 'total': 1001, 'used': 1001, 'remaining': 0},
    });
    expect((x.series!.start, x.series!.next, x.series!.remaining, x.effectivePrefix), ('JBL121690001', null, 0, 'KAS'));
    expect(AdminIpo.fromJson({'id': 'i2', 'company_name': 'X', 'status': 'open', 'series': null}).series, isNull);
    expect(Me.fromJson({'user_id': 'u', 'is_admin': true}).isAdmin, isTrue);
    expect(Me.fromJson({'user_id': 'u'}).isAdmin, isFalse);
  });

  testWidgets('admin entry shows only for admins; series can be set, rejected and removed', (tester) async {
    final s = await pump(tester, AppState(cfg: real, auth: FakeAuth(signedIn: true), startScreen: 'profile'));
    expect(find.text('Admin'), findsNothing); // /me aane se pehle nahi
    await s.loadMe();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Admin'));
    await tester.pumpAndSettle();
    expect(s.screen, 'admin');
    expect(find.text('JBL121690001 – JBL121691001'), findsOneWidget);
    expect(find.text('JBL121690043'), findsOneWidget); // next number

    // Aarohan: abhi series nahi.
    await tester.tap(find.text('Set series').first);
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(0), 'abc0001');
    await tester.enterText(find.byType(TextField).at(1), 'ABC0000');
    await tester.tap(find.text('Save series'));
    await tester.pumpAndSettle();
    expect(find.textContaining('same letters, same length'), findsOneWidget);

    await tester.enterText(find.byType(TextField).at(1), 'ABC0100');
    await tester.tap(find.text('Save series'));
    await tester.pumpAndSettle();
    expect(find.text('ABC0001 – ABC0100'), findsOneWidget);
    final aarohan = s.adminIpos.data!.firstWhere((x) => x.id == 'aarohan');
    expect((aarohan.series!.total, aarohan.series!.next), (100, 'ABC0001'));

    await tester.tap(find.text('Change series').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove series'));
    await tester.pumpAndSettle();
    expect(find.text('ABC0001 – ABC0100'), findsNothing);
    await tester.pump(const Duration(seconds: 3)); // toast ka timer
  });
}
