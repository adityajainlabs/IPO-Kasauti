import 'package:material_ui/material_ui.dart';

import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// Login sirf Apply, My applications aur Profile par. Ek hi button: "Continue with Google".
class SignInCard extends StatelessWidget {
  const SignInCard({super.key, required this.title, required this.body});
  final String title, body;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final note = switch (s.authNote) {
      'not_allowed' => s.l.errSignInNotAllowed,
      'expired' => s.l.errSignInAgain,
      _ => null,
    };
    return Box(
      padding: const EdgeInsets.all(20),
      child: Gap(12, [
        const Align(alignment: Alignment.centerLeft, child: IconTile('lock')),
        Text(
          title,
          style: Fonts.head(size: 15, weight: FontWeight.w600, color: p.tx),
        ),
        Text(body, style: Fonts.body(size: 12, color: p.mut)),
        if (note != null)
          Container(
            padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 12),
            decoration: BoxDecoration(color: p.negbg, borderRadius: BorderRadius.circular(6)),
            child: Text(
              note,
              style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.neg),
            ),
          ),
        CtaBtn(
          label: s.signingIn ? s.l.signingIn : s.l.contGoogle,
          onTap: s.signingIn ? null : s.signIn,
          leading: const GoogleG(),
        ),
      ]),
    );
  }
}
