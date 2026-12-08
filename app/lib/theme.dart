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

  // Shared across both themes.
  static const brand = Color(0xFF4A0D57);
  static const lav = Color(0xFFE8D5EF);
  static const onhero = Color(0xFFF7F2F8);
  static const heroline = Color(0x33E8D5EF);
  static const nav = Color(0xFF120F14);
  static const navline = Color(0xFF39313D);
  static const navmut = Color(0xFFA79DAB);
  static const scrim = Color(0x99000000);
  static const hero = LinearGradient(
    begin: Alignment(-0.5, -0.87), // CSS 150deg
    end: Alignment(0.5, 0.87),
    colors: [Color(0xFF4A0D57), Color(0xFF35103F)],
  );

  List<BoxShadow> get shadows => [BoxShadow(color: shadow, blurRadius: 24, offset: const Offset(0, 8))];

  static const darkPal = Pal(
    dark: true,
    bg: Color(0xFF171419),
    surf: Color(0xFF241F27),
    surf2: Color(0xFF29232C),
    line: Color(0xFF39313D),
    tx: Color(0xFFF7F2F8),
    mut: Color(0xFFB8AEBB),
    acc: Color(0xFFE8D5EF),
    tint: Color(0xFF33263A),
    bar: Color(0xFF6A3A76),
    pos: Color(0xFF39B879),
    neg: Color(0xFFEE8A84),
    posbg: Color(0xFF1C3229),
    negbg: Color(0xFF3A2426),
    cta: Color(0xFFE8D5EF),
    oncta: Color(0xFF4A0D57),
    selpos: Color(0xFF1B7A4B),
    brandline: Color(0x2EE8D5EF),
    shadow: Color(0x59000000),
  );

  static const lightPal = Pal(
    dark: false,
    bg: Color(0xFFF7F2F8),
    surf: Color(0xFFFFFFFF),
    surf2: Color(0xFFF0E9F2),
    line: Color(0xFFE3D9E6),
    tx: Color(0xFF171419),
    mut: Color(0xFF635A67),
    acc: Color(0xFF4A0D57),
    tint: Color(0xFFE8D5EF),
    bar: Color(0xFFC9AED3),
    pos: Color(0xFF1B7A4B),
    neg: Color(0xFFB5352E),
    posbg: Color(0xFFE1F3EA),
    negbg: Color(0xFFF9E6E4),
    cta: Color(0xFF4A0D57),
    oncta: Color(0xFFFFFFFF),
    selpos: Color(0xFF9FE0BD),
    brandline: Color(0x00000000),
    shadow: Color(0x141B1B1B),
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
