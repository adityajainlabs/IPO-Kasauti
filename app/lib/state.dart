import 'dart:async';
import 'dart:convert';

import 'package:flutter/widgets.dart';

import 'api/client.dart';
import 'api/errors.dart';
import 'api/mock_repo.dart';
import 'api/repo.dart';
import 'apply/apply_draft.dart';
import 'auth/auth.dart';
import 'api/models.dart';
import 'config.dart';
import 'data/models.dart';
import 'data/sample_data.dart';
import 'format.dart';
import 'l10n/app_localizations.dart';
import 'lock.dart';
import 'kv.dart';
import 'logic.dart';
import 'pans/pan_store.dart';
import 'reminders/reminders.dart';
import 'state_data.dart';
import 'theme.dart';

/// All UI state of the prototype, in one place like the original component.
class AppState extends ChangeNotifier with DataState {
  AppState({
    this.cfg = AppConfig.sample,
    Repo? repo,
    AuthService? auth,
    PanStore? pans,
    Kv? kv,
    Notifier? notifier,
    AppLock? lock,
    String theme = 'dark',
    String startScreen = 'home',
    this.ready = true,
    bool intro = false,
  }) : repo = repo ?? MockRepo(latency: Duration.zero),
       auth = auth ?? FakeAuth(),
       panStore = pans ?? MemoryPanStore(cfg.mock ? kSamplePans : const []),
       kv = kv ?? MemoryKv(),
       notifier = notifier ?? FakeNotifier(),
       lock = lock ?? FakeLock(),
       themeN = ValueNotifier(theme),
       screen = startScreen == 'analysis' ? 'detail' : startScreen,
       dtab = startScreen == 'analysis' ? 'analysis' : 'overview' {
    appNow = cfg.mock ? demoNow : DateTime.now;
    this.auth.addListener(_onAuth);
    q.addListener(_onQ);
    hq.addListener(_onHq);
    _enter(screen);
    unawaited(_loadPans());
    unawaited(_loadReminders());
    if (intro) unawaited(_loadIntro());
  }

  /// Pehli baar ke panne (onboarding). null = abhi pata nahi (storage padh rahe hain), true = dikhao.
  /// Tests/default me false: seedha app.
  bool? showIntro = false;
  static const _introKey = 'intro_seen_v1';

  Future<void> _loadIntro() async {
    showIntro = null;
    String? seen;
    try {
      seen = await kv.read(_introKey);
    } on Object {
      seen = 'x'; // storage na khule to baar-baar mat dikhao
    }
    set(() => showIntro = seen == null);
  }

  void finishIntro() {
    set(() => showIntro = false);
    unawaited(kv.write(_introKey, '1').catchError((Object _) {}));
  }

  /// dart-define wala config; tests aur MOCK me [AppConfig.sample].
  final AppConfig cfg;

  @override
  final Repo repo;

  @override
  final AuthService auth;

  /// Login/logout: logout par account ka data hatao, login par /me lao.
  void _onAuth() {
    if (auth.signedIn) {
      authNote = null;
      loadMe();
      unawaited(_loadPans()); // saved PANs account par: login ke baad hi milte hain
      if (screen == 'allot' || screen == 'app') _enter(screen);
    } else {
      clearAccount();
      pans = []; // doosre account ke PAN na dikhen
      notifyListeners();
    }
  }

  // Navigation
  String screen;
  String back = 'home', nBack = 'home', pBack = 'profile', ipoId = 'aarohan', dtab;

  /// UI ki bhasha. V1 sirf English; Hindi strings app_hi.arb me hain.
  String get lang => _lang;
  set lang(String v) {
    _lang = v;
    l = lookupAppLocalizations(Locale(v));
  }

  String _lang = 'en';

  /// Saare UI strings (lib/l10n/app_en.arb).
  AppLocalizations l = lookupAppLocalizations(const Locale('en'));

  /// Theme on its own notifier so only MaterialApp's theme listens to it, not to every state change.
  final ValueNotifier<String> themeN;
  String get theme => themeN.value;
  set theme(String v) => themeN.value = v;

  /// Set to false while first data loads (e.g. from a backend); the shell shows glowing placeholders until then.
  bool ready;

