import 'package:material_ui/material_ui.dart';
import 'package:flutter/rendering.dart' show OverflowBoxFit;
import 'package:flutter_svg/flutter_svg.dart';

import 'api/errors.dart';
import 'api/models.dart';
import 'logic.dart';
import 'motion.dart';
import 'state.dart';
import 'theme.dart';

/// The prototype's stroke icons (24×24 SVG paths).
const kIcons = {
  'home': 'M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z',
  'trend': 'M3 17l6-6 4 4 8-8M15 7h6v6',
  'calendar': 'M6 5h12a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V8a3 3 0 0 1 3-3zM3 10h18M8 3v4M16 3v4',
  'card': 'M5 5h14a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3V8a3 3 0 0 1 3-3zM6 14h5M6 10h2M15 10h3',
  'allot': 'M6 4h12a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V7a3 3 0 0 1 3-3zM8.5 12l2.5 2.5 4.5-5',
  'profile': 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21c0-4 4-6 8-6s8 2 8 6',
  'bell': 'M6 9a6 6 0 0 1 12 0c0 6 2 7 2 8H4c0-1 2-2 2-8zM10 20a2 2 0 0 0 4 0',
  'search': 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-3.5-3.5',
  'back': 'M15 5l-7 7 7 7',
  'right': 'M9 5l7 7-7 7',
  'down': 'M5 9l7 7 7-7',
  'ext': 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
  'check': 'M5 12.5l4.5 4.5L19 7.5',
  'copy': 'M9 9h10v10H9z M5 15V5h10',
  'x': 'M6 6l12 12M18 6L6 18',
  'minus': 'M6 12h12',
  'plus': 'M12 5v14M5 12h14',
  'edit': 'M4 20h4L19 9l-4-4L4 16v4zM14 6l4 4',
  'lock': 'M7 11h10a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-6a2 2 0 0 1 2-2zM8 11V8a4 4 0 0 1 8 0v3',
  'trash': 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  'refresh': 'M20 11a8 8 0 0 0-14.5-4.5L4 8M4 4v4h4M4 13a8 8 0 0 0 14.5 4.5L20 16M20 20v-4h-4',
  'sort': 'M7 4v16M7 20l-3-3M7 20l3-3M17 20V4M17 4l-3 3M17 4l3 3',
  'filter': 'M4 6h10M18 6h2M4 12h2M10 12h10M4 18h8M16 18h4M16 4v4M8 10v4M14 16v4',
  'info': 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 11v6M12 7.5v.5',
  'clock': 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2',
  'flag': 'M5 21V4M5 4h12l-2 4 2 4H5',
};

class Ico extends StatelessWidget {
  const Ico(this.name, {super.key, this.size = 22, this.color, this.stroke = 2});
  final String name;
  final double size, stroke;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final c = color ?? DefaultTextStyle.of(context).style.color ?? Colors.black;
    return SvgPicture.string(
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="${kIcons[name]}" fill="none" stroke="#000" '
      'stroke-width="$stroke" stroke-linecap="round" stroke-linejoin="round"/></svg>',
      width: size,
      height: size,
      colorFilter: ColorFilter.mode(c, BlendMode.srcIn),
    );
  }
}

/// A tappable area that shrinks slightly while pressed, like the prototype's buttons.
class Btn extends StatefulWidget {
  const Btn({super.key, required this.child, this.onTap, this.label, this.selected});
  final Widget child;
  final VoidCallback? onTap;
  final String? label;
  final bool? selected;

  @override
  State<Btn> createState() => _BtnState();
}

class _BtnState extends State<Btn> {
  bool _down = false;

  void _press(bool v) => setState(() => _down = v);

  @override
  Widget build(BuildContext context) {
    final on = widget.onTap != null;
    return Semantics(
      button: true,
      enabled: on,
      label: widget.label,
      selected: widget.selected,
      child: MouseRegion(
        cursor: on ? SystemMouseCursors.click : SystemMouseCursors.basic,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: widget.onTap,
          onTapDown: on ? (_) => _press(true) : null,
          onTapUp: on ? (_) => _press(false) : null,
          onTapCancel: on ? () => _press(false) : null,
          child: AnimatedScale(
            scale: _down ? 0.97 : 1,
            duration: const Duration(milliseconds: 120),
            child: Opacity(opacity: on ? 1 : 0.55, child: widget.child),
          ),
        ),
      ),
    );
  }
}

