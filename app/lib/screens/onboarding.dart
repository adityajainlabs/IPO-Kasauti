import 'dart:math' as math;

import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../motion.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// App ka nishan: chadhte bars, aakhri wala upar jaata teer. Launcher icon (assets/brand) jaisa hi.
class Logo extends StatelessWidget {
  const Logo({super.key, this.size = 32});
  final double size;

  @override
  Widget build(BuildContext context) => SvgPicture.string(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#111111"/>'
    '<rect x="13" y="37" width="9" height="13" rx="2" fill="#8A4A25"/><rect x="27" y="28" width="9" height="22" rx="2" fill="#8A4A25"/>'
    '<path d="M41 50V25h-6.5L45.5 11 56.5 25H50v25a2 2 0 0 1-2 2h-5a2 2 0 0 1-2-2z" fill="#F27F3D"/></svg>',
    width: size,
    height: size,
  );
}

/// Pehli baar app khulne par teen panne: IPO dekho, saare PAN se ek saath apply, allotment tak nazar.
class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({super.key});

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen> with SingleTickerProviderStateMixin {
  final _pages = PageController();
  late final _loop = AnimationController(vsync: this, duration: const Duration(milliseconds: 3600))..repeat();
  int page = 0;

  @override
  void dispose() {
    _pages.dispose();
    _loop.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, still = reduceMotion(context);
    final slides = [(s.l.ob1T, s.l.ob1B), (s.l.ob2T, s.l.ob2B), (s.l.ob3T, s.l.ob3B)];
    final last = page == slides.length - 1;
    return ColoredBox(
      color: p.bg,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                const Logo(),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    'IPOLagao',
                    style: Fonts.head(size: 18, weight: FontWeight.w700, color: p.tx),
                  ),
                ),
                if (!last) LinkBtn(s.l.obSkip, s.finishIntro, color: p.mut),
              ],
            ),
            Expanded(
              child: PageView.builder(
                controller: _pages,
                itemCount: slides.length,
                // Naya panna: tasveer shuru se chale.
                onPageChanged: (i) => setState(() {
                  page = i;
                  _loop
                    ..reset()
                    ..repeat();
                }),
                // Chhoti screen / bade font par scroll, overflow nahi.
                itemBuilder: (_, i) => Center(
                  child: SingleChildScrollView(
                    child: Column(
                      children: [
                        // Sajawat: screen reader ke liye neeche ka text kaafi hai.
                        ExcludeSemantics(
                          child: SizedBox(
                            height: 240,
                            width: 300,
                            child: AnimatedBuilder(
                              animation: _loop,
                              builder: (_, _) => CustomPaint(painter: _Art(i, still ? 0.7 : _loop.value, p)),
                            ),
                          ),
                        ),
                        const SizedBox(height: 32),
                        Text(
                          slides[i].$1,
                          textAlign: TextAlign.center,
                          style: Fonts.head(size: 24, weight: FontWeight.w700, height: 1.2, color: p.tx),
                        ),
                        const SizedBox(height: 12),
                        Text(
                          slides[i].$2,
                          textAlign: TextAlign.center,
                          style: Fonts.body(size: 15, height: 1.5, color: p.mut),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                for (var i = 0; i < slides.length; i++)
                  AnimatedContainer(
                    duration: const Duration(milliseconds: 220),
                    margin: const EdgeInsets.symmetric(horizontal: 3),
                    width: i == page ? 22 : 7,
                    height: 7,
                    decoration: BoxDecoration(color: i == page ? p.acc : p.bar, borderRadius: BorderRadius.circular(4)),
                  ),
              ],
            ),
            const SizedBox(height: 24),
            CtaBtn(
              label: last ? s.l.obStart : s.l.obNext,
              onTap: last ? s.finishIntro : () => _pages.nextPage(duration: const Duration(milliseconds: 320), curve: Curves.easeOutCubic),
            ),
          ],
        ),
      ),
    );
  }
}

/// Teeno pannon ki chalti tasveer. [t] 0..1 ka loop: banta hai, rukta hai, halka ho kar dobara.
class _Art extends CustomPainter {
  _Art(this.kind, this.t, this.p);
  final int kind;
  final double t;
  final Pal p;

  /// [from]..[to] ke beech 0→1 (ease out); pehle 0, baad me 1.
  double _in(double from, double to) => Curves.easeOutCubic.transform(((t - from) / (to - from)).clamp(0.0, 1.0));