  /// Bumped each time a registrar result includes an allotment, to fire the confetti.
  int celebrate = 0;
  final scroll = ScrollController();

  // Home + IPO list
  String ltab = 'open', seg = 'all', sort = 'date';
  bool hf = false;
  final hq = TextEditingController(), q = TextEditingController();

  // Detail
  final acc = {'rhp': true, 'ofs': false, 'fin': false, 'chk': false};
  int? chkOpen;

  // Calendar: 'month' ya 'week'; mOff/wOff = aaj ke mahine/hafte se kitna aage-peeche.
  String calView = 'month';
  String? _day;
  int mOff = 0, wOff = 0;

  /// Chuna hua din (month view); pehle aaj.
  String get day => _day ?? today;
  set day(String v) => _day = v;

  // Allotment
  /// Saved PANs (account par encrypted, [panStore]). MOCK me sample PANs.
  final PanStore panStore;
  List<SavedPan> pans = [];
  bool pansReady = false;
  bool addOpen = false, ran = false;
  final nName = TextEditingController(), nPan = TextEditingController();
  String nErr = '';
  final run = <String, String>{};
  final _timers = <Timer>[];

  // Notifications + settings
  String nf = 'all';
  final read = {'n4', 'n5', 'n6', 'n7'};

  /// Reminder ke prakar (kReminderKinds); Profile se on/off.
  final prefs = {'open': true, 'closing': true, 'allot': true, 'listing': true};
  final info = {'priv': false, 'about': false};
  bool sheet = false;
  String toastMsg = '';
  Timer? _toastTimer;

  // Data loading
  /// Aaj (IST); MOCK me sample data ka din.
  String get today => istToday();

  @override
  DateTime clock() => appNow();

  /// Home ka "This week": aaj se 7 din.
  (String, String) get weekRange => (today, fdIso(DateTime.parse(today).add(const Duration(days: 6))));

  /// Calendar ka mahina: pehla aur aakhri din.
  (String, String) get monthRange {
    final t = DateTime.parse(today), a = DateTime(t.year, t.month + mOff, 1), b = DateTime(a.year, a.month + 1, 0);
    return (fdIso(a), fdIso(b));
  }

  /// Calendar ka hafta: Somvaar se Ravivaar.
  (String, String) get calWeek {
    final t = DateTime.parse(today), a = t.subtract(Duration(days: t.weekday - 1)).add(Duration(days: 7 * wOff));
    return (fdIso(a), fdIso(a.add(const Duration(days: 6))));
  }

  (String, String) get calRange => calView == 'week' ? calWeek : monthRange;

  /// View ya mahina/hafta badla: naya range load.
  void setCal({String? view, int? month, int? week}) {
    set(() {
      if (view != null) calView = view;
      if (month != null) mOff = month;
      if (week != null) wOff = week;
    });
    unawaited(loadCal(calRange.$1, calRange.$2));
  }

  /// Screen khulte hi uska data (fresh ho to dobara nahi).
  void _enter(String sc) {
    switch (sc) {
      case 'home':
        unawaited(loadHome());
        unawaited(loadCal(weekRange.$1, weekRange.$2));
      case 'ipos':
        if (list.key != _listKey) unawaited(reloadList());
      case 'detail':
        final id = ipoId;
        unawaited(loadIpo(id).then((_) => _syncReminder(id)));
        unawaited(loadSub(ipoId));
      case 'calendar':
        unawaited(loadCal(calRange.$1, calRange.$2));
      case 'apply':
        unawaited(loadIpo(ipoId));
        if (auth.signedIn && me.data == null) unawaited(loadMe());
      case 'allot':
        if (auth.signedIn) unawaited(loadApps());
      case 'profile':
        // App pehle se login ke saath khula ho to auth ka event nahi aata: /me yahin lao.
        if (auth.signedIn && me.data == null) unawaited(loadMe());
      case 'admin':
        if (auth.signedIn) unawaited(loadAdmin());
      case 'app':
        if (auth.signedIn) unawaited(loadApp(appId));
    }
  }

