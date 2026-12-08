import 'dart:async';
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'format.dart';
import 'state.dart';
import 'theme.dart';
import 'widgets.dart';

/// True when the user asked the OS for less motion.
bool reduceMotion(BuildContext context) => MediaQuery.maybeDisableAnimationsOf(context) ?? false;

/// Card entrance: fades in and slides up 18px, each [index] a little later than the one before.
class SlideIn extends StatefulWidget {
  const SlideIn({super.key, required this.index, required this.child});
  final int index;
  final Widget child;

  @override
  State<SlideIn> createState() => _SlideInState();
}

class _SlideInState extends State<SlideIn> with SingleTickerProviderStateMixin {
  static const _step = 55, _run = 420;
  late final int _delay = math.min(widget.index, 8) * _step;
  late final _c = AnimationController(
    vsync: this,
    duration: Duration(milliseconds: _delay + _run),
  )..forward();
  late final _v = CurvedAnimation(
    parent: _c,
    curve: Interval(_delay / (_delay + _run), 1, curve: Curves.easeOutCubic),
  );

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (reduceMotion(context)) return widget.child;
    return AnimatedBuilder(
      animation: _v,
      builder: (_, child) => Opacity(
        opacity: _v.value,
        child: Transform.translate(offset: Offset(0, 18 * (1 - _v.value)), child: child),
      ),
      child: widget.child,
    );
  }
}

/// A number that counts up from zero to [value] the first time it shows.
class CountUp extends StatelessWidget {
  const CountUp(this.value, {super.key, required this.format, required this.style});
  final num value;
  final String Function(double) format;
  final TextStyle style;

  @override
  Widget build(BuildContext context) {
    if (reduceMotion(context)) return Text(format(value.toDouble()), style: style);
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: value.toDouble()),
      duration: const Duration(milliseconds: 900),
      curve: Curves.easeOutCubic,
      builder: (_, v, _) => Text(format(v), style: style),
    );
  }
}

/// Scales a badge in with a little bounce.
class PopIn extends StatelessWidget {
  const PopIn({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (reduceMotion(context)) return child;
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0.6, end: 1),
      duration: const Duration(milliseconds: 600),
      curve: Curves.elasticOut,
      builder: (_, v, c) => Transform.scale(scale: v, child: c),
      child: child,
    );
  }
}

/// Live "1d 04h 32m 10s" countdown to [target] on the app clock ([appNow]). Shows [ended] once it passes.
class Countdown extends StatefulWidget {
  const Countdown({super.key, required this.target, required this.style, required this.ended, this.builder});
  final DateTime target;
  final TextStyle style;
  final String ended;

  /// Draws the time left yourself (e.g. as boxes); [ended] text is still shown once it hits zero.
  final Widget Function(Duration left)? builder;

  @override
  State<Countdown> createState() => _CountdownState();
}

class _CountdownState extends State<Countdown> {
  late final Timer _t;

  @override
  void initState() {
    super.initState();
    _t = Timer.periodic(const Duration(seconds: 1), (_) => setState(() {}));
  }

  @override
  void dispose() {
    _t.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final left = widget.target.difference(appNow());
    if (left.isNegative) return Text(widget.ended, style: widget.style);
    return widget.builder?.call(left) ?? Text(countdownLabel(left), style: widget.style);
  }
}

/// One-off confetti burst from the top of the screen.
class Confetti extends StatefulWidget {
  const Confetti({super.key});

  @override
  State<Confetti> createState() => _ConfettiState();
}

class _ConfettiState extends State<Confetti> with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 1800))..forward();
  final _bits = List.generate(46, (i) => _Bit(math.Random(i * 7919)));

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (reduceMotion(context)) return const SizedBox();
    return IgnorePointer(
      child: CustomPaint(painter: _ConfettiPainter(_c, _bits), size: Size.infinite),
    );
  }
}