/// The prototype's `.in` entrance: fade in and rise 8px.
class FadeIn extends StatelessWidget {
  const FadeIn({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) => TweenAnimationBuilder<double>(
    tween: Tween(begin: 0, end: 1),
    duration: const Duration(milliseconds: 280),
    curve: Curves.ease,
    builder: (_, v, ch) => Opacity(
      opacity: v,
      child: Transform.translate(offset: Offset(0, 8 * (1 - v)), child: ch),
    ),
    child: child,
  );
}

/// Rounded surface card with a hairline border.
class Box extends StatelessWidget {
  const Box({super.key, required this.child, this.padding, this.color, this.radius = 8, this.border = true});
  final Widget child;
  final EdgeInsetsGeometry? padding;
  final Color? color;
  final double radius;
  final bool border;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      padding: padding,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: color ?? p.surf,
        borderRadius: BorderRadius.circular(radius),
        border: border ? Border.all(color: p.line) : null,
      ),
      child: child,
    );
  }
}

/// Dashed outline box used for empty states.
class DashedBox extends StatelessWidget {
  const DashedBox({super.key, required this.child, this.padding = const EdgeInsets.symmetric(vertical: 40, horizontal: 24)});
  final Widget child;
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) => CustomPaint(
    painter: _Dash(App.of(context).pal.line),
    child: Padding(
      padding: padding,
      child: SizedBox(width: double.infinity, child: child),
    ),
  );
}

class _Dash extends CustomPainter {
  _Dash(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final path = Path()..addRRect(RRect.fromRectAndRadius(Offset.zero & size, const Radius.circular(8)));
    final paint = Paint()
      ..color = color
      ..style = PaintingStyle.stroke;
    for (final m in path.computeMetrics()) {
      for (var d = 0.0; d < m.length; d += 6) {
        canvas.drawPath(m.extractPath(d, d + 3), paint);
      }
    }
  }

  @override
  bool shouldRepaint(_Dash old) => old.color != color;
}

/// Empty state: icon tile, title, body and an optional action.
class EmptyState extends StatelessWidget {
  const EmptyState({super.key, required this.icon, required this.title, required this.body, this.action});
  final String icon, title, body;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return DashedBox(
      child: Column(
        children: [
          IconTile(icon, size: 56, radius: 10),
          const SizedBox(height: 12),
          Text(
            title,
            textAlign: TextAlign.center,
            style: Fonts.head(size: 14, color: p.tx),
          ),
          const SizedBox(height: 12),
          Text(
            body,
            textAlign: TextAlign.center,
            style: Fonts.body(size: 12, color: p.mut),
          ),
          if (action != null) ...[const SizedBox(height: 12), action!],
        ],
      ),
    );
  }
}

/// Tinted square with an icon in the accent color.
class IconTile extends StatelessWidget {
  const IconTile(this.icon, {super.key, this.size = 40, this.radius = 6, this.iconSize = 22});
  final String icon;
  final double size, radius, iconSize;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: p.tint, borderRadius: BorderRadius.circular(radius)),
      alignment: Alignment.center,
      child: Ico(icon, size: iconSize, color: p.acc),
    );
  }
}

/// Tinted square with a company's initials.
class Ini extends StatelessWidget {
  const Ini(this.text, {super.key, this.size = 40, this.radius = 6, this.fontSize = 13, this.bg, this.fg});
  final String text;
  final double size, radius, fontSize;
  final Color? bg, fg;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: bg ?? p.tint, borderRadius: BorderRadius.circular(radius)),
      alignment: Alignment.center,
      child: Text(
        text,
        style: Fonts.body(size: fontSize, weight: FontWeight.w600, color: fg ?? p.acc, height: 1),
      ),
    );
  }
}