  /// Pull-to-refresh: jo screen khuli hai uska data dobara.
  Future<void> refreshScreen() => switch (screen) {
    'home' => Future.wait([loadHome(force: true), loadCal(weekRange.$1, weekRange.$2, force: true)]),
    'ipos' => reloadList(),
    'calendar' => loadCal(calRange.$1, calRange.$2, force: true),
    'allot' => auth.signedIn ? loadApps() : Future.value(),
    'admin' => auth.signedIn ? loadAdmin() : Future.value(),
    'profile' => auth.signedIn ? loadMe() : Future.value(),
    'app' => auth.signedIn ? loadApp(appId) : Future.value(),
    'detail' => Future.wait([loadIpo(ipoId, force: true), loadSub(ipoId, force: true)]),
    _ => Future.value(),
  };

  // IPO list: tab (status), board aur search (q).
  String? get board => switch (seg) {
    'main' => 'mainboard',
    'sme' => 'sme',
    _ => null,
  };

  /// API ka q 2–50 akshar; usse chhota/lamba ho to khoj nahi.
  static String validQ(String raw) {
    final t = raw.trim();
    return t.length >= 2 && t.length <= 50 ? t : '';
  }

  String get _listKey => '$ltab|${board ?? ''}|${validQ(q.text).toLowerCase()}';

  Future<void> reloadList() => loadList(status: ltab, board: board, q: validQ(q.text));
  Future<void> moreList() => loadList(status: ltab, board: board, q: validQ(q.text), more: true);

  /// Tab ya board badla.
  void setListFilter({String? tab, String? seg}) {
    set(() {
      if (tab != null) ltab = tab;
      if (seg != null) this.seg = seg;
    });
    unawaited(reloadList());
  }

  Timer? _qTimer, _hqTimer;

  void _onQ() {
    _qTimer?.cancel();
    _qTimer = Timer(const Duration(milliseconds: 400), () {
      if (screen == 'ipos' && list.key != _listKey) unawaited(reloadList());
    });
  }

  /// Home ki khoj: saare status me (API ka q bina status).
  final searchRes = Loadable<IpoPage>();
  String _searchQ = '';
  int _searchGen = 0;

  void _onHq() {
    _hqTimer?.cancel();
    _hqTimer = Timer(const Duration(milliseconds: 400), () => unawaited(_search(validQ(hq.text))));
  }

  Future<void> _search(String qv) async {
    if (qv == _searchQ) return;
    _searchQ = qv;
    final gen = ++_searchGen;
    if (qv.isEmpty) {
      searchRes
        ..data = null
        ..error = null
        ..loading = false;
      return notifyListeners();
    }
    searchRes
      ..loading = true
      ..error = null;
    notifyListeners();
    try {
      final page = await repo.ipos(q: qv, limit: 10);
      if (gen == _searchGen) searchRes.data = page;
    } catch (e) {
      if (gen == _searchGen) searchRes.error = e;
    } finally {
      if (gen == _searchGen) {
        searchRes.loading = false;
        notifyListeners();
      }
    }
  }

  /// Detail screen ka IPO: detail aaya ho to woh, warna list se mila summary.
  IpoSummary? get cur => detailOf(ipoId).data ?? _summaryOf(ipoId);

  IpoSummary? _summaryOf(String id) {
    for (final l in [
      list.items,
      ...[openIpos, upcomingIpos, listedIpos, searchRes].map((x) => x.data?.items ?? const <IpoSummary>[]),
    ]) {
      for (final i in l) {
        if (i.id == id) return i;
      }
    }
    return null;
  }

  /// Kisi IPO ka naam (calendar/applications me jahan sirf id/symbol hai).
  String? nameOf(String id) => detailOf(id).data?.companyName ?? _summaryOf(id)?.companyName;

  // Helpers
  int get li => lang == 'hi' ? 1 : 0;
  String L(List<String> p) => p[li];
  Pal get pal => theme == 'dark' ? Pal.darkPal : Pal.lightPal;
  Ipo get ipo => kIpos.firstWhere((i) => i.id == ipoId, orElse: () => kIpos.first);

  void set(VoidCallback f) {
    f();
    notifyListeners();
  }

  void _top() {
    if (scroll.hasClients) scroll.jumpTo(0);
  }

  void go(String s) {
    set(() {
      screen = s;
      sheet = false;
      _top();
    });
    _enter(s);
  }