  @override
  void paint(Canvas canvas, Size size) {
    // Loop ke aakhir me poori tasveer halki ho kar dobara shuru.
    canvas.saveLayer(Offset.zero & size, Paint()..color = Colors.white.withValues(alpha: 1 - _in(0.9, 1)));
    final w = size.width, h = size.height;
    final fill = Paint(),
        line = Paint()
          ..style = PaintingStyle.stroke
          ..strokeCap = StrokeCap.round
          ..strokeJoin = StrokeJoin.round;
    RRect rr(double l, double top, double r, double b, [double rad = 8]) => RRect.fromLTRBR(l, top, r, b, Radius.circular(rad));

    switch (kind) {
      case 0: // chadhte bars, phir upar jaati rekha aur teer
        canvas.drawLine(
          Offset(20, h - 30),
          Offset(w - 20, h - 30),
          line
            ..color = p.line
            ..strokeWidth = 2,
        );
        const heights = [0.28, 0.42, 0.36, 0.6, 0.82];
        final tops = <Offset>[];
        for (var i = 0; i < 5; i++) {
          final g = _in(i * 0.07, 0.3 + i * 0.07), x = 38.0 + i * 50, top = h - 30 - (h - 70) * heights[i] * g;
          canvas.drawRRect(rr(x, top, x + 30, h - 30, 6), fill..color = i == 4 ? p.acc : p.acc.withValues(alpha: 0.35));
          tops.add(Offset(x + 15, h - 30 - (h - 70) * heights[i] - 18));
        }
        final path = Path()..moveTo(tops[0].dx, tops[0].dy);
        for (final o in tops.skip(1)) {
          path.lineTo(o.dx, o.dy);
        }
        final m = path.computeMetrics().first, d = m.length * _in(0.4, 0.75);
        canvas.drawPath(
          m.extractPath(0, d),
          line
            ..color = p.tx
            ..strokeWidth = 3,
        );
        final tip = m.getTangentForOffset(d)!;
        canvas.drawCircle(tip.position, 6, fill..color = p.acc);
        canvas.drawCircle(
          tip.position,
          6 + 10 * _in(0.75, 0.9),
          line
            ..color = p.acc.withValues(alpha: 0.5 * (1 - _in(0.75, 0.9)))
            ..strokeWidth = 2,
        );

      case 1: // teen PAN card ek-ek karke aate hain, har ek par tick
        for (var i = 0; i < 3; i++) {
          final a = _in(i * 0.14, 0.25 + i * 0.14), top = 14.0 + i * 74 + 24 * (1 - a);
          canvas.saveLayer(Offset.zero & size, Paint()..color = Colors.white.withValues(alpha: a));
          final card = rr(24, top, w - 24, top + 62, 12);
          canvas.drawRRect(card, fill..color = p.surf2);
          canvas.drawRRect(
            card,
            line
              ..color = p.line
              ..strokeWidth = 1.5,
          );
          canvas.drawCircle(Offset(56, top + 31), 16, fill..color = p.tint);
          canvas.drawCircle(Offset(56, top + 26), 5, fill..color = p.acc);
          canvas.drawArc(Rect.fromCircle(center: Offset(56, top + 43), radius: 9), math.pi, math.pi, true, fill..color = p.acc);
          canvas.drawRRect(rr(84, top + 18, 84 + 96.0 - i * 14, top + 27, 4), fill..color = p.tx.withValues(alpha: 0.85));
          canvas.drawRRect(rr(84, top + 36, 84 + 64.0 + i * 10, top + 43, 3), fill..color = p.mut.withValues(alpha: 0.6));
          canvas.restore();
          final k = _in(0.5 + i * 0.1, 0.62 + i * 0.1), c = Offset(w - 54, 14.0 + i * 74 + 31);
          canvas.drawCircle(c, 13 * k, fill..color = p.pos);
          if (k > 0.5) {
            final tick = Path()
              ..moveTo(c.dx - 5, c.dy)
              ..lineTo(c.dx - 1.5, c.dy + 3.5)
              ..lineTo(c.dx + 5.5, c.dy - 4);
            canvas.drawPath(
              tick,
              line
                ..color = p.bg
                ..strokeWidth = 2.5,
            );
          }
        }

      default: // allotment: gola, tick, phailti lehren aur confetti
        final c = Offset(w / 2, h / 2), grow = _in(0, 0.3);
        for (var i = 0; i < 2; i++) {
          final r = _in(0.3 + i * 0.15, 0.75 + i * 0.15);
          canvas.drawCircle(
            c,
            52 + 50 * r,
            line
              ..color = p.pos.withValues(alpha: 0.45 * (1 - r))
              ..strokeWidth = 2,
          );
        }
        canvas.drawCircle(c, 52 * grow, fill..color = p.posbg);
        canvas.drawCircle(
          c,
          52 * grow,
          line
            ..color = p.pos
            ..strokeWidth = 3,
        );
        final tick = Path()
          ..moveTo(c.dx - 20, c.dy + 1)
          ..lineTo(c.dx - 6, c.dy + 15)
          ..lineTo(c.dx + 22, c.dy - 15);
        final m = tick.computeMetrics().first;
        canvas.drawPath(
          m.extractPath(0, m.length * _in(0.25, 0.5)),
          line
            ..color = p.pos
            ..strokeWidth = 6,
        );
        final burst = _in(0.4, 0.85);
        for (var i = 0; i < 12; i++) {
          final ang = i * math.pi / 6 + 0.3, dist = 62 + 52 * burst + (i.isEven ? 0 : 14);
          final o = c + Offset(math.cos(ang), math.sin(ang)) * dist;
          fill.color = [p.acc, p.pos, p.tx][i % 3].withValues(alpha: burst == 0 ? 0 : 1 - _in(0.7, 0.9));
          i.isEven ? canvas.drawCircle(o, 4, fill) : canvas.drawRRect(RRect.fromRectAndRadius(Rect.fromCenter(center: o, width: 9, height: 5), const Radius.circular(2)), fill);
        }
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_Art old) => old.t != t || old.kind != kind || old.p != p;
}
