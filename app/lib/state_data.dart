import 'package:flutter/foundation.dart';

import 'api/client.dart';
import 'api/models.dart';
import 'api/repo.dart';
import 'auth/auth.dart';

/// Ek cheez ka loading / data / error. Purana data error ke baad bhi rehta hai (retry tak dikhta rahe).
class Loadable<T> {
  T? data;
  Object? error;
  bool loading = false;
  DateTime? at;

  bool get hasData => data != null;

  /// docs/api.md ka Cache-Control: isse purana data dobara laate hain.
  bool fresh(Duration maxAge, DateTime now) => at != null && now.difference(at!) < maxAge;
}

/// IPO list screen: ek filter (status|board|q) ke pages, `next_cursor` se aage.
class IpoListData {
  String key = '';
  final items = <IpoSummary>[];
  String? cursor;
  bool loading = false, done = false;
  Object? error;
  int _gen = 0;
}

/// Backend se aane wala saara data aur uske loaders. [AppState] isse mix karta hai.
mixin DataState on ChangeNotifier {
  Repo get repo;
  AuthService get auth;

  /// Tests me ghadi pakki rakhne ke liye override.
  DateTime clock() => DateTime.now();

  static const _ipoAge = Duration(seconds: 60), _subAge = Duration(seconds: 30);

  // Home
  final openIpos = Loadable<IpoPage>(), upcomingIpos = Loadable<IpoPage>(), listedIpos = Loadable<IpoPage>();

  // IPO list screen
  final list = IpoListData();

  final _details = <String, Loadable<IpoDetail>>{};
  final _subs = <String, Loadable<Subscription>>{};
  final _cal = <String, Loadable<CalendarRange>>{};

  // Login wale
  final me = Loadable<Me>();
  final apps = Loadable<List<Application>>();
  final _app = <String, Loadable<Application>>{};
  final _allot = <String, Loadable<Allotment>>{};

  Loadable<IpoDetail> detailOf(String id) => _details.putIfAbsent(id, Loadable.new);
  Loadable<Subscription> subOf(String id) => _subs.putIfAbsent(id, Loadable.new);
  Loadable<CalendarRange> calOf(String from, String to) => _cal.putIfAbsent('$from|$to', Loadable.new);
  Loadable<Application> appOf(String id) => _app.putIfAbsent(id, Loadable.new);
  Loadable<Allotment> allotOf(String id) => _allot.putIfAbsent(id, Loadable.new);

  /// [slot] me [f] ka nateeja. Chalu load ke beech dobara nahi chalta.
  Future<void> load<T>(Loadable<T> slot, Future<T> Function() f) async {
    if (slot.loading) return;
    slot
      ..loading = true
      ..error = null;
    notifyListeners();
    try {
      slot
        ..data = await f()
        ..at = clock();
    } catch (e) {
      slot.error = e;
      await onApiError(e);
    } finally {
      slot.loading = false;
      notifyListeners();
    }
  }

  /// 401 (refresh ke baad bhi) = session khatam: logout taaki login dobara dikhe.
  /// 403 sign_in_not_allowed: dobara try se kuch nahi badlega, logout.
  @protected
  Future<void> onApiError(Object e) async {
    if (e is ApiException && (e.needsLogin || e.code == 'sign_in_not_allowed') && auth.signedIn) {
      authNote = e.code == 'sign_in_not_allowed' ? 'not_allowed' : 'expired';
      await auth.signOut();
    }
  }

  /// Login card par: kyun logout hua ('not_allowed' = 403 sign_in_not_allowed, 'expired' = 401).
  String? authNote;

  Future<void> loadHome({bool force = false}) => Future.wait([
    for (final (slot, st, n) in [(openIpos, 'open', 50), (upcomingIpos, 'upcoming', 50), (listedIpos, 'listed', 5)])
      if (force || !slot.fresh(_ipoAge, clock())) load(slot, () => repo.ipos(status: [st], limit: n)),
  ]);

  /// List screen ka pehla page ([more] = false) ya agla page. Filter badla to purana cursor nahi jaata.
  Future<void> loadList({required String status, String? board, String q = '', bool more = false}) async {
    final key = '$status|${board ?? ''}|${q.trim().toLowerCase()}';
    final l = list;
    if (key != l.key) {
      l
        ..key = key
        ..items.clear()
        ..cursor = null
        ..done = false
        ..error = null
        ..loading = false;
      more = false;
    } else if (more && (l.done || l.loading || l.cursor == null)) {
      return;
    } else if (!more) {
      l
        ..items.clear()
        ..cursor = null
        ..done = false;
    }
    final gen = ++l._gen;
    l
      ..loading = true
      ..error = null;
    notifyListeners();
    try {
      final page = await repo.ipos(status: [status], board: board, q: q.trim().isEmpty ? null : q, cursor: more ? l.cursor : null);
      if (gen != l._gen) return; // beech me filter badal gaya
      l.items.addAll(page.items);
      l.cursor = page.nextCursor;
      l.done = page.nextCursor == null;
    } catch (e) {
      if (gen != l._gen) return;
      l.error = e;
    } finally {
      if (gen == l._gen) {
        l.loading = false;
        notifyListeners();
      }
    }
  }

  Future<void> loadIpo(String id, {bool force = false}) {
    final d = detailOf(id);
    if (!force && d.fresh(_ipoAge, clock())) return Future.value();
    return load(d, () => repo.ipo(id));
  }

  Future<void> loadSub(String id, {bool force = false}) {
    final d = subOf(id);
    if (!force && d.fresh(_subAge, clock())) return Future.value();
    return load(d, () => repo.subscription(id));
  }

  Future<void> loadCal(String from, String to, {bool force = false}) {
    final d = calOf(from, to);
    if (!force && d.fresh(_ipoAge, clock())) return Future.value();
    return load(d, () => repo.calendar(from, to));
  }

  Future<void> loadMe() => load(me, repo.me);

  final adminIpos = Loadable<List<AdminIpo>>();
  Future<void> loadAdmin() => load(adminIpos, repo.adminIpos);

  /// Series save/hatao, phir list dobara. Galti ho to wahi lautata hai (form dikhata hai).
  Future<Object?> saveSeries(String ipoId, String? start, String? end) async {
    try {
      await repo.setSeries(ipoId, start, end);
    } catch (e) {
      await onApiError(e);
      return e;
    }
    await loadAdmin();
    return null;
  }
  Future<void> loadApps() => load(apps, repo.applications);
  Future<void> loadApp(String id) => load(appOf(id), () => repo.application(id));

  /// Allotment check; nateeja application me bhi daal dete hain.
  Future<void> checkAllotment(String id) async {
    await load(allotOf(id), () => repo.allotment(id));
    final a = allotOf(id).data;
    if (a == null) return;
    final one = appOf(id);
    if (one.data != null) one.data = one.data!.withAllotment(a);
    final all = apps.data;
    if (all != null) apps.data = [for (final x in all) x.id == id ? x.withAllotment(a) : x];
    notifyListeners();
  }

  /// Jin applications ka cancel chal raha hai.
  final cancelling = <String>{};

  /// Cancel. Kamyaab ho to naya haal sab jagah; warna error lautata hai (UI dikhaye).
  Future<Object?> cancelApp(String id) async {
    if (!cancelling.add(id)) return null;
    notifyListeners();
    try {
      putApp((await repo.cancel(id)).application);
      return null;
    } catch (e) {
      await onApiError(e);
      return e;
    } finally {
      cancelling.remove(id);
      notifyListeners();
    }
  }

  /// Logout par login wala saara data hatao.
  void clearAccount() {
    for (final l in <Loadable<Object>>[me, apps, adminIpos]) {
      l
        ..data = null
        ..error = null
        ..at = null;
    }
    _app.clear();
    _allot.clear();
  }

  /// Ek application ka naya haal sab jagah (list + detail).
  void putApp(Application a) {
    appOf(a.id)
      ..data = a
      ..at = clock();
    final all = apps.data;
    if (all != null) {
      apps.data = all.any((x) => x.id == a.id) ? [for (final x in all) x.id == a.id ? a : x] : [a, ...all];
    }
    notifyListeners();
  }
}
