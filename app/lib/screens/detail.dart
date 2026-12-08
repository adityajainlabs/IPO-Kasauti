import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/sample_data.dart';
import '../format.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../motion.dart';
import '../widgets.dart';

class DetailScreen extends StatelessWidget {
  const DetailScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, x = s.ipo, v = IpoView(x, s);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        BackHeader(title: s.t('details'), onBack: () => s.go(s.back)),
        Row(
          children: [
            Ini(v.ini, size: 56, radius: 16, fontSize: 18),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    v.n,
                    style: Fonts.head(size: 20, weight: FontWeight.w700, spacing: -0.2, height: 1.25, color: p.tx),
                  ),
                  const SizedBox(height: 6),
                  IpoBadges(v),
                ],
              ),
            ),
          ],
        ),
        SegTabs(
          items: [
            for (final k in ['overview', 'analysis', 'demand']) (k, s.t(k)),
          ],
          cur: s.dtab,
          onPick: (k) => s.set(() => s.dtab = k),
        ),
        FadeIn(
          key: ValueKey('${x.id}-${s.dtab}'),
          child: switch (s.dtab) {
            'analysis' => _Analysis(x),
            'demand' => _Demand(x),
            _ => _Overview(x, v),
          },
        ),
      ]),
    );
  }
}

class _Overview extends StatelessWidget {
  const _Overview(this.x, this.v);
  final Ipo x;
  final IpoView v;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final fp = x.fresh / x.size * 100;
    Widget stat(String l, String val, String sub) => Box(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          caption(l, p),
          const SizedBox(height: 2),
          Text(
            val,
            style: Fonts.body(size: 18, weight: FontWeight.w700, color: p.tx),
          ),
          caption(sub, p),
        ],
      ),
    );
    Widget step(String l, String iso) {
      final done = iso.compareTo(today) <= 0;
      return SizedBox(
        height: 40,
        child: Row(
          children: [
            Container(
              width: 14,
              height: 14,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: done ? p.acc : null,
                border: done ? null : Border.all(color: p.line, width: 2),
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                l,
                style: Fonts.body(weight: FontWeight.w500, color: p.tx),
              ),
            ),
            Text(
              fd(iso, s.li),
              style: Fonts.body(weight: FontWeight.w700, color: done ? p.tx : p.mut),
            ),
          ],
        ),
      );
    }

    return Gap(16, [
      Grid(
        cols: 2,
        equalHeight: true,
        children: [
          stat(s.t('priceBand'), v.band, s.t('perShare')),
          stat(s.t('lotSize'), '${localeIn(x.lot)} ${s.t('shares')}', s.t('perLotS')),
          stat(s.t('minInvest'), v.minL, s.t('perLot')),
          stat(s.t('issueSize'), v.sizeL, s.t('totalIssue')),
        ],
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(4, [
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(s.t('timeline'), style: Fonts.head(size: 15, color: p.tx)),
          ),
          step(s.t('tOpen'), x.openDate),
          step(s.t('tClose'), x.closeDate),
          step(s.t('tAllot'), x.allotDate),
          step(s.t('tList'), x.listDate),
        ]),
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(12, [
          Text(s.t('fvo'), style: Fonts.head(size: 15, color: p.tx)),
          Bar(fp / 100, height: 12, track: p.bar),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              _Legend(color: p.acc, label: s.t('fresh'), value: '${cr(x.fresh)} · ${pctS(fp)}'),
              _Legend(color: p.bar, label: s.t('ofs'), value: '${cr(x.size - x.fresh)} · ${pctS(100 - fp)}', end: true),
            ],
          ),
        ]),
      ),
      Box(
        padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 16),
        child: Column(
          children: [
            for (final (l, val) in [
              (s.t('registrar'), x.registrar),
              (s.t('leadMgr'), 'Meridian Capital Advisors'),
              (s.t('listingAt'), x.isMainboard ? 'NSE, BSE' : 'NSE Emerge'),
            ])
              Container(
                padding: const EdgeInsets.symmetric(vertical: 14),
                decoration: BoxDecoration(
                  border: Border(bottom: BorderSide(color: p.line)),
                ),
                child: Row(
                  children: [
                    Text(l, style: Fonts.body(color: p.mut)),
                    const SizedBox(width: 16),
                    Expanded(
                      child: Text(
                        val,
                        textAlign: TextAlign.right,
                        style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                      ),
                    ),
                  ],
                ),
              ),
          ],
        ),
      ),
      caption(s.t('srcRhp'), p, align: TextAlign.center),
    ]);
  }
}