  /// Android back: pichhli screen par. false = home par hain (bahar jaane se pehle poochho).
  bool goBack() {
    final to = switch (screen) {
      'home' => null,
      'detail' => back,
      'apply' => 'detail',
      'notifs' => nBack,
      'pans' => pBack,
      'admin' => 'profile',
      'app' => 'allot',
      _ => 'home',
    };
    if (to == null) return false;
    go(to);
    return true;
  }

  void openIpo(String id, [String? tab]) {
    set(() {
      back = screen == 'detail' ? back : screen;
      screen = 'detail';
      ipoId = id;
      dtab = tab ?? 'overview';
      chkOpen = null;
      _top();
    });
    _enter('detail');
  }

  /// Ek application ka detail (My applications se).
  String appId = '';
  void openApp(String id) {
    set(() {
      appId = id;
      screen = 'app';
      _top();
    });
    _enter('app');
  }

  // Apply
  final AppLock lock;
  ApplyDraft? draft;
  bool applying = false;
  /// PAN id → (body ka fingerprint, Idempotency-Key): adhoori koshish dobara usi key se.
  final _idem = <String, (String, String)>{};

  /// Detail se Apply: usi IPO ka draft bacha rehta hai.
  void openApply() {
    if (draft?.ipoId != ipoId) {
      draft?.dispose();
      draft = ApplyDraft(ipoId);
    }
    set(() {
      screen = 'apply';
      _top();
    });
    _enter('apply');
  }

  /// Lock khula ho to har chune hue PAN ki application ek-ek karke bhejo. Jo ho chuki woh dobara
  /// nahi jaati. Wahi body dobara (retry, timeout) = wahi Idempotency-Key; kamyaab = key hat jaati hai.
  Future<void> submitApply(IpoSummary x) async {
    final d = draft;
    if (d == null || applying) return;
    final errs = d.check(x, pans);
    set(() {
      d.errs = errs;
      d.error = null;
    });
    if (errs.isNotEmpty) return;
    switch (await lock.unlock(l.lockReason)) {
      case LockResult.cancelled:
        return;
      case LockResult.noLock:
        return toast(l.noLockSet);
      case LockResult.ok:
    }
    final todo = d.chosen(pans);
    set(() {
      applying = true;
      d.failed.clear();
    });
    try {
      for (final p in todo) {
        if (d.results.containsKey(p.id)) continue;
        final req = d.request(x, p);
        final sig = bodySig(jsonEncode(req.toJson()));
        final old = _idem[p.id];
        final key = old != null && old.$1 == sig ? old.$2 : newIdemKey();
        _idem[p.id] = (sig, key);
        try {
          final r = await repo.apply(req, key);
          _idem.remove(p.id);
          putApp(r.application);
          set(() => d.results[p.id] = r);
        } catch (e) {
          await onApiError(e);
          final fields = e is ApiException && e.status == 422 ? ApplyDraft.fromServer(e.fields) : const <String, String>{};
          // Quantity/price ki galti sab PAN par wahi hogi: form par dikhao, aage mat bhejo.
          if (d.results.isEmpty && fields.keys.any(const {'qty', 'price', 'general'}.contains)) {
            set(() => d.errs = fields);
            return;
          }
          set(() => d.failed[p.id] = e);
          // Server tak pahunch hi nahi rahe / login gaya: baaki PAN par bhi wahi hoga.
          if (e is ApiException && (e.status == 0 || e.status == 401)) break;
        }
      }
      set(() => d.sent = [for (final p in todo) p.id]);
    } finally {
      set(() => applying = false);
    }
  }

  /// "Continue with Google". Cancel par kuch nahi; galti par chhota sandesh (token kabhi nahi).
  bool signingIn = false;
  Future<void> signIn() async {
    if (signingIn) return;
    set(() => signingIn = true);
    try {
      await auth.signInWithGoogle();
    } on AuthCancelled {
      // user ne khud band kiya
    } on AuthFailed {
      toast(l.signInFailed);
    } catch (e) {
      toast(friendlyError(e, l));
    } finally {
      set(() => signingIn = false);
    }
  }

  Future<void> signOut() async {
    authNote = null;
    await auth.signOut();
  }