/// Small pill badge (`.bdg`).
class Bdg extends StatelessWidget {
  const Bdg(this.label, {super.key, this.bg, this.fg, this.outlined = false});
  final String label;
  final Color? bg, fg;
  final bool outlined;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: outlined ? null : bg,
        borderRadius: BorderRadius.circular(4),
        border: outlined ? Border.all(color: p.line) : null,
      ),
      child: Center(
        widthFactor: 1,
        child: Text(
          label,
          maxLines: 1,
          style: Fonts.body(size: 11, weight: FontWeight.w500, color: outlined ? p.mut : fg, height: 1, spacing: 0.2),
        ),
      ),
    );
  }
}

/// Segment and status badges for an IPO.
class IpoBadges extends StatelessWidget {
  const IpoBadges(this.v, {super.key});
  final IpoView v;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 4,
    children: [
      Bdg(v.segL, outlined: true),
      Bdg(v.stL, bg: v.stBg, fg: v.stFg),
    ],
  );
}

/// Segmented control: equal-width options in a tinted track.
class SegTabs extends StatelessWidget {
  const SegTabs({super.key, required this.items, required this.cur, required this.onPick, this.compact = false});
  final List<(String, String)> items;
  final String cur;
  final ValueChanged<String> onPick;
  final bool compact; // the small language switch on the analysis tab

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    Widget opt((String, String) it) {
      final on = it.$1 == cur;
      return Btn(
        onTap: () => onPick(it.$1),
        selected: on,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 200),
          constraints: const BoxConstraints(minHeight: 36),
          padding: compact ? const EdgeInsets.symmetric(horizontal: 16) : null,
          alignment: Alignment.center,
          decoration: BoxDecoration(color: on ? p.cta : Colors.transparent, borderRadius: BorderRadius.circular(compact ? 8 : 10)),
          child: Text(
            it.$2,
            textAlign: TextAlign.center,
            style: Fonts.head(size: 12, color: on ? p.oncta : p.mut),
          ),
        ),
      );
    }

    return Container(
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(compact ? 12 : 14)),
      child: Row(
        mainAxisSize: compact ? MainAxisSize.min : MainAxisSize.max,
        children: [
          for (final (i, it) in items.indexed) ...[if (i > 0) const SizedBox(width: 4), compact ? opt(it) : Expanded(child: opt(it))],
        ],
      ),
    );
  }
}

/// Rounded filter chip (segment / notification category).
class Chip2 extends StatelessWidget {
  const Chip2({super.key, required this.label, required this.on, required this.onTap});
  final String label;
  final bool on;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Btn(
      onTap: onTap,
      selected: on,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 200),
        height: 34,
        padding: const EdgeInsets.symmetric(horizontal: 12),
        decoration: BoxDecoration(
          color: on ? p.tint : p.surf,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(color: on ? Colors.transparent : p.line),
        ),
        child: Center(
          widthFactor: 1,
          child: Text(label, style: Fonts.head(size: 12, color: on ? p.acc : p.mut)),
        ),
      ),
    );
  }
}

/// All / Mainboard / SME chips.
List<Widget> segChips(AppState s) => [
  for (final (k, l) in [('all', s.l.all), ('main', s.l.mainboard), ('sme', 'SME')])
    Chip2(label: l, on: s.seg == k, onTap: () => s.set(() => s.seg = k)),
];

/// Compact IPO row used in search results and home sections.
class IpoRow extends StatelessWidget {
  const IpoRow(this.v, {super.key});
  final IpoView v;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Btn(
      onTap: () => s.openIpo(v.x.id),
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
        decoration: BoxDecoration(
          border: Border(bottom: BorderSide(color: p.line)),
        ),
        child: Row(
          children: [
            Ini(v.ini),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    v.n,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Fonts.head(weight: FontWeight.w600, color: p.tx),
                  ),
                  const SizedBox(height: 6),
                  IpoBadges(v),
                ],
              ),
            ),
            const SizedBox(width: 12),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text(
                  v.r1,
                  style: Fonts.body(weight: FontWeight.w600, color: v.r1C ?? p.tx),
                ),
                Text(v.r2, style: Fonts.body(size: 12, color: p.mut)),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// Section title with a "See all" link.