class _Legend extends StatelessWidget {
  const _Legend({required this.color, required this.label, required this.value, this.end = false});
  final Color color;
  final String label, value;
  final bool end;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Column(
      crossAxisAlignment: end ? CrossAxisAlignment.end : CrossAxisAlignment.start,
      children: [
        Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              width: 8,
              height: 8,
              decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(2)),
            ),
            const SizedBox(width: 6),
            caption(label, p),
          ],
        ),
        Text(value, style: Fonts.head(size: 15, color: p.tx)),
      ],
    );
  }
}

/// Collapsible card on the Analysis tab.
class _Acc extends StatelessWidget {
  const _Acc({required this.k, required this.title, required this.sub, required this.child});
  final String k, title, sub;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, on = s.acc[k]!;
    return Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Btn(
            onTap: () => s.set(() => s.acc[k] = !on),
            child: Container(
              constraints: const BoxConstraints(minHeight: 64),
              padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(title, style: Fonts.head(size: 15, color: p.tx)),
                        caption(sub, p),
                      ],
                    ),
                  ),
                  const SizedBox(width: 12),
                  Chevron(on),
                ],
              ),
            ),
          ),
          if (on) FadeIn(child: child),
        ],
      ),
    );
  }
}

class _Analysis extends StatelessWidget {
  const _Analysis(this.x);
  final Ipo x;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final checks = runChecks(x, s);
    final passed = checks.where((c) => c.st == 'pass').length;
    final failed = checks.where((c) => c.st == 'fail').length, na = checks.where((c) => c.st == 'na').length;
    final fp = x.fresh / x.size * 100;
    final split = kUseSplit[kIpos.indexOf(x) % 3];

