import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../api/models.dart';
import '../data/models.dart';
import '../data/sample_data.dart';
import '../features.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../motion.dart';
import '../widgets.dart';

/// IPO detail: overview (asli data), analysis (Coming soon), demand (subscription).
class DetailScreen extends StatelessWidget {
  const DetailScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, d = s.detailOf(s.ipoId), x = s.cur;
    final back = BackHeader(title: s.l.details, onBack: () => s.go(s.back));
    if (x == null) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        child: Gap(16, [
          back,
          if (d.error != null) ErrorBox(d.error!, onRetry: () => s.loadIpo(s.ipoId, force: true)) else const LoadingCards(n: 3, height: 96),
        ]),
      );
    }
    final v = SummaryView(x, s);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        back,
        Row(
          children: [
            Ini(v.ini, size: 56, radius: 16, fontSize: 18),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    x.companyName,
                    style: Fonts.head(size: 20, weight: FontWeight.w700, spacing: -0.2, height: 1.25, color: p.tx),
                  ),
                  const SizedBox(height: 6),
                  SummaryBadges(v),
                ],
              ),
            ),
          ],
        ),
        if (d.error != null && d.data == null) ErrorBox(d.error!, onRetry: () => s.loadIpo(s.ipoId, force: true), compact: true),
        SegTabs(
          items: [
            for (final k in ['overview', 'analysis', 'demand']) (k, s.l.detailTab(k)),
          ],
          cur: s.dtab,
          onPick: (k) => s.set(() => s.dtab = k),
        ),
        FadeIn(
          key: ValueKey('${x.id}-${s.dtab}'),
          child: switch (s.dtab) {
            'analysis' => const _AnalysisTab(),
            'demand' => _DemandTab(x),
            _ => _Overview(x, d.data, v),
          },
        ),
      ]),
    );
  }
}

class _Overview extends StatelessWidget {
  const _Overview(this.x, this.d, this.v);
  final IpoSummary x;

  /// Poora detail; aane tak sirf list wala summary.
  final IpoDetail? d;
  final SummaryView v;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, li = s.li;
    Widget stat(String l, String val, String sub) => Box(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          caption(l, p),
          const SizedBox(height: 2),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(
              val,
              style: Fonts.body(size: 18, weight: FontWeight.w700, color: p.tx),
            ),
          ),
          caption(sub, p),
        ],
      ),
    );
    String shares(int? n) => n == null ? '—' : '${localeIn(n)} ${s.l.shares}';

    /// Timeline ki line; [est] = asli tareekh nahi, anumaan.
    Widget step(String l, String? iso, {bool est = false}) {
      final done = iso != null && iso.compareTo(s.today) <= 0;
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
            if (est && iso != null) ...[const EstTag(), const SizedBox(width: 8)],
            Text(
              iso == null ? '—' : fd(iso, li),
              style: Fonts.body(weight: FontWeight.w700, color: done ? p.tx : p.mut),
            ),
          ],
        ),
      );
    }

    final dd = d;
    final allot = dd?.allotmentDate, list = dd?.listingDate;
    final fo = dd?.freshOfs;
    final lead = dd?.leadManagers?.trim() ?? '';

    final rows = <(String, String)>[
      (s.l.registrar, x.registrarName ?? '—'),
      if (lead.isNotEmpty) (s.l.leadMgr, lead),
      if (x.symbol != null) (s.l.symbol, x.symbol!),
      if (dd?.isin != null) ('ISIN', dd!.isin!),
      if (dd?.pricingMethod != null) (s.l.pricing, dd!.pricingMethod!),
      if (dd?.issuePrice != null) (s.l.issuePrice, rupees(dd!.issuePrice)),
    ];

    return Gap(16, [
      Grid(
        cols: 2,
        equalHeight: true,
        children: [
          stat(s.l.priceBand, v.band, s.l.perShare),
          stat(s.l.lotSize, shares(x.lotSize), s.l.perLotS),
          stat(s.l.minBidQty, shares(x.minBid), s.l.minBidSub),
          stat(s.l.minInvest, v.minL, s.l.atUpper),
          stat(s.l.issueSize, x.issueSizeShares == null ? '—' : '${shortNum(x.issueSizeShares!)} ${s.l.shares}', s.l.totalIssue),
          stat(s.l.faceValue, rupees(dd?.faceValue), s.l.perShare),
        ],
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(4, [
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(s.l.timeline, style: Fonts.head(size: 15, color: p.tx)),
          ),
          step(s.l.tOpen, x.openDate),
          step(s.l.tClose, x.closeDate),
          step(s.l.tAllot, allot ?? x.expectedAllotmentDate, est: allot == null),
          step(s.l.tList, list ?? x.expectedListingDate, est: list == null),
          Padding(padding: const EdgeInsets.only(top: 4), child: caption(s.l.estNote, p)),
        ]),
      ),
      if (fo != null)
        Box(
          padding: const EdgeInsets.all(16),
          child: Gap(12, [
            Text(s.l.fvo, style: Fonts.head(size: 15, color: p.tx)),
            Bar(fo.freshFrac, height: 12, track: p.bar),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: _Legend(color: p.acc, label: s.l.fresh, value: '${_fo(fo.fresh, fo.shares, s)} · ${pctS(fo.freshFrac * 100)}'),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: _Legend(
                    color: p.bar,
                    label: s.l.ofs,
                    value: '${_fo(fo.ofs, fo.shares, s)} · ${pctS(100 - fo.freshFrac * 100)}',
                    end: true,
                  ),
                ),
              ],
            ),
          ]),
        )
      else if (dd != null)
        ComingSoonCard(title: s.l.fvo, line: s.l.fvoSoonB, icon: 'info'),
      if (x.status == 'listed' && !isOn(Feature.listingGain))
        ComingSoonCard(title: s.l.listGainSoonT, line: s.l.listGainSoonB, icon: 'trend'),
      Box(
        padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 16),
        child: Column(
          children: [
            for (final (l, val) in rows)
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
      caption(dd?.updatedAt == null ? s.l.srcNse : '${s.l.srcNse} · ${s.l.updatedAt(fdTime(dd!.updatedAt!))}', p, align: TextAlign.center),
    ]);
  }

  static String _fo(double v, bool shares, AppState s) => shares ? '${shortNum(v)} ${s.l.shares}' : rupeesShort(v);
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
            Flexible(child: caption(label, p)),
          ],
        ),
        Text(
          value,
          textAlign: end ? TextAlign.right : TextAlign.left,
          style: Fonts.head(size: 14, color: p.tx),
        ),
      ],
    );
  }
}

