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

  // Shared across both themes: "Midnight and saffron".
  static const brand = Color(0xFF181B36); // midnight panel; also the ink on saffron
  static const lav = Color(0xFFFF9933); // saffron, the one bright accent
  static const onhero = Color(0xFFECEEFA);
  static const heromut = Color(0xFF8C90B5);
  static const heroline = Color(0xFF262A4D);
  static const nav = Color(0xFF0B0D1E);
  static const navline = Color(0xFF262A4D);
  static const navmut = Color(0xFF8C90B5);
  static const scrim = Color(0x99000000);
  static const hero = LinearGradient(
    begin: Alignment(-0.5, -0.87), // CSS 150deg
    end: Alignment(0.5, 0.87),
    colors: [Color(0xFF1D2142), Color(0xFF151832)],
  );

  List<BoxShadow> get shadows => [BoxShadow(color: shadow, blurRadius: 24, offset: const Offset(0, 8))];

  static const darkPal = Pal(
    dark: true,
    bg: Color(0xFF0E1024),
    surf: Color(0xFF181B36),
    surf2: Color(0xFF1E2242),
    line: Color(0xFF262A4D),
    tx: Color(0xFFECEEFA),
    mut: Color(0xFF8C90B5),
    acc: Color(0xFFFF9933),
    tint: Color(0xFF33261F),
    bar: Color(0xFF3A3F6B),
    pos: Color(0xFF5BD6A0),
    neg: Color(0xFFFF8A80),
    posbg: Color(0xFF12302A),
    negbg: Color(0xFF3A1E2A),
    cta: Color(0xFFFF9933),
    oncta: Color(0xFF2A1300),
    selpos: Color(0xFF1F7A55),
    brandline: Color(0xFF262A4D),
    shadow: Color(0x66000000),
  );

  static const lightPal = Pal(
    dark: false,
    bg: Color(0xFFF5F6FB),
    surf: Color(0xFFFFFFFF),
    surf2: Color(0xFFEEF0F8),
    line: Color(0xFFDFE2EF),
    tx: Color(0xFF0E1024),
    mut: Color(0xFF565B80),
    acc: Color(0xFFB35600), // darker saffron so text passes contrast on white
    tint: Color(0xFFFFEBD6),
    bar: Color(0xFFC9CCE3),
    pos: Color(0xFF0E7A52),
    neg: Color(0xFFC0392B),
    posbg: Color(0xFFE1F5EC),
    negbg: Color(0xFFFBE7E5),
    cta: Color(0xFFFF9933),
    oncta: Color(0xFF2A1300),
    selpos: Color(0xFFA8E6C9),
    brandline: Color(0x00000000),
    shadow: Color(0x140E1024),
  );
}

/// Inter for body text, Manrope for headings, Noto Sans Devanagari for Hindi.
class Fonts {
  static const _deva = ['NotoSansDevanagari'];
  static const _tab = [FontFeature.tabularFigures()];

  static TextStyle body({double size = 14, FontWeight weight = FontWeight.w400, Color? color, double height = 1.5, double? spacing}) =>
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

  static TextStyle head({double size = 14, FontWeight weight = FontWeight.w600, Color? color, double height = 1.5, double? spacing}) =>
      TextStyle(
        fontFamily: 'Manrope',
        fontFamilyFallback: _deva,
        fontSize: size,
        fontWeight: weight,
        color: color,
        height: height,
        letterSpacing: spacing,
        fontFeatures: _tab,
      );
}
