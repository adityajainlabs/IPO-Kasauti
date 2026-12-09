import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/apply/apply_draft.dart';
import 'package:ipolagao/pans/pan_store.dart';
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

  test('picking a saved PAN fills its UPI; a toast does not break the apply form', () async {
    final s = AppState();
    final d = ApplyDraft('x')..pick(const SavedPan('u', 'Asha', 'ABCPE1234F', upi: 'asha@okhdfc'));
    expect(d.upi.text, 'asha@okhdfc');
    d
      ..pick(const SavedPan('v', 'Dev', 'ABCPE1234G')) // bina UPI wala PAN likha hua UPI nahi mitata
      ..dispose();
    s
      ..openApply()
      ..toast('saved');
    // Apply me bhara UPI/demat saved PAN se alag: save karne ka option; save ke baad nahi.
    const pn = SavedPan('k', 'Asha', 'ABCPE1234F');
    await s.putPan(pn);
    s.draft!
      ..pick(pn)
      ..dep = 'CDSL'
      ..bo.text = '1234567890123456'
      ..upi.text = 'new@okhdfc';
    final keep = s.draftPan!;
    expect((keep.id, keep.pan, keep.upi, keep.boId), (pn.id, pn.pan, 'new@okhdfc', '1234567890123456'));
    expect(PanRules.check(keep, s.pans), isEmpty);
    s.draft!.upi.addListener(() {}); // pehle toast draft ke controllers dispose kar deta tha (yahan assert phat-ta)
  });
}