    final score = Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(color: p.tint, borderRadius: BorderRadius.circular(18)),
      child: Row(
        children: [
          TweenAnimationBuilder<double>(
            tween: Tween(begin: reduceMotion(context) ? passed / 7 : 0, end: passed / 7),
            duration: const Duration(milliseconds: 900),
            curve: Curves.easeOutCubic,
            builder: (_, v, _) => Ring(
              frac: v,
              size: 76,
              hole: 58,
              holeColor: p.tint,
              child: Text(
                '${(v * 7).round()}/7',
                style: Fonts.body(size: 20, weight: FontWeight.w700, color: p.acc),
              ),
            ),
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  scoreLabel(passed, s),
                  style: Fonts.body(size: 17, weight: FontWeight.w700, color: p.acc),
                ),
                const SizedBox(height: 2),
                Text(
                  s.li == 1 ? '$failed पास नहीं · $na उपलब्ध नहीं' : '$failed not passed · $na unavailable',
                  style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.tx),
                ),
                const SizedBox(height: 6),
                caption(s.t('notAdvice'), p),
              ],
            ),
          ),
        ],
      ),
    );

    final rhp = Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 20),
      child: Gap(16, cross: CrossAxisAlignment.start, [
        SegTabs(compact: true, items: const [('en', 'English'), ('hi', 'हिन्दी')], cur: s.lang, onPick: (k) => s.set(() => s.lang = k)),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            overline(s.t('whatDoes'), p),
            const SizedBox(height: 6),
            Text(s.L(x.about), style: Fonts.body(size: 15, height: 1.55, color: p.tx)),
          ],
        ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            overline(s.t('useFunds'), p),
            Padding(padding: const EdgeInsets.only(top: 2, bottom: 10), child: caption(s.t('useNote'), p)),
            Gap(12, [
              for (final (i, u) in kUses.indexed)
                Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            s.L(u),
                            style: Fonts.body(weight: FontWeight.w500, color: p.tx),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Text(
                          '${split[i]}%',
                          style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                        ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Bar(split[i] / 100),
                  ],
                ),
            ]),
          ],
        ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            overline(s.t('risks'), p),
            const SizedBox(height: 10),
            Gap(10, [
              for (final (i, r) in risksFor(x, s).indexed)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Container(
                      width: 22,
                      height: 22,
                      alignment: Alignment.center,
                      decoration: BoxDecoration(color: p.negbg, shape: BoxShape.circle),
                      child: Text(
                        '${i + 1}',
                        style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.neg, height: 1),
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(r, style: Fonts.body(color: p.tx)),
                    ),
                  ],
                ),
            ]),
          ],
        ),
      ]),
    );

    Widget legendCol(Color c, String label, String big, String small) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Container(
              width: 8,
              height: 8,
              decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(2)),
            ),
            const SizedBox(width: 6),
            Expanded(child: caption(label, p)),
          ],
        ),
        Text(
          big,
          style: Fonts.body(size: 17, weight: FontWeight.w700, color: p.tx),
        ),
        Text(
          small,
          style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.tx),
        ),
      ],
    );
    final ofs = Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 20),
      child: Gap(16, [
        Row(
          children: [
            Semantics(
              label: '${s.t('fresh')} ${pctS(fp)}, ${s.t('ofs')} ${pctS(100 - fp)}',
              child: Ring(
                frac: fp / 100,
                size: 112,
                hole: 72,
                holeColor: p.surf,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    caption(s.t('issueSize'), p),
                    Text(
                      cr(x.size),
                      style: Fonts.body(size: 13, weight: FontWeight.w700, color: p.tx, height: 1.2),
                    ),
                  ],
                ),
              ),
            ),
            const SizedBox(width: 20),
            Expanded(
              child: Gap(12, [
                legendCol(p.acc, s.t('toCo'), cr(x.fresh), '${s.t('fresh')} · ${pctS(fp)}'),
                legendCol(p.bar, s.t('toSh'), cr(x.size - x.fresh), '${s.t('ofs')} · ${pctS(100 - fp)}'),
              ]),
            ),
          ],
        ),
        Container(
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
          decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(12)),
          child: Gap(8, [
            Text(s.t('fvoExp1'), style: Fonts.body(size: 13, color: p.tx)),
            Text(s.t('fvoExp2'), style: Fonts.body(size: 13, color: p.tx)),
          ]),
        ),
      ]),
    );

    Widget chart(String title, List<num> vals) {
      final mx = vals.map((v) => v.abs()).reduce(math.max);
      final ch = (vals[2] - vals[0]) / vals[0].abs() * 100;
      return Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(14)),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                Expanded(
                  child: Text(title, style: Fonts.head(color: p.tx)),
                ),
                caption(s.t('crore'), p),
              ],
            ),
            const SizedBox(height: 2),
            Text(
              'FY24 → FY26: ${ch >= 0 ? '+' : '−'}${ch.round().abs()}%',
              style: Fonts.body(size: 12, weight: FontWeight.w700, color: gainColor(ch, p)),
            ),
            const SizedBox(height: 12),
            SizedBox(
              height: 132,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  for (final (i, val) in vals.indexed) ...[
                    if (i > 0) const SizedBox(width: 16),
                    Expanded(
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.end,
                        children: [
                          Text(
                            '${val < 0 ? '−' : ''}${localeIn(val.abs())}',
                            style: Fonts.body(size: 13, weight: FontWeight.w700, color: val < 0 ? p.neg : p.tx),
                          ),
                          const SizedBox(height: 6),
                          Container(
                            constraints: const BoxConstraints(maxWidth: 64),
                            height: math.max(6, (val.abs() / mx * 84).round()).toDouble(),
                            decoration: BoxDecoration(
                              color: val < 0 ? p.neg : (i == 2 ? p.acc : p.bar),
                              borderRadius: const BorderRadius.vertical(top: Radius.circular(8), bottom: Radius.circular(3)),
                            ),
                          ),
                          const SizedBox(height: 6),
                          Text(
                            'FY${24 + i}',
                            style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.mut),
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      );
    }

    Widget finCard(String l, String val) => Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(14)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l, style: Fonts.body(size: 12, height: 1.3, color: p.mut)),
          const SizedBox(height: 4),
          Text(
            val,
            style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
          ),
        ],
      ),
    );
    final fin = Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 20),
      child: Gap(12, [
        chart(s.t('revenue'), x.revenue),
        chart(s.t('pat'), x.pat),
        Grid(
          cols: 3,
          equalHeight: true,
          gap: 8,
          children: [
            finCard(s.t('debt'), cr(x.debt)),
            finCard(s.t('de'), x.de == null ? '—' : '${jsNum(x.de!)}x'),
            finCard(s.t('margin'), pctS(x.pat[2] / x.revenue[2] * 100)),
          ],
        ),
        caption(s.t('finNote'), p),
      ]),
    );

    final meta = {
      'pass': (s.t('passed'), 'check', p.posbg, p.pos),
      'fail': (s.t('failed'), 'x', p.negbg, p.neg),
      'na': (s.t('na'), 'minus', p.surf2, p.mut),
    };
    final chk = Padding(
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final (i, c) in checks.indexed)
            Container(
              decoration: BoxDecoration(
                border: Border(top: BorderSide(color: p.line)),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Btn(
                    onTap: () => s.set(() => s.chkOpen = s.chkOpen == i ? null : i),
                    child: Container(
                      constraints: const BoxConstraints(minHeight: 60),
                      padding: const EdgeInsets.symmetric(vertical: 10),
                      child: Row(
                        children: [
                          Container(
                            width: 28,
                            height: 28,
                            alignment: Alignment.center,
                            decoration: BoxDecoration(color: meta[c.st]!.$3, shape: BoxShape.circle),
                            child: Ico(meta[c.st]!.$2, size: 16, color: meta[c.st]!.$4),
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  s.L(kChecks[i].t),
                                  style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                                ),
                                caption('${meta[c.st]!.$1} · ${c.val}', p),
                              ],
                            ),
                          ),
                          const SizedBox(width: 12),
                          Chevron(s.chkOpen == i, size: 16),
                        ],
                      ),
                    ),
                  ),
                  if (s.chkOpen == i)
                    FadeIn(
                      child: Container(
                        margin: const EdgeInsets.only(left: 40, bottom: 12),
                        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
                        decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(12)),
                        child: Text(s.L(kChecks[i].e), style: Fonts.body(size: 13, color: p.tx)),
                      ),
                    ),
                ],
              ),
            ),
          Container(
            padding: const EdgeInsets.only(top: 12),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: p.line)),
            ),
            child: caption(s.t('notAdvice'), p),
          ),
        ],
      ),
    );

    return Gap(12, [
      score,
      _Acc(k: 'rhp', title: s.t('rhp'), sub: s.t('rhpSub'), child: rhp),
      _Acc(k: 'ofs', title: s.t('fvo'), sub: s.t('fvoSub'), child: ofs),
      _Acc(k: 'fin', title: s.t('fin'), sub: s.t('finSub'), child: fin),
      _Acc(k: 'chk', title: s.t('chk'), sub: scoreLabel(passed, s), child: chk),
      caption(s.t('srcRhp'), p, align: TextAlign.center),
    ]);
  }
}

