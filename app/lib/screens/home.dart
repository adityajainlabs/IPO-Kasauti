import 'package:material_ui/material_ui.dart';

import '../api/models.dart';
import '../data/sample_data.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../logic.dart';
import '../motion.dart';
import '../state.dart';
import '../state_data.dart';
import '../theme.dart';
import '../widgets.dart';

/// Home: khula/aane wala IPO (countdown), is hafte ke events, open/upcoming/listed, khoj.
class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, li = s.li;
    bool segOk(IpoSummary x) => s.seg == 'all' || (s.seg == 'main') != x.isSme;
    List<IpoSummary> of(Loadable<IpoPage> l, {bool filter = true}) => [...?l.data?.items.where((x) => !filter || segOk(x))];

    final open = of(s.openIpos), upcoming = of(s.upcomingIpos), listed = of(s.listedIpos);
    final firstLoad = !s.openIpos.hasData && (s.openIpos.loading || s.upcomingIpos.loading);
    final loadErr = s.openIpos.hasData ? null : s.openIpos.error ?? s.upcomingIpos.error;
    final hfOn = s.hf || s.seg != 'all';

    Widget squareBtn(String icon, String label, VoidCallback onTap, {Widget? badge, bool active = false, double size = 44}) => Btn(
      onTap: onTap,
      label: label,
      child: Container(
        width: size,
        height: size,
        decoration: BoxDecoration(
          color: active ? p.tint : p.surf,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: active ? Colors.transparent : p.line),
        ),
        child: Stack(
          alignment: Alignment.center,
          clipBehavior: Clip.none,
          children: [
            Ico(icon, color: active ? p.acc : p.tx),
            ?badge,
          ],
        ),
      ),
    );

    final header = Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                s.l.namaste,
                style: Fonts.head(size: 22, weight: FontWeight.w700, spacing: -0.22, height: 1.25, color: p.tx),
              ),
              Text('${greeting(s)} · ${fd(s.today, li)}', style: Fonts.body(size: 13, color: p.mut)),
            ],
          ),
        ),
        squareBtn('bell', s.l.reminders, s.openNotifs),
        const SizedBox(width: 8),
        squareBtn('profile', s.l.profile, () => s.go('profile')),
      ],
    );

    final search = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Gap(12, [
          Row(
            children: [
              Expanded(
                child: SearchField(controller: s.hq, hint: s.l.searchIpos),
              ),
              const SizedBox(width: 8),
              squareBtn(
                'filter',
                s.l.filter,
                () => s.set(() => s.hf = !s.hf),
                size: 48,
                active: hfOn,
                badge: s.seg != 'all'
                    ? Positioned(
                        top: 8,
                        right: 8,
                        child: Container(
                          width: 8,
                          height: 8,
                          decoration: BoxDecoration(color: p.acc, shape: BoxShape.circle),
                        ),
                      )
                    : null,
              ),
            ],
          ),
          if (s.hf) FadeIn(child: Wrap(spacing: 8, runSpacing: 8, children: segChips(s))),
        ]),
        // Sirf khoj ka hissa typing sunta hai.
        ListenableBuilder(
          listenable: s.hq,
          builder: (context, _) {
            final typed = s.hq.text.trim();
            if (typed.isEmpty) return const SizedBox.shrink();
            final r = s.searchRes, items = r.data?.items ?? const <IpoSummary>[];
            return Padding(
              padding: const EdgeInsets.only(top: 12),
              child: FadeIn(
                child: Box(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Container(
                        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
                        decoration: BoxDecoration(
                          border: Border(bottom: BorderSide(color: p.line)),
                        ),
                        child: Text(s.l.results, style: Fonts.head(color: p.tx)),
                      ),
                      if (typed.length < 2)
                        _note(s.l.searchMin, p)
                      else if (r.loading && items.isEmpty)
                        const Padding(padding: EdgeInsets.all(12), child: LoadingCards(n: 1)),
                      if (typed.length >= 2 && r.error != null) Padding(padding: const EdgeInsets.all(12), child: ErrorBox(r.error!)),
                      ...items.map(IpoSummaryRow.new),
                      if (typed.length >= 2 && !r.loading && r.error == null && r.data != null && items.isEmpty) _note(s.l.emptyT, p),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
      ],
    );

    // Hero: khula IPO (band hone ka countdown), warna sabse pehle khulne wala.
    final heroX = open.isNotEmpty ? open.first : (upcoming.isNotEmpty ? upcoming.first : null);
    Widget? hero;
    if (heroX != null) {
      final up = heroX.status == 'upcoming', v = SummaryView(heroX, s);
      final target = up
          ? (heroX.openDate == null ? null : biddingOpens(heroX.openDate!))
          : (heroX.closeDate == null ? null : biddingCloses(heroX.closeDate!));
      Widget timeBox(int n, String unit) => Container(
        constraints: const BoxConstraints(minWidth: 44),
        padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
        decoration: BoxDecoration(color: Pal.nav, borderRadius: BorderRadius.circular(10)),
        child: Column(
          children: [
            Text(
              pad2(n),
              style: Fonts.body(size: 18, weight: FontWeight.w700, height: 1.2, color: Pal.onhero),
            ),
            Text(s.l.timeUnit(unit), style: Fonts.body(size: 11, height: 1.2, color: Pal.heromut)),
          ],
        ),
      );
      hero = Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          gradient: Pal.hero,
          borderRadius: BorderRadius.circular(18),
          border: Border.all(color: Pal.heroline),
          boxShadow: p.shadows,
        ),
        child: Gap(12, [
          Row(
            children: [
              Expanded(
                child: Text(
                  up ? s.l.opensIn : s.l.closesIn,
                  style: Fonts.body(size: 12, weight: FontWeight.w500, color: Pal.heromut),
                ),
              ),
              Bdg(up ? v.stL : s.l.live, bg: Pal.heroline, fg: Pal.lav),
            ],
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                heroX.companyName,
                style: Fonts.head(size: 18, weight: FontWeight.w700, spacing: -0.18, height: 1.25, color: Pal.onhero),
              ),
              Text('${v.segL} · ${v.band}', style: Fonts.body(size: 12, color: Pal.heromut)),
            ],
          ),
          Row(
            children: [
              if (target != null)
                Countdown(
                  target: target,
                  ended: s.l.biddingEnded,
                  style: Fonts.body(size: 16, weight: FontWeight.w700, color: Pal.onhero),
                  builder: (d) => Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (d.inDays > 0) ...[timeBox(d.inDays, 'days'), const SizedBox(width: 6)],
                      timeBox(d.inHours % 24, 'hrs'),
                      const SizedBox(width: 6),
                      timeBox(d.inMinutes % 60, 'mins'),
                      const SizedBox(width: 6),
                      timeBox(d.inSeconds % 60, 'secs'),
                    ],
                  ),
                ),
              const Spacer(),
              Btn(
                onTap: () => s.openIpo(heroX.id),
                label: s.l.details,
                child: Container(
                  width: 48,
                  height: 48,
                  decoration: BoxDecoration(color: Pal.lav, borderRadius: BorderRadius.circular(14)),
                  child: const Center(child: Ico('right', color: Pal.brand)),
                ),
              ),
            ],
          ),
        ]),
      );
    }

    Widget tile(String l, Widget v, Widget foot) => Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: p.surf,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: p.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l, style: Fonts.body(size: 12, color: p.mut)),
          const SizedBox(height: 2),
          v,
          const SizedBox(height: 4),
          foot,
        ],
      ),
    );
    final bigNum = Fonts.head(size: 22, weight: FontWeight.w700, height: 1.2, color: p.tx);
    TextStyle footStyle() => Fonts.body(size: 11, height: 1.3, color: p.mut);
    final tiles = heroX == null
        ? null
        : Grid(
            cols: 2,
            equalHeight: true,
            children: [
              Btn(
                onTap: () => s.openIpo(heroX.id, 'analysis'),
                child: tile(s.l.kScore, Bdg(s.l.comingSoon, bg: p.tint, fg: p.acc), Text(s.l.scoreSoonB, maxLines: 3, style: footStyle())),
              ),
              Btn(
                onTap: () => s.openIpo(heroX.id),
                child: tile(
                  s.l.minInvShort,
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    alignment: Alignment.centerLeft,
                    child: Text(rupees(heroX.minInvestment), style: bigNum),
                  ),
                  Text(
                    '${heroX.minBid == null ? '' : '${localeIn(heroX.minBid!)} ${s.l.shares} · '}${s.l.atUpper}',
                    maxLines: 2,
                    style: footStyle(),
                  ),
                ),
              ),
            ],
          );

    // Is hafte: /calendar se aaj + 6 din.
    final (wFrom, wTo) = s.weekRange;
    final week = s.calOf(wFrom, wTo);
    const kindOf = {'open': 'o', 'close': 'c', 'expected_allotment': 'a', 'expected_listing': 'l'};
    final counts = <String, int>{};
    for (final d in week.data?.days ?? const <CalendarDay>[]) {
      for (final e in d.events) {
        final k = kindOf[e.event];
        if (k != null) counts[k] = (counts[k] ?? 0) + 1;
      }
    }
    final weekL = counts.isEmpty
        ? (week.hasData ? s.l.wkNone : '')
        : [
            for (final k in ['o', 'c', 'a', 'l'])
              if (counts[k] != null) '${counts[k]} ${s.l.weekKind(k)}',
          ].join(' · ');
    final day0 = DateTime.parse(wFrom);
    final days = [for (var d = 0; d < 7; d++) day0.add(Duration(days: d))];
    final perDay = [for (final d in days) week.data?.on(fdIso(d)).length ?? 0];
    final most = perDay.fold(1, (a, b) => a > b ? a : b);
    final thisWeek = Btn(
      onTap: () => s.set(() {
        s.calView = 'week';
        s.go('calendar');
      }),
      label: s.l.thisWeek,
      child: Box(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    s.l.thisWeek,
                    style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                  ),
                ),
                Ico('right', size: 16, color: p.mut),
              ],
            ),
            if (week.error != null && !week.hasData) caption(s.l.errTryLater, p) else caption(weekL, p),
            const SizedBox(height: 12),
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                for (final (i, d) in days.indexed)
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 4),
                      child: Column(
                        children: [
                          Container(
                            height: 6 + 38 * perDay[i] / most,
                            decoration: BoxDecoration(color: i == 0 ? Pal.lav : p.bar, borderRadius: BorderRadius.circular(4)),
                          ),
                          const SizedBox(height: 4),
                          Text(kWd[li][d.weekday - 1], style: Fonts.body(size: 11, height: 1.2, color: i == 0 ? p.acc : p.mut)),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );

    Widget openCard(IpoSummary x) {
      final o = SummaryView(x, s);
      return Btn(
        onTap: () => s.openIpo(x.id),
        child: Container(
          width: 252,
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: p.surf,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: p.line),
          ),
          child: Gap(12, [
            Row(
              children: [
                Ini(o.ini),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        x.companyName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                      ),
                      const SizedBox(height: 6),
                      SummaryBadges(o),
                    ],
                  ),
                ),
              ],
            ),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Flexible(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      caption(s.l.priceBand, p),
                      Text(
                        o.band,
                        style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    caption(s.l.minInv, p),
                    Text(
                      o.minL,
                      style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
                    ),
                  ],
                ),
              ],
            ),
            Row(
              children: [
                Ico('clock', size: 16, color: p.mut),
                const SizedBox(width: 6),
                Text(
                  o.when,
                  style: Fonts.body(size: 13, weight: FontWeight.w500, color: p.mut),
                ),
              ],
            ),
          ]),
        ),
      );
    }

    final openSection = Gap(12, [
      SectionHead(s.l.openIpos, onAll: () => s.toList('open')),
      if (open.isEmpty)
        DashedBox(
          padding: const EdgeInsets.symmetric(vertical: 20, horizontal: 16),
          child: Column(
            children: [
              Text(
                s.l.noOpenT,
                textAlign: TextAlign.center,
                style: Fonts.head(size: 14, color: p.tx),
              ),
              const SizedBox(height: 4),
              Text(
                s.l.noOpenB,
                textAlign: TextAlign.center,
                style: Fonts.body(size: 13, color: p.mut),
              ),
            ],
          ),
        )
      else
        Bleed(
          child: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final (i, x) in open.indexed) ...[if (i > 0) const SizedBox(width: 12), openCard(x)],
              ],
            ),
          ),
        ),
    ]);

    Widget section(String title, String tab, List<IpoSummary> rows) => Gap(12, [
      SectionHead(title, onAll: () => s.toList(tab)),
      Box(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [if (rows.isEmpty) _note(s.l.noneSeg, p), ...rows.take(5).map(IpoSummaryRow.new)],
        ),
      ),
    ]);

    String countL(Loadable<IpoPage> l) => '${l.data?.items.length ?? 0}${l.data?.nextCursor != null ? '+' : ''}';
    Widget snapCard(String v, String l) => Container(
      padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
      decoration: BoxDecoration(
        color: p.surf,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: p.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l,
            style: Fonts.body(size: 13, weight: FontWeight.w500, height: 1.35, color: p.mut),
          ),
          const SizedBox(height: 4),
          Text(
            v,
            style: Fonts.body(size: 24, weight: FontWeight.w700, height: 1.2, spacing: -0.24, color: p.tx),
          ),
        ],
      ),
    );
    final snapshot = Gap(12, [
      Text(s.l.snapshot, style: Fonts.head(size: 16, color: p.tx)),
      Grid(
        cols: 2,
        equalHeight: true,
        children: [snapCard(countL(s.openIpos), s.l.openNow), snapCard(countL(s.upcomingIpos), s.l.upcoming)],
      ),
    ]);

    Widget quick(String icon, String title, String sub, String to) => Btn(
      onTap: () => s.go(to),
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: p.surf,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: p.line),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            IconTile(icon),
            const SizedBox(height: 12),
            Text(
              title,
              style: Fonts.body(weight: FontWeight.w700, color: p.tx),
            ),
            Text(sub, style: Fonts.body(size: 12, color: p.mut)),
          ],
        ),
      ),
    );

    var i = 0;
    Widget slide(Widget w) => SlideIn(index: i++, child: w);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(24, [
        slide(header),
        search,
        if (firstLoad) const LoadingCards(n: 3, height: 120),
        if (loadErr != null) ErrorBox(loadErr, onRetry: () => s.loadHome(force: true)),
        if (!firstLoad && loadErr == null) ...[
          ?(hero == null ? null : slide(hero)),
          ?(tiles == null ? null : slide(tiles)),
          slide(thisWeek),
          slide(openSection),
          slide(section(s.l.upIpos, 'upcoming', upcoming)),
          slide(section(s.l.recent, 'listed', listed)),
          slide(snapshot),
        ],
        Grid(
          cols: 2,
          equalHeight: true,
          children: [quick('calendar', s.l.calTitle, s.l.calSub, 'calendar'), quick('allot', s.l.appsTitle, s.l.appsSub, 'allot')],
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: caption(s.l.disclaimer, p, align: TextAlign.center),
        ),
      ]),
    );
  }
}

