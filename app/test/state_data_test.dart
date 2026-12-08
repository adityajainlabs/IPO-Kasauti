import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/client.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/auth/auth.dart';
import 'package:ipolagao/state.dart';

/// MockRepo jiske ipos() ko test rok/chhod sakta hai, aur me() ko fail kara sakta hai.
class GatedRepo extends MockRepo {
  GatedRepo() : super(latency: Duration.zero);
  final gates = <Completer<void>>[];
  bool gate = false;
  Object? meError;

  @override
  Future<IpoPage> ipos({List<String> status = const [], String? board, String? q, String? cursor, int limit = 20}) async {
    if (gate) {
      final c = Completer<void>();
      gates.add(c);
      await c.future;
    }
    return super.ipos(status: status, board: board, q: q, cursor: cursor, limit: limit);
  }

  @override
  Future<Me> me() async => meError != null ? throw meError! : super.me();
}

void main() {
  test('list: first page, then more with the cursor, until done', () async {
    final s = AppState();
    await s.loadList(status: 'closed');
    final first = s.list.items.length;
    expect(first, greaterThan(0));
    while (!s.list.done) {
      await s.loadList(status: 'closed', more: true);
    }
    expect(s.list.items.map((i) => i.id).toSet(), hasLength(s.list.items.length)); // koi duplicate nahi
    expect(s.list.items.every((i) => i.status == 'closed'), isTrue);
  });

  test('list: a filter change drops the old answer that comes late', () async {
    final repo = GatedRepo();
    final s = AppState(repo: repo);
    await Future<void>.delayed(Duration.zero); // home ka pehla load gate ke bina
    repo.gate = true;
    final slow = s.loadList(status: 'open');
    final fast = s.loadList(status: 'closed');
    repo.gates[1].complete();
    await fast;
    repo.gates[0].complete();
    await slow;
    expect(s.list.key, startsWith('closed'));
    expect(s.list.items.every((i) => i.status == 'closed'), isTrue);
  });

  test('home loads open, upcoming and listed', () async {
    final s = AppState();
    await s.loadHome();
    expect(s.openIpos.data!.items.every((i) => i.status == 'open'), isTrue);
    expect(s.upcomingIpos.hasData && s.listedIpos.hasData, isTrue);
  });

  test('detail and subscription load once while fresh', () async {
    final s = AppState();
    await s.loadIpo('aarohan');
    final at = s.detailOf('aarohan').at;
    await s.loadIpo('aarohan');
    expect(s.detailOf('aarohan').at, at);
    await s.loadSub('aarohan');
    expect(s.subOf('aarohan').data!.totals, hasLength(3));
    await s.loadIpo('nope');
    expect((s.detailOf('nope').error as ApiException).status, 404);
  });

  test('login loads /me; 401 or sign_in_not_allowed signs out and clears account data', () async {
    final repo = GatedRepo();
    final auth = FakeAuth();
    final s = AppState(repo: repo, auth: auth);
    await auth.signInWithGoogle();
    await Future<void>.delayed(Duration.zero);
    expect(s.me.data?.canApply, isTrue);

    repo.meError = const ApiException(403, 'sign_in_not_allowed');
    await s.loadMe();
    expect(auth.signedIn, isFalse);
    expect(s.me.data, isNull);

    await auth.signInWithGoogle();
    repo.meError = const ApiException(401, 'unauthorized');
    await s.loadMe();
    expect(auth.signedIn, isFalse);
  });

  test('allotment check updates the application everywhere', () async {
    final s = AppState(auth: FakeAuth(signedIn: true));
    final open = (await s.repo.ipos(status: ['open'])).items.first;
    final res = await s.repo.apply(
      ApplyRequest(
        ipoId: open.id,
        bids: [BidInput(quantity: open.minBid!, atCutOff: true)],
        investor: const InvestorInput(
          pan: 'ABCPE1234F',
          depository: 'CDSL',
          clientBenId: '1234567890123456',
          upi: 'a@ok',
          clientName: 'A B',
        ),
      ),
      'key-allot-1',
    );
    await s.loadApps();
    await s.checkAllotment(res.application.id);
    expect(s.allotOf(res.application.id).data!.status, 'not_available'); // abhi open hai
  });
}