class _Demand extends StatelessWidget {
  const _Demand(this.x);
  final Ipo x;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, sub = x.sub;
    if (sub == null) return EmptyState(icon: 'clock', title: s.t('noSubT'), body: s.t('noSubB'));
    final mx3 = sub.reduce(math.max);
    final fr = x.days == 3
        ? [0.12, 0.4, 1.0]
        : x.days == 2
        ? [0.35, 1.0]
        : [1.0];
    const cols = [1.1, 1.0, 1.0, 1.0, 1.0];
    Widget row(List<String> cells, TextStyle base, {bool header = false}) => Container(
      padding: EdgeInsets.symmetric(vertical: header ? 8 : 12),
      decoration: header
          ? null
          : BoxDecoration(
              border: Border(top: BorderSide(color: p.line)),
            ),
      child: Row(
        children: [
          for (final (i, c) in cells.indexed)
            Expanded(
              flex: (cols[i] * 10).round(),
              child: Text(
                c,
                textAlign: i == 0 ? TextAlign.left : TextAlign.right,
                style: header
                    ? base
                    : i == 0
                    ? base.copyWith(fontWeight: FontWeight.w700)
                    : i == 4
                    ? base.copyWith(fontWeight: FontWeight.w700, color: p.acc)
                    : base,
              ),
            ),
        ],
      ),
    );