class SectionHead extends StatelessWidget {
  const SectionHead(this.title, {super.key, this.onAll});
  final String title;
  final VoidCallback? onAll;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Row(
      children: [
        Expanded(
          child: Text(title, style: Fonts.head(size: 14, color: p.tx)),
        ),
        if (onAll != null) LinkBtn(s.l.seeAll, onAll!),
      ],
    );
  }
}

class LinkBtn extends StatelessWidget {
  const LinkBtn(this.label, this.onTap, {super.key, this.color});
  final String label;
  final VoidCallback onTap;
  final Color? color;

  @override
  Widget build(BuildContext context) => Btn(
    onTap: onTap,
    child: Container(
      constraints: const BoxConstraints(minHeight: 44),
      padding: const EdgeInsets.symmetric(horizontal: 4),
      alignment: Alignment.center,
      child: Text(label, style: Fonts.head(size: 12, color: color ?? App.of(context).pal.acc)),
    ),
  );
}

/// Page title (22px heading).
class PageTitle extends StatelessWidget {
  const PageTitle(this.text, {super.key});
  final String text;

  @override
  Widget build(BuildContext context) => Text(
    text,
    style: Fonts.head(size: 18, weight: FontWeight.w600, spacing: -0.22, height: 1.25, color: App.of(context).pal.tx),
  );
}

/// Back button + title header used on detail and notifications.
class BackHeader extends StatelessWidget {
  const BackHeader({super.key, required this.title, required this.onBack, this.size = 15, this.trailing});
  final String title;
  final VoidCallback onBack;
  final double size;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Transform.translate(
      offset: const Offset(-8, 0),
      child: Row(
        children: [
          Btn(
            onTap: onBack,
            label: s.l.back,
            child: SizedBox(
              width: 44,
              height: 44,
              child: Center(child: Ico('back', color: p.tx)),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              title,
              style: Fonts.head(size: size, weight: FontWeight.w600, color: p.tx),
            ),
          ),
          ?trailing,
        ],
      ),
    );
  }
}

/// Chevron that flips when its section is open.
class Chevron extends StatelessWidget {
  const Chevron(this.open, {super.key, this.size = 22});
  final bool open;
  final double size;

  @override
  Widget build(BuildContext context) => AnimatedRotation(
    turns: open ? 0.5 : 0,
    duration: const Duration(milliseconds: 200),
    child: Ico('down', size: size, color: App.of(context).pal.mut),
  );
}

/// Small caption under a value (12px, muted).
Text caption(String text, Pal p, {TextAlign? align}) => Text(
  text,
  textAlign: align,
  style: Fonts.body(size: 12, color: p.mut),
);

/// Uppercase accent label.
Text overline(String text, Pal p, {double spacing = 0.72}) => Text(
  text.toUpperCase(),
  style: Fonts.body(size: 11, weight: FontWeight.w600, spacing: spacing, color: p.mut),
);

/// Full-width primary button.
class CtaBtn extends StatelessWidget {
  const CtaBtn({
    super.key,
    required this.label,
    this.onTap,
    this.leading,
    this.trailing,
  });
  final String label;
  final VoidCallback? onTap;
  final Widget? leading, trailing;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Btn(
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(minHeight: 44),
        padding: const EdgeInsets.symmetric(horizontal: 20),
        decoration: BoxDecoration(color: p.cta, borderRadius: BorderRadius.circular(6)),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          mainAxisSize: MainAxisSize.min,
          children: [
            if (leading != null) ...[leading!, const SizedBox(width: 10)],
            Flexible(
              child: Text(
                label,
                textAlign: TextAlign.center,
                style: Fonts.head(size: 14, color: p.oncta),
              ),
            ),
            if (trailing != null) ...[const SizedBox(width: 10), trailing!],
          ],
        ),
      ),
    );
  }
}

/// Thin progress bar.
class Bar extends StatelessWidget {
  const Bar(this.frac, {super.key, this.height = 6, this.color, this.track});
  final double frac, height;
  final Color? color, track;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      height: height,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(color: track ?? p.surf2, borderRadius: BorderRadius.circular(height / 2)),
      alignment: Alignment.centerLeft,
      child: AnimatedFractionallySizedBox(
        duration: const Duration(milliseconds: 400),
        curve: Curves.ease,
        widthFactor: frac.clamp(0, 1),
        child: Container(
          decoration: BoxDecoration(color: color ?? p.acc, borderRadius: BorderRadius.circular(height / 2)),
        ),
      ),
    );
  }
}

