import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/state.dart';

import 'widget_test.dart' show loadFonts, pumpApp;

void main() {
  setUpAll(loadFonts);

  testWidgets('phone back goes one screen back, and asks before leaving from home', (tester) async {
    final s = AppState();
    await pumpApp(tester, s, () async {
      s.openIpo(s.openIpos.data!.items.first.id);
      await tester.pumpAndSettle();
      s.openApply();
      await tester.pumpAndSettle();

      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(s.screen, 'detail');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(s.screen, 'home');

      s.go('profile');
      s.openPans();
      await tester.pumpAndSettle();
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(s.screen, 'profile');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(s.screen, 'home');

      // Home par: app band nahi hota, pehle poochhta hai.
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.text('Leave IPOLagao?'), findsOneWidget);
      await tester.tap(find.text('Stay'));
      await tester.pumpAndSettle();
      expect(find.text('Leave IPOLagao?'), findsNothing);
      expect(s.screen, 'home');
    });
  });

  test('a toast does not break the apply form; PANs tab remembers where to go back', () async {
    final s = AppState()
      ..openApply()
      ..toast('saved');
    s.draft!.price.addListener(() {}); // pehle toast draft ke controllers dispose kar deta tha (yahan assert phat-ta)
    s.openPans();
    expect((s.screen, s.goBack(), s.screen), ('pans', true, 'apply'));
  });
}