  // Reminders ("Remind me"): sirf is phone par local notifications.
  final Kv kv;
  final Notifier notifier;
  Map<String, RemindedIpo> reminded = {};
  bool remindersOn = true;
  static const _remKey = 'reminders_v1';

  Future<void> _loadReminders() async {
    try {
      await notifier.init(openIpo);
      final raw = await kv.read(_remKey);
      if (raw != null) {
        final j = jsonDecode(raw) as Map<String, dynamic>;
        remindersOn = j['on'] as bool? ?? true;
        for (final MapEntry(:key, :value) in ((j['prefs'] as Map?) ?? const {}).entries) {
          if (prefs.containsKey(key) && value is bool) prefs[key as String] = value;
        }
        reminded = {for (final r in (j['ipos'] as List?) ?? const []) (r as Map<String, dynamic>)['id'] as String: RemindedIpo.fromJson(r)}
          ..removeWhere((_, x) => x.over(today));
      }
    } on Object {
      // settings na padh paaye: default (sab on, koi IPO nahi)
    }
    notifyListeners();
  }

  Future<void> _saveReminders() => kv.write(
    _remKey,
    jsonEncode({
      'on': remindersOn,
      'prefs': prefs,
      'ipos': [for (final x in reminded.values) x.toJson()],
    }),
  );

  /// Is IPO ke purane cancel, phir (on ho to) naye schedule.
  Future<void> _schedule(RemindedIpo x) async {
    for (final k in kReminderKinds) {
      await notifier.cancel(reminderId(x.id, k));
    }
    if (!remindersOn) return;
    for (final r in planReminders(x, prefs, appNow(), l)) {
      await notifier.schedule(r);
    }
  }

  bool isReminded(String id) => reminded.containsKey(id);

  /// "Remind me" on/off is IPO ke liye.
  Future<void> toggleRemind(IpoSummary x) async {
    final old = reminded.remove(x.id);
    if (old != null) {
      notifyListeners();
      for (final k in kReminderKinds) {
        await notifier.cancel(reminderId(x.id, k));
      }
      await _saveReminders();
      return toast(l.remindOff);
    }
    if (!remindersOn) return toast(l.remindersOffT);
    if (!await notifier.askPermission()) return toast(l.notifDenied);
    final r = RemindedIpo.of(x);
    set(() => reminded[x.id] = r);
    await _schedule(r);
    await _saveReminders();
    toast(planReminders(r, prefs, appNow(), l).isEmpty ? l.remindNothing : l.remindSet);
  }

  /// Ek prakar (open/closing/allot/listing) on/off: sab IPO dobara.
  Future<void> setPref(String k) async {
    set(() => prefs[k] = !(prefs[k] ?? true));
    for (final x in reminded.values) {
      await _schedule(x);
    }
    await _saveReminders();
  }

  /// Saare reminders on/off (Profile).
  Future<void> setRemindersOn(bool on) async {
    if (on && !await notifier.askPermission()) return toast(l.notifDenied);
    set(() => remindersOn = on);
    for (final x in reminded.values) {
      await _schedule(x);
    }
    await _saveReminders();
  }

  /// Detail aaya: asli allotment/listing date aa gayi ho to dobara schedule.
  Future<void> _syncReminder(String id) async {
    final d = detailOf(id).data, old = reminded[id];
    if (d == null || old == null) return;
    final fresh = RemindedIpo.of(d);
    if (jsonEncode(fresh.toJson()) == jsonEncode(old.toJson())) return;
    reminded[id] = fresh;
    await _schedule(fresh);
    await _saveReminders();
  }

  /// Saved PANs (tab); back wahi jahan se aaye (jaise apply).
  void openPans() => set(() {
    if (screen != 'pans') pBack = screen;
    screen = 'pans';
    _top();
  });

  void openNotifs() => set(() {
    nBack = screen == 'notifs' || screen == 'detail' ? 'home' : screen;
    screen = 'notifs';
    _top();
  });

  void toList(String tab) {
    set(() {
      screen = 'ipos';
      ltab = tab;
      seg = 'all';
      q.clear();
      _top();
    });
    unawaited(reloadList());
  }

  void toast(String msg) {
    _toastTimer?.cancel();
    set(() => toastMsg = msg);
    _toastTimer = Timer(const Duration(milliseconds: 2400), () => set(() => toastMsg = ''));
  }