/// Ring / donut drawn with a sweep gradient, like CSS conic-gradient.
class Ring extends StatelessWidget {
  const Ring({super.key, required this.frac, required this.size, required this.hole, required this.holeColor, required this.child});
  final double frac, size, hole;
  final Color holeColor;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        gradient: SweepGradient(
          startAngle: 0,
          endAngle: 6.283185307179586,
          transform: const GradientRotation(-1.5707963267948966),
          colors: [p.acc, p.acc, p.bar, p.bar],
          stops: [0, frac, frac, 1],
        ),
      ),
      alignment: Alignment.center,
      child: Container(
        width: hole,
        height: hole,
        decoration: BoxDecoration(shape: BoxShape.circle, color: holeColor),
        alignment: Alignment.center,
        child: child,
      ),
    );
  }
}

/// Spinning arc used while checking allotment.
class Spinner extends StatefulWidget {
  const Spinner({
    super.key,
    required this.size,
    required this.color,
    this.track = Colors.transparent,
    this.width = 2.5,
    this.halfArc = true,
  });
  final double size, width;
  final Color color, track;
  final bool halfArc;

  @override
  State<Spinner> createState() => _SpinnerState();
}

class _SpinnerState extends State<Spinner> with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 800))..repeat();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RotationTransition(
    turns: _c,
    child: SizedBox(
      width: widget.size,
      height: widget.size,
      child: CircularProgressIndicator(
        value: widget.halfArc ? 0.5 : 0.25,
        strokeWidth: widget.width,
        color: widget.color,
        backgroundColor: widget.track,
      ),
    ),
  );
}

/// Pulsing placeholder (`.shim`).
class Shimmer extends StatefulWidget {
  const Shimmer({super.key, required this.child});
  final Widget child;

  @override
  State<Shimmer> createState() => _ShimmerState();
}

class _ShimmerState extends State<Shimmer> with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 600))..repeat(reverse: true);

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => FadeTransition(
    opacity: Tween<double>(begin: 0.4, end: 1).animate(CurvedAnimation(parent: _c, curve: Curves.easeInOut)),
    child: widget.child,
  );
}

/// Column with a fixed gap between children.
class Gap extends StatelessWidget {
  const Gap(this.gap, this.children, {super.key, this.cross = CrossAxisAlignment.stretch});
  final double gap;
  final List<Widget> children;
  final CrossAxisAlignment cross;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: cross,
    children: [
      for (final (i, c) in children.indexed) ...[if (i > 0) SizedBox(height: gap), c],
    ],
  );
}

/// CSS-grid-like rows of equal-width cells. [equalHeight] stretches each row's cells to the tallest one,
/// which costs a second layout pass, so only cards whose text may wrap differently ask for it.
class Grid extends StatelessWidget {
  const Grid({super.key, required this.cols, required this.children, this.gap = 12, this.rowGap, this.equalHeight = false});
  final int cols;
  final bool equalHeight;
  final double gap;
  final double? rowGap;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Gap(rowGap ?? gap, [for (var r = 0; r < children.length; r += cols) _row(r)]);

  Widget _row(int r) {
    final row = Row(
      crossAxisAlignment: equalHeight ? CrossAxisAlignment.stretch : CrossAxisAlignment.start,
      children: [
        for (var c = 0; c < cols; c++) ...[
          if (c > 0) SizedBox(width: gap),
          Expanded(child: r + c < children.length ? children[r + c] : const SizedBox()),
        ],
      ],
    );
    return equalHeight ? IntrinsicHeight(child: row) : row;
  }
}