Widget _note(String text, Pal p) => Padding(
  padding: const EdgeInsets.symmetric(vertical: 20, horizontal: 16),
  child: Text(
    text,
    textAlign: TextAlign.center,
    style: Fonts.body(size: 13, color: p.mut),
  ),
);

/// Rounded search box with a leading icon.
class SearchField extends StatelessWidget {
  const SearchField({super.key, required this.controller, required this.hint, this.weight = FontWeight.w400});
  final TextEditingController controller;
  final String hint;
  final FontWeight weight;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Container(
      height: 48,
      padding: const EdgeInsets.symmetric(horizontal: 16),
      decoration: BoxDecoration(
        color: p.surf,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: p.line),
      ),
      child: Row(
        children: [
          Ico('search', color: p.mut),
          const SizedBox(width: 12),
          Expanded(
            child: TextField(
              controller: controller,
              cursorColor: p.acc,
              style: Fonts.body(weight: weight, color: p.tx),
              decoration: InputDecoration.collapsed(
                hintText: hint,
                hintStyle: Fonts.body(weight: weight, color: p.mut),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String whole(double v) => '${v.round()}';

/// Good morning / afternoon / evening on the app's clock.
String greeting(AppState s) {
  final h = ist(appNow()).hour;
  return h < 12
      ? s.l.gMorning
      : h < 17
      ? s.l.gAfternoon
      : s.l.gEvening;
}

/// Sample data (prototype): aaj se 6 din ke events, kind (o, c, a, l) ke hisaab se.
Map<String, int> weekCounts() {
  final end = fdIso(DateTime.parse(today).add(const Duration(days: 6)));
  final counts = <String, int>{};
  for (final k in ['o', 'c', 'a', 'l']) {
    final n = kEvents.where((e) => e.k == k && e.date.compareTo(today) >= 0 && e.date.compareTo(end) <= 0).length;
    if (n > 0) counts[k] = n;
  }
  return counts;
}