class _Bit {
  _Bit(math.Random r)
    : x = r.nextDouble(),
      vx = (r.nextDouble() - 0.5) * 0.5,
      vy = 0.35 + r.nextDouble() * 0.5,
      spin = (r.nextDouble() - 0.5) * 14,
      w = 6 + r.nextDouble() * 5,
      color = const [Pal.lav, Color(0xFF5BD6A0), Color(0xFFFFC46B), Color(0xFF8C90B5), Color(0xFFFFFFFF)][r.nextInt(5)];
  final double x, vx, vy, spin, w;
  final Color color;
}

class _ConfettiPainter extends CustomPainter {
  _ConfettiPainter(this.anim, this.bits) : super(repaint: anim);
  final Animation<double> anim;
  final List<_Bit> bits;

  @override
  void paint(Canvas canvas, Size size) {
    final t = anim.value;
    if (t >= 1) return;
    final fade = t < 0.7 ? 1.0 : (1 - t) / 0.3;
    for (final b in bits) {
      // Thrown up and out from the top centre, then pulled down by gravity.
      final x = size.width * (0.5 + (b.x - 0.5) * 0.3 + b.vx * t * 2);
      final y = size.height * (0.05 - b.vy * t * 0.6 + 1.6 * t * t);
      canvas.save();
      canvas.translate(x, y);
      canvas.rotate(b.spin * t);
      canvas.drawRect(
        Rect.fromCenter(center: Offset.zero, width: b.w, height: b.w * 0.5),
        Paint()..color = b.color.withValues(alpha: fade),
      );
      canvas.restore();
    }
  }

  @override
  bool shouldRepaint(_ConfettiPainter old) => false;
}

/// Glowing grey block standing in for content that is still loading.
class Bone extends StatelessWidget {
  const Bone({super.key, this.width, required this.height, this.radius, this.color});
  final double? width, radius;
  final double height;
  final Color? color;

  @override
  Widget build(BuildContext context) => Container(
    width: width,
    height: height,
    decoration: BoxDecoration(color: color ?? App.of(context).pal.surf2, borderRadius: BorderRadius.circular(radius ?? height / 2)),
  );
}

/// Glowing placeholder card shaped like a list row: icon tile and two text lines.
class SkeletonCard extends StatelessWidget {
  const SkeletonCard({super.key, this.height = 76});
  final double height;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Container(
      height: height,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: p.surf,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: p.line),
      ),
      child: const Row(
        children: [
          Bone(width: 40, height: 40, radius: 12),
          SizedBox(width: 12),
          Expanded(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [Bone(width: 150, height: 12), SizedBox(height: 8), Bone(width: 90, height: 10)],
            ),
          ),
        ],
      ),
    );
  }
}

/// Builds the first [pageSize] items straight away, then the next page each time the user
/// scrolls near the bottom of the surrounding scroll view, with a glowing placeholder in between.
class LazyColumn extends StatefulWidget {
  const LazyColumn({super.key, required this.itemCount, required this.itemBuilder, this.pageSize = 10, this.gap = 16});
  final int itemCount, pageSize;
  final IndexedWidgetBuilder itemBuilder;
  final double gap;

  @override
  State<LazyColumn> createState() => _LazyColumnState();
}

class _LazyColumnState extends State<LazyColumn> {
  static const _nearBottom = 600.0; // px left to scroll when the next page starts building
  late int _shown = widget.pageSize;
  ScrollPosition? _pos;

  bool get _more => _shown < widget.itemCount;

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
    if (!mounted || !_more || pos == null || !pos.hasContentDimensions || pos.extentAfter > _nearBottom) return;
    setState(() => _shown += widget.pageSize);
  }

  @override
  Widget build(BuildContext context) {
    // A short screen may not scroll at all, so look again after each frame while more remain.
    if (_more) WidgetsBinding.instance.addPostFrameCallback((_) => _check());
    final n = math.min(_shown, widget.itemCount);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var i = 0; i < n; i++) ...[
          if (i > 0) SizedBox(height: widget.gap),
          SlideIn(index: i % widget.pageSize, child: widget.itemBuilder(context, i)),
        ],
        if (_more) ...[SizedBox(height: widget.gap), const Shimmer(child: SkeletonCard())],
      ],
    );
  }
}
