import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/client.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/pans/pan_store.dart';

// Saved PANs on the account (server). Sirf nakli PANs.
const asha = SavedPan('old-1', 'Asha', 'ABCPE1234F', depository: 'NSDL', dpId: 'IN301234', boId: '12345678', upi: 'asha@okhdfc');
const dev = SavedPan('old-2', 'Dev', 'BXTPM5678L');

/// MockRepo that can pretend to be signed out.
class SignedOut extends MockRepo {
  SignedOut() : super(latency: Duration.zero);
  @override
  Future<List<Map<String, dynamic>>> savedPans() async => throw const ApiException(401, 'unauthorized');
}

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('newPanId is a UUID v4', () {
    final id = newPanId();
    expect(id, matches(RegExp(r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$')));
    expect(newPanId(), isNot(id));
  });

  test('first load moves the phone list to the account and deletes it from the phone', () async {
    final phone = SecurePanStore();
    await phone.save([asha, dev]);
    final repo = MockRepo(latency: Duration.zero);
    final store = AccountPanStore(repo, phone);

    final list = await store.load();
    expect(list.map((p) => p.name), ['Asha', 'Dev']);
    expect(list.first.dpId, 'IN301234');
    expect(list.first.boId, '12345678');
    expect(list.first.upi, 'asha@okhdfc');
    expect(list.last.depository, isNull); // PAN alone stays PAN alone
    expect(list.every((p) => RegExp(r'^[0-9a-f-]{36}$').hasMatch(p.id)), isTrue); // old ids replaced
    expect(await phone.load(), isEmpty); // nothing left on the phone
    expect(await AccountPanStore(repo, phone).load(), hasLength(2)); // a second phone sees the same list
  });

  test('signed out: nothing read from the account, phone list kept for later', () async {
    final phone = SecurePanStore();
    await phone.save([asha]);
    await expectLater(AccountPanStore(SignedOut(), phone).load(), throwsA(isA<ApiException>()));
    expect(await phone.load(), hasLength(1));
  });

  test('save sends only changes: new and edited PUT, removed DELETE', () async {
    final repo = MockRepo(latency: Duration.zero);
    final store = AccountPanStore(repo);
    await store.load();
    final a = SavedPan(newPanId(), 'Asha', 'ABCPE1234F');
    final d = SavedPan(newPanId(), 'Dev', 'BXTPM5678L');
    await store.save([a, d]);
    expect((await repo.savedPans()).length, 2);

    final edited = SavedPan(a.id, 'Asha', 'ABCPE1234F', depository: 'CDSL', boId: '1234567812345678', upi: 'asha@ybl');
    await store.save([edited]); // Dev removed, Asha edited
    final now = await repo.savedPans();
    expect(now, hasLength(1));
    expect(now.single['client_ben_id'], '1234567812345678');
    expect(now.single.containsKey('dp_id'), isFalse); // CDSL: no DP ID sent
  });

  test('same PAN twice on the account is refused (409)', () async {
    final repo = MockRepo(latency: Duration.zero);
    final store = AccountPanStore(repo);
    await store.load();
    await store.save([SavedPan(newPanId(), 'Asha', 'ABCPE1234F')]);
    final other = AccountPanStore(repo);
    await other.load();
    await expectLater(
      other.save([...await other.load(), SavedPan(newPanId(), 'Asha again', 'ABCPE1234F')]),
      throwsA(isA<ApiException>().having((e) => e.status, 'status', 409)),
    );
  });
}
