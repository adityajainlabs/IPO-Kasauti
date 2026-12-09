import 'dart:ui';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' show TextField;
import 'package:ipolagao/main.dart';
import 'package:ipolagao/pans/pan_store.dart';
import 'package:ipolagao/state.dart';

import 'features_test.dart' show real;

// Sirf nakli PANs (asli kabhi nahi).
const a = SavedPan('a', 'Asha', 'ABCPE1234F');

void main() {
  test('rules: PAN, duplicate, NSDL DP + client, CDSL BO', () {
    expect(PanRules.check(a, const []), isEmpty);
    expect(PanRules.check(const SavedPan('b', ' ', 'abc'), const []), {'name': 'required', 'pan': 'invalid_pan'});
    expect(PanRules.check(const SavedPan('b', 'Dev', 'ABCPE1234F'), [a]), {'pan': 'duplicate'});
    expect(PanRules.check(a, [a]), isEmpty); // khud se duplicate nahi
    expect(PanRules.check(const SavedPan('b', 'Dev', 'ABCPE1234G', depository: 'NSDL', dpId: 'IN30123', boId: '1234567'), const []), {
      'dp_id': 'invalid_dp_id',
      'bo_id': 'invalid_client_ben_id',
    });
    expect(PanRules.check(const SavedPan('b', 'Dev', 'ABCPE1234G', depository: 'CDSL', boId: '1234567890123456'), const []), isEmpty);
  });

  test('saved UPI: optional, checked, round-trips and is not in toString', () {
    const withUpi = SavedPan('u', 'Asha', 'ABCPE1234F', upi: 'asha@okhdfc');
    expect(PanRules.check(withUpi, const []), isEmpty);
    expect(PanRules.check(const SavedPan('u', 'Asha', 'ABCPE1234F', upi: 'not a upi'), const []), {'upi': 'invalid_upi'});
    expect(SavedPan.fromJson(withUpi.toJson().cast()).upi, 'asha@okhdfc');
    expect(SavedPan.fromJson(a.toJson().cast()).upi, isNull); // purana data bina upi ke
    expect('$withUpi', isNot(contains('asha@okhdfc')));
  });

  test('toString and masked never show the PAN', () {
    expect('$a', isNot(contains('ABCPE1234F')));
    expect(a.masked, 'XXXXXX234F');
  });

  test('secure store round-trips JSON under one key', () async {
    FlutterSecureStorage.setMockInitialValues({});
    final store = SecurePanStore();
    expect(await store.load(), isEmpty);
    await store.save([a, const SavedPan('b', 'Dev', 'BXTPM5678L', depository: 'CDSL', boId: '1234567890123456')]);
    final back = await store.load();
    expect(back.map((p) => (p.id, p.pan, p.depository, p.boId)), [
      ('a', 'ABCPE1234F', null, null),
      ('b', 'BXTPM5678L', 'CDSL', '1234567890123456'),
    ]);
  });

  test('real mode starts with no PANs; put, edit and delete save to the store', () async {
    final store = MemoryPanStore();
    final s = AppState(cfg: real, pans: store);
    await Future<void>.delayed(Duration.zero);
    expect(s.pansReady, isTrue);
    expect(s.pans, isEmpty);

    expect(await s.putPan(a), isEmpty);
    expect(await s.putPan(const SavedPan('a', 'Asha V', 'ABCPE1234F')), isEmpty);
    expect(s.pans.single.name, 'Asha V');
    expect((await store.load()).single.name, 'Asha V');
    expect(await s.putPan(const SavedPan('c', 'X', 'ABCPE1234F')), {'pan': 'duplicate'});

    await s.deletePan('a');
    expect(await store.load(), isEmpty);
    expect(store.saves, 3);
  });

  testWidgets('screen: add with CDSL demat, error shown, then delete with confirm', (tester) async {
    tester.view.physicalSize = const Size(390, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final store = MemoryPanStore();
    final s = AppState(cfg: real, pans: store, startScreen: 'profile');
    await tester.pumpWidget(IpoLagaoApp(state: s));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Saved PANs'));
    await tester.pumpAndSettle();
    expect(s.screen, 'pans');

    await tester.tap(find.text('Add family PAN'));
    await tester.pumpAndSettle();
    final fields = find.byType(TextField);
    await tester.enterText(fields.at(0), 'Asha');
    await tester.enterText(fields.at(1), 'abcpe1234f');
    await tester.tap(find.text('CDSL'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).at(2), '1234');
    await tester.tap(find.text('Save on device'));
    await tester.pumpAndSettle();
    expect(find.text('CDSL BO ID is 16 digits.'), findsOneWidget);

    await tester.enterText(find.byType(TextField).at(2), '1234567890123456');
    await tester.tap(find.text('Save on device'));
    await tester.pumpAndSettle();
    expect(find.text('XXXXXX234F · CDSL'), findsOneWidget);
    expect(find.text('ABCPE1234F'), findsNothing);
    expect((await store.load()).single.pan, 'ABCPE1234F');

    await tester.tap(find.bySemanticsLabel('Remove Asha'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
    expect(s.pans, isEmpty);
    await tester.pump(const Duration(seconds: 3));
  });
}
