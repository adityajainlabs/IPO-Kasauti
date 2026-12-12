import 'package:flutter/services.dart' show SystemNavigator, SystemUiOverlayStyle;
import 'package:material_ui/material_ui.dart';
import 'package:supabase_flutter/supabase_flutter.dart' show Supabase;

import 'api/client.dart';
import 'api/mock_repo.dart';
import 'api/repo.dart';
import 'auth/auth.dart';
import 'auth/supabase_auth.dart';
import 'config.dart';
import 'kv.dart';
import 'l10n/app_localizations.dart';
import 'lock.dart';
import 'pans/pan_store.dart';
import 'reminders/reminders.dart';
import 'shell.dart';
import 'state.dart';
import 'theme.dart';
import 'widgets.dart';

/// Optional start state, e.g. `?theme=light&screen=analysis` on the web build,
/// to open the same views as the prototype's artboards.
Future<void> main() async {
  final cfg = AppConfig.fromEnvironment();
  final problems = [...cfg.missing.map((k) => '$k is not set'), if (!cfg.mock && cfg.missing.isEmpty) ?cfg.apiBaseError];
  if (problems.isNotEmpty) return runApp(ConfigErrorApp(problems));

  if (!cfg.mock) {
    WidgetsFlutterBinding.ensureInitialized();
    // Pichla session phone se wapas aata hai aur khud refresh hota rehta hai.
    // SUPABASE_ANON_KEY: purana anon key ya naya publishable key, dono chalte hain.
    await Supabase.initialize(url: cfg.supabaseUrl, publishableKey: cfg.supabaseAnonKey);
  }
  final (Repo repo, AuthService auth) = cfg.mock ? (MockRepo(), FakeAuth()) : _real(cfg);
  final q = Uri.base.queryParameters;
  runApp(
    IpoLagaoApp(
      state: AppState(
        cfg: cfg,
        repo: repo,
        auth: auth,
        // MOCK me sample PANs (memory); asli me account par (encrypted), phone ki purani list wahan chali jaati hai.
        pans: cfg.mock ? null : AccountPanStore(repo, SecurePanStore()),
        kv: SecureKv(),
        notifier: LocalNotifier(),
        lock: DeviceLock(),
        theme: q['theme'] ?? 'dark',
        startScreen: q['screen'] ?? 'home',
        intro: true,
      ),
    ),
  );
}

/// Asli backend. Token har request par auth se (Supabase session), 401 par ek refresh.
(Repo, AuthService) _real(AppConfig cfg) {
  final AuthService auth = SupabaseAuth(webClientId: cfg.googleWebClientId, iosClientId: cfg.googleIosClientId);
  final api = ApiClient(baseUrl: cfg.apiBase, token: auth.accessToken, refresh: auth.refresh);
  return (ApiRepo(api), auth);
}

/// material_ui ke apne Material/Cupertino/Widgets delegates (flutter_localizations wale nahi).
const _delegates = [AppLocalizations.delegate, ...GlobalMaterialLocalizations.delegates];

class IpoLagaoApp extends StatelessWidget {
  const IpoLagaoApp({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) => App(
    state: state,
    // Rebuilds MaterialApp only when the theme changes, not on every state change.
    child: ValueListenableBuilder<String>(
      valueListenable: state.themeN,
      builder: (context, _, _) {
        final p = state.pal;
        return MaterialApp(
          title: 'IPOLagao',
          debugShowCheckedModeBanner: false,
          localizationsDelegates: _delegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('en'),
          theme: ThemeData(
            brightness: p.dark ? Brightness.dark : Brightness.light,
            scaffoldBackgroundColor: p.bg,
            textSelectionTheme: TextSelectionThemeData(cursorColor: p.acc, selectionColor: p.tint),
          ),
          // Phone ka bada font: 1.2x tak (layout na toote). Status/navigation bar theme ke rang me.
          builder: (context, child) => AnnotatedRegion<SystemUiOverlayStyle>(
            value: (p.dark ? SystemUiOverlayStyle.light : SystemUiOverlayStyle.dark).copyWith(
              statusBarColor: const Color(0x00000000),
              systemNavigationBarColor: p.bg,
              systemNavigationBarIconBrightness: p.dark ? Brightness.light : Brightness.dark,
            ),
            child: MediaQuery.withClampedTextScaling(maxScaleFactor: 1.2, child: child!),
          ),
          home: Builder(
            // Phone ka back: pehle app ke andar peechhe; home par ho to bahar jaane se pehle poochho.
            builder: (context) => PopScope(
              canPop: false,
              onPopInvokedWithResult: (didPop, _) async {
                if (didPop || state.goBack()) return;
                final l = state.l;
                if (await confirmDialog(context, state, l.exitT, l.exitB, yes: l.exitLeave, no: l.exitStay)) await SystemNavigator.pop();
              },
              child: Scaffold(
                body: SafeArea(
                  // The prototype is a 390px phone; keep it phone-width on tablets and the web.
                  child: Center(
                    child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 430), child: const Shell()),
                  ),
                ),
              ),
            ),
          ),
        );
      },
    ),
  );
}

/// Asli mode me koi dart-define chhoota ho to sirf ye dikhta hai (koi network call nahi).
class ConfigErrorApp extends StatelessWidget {
  const ConfigErrorApp(this.problems, {super.key});
  final List<String> problems;

  @override
  Widget build(BuildContext context) => MaterialApp(
    debugShowCheckedModeBanner: false,
    localizationsDelegates: GlobalMaterialLocalizations.delegates,
    home: Scaffold(
      backgroundColor: Pal.brand,
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'App config missing',
                style: Fonts.head(size: 18, weight: FontWeight.w600, color: Pal.onhero),
              ),
              const SizedBox(height: 12),
              for (final p in problems) Text('• $p', style: Fonts.body(color: Pal.onhero)),
              const SizedBox(height: 16),
              Text(
                'Run with --dart-define-from-file=env/dev.json, or with MOCK=true for sample data. See app/README.md.',
                style: Fonts.body(size: 12, color: Pal.heromut),
              ),
            ],
          ),
        ),
      ),
    ),
  );
}