/// Lets a horizontal scroller run edge to edge past the page's 16px padding.
class Bleed extends StatelessWidget {
  const Bleed({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (_, k) => OverflowBox(minWidth: k.maxWidth + 32, maxWidth: k.maxWidth + 32, fit: OverflowBoxFit.deferToChild, child: child),
  );
}

/// Load fail: saaf message, server ki galti par ref id, aur "Retry".
class ErrorBox extends StatelessWidget {
  const ErrorBox(this.error, {super.key, this.onRetry, this.compact = false});
  final Object error;
  final VoidCallback? onRetry;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final ref = errorRef(error);
    return Container(
      padding: EdgeInsets.symmetric(vertical: compact ? 12 : 20, horizontal: 16),
      decoration: BoxDecoration(color: p.negbg, borderRadius: BorderRadius.circular(8)),
      child: Row(
        children: [
          Ico('info', size: 18, color: p.neg),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  friendlyError(error, s.l),
                  style: Fonts.body(size: 12, weight: FontWeight.w600, color: p.tx),
                ),
                if (ref != null) caption(s.l.errRef(ref), p),
              ],
            ),
          ),
          if (onRetry != null) LinkBtn(s.l.retry, onRetry!),
        ],
      ),
    );
  }
}

/// Jo abhi backend me nahi (lib/features.dart): halka card, chhota icon, "Coming soon" badge.
/// Tap par sirf ek chhota sandesh.
class ComingSoonCard extends StatelessWidget {
  const ComingSoonCard({super.key, required this.title, required this.line, this.icon = 'clock'});
  final String title, line, icon;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Btn(
      onTap: () => s.toast(s.l.comingSoonTap),
      label: '$title. ${s.l.comingSoon}',
      child: Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(8)),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 2),
              child: Ico(icon, size: 18, color: p.mut),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Wrap(
                    spacing: 8,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(title, style: Fonts.head(size: 13, color: p.tx)),
                      Bdg(s.l.comingSoon, bg: p.tint, fg: p.acc),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Text(line, style: Fonts.body(size: 12, color: p.mut)),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Load ho raha hai: [n] chamakte placeholder cards.
class LoadingCards extends StatelessWidget {
  const LoadingCards({super.key, this.n = 3, this.height = 76});
  final int n;
  final double height;

  @override
  Widget build(BuildContext context) => Semantics(
    label: App.of(context).l.loadingL,
    child: Shimmer(child: Gap(12, [for (var i = 0; i < n; i++) SkeletonCard(height: height)])),
  );
}

/// Bahar wale scroll ke neeche pahunchne par [onNear] (agla page laane ke liye).
class NearBottom extends StatefulWidget {
  const NearBottom({super.key, required this.onNear, required this.enabled, required this.child});
  final VoidCallback onNear;
  final bool enabled;
  final Widget child;

  @override
  State<NearBottom> createState() => _NearBottomState();
}

class _NearBottomState extends State<NearBottom> {
  ScrollPosition? _pos;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final pos = Scrollable.maybeOf(context)?.position;
    if (pos == _pos) return;
    _pos?.removeListener(_check);
    _pos = pos?..addListener(_check);
  }

  @override
  void dispose() {
    _pos?.removeListener(_check);
    super.dispose();
  }

  void _check() {
    final pos = _pos;
    if (!mounted || !widget.enabled || pos == null || !pos.hasContentDimensions || pos.extentAfter > 600) return;
    widget.onNear();
  }

  @override
  Widget build(BuildContext context) {
    // Chhoti list scroll hi na ho to bhi agla page: har frame ke baad dekh lo.
    if (widget.enabled) WidgetsBinding.instance.addPostFrameCallback((_) => _check());
    return widget.child;
  }
}

/// API IPO ki compact row (khoj, home sections).
class IpoSummaryRow extends StatelessWidget {
  const IpoSummaryRow(this.x, {super.key});
  final IpoSummary x;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, v = SummaryView(x, s);
    return Btn(
      onTap: () => s.openIpo(x.id),
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
        decoration: BoxDecoration(
          border: Border(bottom: BorderSide(color: p.line)),
        ),
        child: Row(
          children: [
            Ini(v.ini),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    x.companyName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Fonts.head(weight: FontWeight.w600, color: p.tx),
                  ),
                  const SizedBox(height: 6),
                  SummaryBadges(v),
                ],
              ),
            ),
            const SizedBox(width: 12),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text(
                  v.band,
                  style: Fonts.body(weight: FontWeight.w600, color: p.tx),
                ),
                Text(v.when, style: Fonts.body(size: 12, color: p.mut)),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class SummaryBadges extends StatelessWidget {
  const SummaryBadges(this.v, {super.key});
  final SummaryView v;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 4,
    children: [
      Bdg(v.segL, outlined: true),
      Bdg(v.stL, bg: v.stBg, fg: v.stFg),
    ],
  );
}

