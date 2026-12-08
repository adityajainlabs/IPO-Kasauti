import 'dart:async';

import 'package:flutter/widgets.dart';

import 'api/mock_repo.dart';
import 'api/repo.dart';
import 'auth/auth.dart';
import 'config.dart';
import 'data/models.dart';
import 'data/sample_data.dart';
import 'l10n/app_localizations.dart';
import 'logic.dart';
import 'state_data.dart';
import 'theme.dart';

/// All UI state of the prototype, in one place like the original component.
class AppState extends ChangeNotifier with DataState {
  AppState({
    this.cfg = AppConfig.sample,
    Repo? repo,
    AuthService? auth,
    String theme = 'dark',
    String startScreen = 'home',
    this.ready = true,
  }) : repo = repo ?? MockRepo(latency: Duration.zero),
       auth = auth ?? FakeAuth(),
       themeN = ValueNotifier(theme),
       screen = startScreen == 'analysis' ? 'detail' : startScreen,
       dtab = startScreen == 'analysis' ? 'analysis' : 'overview' {
    this.auth.addListener(_onAuth);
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
      loadMe();
    } else {
      clearAccount();
      notifyListeners();
    }
  }

  // Navigation
  String screen;
  String back = 'home', nBack = 'home', ipoId = 'aarohan', dtab;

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
  String userName = 'Rohan Mehta';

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

  // Calendar
  String calView = 'month', day = '2026-12-03';
  int mOff = 0;

  // Allotment
  final pans = <SavedPan>[
    const SavedPan('p1', 'Rohan Mehta', 'ABCPM1234K'),
    const SavedPan('p2', 'Asha Mehta', 'BXTPM5678L'),
    const SavedPan('p3', 'Dev Mehta (HUF)', 'AAGHM9012Q'),
  ];
  bool addOpen = false, ran = false;
  final nName = TextEditingController(), nPan = TextEditingController();
  String nErr = '';
  final run = <String, String>{};
  final _timers = <Timer>[];

  // Notifications + settings
  String nf = 'all';
  final read = {'n4', 'n5', 'n6', 'n7'};
  final prefs = {'open': true, 'closing': true, 'allot': true, 'listing': false};
  final info = {'priv': false, 'about': false};
  bool sheet = false;
  String toastMsg = '';
  Timer? _toastTimer;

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

  void go(String s) => set(() {
    screen = s;
    sheet = false;
    _top();
  });

  void openIpo(String id, [String? tab]) => set(() {
    back = screen == 'detail' ? back : screen;
    screen = 'detail';
    ipoId = id;
    dtab = tab ?? 'overview';
    chkOpen = null;
    _top();
  });

  void openNotifs() => set(() {
    nBack = screen == 'notifs' || screen == 'detail' ? 'home' : screen;
    screen = 'notifs';
    _top();
  });

  void toList(String tab) => set(() {
    screen = 'ipos';
    ltab = tab;
    seg = 'all';
    q.clear();
    _top();
  });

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

  void savePan() {
    final name = nName.text.trim(), pan = nPan.text;
    if (name.isEmpty) return set(() => nErr = l.errName);
    if (!RegExp(r'^[A-Z]{5}[0-9]{4}[A-Z]$').hasMatch(pan)) return set(() => nErr = l.errPan);
    if (pans.any((p) => p.pan == pan)) return set(() => nErr = l.errDup);
    set(() {
      pans.add(SavedPan('p${DateTime.now().millisecondsSinceEpoch}', name, pan));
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
