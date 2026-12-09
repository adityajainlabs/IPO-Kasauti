import 'package:material_ui/material_ui.dart';

/// The prototype's CSS custom properties (--bg, --surf, ...) for one theme.
class Pal {
  const Pal({
    required this.dark,
    required this.bg,
    required this.surf,
    required this.surf2,
    required this.line,
    required this.tx,
    required this.mut,
    required this.acc,
    required this.tint,
    required this.bar,
    required this.pos,
    required this.neg,
    required this.posbg,
    required this.negbg,
    required this.cta,
    required this.oncta,
    required this.selpos,
    required this.brandline,
    required this.shadow,
  });

  final bool dark;
  final Color bg, surf, surf2, line, tx, mut, acc, tint, bar, pos, neg, posbg, negbg, cta, oncta, selpos, brandline, shadow;

  // Shared across both themes: neutral black with one orange accent.
  static const brand = Color(0xFF111111); // ink on the bright accent; also the always-dark panel
  static const lav = Color(0xFFF27F3D); // the one bright accent
  static const onhero = Color(0xFFE8E8E8);
  static const heromut = Color(0xFF8E8E8E);
  static const heroline = Color(0xFF262626);
  static const nav = Color(0xFF000000);
  static const scrim = Color(0x99000000);
  static const hero = LinearGradient(
    begin: Alignment(-0.5, -0.87), // CSS 150deg
    end: Alignment(0.5, 0.87),
    colors: [Color(0xFF1A1A1A), Color(0xFF111111)],
  );

  List<BoxShadow> get shadows => [BoxShadow(color: shadow, blurRadius: 24, offset: const Offset(0, 8))];

  static const darkPal = Pal(
    dark: true,
    bg: Color(0xFF000000),
    surf: Color(0xFF111111),
    surf2: Color(0xFF1A1A1A),
    line: Color(0xFF242424),
    tx: Color(0xFFE8E8E8),
    mut: Color(0xFF8E8E8E),
    acc: Color(0xFFF27F3D),
    tint: Color(0xFF2B1A10),
    bar: Color(0xFF333333),
    pos: Color(0xFF3CC48D),
    neg: Color(0xFFF2736A),
    posbg: Color(0xFF0F2A20),
    negbg: Color(0xFF2E1614),
    cta: Color(0xFFC94F0A), // deep enough for white text (4.5:1)
    oncta: Color(0xFFFFFFFF),
    selpos: Color(0xFF1F7A55),
    brandline: Color(0xFF242424),
    shadow: Color(0x66000000),
  );

  static const lightPal = Pal(
    dark: false,
    bg: Color(0xFFF6F6F6),
    surf: Color(0xFFFFFFFF),
    surf2: Color(0xFFEFEFEF),
    line: Color(0xFFE2E2E2),
    tx: Color(0xFF161616),
    mut: Color(0xFF666666),
    acc: Color(0xFFB8480A), // darker orange so text passes contrast on white
    tint: Color(0xFFFBEADD),
    bar: Color(0xFFCFCFCF),
    pos: Color(0xFF0E7A52),
    neg: Color(0xFFC0392B),
    posbg: Color(0xFFE1F5EC),
    negbg: Color(0xFFFBE7E5),
    cta: Color(0xFFC94F0A),
    oncta: Color(0xFFFFFFFF),
    selpos: Color(0xFFA8E6C9),
    brandline: Color(0x00000000),
    shadow: Color(0x14000000),
  );
}

/// Inter everywhere (headings are just heavier), Noto Sans Devanagari for Hindi.
class Fonts {
  static const _deva = ['NotoSansDevanagari'];
  static const _tab = [FontFeature.tabularFigures()];

  static TextStyle body({double size = 13, FontWeight weight = FontWeight.w400, Color? color, double height = 1.4, double? spacing}) =>
      TextStyle(
        fontFamily: 'Inter',
        fontFamilyFallback: _deva,
        fontSize: size,
        fontWeight: weight,
        color: color,
        height: height,
        letterSpacing: spacing,
        fontFeatures: _tab,
      );

  static TextStyle head({double size = 13, FontWeight weight = FontWeight.w600, Color? color, double height = 1.4, double? spacing}) =>
      TextStyle(
        fontFamily: 'Inter',
        fontFamilyFallback: _deva,
        fontSize: size,
        fontWeight: weight,
        color: color,
        height: height,
        letterSpacing: spacing,
        fontFeatures: _tab,
      );
}