/// "anumaanit" (estimated) chhota label.
class EstTag extends StatelessWidget {
  const EstTag({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Bdg(s.l.est, bg: p.surf2, fg: p.mut);
  }
}

/// Google ka rangeen "G" (official 48x48 shape), safed gol ghere me; "Continue with Google" button ke liye.
class GoogleG extends StatelessWidget {
  const GoogleG({super.key, this.size = 28});
  final double size;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: const BoxDecoration(color: Color(0xFFFFFFFF), shape: BoxShape.circle),
    child: CustomPaint(size: Size.square(size * 0.58), painter: _GPainter()),
  );
}

class _GPainter extends CustomPainter {
  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 48);
    void fill(int color, Path p) => canvas.drawPath(p, Paint()..color = Color(color));
    fill(0xFFEA4335, Path()
      ..moveTo(24, 9.5)
      ..relativeCubicTo(3.54, 0, 6.71, 1.22, 9.21, 3.6)
      ..relativeLineTo(6.85, -6.85)
      ..cubicTo(35.9, 2.38, 30.47, 0, 24, 0)
      ..cubicTo(14.62, 0, 6.51, 5.38, 2.56, 13.22)
      ..relativeLineTo(7.98, 6.19)
      ..cubicTo(12.43, 13.72, 17.74, 9.5, 24, 9.5)
      ..close());
    fill(0xFF4285F4, Path()
      ..moveTo(46.98, 24.55)
      ..relativeCubicTo(0, -1.57, -.15, -3.09, -.38, -4.55)
      ..lineTo(24, 20)
      ..relativeLineTo(0, 9.02)
      ..relativeLineTo(12.94, 0)
      ..relativeCubicTo(-.58, 2.96, -2.26, 5.48, -4.78, 7.18)
      ..relativeLineTo(7.73, 6)
      ..relativeCubicTo(4.51, -4.18, 7.09, -10.36, 7.09, -17.65)
      ..close());
    fill(0xFFFBBC05, Path()
      ..moveTo(10.53, 28.59)
      ..relativeCubicTo(-.48, -1.45, -.76, -2.99, -.76, -4.59)
      ..relativeCubicTo(0, -1.6, .27, -3.14, .76, -4.59)
      ..relativeLineTo(-7.98, -6.19)
      ..cubicTo(.92, 16.46, 0, 20.12, 0, 24)
      ..relativeCubicTo(0, 3.88, .92, 7.54, 2.56, 10.78)
      ..relativeLineTo(7.97, -6.19)
      ..close());
    fill(0xFF34A853, Path()
      ..moveTo(24, 48)
      ..relativeCubicTo(6.48, 0, 11.93, -2.13, 15.89, -5.81)
      ..relativeLineTo(-7.73, -6)
      ..relativeCubicTo(-2.15, 1.45, -4.92, 2.3, -8.16, 2.3)
      ..relativeCubicTo(-6.26, 0, -11.57, -4.22, -13.47, -9.91)
      ..relativeLineTo(-7.98, 6.19)
      ..cubicTo(6.51, 42.62, 14.62, 48, 24, 48)
      ..close());
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

/// Haan/na ka chhota dialog (bahar jaana, logout, series hatana). true = haan.
Future<bool> confirmDialog(BuildContext context, AppState s, String title, String body, {required String yes, required String no}) async {
  final p = s.pal;
  final ok = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      backgroundColor: p.surf,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(8),
        side: BorderSide(color: p.line),
      ),
      title: Text(title, style: Fonts.head(size: 16, color: p.tx)),
      content: Text(body, style: Fonts.body(color: p.mut)),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(ctx).pop(false),
          child: Text(no, style: Fonts.head(color: p.mut)),
        ),
        TextButton(
          onPressed: () => Navigator.of(ctx).pop(true),
          child: Text(yes, style: Fonts.head(color: p.acc)),
        ),
      ],
    ),
  );
  return ok ?? false;
}
