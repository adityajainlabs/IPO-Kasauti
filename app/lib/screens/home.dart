import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/sample_data.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../logic.dart';
import '../motion.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    bool segOk(Ipo x) => s.seg == 'all' || (s.seg == 'main') == x.isMainboard;
    List<IpoView> by(String st, {bool filter = true}) =>
        kIpos.where((x) => x.status == st && (!filter || segOk(x))).map((x) => IpoView(x, s)).toList();

    final fx = kIpos.first, f = IpoView(fx, s);
    final listed = kIpos.where((x) => x.status == 'listed').toList();
    final avg = listed.fold<num>(0, (a, x) => a + x.gain!) / listed.length;
    final openList = by('open');
    final unread = kNotifs.where((n) => !s.read.contains(n.id)).length;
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
                '${s.l.namasteName}${s.userName.split(' ').first}',
                style: Fonts.head(size: 22, weight: FontWeight.w700, spacing: -0.22, height: 1.25, color: p.tx),
              ),
              Text('${greeting(s)} · ${fd(today, s.li)}', style: Fonts.body(size: 13, color: p.mut)),
            ],
          ),
        ),
        squareBtn(
          'bell',
          s.l.notifs,
          s.openNotifs,
          badge: unread > 0
              ? Positioned(
                  top: 6,
                  right: 6,
                  child: Container(
                    constraints: const BoxConstraints(minWidth: 16),
                    height: 16,
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    alignment: Alignment.center,
                    decoration: BoxDecoration(color: Pal.lav, borderRadius: BorderRadius.circular(8)),
                    child: Text(
                      '$unread',
                      style: Fonts.body(size: 10, weight: FontWeight.w700, color: Pal.brand, height: 1),
                    ),
                  ),
                )
              : null,
        ),
        const SizedBox(width: 8),
        Btn(
          onTap: () => s.go('profile'),
          label: s.l.profile,
          child: Ini(initials(s.userName), size: 44, radius: 14, fontSize: 14, bg: Pal.lav, fg: Pal.brand),
        ),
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
        // Only the results box listens to typing, so a keystroke doesn't redraw the rest of the app.
        ListenableBuilder(
          listenable: s.hq,
          builder: (context, _) {
            final hql = s.hq.text.trim().toLowerCase();
            if (hql.isEmpty) return const SizedBox.shrink();
            final hres = kIpos.where((i) => i.name.toLowerCase().contains(hql)).map((x) => IpoView(x, s)).toList();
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
                      ...hres.map(IpoRow.new),
                      if (hres.isEmpty)
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 20, horizontal: 16),
                          child: Text(
                            s.l.emptyT,
                            textAlign: TextAlign.center,
                            style: Fonts.body(size: 13, color: p.mut),
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
      ],
    );

    final upcomingHero = fx.status == 'upcoming';
    final passed = passedCount(fx, s);
    Widget timeBox(int v, String unit) => Container(
      constraints: const BoxConstraints(minWidth: 44),
      padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
      decoration: BoxDecoration(color: Pal.nav, borderRadius: BorderRadius.circular(10)),
      child: Column(
        children: [
          Text(
            pad2(v),
            style: Fonts.body(size: 18, weight: FontWeight.w700, height: 1.2, color: Pal.onhero),
          ),
          Text(s.l.timeUnit(unit), style: Fonts.body(size: 11, height: 1.2, color: Pal.heromut)),
        ],
      ),
    );
    final hero = Container(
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
                upcomingHero ? s.l.opensIn : s.l.closesIn,
                style: Fonts.body(size: 12, weight: FontWeight.w500, color: Pal.heromut),
              ),
            ),
            Bdg(upcomingHero ? f.stL : s.l.live, bg: Pal.heroline, fg: Pal.lav),
          ],
        ),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              f.n,
              style: Fonts.head(size: 18, weight: FontWeight.w700, spacing: -0.18, height: 1.25, color: Pal.onhero),
            ),
            Text('${f.segL} · ${f.band}', style: Fonts.body(size: 12, color: Pal.heromut)),
          ],
        ),
        Row(
          children: [
            Countdown(
              target: upcomingHero ? biddingOpens(fx.openDate) : biddingCloses(fx.closeDate),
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
              onTap: () => s.openIpo(fx.id, 'analysis'),
              label: s.l.viewAnalysis,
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
    final bigNum = Fonts.head(size: 24, weight: FontWeight.w700, height: 1.2, color: p.tx);
    TextStyle footStyle() => Fonts.body(size: 11, height: 1.3, color: p.mut);
    final tiles = Grid(
      cols: 2,
      equalHeight: true,
      children: [
        Btn(
          onTap: () => s.openIpo(fx.id, 'analysis'),
          child: tile(
            s.l.kScore,
            Text.rich(
              TextSpan(
                text: '$passed',
                children: [
                  TextSpan(
                    text: '/${kChecks.length}',
                    style: Fonts.body(size: 14, color: p.mut),
                  ),
                ],
              ),
              style: bigNum,
            ),
            Text(scoreLabel(passed, s), maxLines: 2, overflow: TextOverflow.ellipsis, style: footStyle()),
          ),
        ),
        Btn(
          onTap: () => s.openIpo(fx.id, 'demand'),
          child: tile(
            s.l.subscription,
            fx.sub == null
                ? Text(f.subL, style: bigNum)
                : CountUp(
                    tot(fx.sub!),
                    format: mult,
                    style: bigNum.copyWith(color: p.pos),
                  ),
            Text('${s.l.minInv} ${inr(fx.hi * fx.lot)}', maxLines: 2, style: footStyle()),
          ),
        ),
      ],
    );

    Widget openCard(IpoView o) => Btn(
      onTap: () => s.openIpo(o.x.id),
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
                      o.n,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                    ),
                    const SizedBox(height: 6),
                    IpoBadges(o),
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
                  caption(s.l.subscription, p),
                  Text(
                    o.subL,
                    style: Fonts.body(size: 16, weight: FontWeight.w700, color: p.tx),
                  ),
                ],
              ),
            ],
          ),
          Bar(o.subFrac),
          Row(
            children: [
              Ico('clock', size: 16, color: p.mut),
              const SizedBox(width: 6),
              Text(
                o.closeL,
                style: Fonts.body(size: 13, weight: FontWeight.w500, color: p.mut),
              ),
            ],
          ),
        ]),
      ),
    );

    final openSection = Gap(12, [
      SectionHead(s.l.openIpos, onAll: () => s.toList('open')),
      Bleed(
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              for (final (i, o) in openList.indexed) ...[if (i > 0) const SizedBox(width: 12), openCard(o)],
            ],
          ),
        ),
      ),
    ]);

    Widget emptySeg() => Padding(
      padding: const EdgeInsets.symmetric(vertical: 20, horizontal: 16),
      child: Text(
        s.l.noneSeg,
        textAlign: TextAlign.center,
        style: Fonts.body(size: 13, color: p.mut),
      ),
    );

    Widget section(String title, String tab) {
      final rows = by(tab);
      return Gap(12, [
        SectionHead(title, onAll: () => s.toList(tab)),
        Box(
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [if (rows.isEmpty) emptySeg(), ...rows.map(IpoRow.new)]),
        ),
      ]);
    }

    Widget snapCard(num v, String Function(double) fmt, String l, Color c) => Container(
      padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
      decoration: BoxDecoration(
        color: p.surf,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: p.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisAlignment: MainAxisAlignment.end,
        children: [
          Text(
            l,
            style: Fonts.body(size: 13, weight: FontWeight.w500, height: 1.35, color: p.mut),
          ),
          const SizedBox(height: 4),
          CountUp(
            v,
            format: fmt,
            style: Fonts.body(size: 24, weight: FontWeight.w700, height: 1.2, spacing: -0.24, color: c),
          ),
        ],
      ),
    );

    final snapshot = Gap(12, [
      Text(s.l.snapshot, style: Fonts.head(size: 16, color: p.tx)),
      Grid(
        cols: 2,
        equalHeight: true,
        children: [
          snapCard(by('open', filter: false).length, whole, s.l.openNow, p.tx),
          snapCard(by('upcoming', filter: false).length, whole, s.l.upcoming, p.tx),
          snapCard(listed.length, whole, s.l.listed30, p.tx),
          snapCard(avg, gainL, s.l.avgGain, gainColor(avg, p)),
        ],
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

    final week = weekCounts();
    final weekL = week.isEmpty ? s.l.wkNone : week.entries.map((e) => '${e.value} ${s.l.weekKind(e.key)}').join(' · ');
    final day0 = DateTime.parse(today);
    final days = [for (var d = 0; d < 7; d++) day0.add(Duration(days: d))];
    final perDay = [for (final d in days) kEvents.where((e) => e.date == fdIso(d)).length];
    final most = perDay.fold(1, (a, b) => a > b ? a : b);
    final thisWeek = Btn(
      onTap: () => s.set(() {
        s.calView = 'list';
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
            caption(weekL, p),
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
                          Text(kWd[s.li][d.weekday - 1], style: Fonts.body(size: 11, height: 1.2, color: i == 0 ? p.acc : p.mut)),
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

    // Same visual order as the prototype's CSS `order` values; each block slides up a beat after the last.
    var i = 0;
    Widget slide(Widget w) => SlideIn(index: i++, child: w);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(24, [
        slide(header),
        search,
        slide(hero),
        slide(tiles),
        slide(thisWeek),
        slide(openSection),
        if (openList.isEmpty) DashedBox(padding: const EdgeInsets.symmetric(vertical: 20, horizontal: 16), child: emptySeg()),
        slide(section(s.l.upIpos, 'upcoming')),
        slide(section(s.l.recent, 'listed')),
        slide(snapshot),
        Grid(
          cols: 2,
          equalHeight: true,
          children: [quick('calendar', s.l.calTitle, s.l.calSub, 'calendar'), quick('allot', s.l.allotTitle, s.l.allotSub, 'allot')],
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: caption(s.l.disclaimer, p, align: TextAlign.center),
        ),
      ]),
    );
  }
}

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
  final h = demoNow().hour;
  return h < 12
      ? s.l.gMorning
      : h < 17
      ? s.l.gAfternoon
      : s.l.gEvening;
}

/// IPO events from today through the next 6 days, counted by kind (o, c, a, l), skipping kinds with none.
Map<String, int> weekCounts() {
  final end = fdIso(DateTime.parse(today).add(const Duration(days: 6)));
  final counts = <String, int>{};
  for (final k in ['o', 'c', 'a', 'l']) {
    final n = kEvents.where((e) => e.k == k && e.date.compareTo(today) >= 0 && e.date.compareTo(end) <= 0).length;
    if (n > 0) counts[k] = n;
  }
  return counts;
}
