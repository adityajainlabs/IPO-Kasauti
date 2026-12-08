import 'package:material_ui/material_ui.dart';

import 'shell.dart';
import 'state.dart';

/// Optional start state, e.g. `?theme=light&screen=analysis` on the web build,
/// to open the same views as the prototype's artboards.
void main() {
  final q = Uri.base.queryParameters;
  runApp(
    KasautiApp(
      state: AppState(theme: q['theme'] ?? 'dark', startScreen: q['screen'] ?? 'home'),
    ),
  );
}

class KasautiApp extends StatelessWidget {
  const KasautiApp({super.key, required this.state});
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
          title: 'IPO Kasauti',
          debugShowCheckedModeBanner: false,
          theme: ThemeData(
            brightness: p.dark ? Brightness.dark : Brightness.light,
            scaffoldBackgroundColor: p.dark ? const Color(0xFF0B0A0C) : const Color(0xFFE9E3EB),
            textSelectionTheme: TextSelectionThemeData(cursorColor: p.acc, selectionColor: p.tint),
          ),
          home: Scaffold(
            body: SafeArea(
              // The prototype is a 390px phone; keep it phone-width on tablets and the web.
              child: Center(
                child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 430), child: const Shell()),
              ),
            ),
          ),
        );
      },
    ),
  );
}