/// RHP, financials aur checklist score abhi backend me nahi: Coming soon.
/// MOCK me neeche prototype ka sample analysis ("Sample data" ke saath).
class _AnalysisTab extends StatelessWidget {
  const _AnalysisTab();

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final sample = s.cfg.mock ? kIpos.where((i) => i.id == s.ipoId).firstOrNull : null;
    return Gap(12, [
      if (!isOn(Feature.checklistScore)) ComingSoonCard(title: s.l.scoreSoonT, line: s.l.scoreSoonB, icon: 'check'),
      if (!isOn(Feature.rhpSummary)) ComingSoonCard(title: s.l.rhpSoonT, line: s.l.rhpSoonB, icon: 'info'),
      if (!isOn(Feature.financials)) ComingSoonCard(title: s.l.finSoonT, line: s.l.finSoonB, icon: 'trend'),
      if (sample != null) ...[const SizedBox(height: 8), caption(s.l.sampleOnly, p), _Analysis(sample)],
    ]);
  }
}

/// Demand: /subscription. Khaali = "Subscription data coming soon"; data aaye to category bars.
/// API sirf bid quantity aur bid count deti hai (reserved shares nahi), isliye "x guna" nahi dikhate.
class _DemandTab extends StatelessWidget {
  const _DemandTab(this.x);
  final IpoSummary x;

  static String _cat(String c, AppState s) => switch (c) {
    'QIB' => 'QIB · ${s.l.qib}',
    'NII' || 'NIB' => 'NII · ${s.l.nii}',
    'RETAIL' || 'IND' || 'INDIV' => 'Retail · ${s.l.retail}',
    'EMP' => s.l.catEmp,
    'SHA' => s.l.catSha,
    _ => c,
  };

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, sub = s.subOf(x.id);
    if (sub.data == null && sub.loading) return const LoadingCards(n: 3, height: 64);
    if (sub.data == null && sub.error != null) return ErrorBox(sub.error!, onRetry: () => s.loadSub(x.id, force: true));
    final data = sub.data;
    if (data == null || data.isEmpty) return ComingSoonCard(title: s.l.subSoonT, line: s.l.subSoonB, icon: 'trend');