    return Gap(16, [
      Container(
        padding: const EdgeInsets.all(20),
        decoration: BoxDecoration(
          color: Pal.brand,
          borderRadius: BorderRadius.circular(18),
          border: Border.all(color: p.brandline),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              s.t('totalSub'),
              style: Fonts.body(size: 12, weight: FontWeight.w500, color: Pal.heromut),
            ),
            Row(
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                CountUp(
                  tot(sub),
                  format: mult,
                  style: Fonts.body(size: 40, weight: FontWeight.w700, spacing: -0.8, height: 1.15, color: Pal.onhero),
                ),
                const SizedBox(width: 8),
                Text(s.t('times'), style: Fonts.body(color: Pal.heromut)),
              ],
            ),
            const SizedBox(height: 8),
            Row(
              children: [
                const Ico('clock', size: 16, color: Pal.lav),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(s.t('updated'), style: Fonts.body(size: 12, color: Pal.heromut)),
                ),
              ],
            ),
          ],
        ),
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(16, [
          Text(s.t('byCat'), style: Fonts.head(size: 15, color: p.tx)),
          for (final (i, (k, desc)) in [('QIB', s.t('qib')), ('NII', s.t('nii')), ('Retail', s.t('retail'))].indexed)
            Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.baseline,
                  textBaseline: TextBaseline.alphabetic,
                  children: [
                    Expanded(
                      child: Text.rich(
                        TextSpan(
                          children: [
                            TextSpan(
                              text: k,
                              style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                            ),
                            TextSpan(
                              text: ' · $desc',
                              style: Fonts.body(size: 12, color: p.mut),
                            ),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Text(
                      mult(sub[i]),
                      style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Bar(math.max(3, sub[i] / mx3 * 100) / 100, height: 10),
              ],
            ),
        ]),
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(s.t('dayWise'), style: Fonts.head(size: 15, color: p.tx)),
            ),
            row(
              [s.t('day'), 'QIB', 'NII', 'Retail', s.t('total')],
              Fonts.body(size: 12, weight: FontWeight.w700, color: p.mut),
              header: true,
            ),
            for (final (i, m) in fr.indexed)
              row([
                '${s.t('day')} ${i + 1}',
                ...sub.map((n) => mult(n * m)),
                mult(tot(sub.map((n) => n * m).toList())),
              ], Fonts.body(size: 13, weight: FontWeight.w500, color: p.tx)),
          ],
        ),
      ),
      Container(
        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
        decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(14)),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 1),
              child: Ico('info', size: 16, color: p.mut),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    s.t('srcEx'),
                    style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.tx),
                  ),
                  caption(x.status == 'open' ? s.t('notLive') : s.t('finalFig'), p),
                ],
              ),
            ),
          ],
        ),
      ),
    ]);
  }
}