  void _setRun(String k, String v) => set(() {
    run[k] = v;
    final ipo = kIpos.firstWhere((i) => i.id == k);
    if (v == 'done' && pans.any((p) => resultOf(p, ipo) == 'a')) celebrate++;
  });

  /// Demo allotment check: registrars answer one by one, the last one fails.
  void check() {
    if (pans.isEmpty) return;
    for (final t in _timers) {
      t.cancel();
    }
    set(() {
      ran = true;
      run
        ..clear()
        ..addAll({'orbit': 'load', 'vindhya': 'load', 'mithila': 'load'});
    });
    _timers
      ..clear()
      ..addAll([
        Timer(const Duration(milliseconds: 1100), () => _setRun('orbit', 'done')),
        Timer(const Duration(milliseconds: 1900), () => _setRun('vindhya', 'done')),
        Timer(const Duration(milliseconds: 2700), () => _setRun('mithila', 'err')),
      ]);
  }

  void retry() {
    _setRun('mithila', 'load');
    _timers.add(Timer(const Duration(milliseconds: 1500), () => _setRun('mithila', 'done')));
  }

  Future<void> _loadPans() async {
    try {
      pans = await panStore.load();
    } on Object {
      pans = []; // storage na khule to khaali; PAN kabhi log nahi
    }
    pansReady = true;
    notifyListeners();
  }

  /// Naya ya badla PAN. Galti ho to field → code (PanRules ya server); sab theek to save karke khaali map.
  /// Server tak na pahunche to toast aur `_` key (form khula rehta hai).
  Future<Map<String, String>> putPan(SavedPan p) async {
    final errs = PanRules.check(p, pans);
    if (errs.isNotEmpty) return errs;
    final i = pans.indexWhere((o) => o.id == p.id);
    final next = [...pans];
    i < 0 ? next.add(p) : next[i] = p;
    try {
      await panStore.save(next);
    } on ApiException catch (e) {
      if (e.status == 409) return const {'pan': 'duplicate'};
      const keys = {'investor.client_name': 'name', 'investor.pan': 'pan', 'investor.dp_id': 'dp_id', 'investor.client_ben_id': 'bo_id', 'investor.upi': 'upi'};
      final f = {for (final x in e.fields) if (keys[x.field] != null) keys[x.field]!: x.code};
      if (e.status == 422 && f.isNotEmpty) return f;
      toast(friendlyError(e, l));
      return const {'_': 'save_failed'};
    }
    set(() => pans = next);
    return const {};
  }

  Future<void> deletePan(String id) async {
    final next = pans.where((o) => o.id != id).toList();
    try {
      await panStore.save(next);
    } on ApiException catch (e) {
      toast(friendlyError(e, l));
      return;
    }
    set(() => pans = next);
  }

  /// Prototype (MOCK registrar demo) ka chhota form.
  Future<void> savePan() async {
    final errs = await putPan(SavedPan(newPanId(), nName.text.trim(), nPan.text));
    if (errs.isNotEmpty) {
      return set(
        () => nErr = switch (errs.entries.first) {
          MapEntry(key: 'name') => l.errName,
          MapEntry(key: 'pan', value: 'duplicate') => l.errDup,
          _ => l.errPan,
        },
      );
    }
    set(() {
      addOpen = false;
      nErr = '';
      nName.clear();
      nPan.clear();
    });
  }

  void cancelAdd() => set(() {
    addOpen = false;
    nErr = '';
    nName.clear();
    nPan.clear();
  });

  @override
  void dispose() {
    for (final t in _timers) {
      t.cancel();
    }
    _toastTimer?.cancel();
    draft?.dispose();
    _qTimer?.cancel();
    _hqTimer?.cancel();
    for (final c in [hq, q, nName, nPan]) {
      c.dispose();
    }
    scroll.dispose();
    themeN.dispose();
    auth.removeListener(_onAuth);
    super.dispose();
  }
}

/// Gives every widget below it the [AppState] and rebuilds them when it changes.
class App extends InheritedNotifier<AppState> {
  const App({super.key, required AppState state, required super.child}) : super(notifier: state);

  static AppState of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<App>()!.notifier!;
}