    final totals = data.totals;
    final all = totals.fold<int>(0, (a, t) => a + t.quantity);
    final mx = totals.map((t) => t.quantity).fold(1, math.max);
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
              s.l.sharesBid,
              style: Fonts.body(size: 12, weight: FontWeight.w500, color: Pal.heromut),
            ),
            Text(
              shortNum(all),
              style: Fonts.body(size: 36, weight: FontWeight.w700, spacing: -0.8, height: 1.2, color: Pal.onhero),
            ),
            if (data.capturedAt != null) ...[
              const SizedBox(height: 8),
              Row(
                children: [
                  const Ico('clock', size: 16, color: Pal.lav),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(s.l.updatedAt(fdTime(data.capturedAt!)), style: Fonts.body(size: 12, color: Pal.heromut)),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(16, [
          Text(s.l.byCat, style: Fonts.head(size: 15, color: p.tx)),
          for (final t in totals)
            Semantics(
              label: '${_cat(t.category, s)}: ${shortNum(t.quantity)} ${s.l.shares}',
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    children: [
                      Expanded(
                        child: Text(
                          _cat(t.category, s),
                          style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                        ),
                      ),
                      const SizedBox(width: 12),
                      Text(
                        shortNum(t.quantity),
                        style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Bar(math.max(0.03, t.quantity / mx), height: 10),
                  if (t.bidCount != null) ...[const SizedBox(height: 4), caption(s.l.bidsCount(localeIn(t.bidCount!)), p)],
                ],
              ),
            ),
        ]),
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
                    s.l.srcNseBids,
                    style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.tx),
                  ),
                  caption(x.status == 'open' ? s.l.notLive : s.l.finalFig, p),
                ],
              ),
            ),
          ],
        ),
      ),
    ]);
  }
}

// ---- Prototype ka sample analysis (sirf MOCK=true me dikhta hai) ----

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
                caption(s.l.notAdvice, p),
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
            overline(s.l.whatDoes, p),
            const SizedBox(height: 6),
            Text(s.L(x.about), style: Fonts.body(size: 15, height: 1.55, color: p.tx)),
          ],
        ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            overline(s.l.useFunds, p),
            Padding(padding: const EdgeInsets.only(top: 2, bottom: 10), child: caption(s.l.useNote, p)),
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
            overline(s.l.risks, p),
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
              label: '${s.l.fresh} ${pctS(fp)}, ${s.l.ofs} ${pctS(100 - fp)}',
              child: Ring(
                frac: fp / 100,
                size: 112,
                hole: 72,
                holeColor: p.surf,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    caption(s.l.issueSize, p),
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
                legendCol(p.acc, s.l.toCo, cr(x.fresh), '${s.l.fresh} · ${pctS(fp)}'),
                legendCol(p.bar, s.l.toSh, cr(x.size - x.fresh), '${s.l.ofs} · ${pctS(100 - fp)}'),
              ]),
            ),
          ],
        ),
        Container(
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
          decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(12)),
          child: Gap(8, [
            Text(s.l.fvoExp1, style: Fonts.body(size: 13, color: p.tx)),
            Text(s.l.fvoExp2, style: Fonts.body(size: 13, color: p.tx)),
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
                caption(s.l.crore, p),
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
        chart(s.l.revenue, x.revenue),
        chart(s.l.pat, x.pat),
        Grid(
          cols: 3,
          equalHeight: true,
          gap: 8,
          children: [
            finCard(s.l.debt, cr(x.debt)),
            finCard(s.l.de, x.de == null ? '—' : '${jsNum(x.de!)}x'),
            finCard(s.l.margin, pctS(x.pat[2] / x.revenue[2] * 100)),
          ],
        ),
        caption(s.l.finNote, p),
      ]),
    );

    final meta = {
      'pass': (s.l.passed, 'check', p.posbg, p.pos),
      'fail': (s.l.failed, 'x', p.negbg, p.neg),
      'na': (s.l.na, 'minus', p.surf2, p.mut),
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
            child: caption(s.l.notAdvice, p),
          ),
        ],
      ),
    );

    return Gap(12, [
      score,
      _Acc(k: 'rhp', title: s.l.rhp, sub: s.l.rhpSub, child: rhp),
      _Acc(k: 'ofs', title: s.l.fvo, sub: s.l.fvoSub, child: ofs),
      _Acc(k: 'fin', title: s.l.fin, sub: s.l.finSub, child: fin),
      _Acc(k: 'chk', title: s.l.chk, sub: scoreLabel(passed, s), child: chk),
      caption(s.l.srcRhp, p, align: TextAlign.center),
    ]);
  }
}
