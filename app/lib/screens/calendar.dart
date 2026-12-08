import 'package:material_ui/material_ui.dart';

import '../api/models.dart';
import '../data/sample_data.dart' show kWd, kMonFull;
import '../format.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// API event → chhota kind (o/c/a/l), dots aur labels ke liye.
const kEventKind = {'open': 'o', 'close': 'c', 'expected_allotment': 'a', 'expected_listing': 'l'};

/// Calendar: /api/v1/calendar se; mahina ya hafta. Event par tap = IPO detail.
class CalendarScreen extends StatelessWidget {
  const CalendarScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, li = s.li;
    final labels = {'o': s.l.eOpen, 'c': s.l.eClose, 'a': s.l.eAllot, 'l': s.l.eList};
    final (from, to) = s.calRange;
    final cal = s.calOf(from, to), data = cal.data;
    List<CalendarEvent> on(String iso) => data?.on(iso) ?? const [];

    Widget dot(String k, double size, {bool sel = false}) {
      final fill = switch (k) {
        'o' => sel ? p.oncta : p.acc,
        'a' => sel ? p.oncta.withValues(alpha: 0.5) : p.mut,
        'l' => sel ? p.selpos : p.pos,
        _ => null,
      };
      return Container(
        width: size,
        height: size,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: fill,
          border: k == 'c' ? Border.all(color: sel ? p.oncta : p.acc, width: 2) : null,
        ),
      );
    }

    Widget navBtn(String icon, String label, VoidCallback onTap) => Btn(
      onTap: onTap,
      label: label,
      child: SizedBox(
        width: 44,
        height: 44,
        child: Center(child: Ico(icon, color: p.tx)),
      ),
    );

    Widget navRow(String title, String prev, String next, VoidCallback onPrev, VoidCallback onNext) => Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        navBtn('back', prev, onPrev),
        Flexible(
          child: Text(
            title,
            textAlign: TextAlign.center,
            style: Fonts.head(size: 16, color: p.tx),
          ),
        ),
        navBtn('right', next, onNext),
      ],
    );

    final legend = Wrap(
      spacing: 16,
      runSpacing: 6,
      children: [
        for (final k in ['o', 'c', 'a', 'l'])
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              dot(k, 8),
              const SizedBox(width: 6),
              Text(
                labels[k]!,
                style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.mut),
              ),
            ],
          ),
      ],
    );

    Widget evRow(CalendarEvent e) {
      final k = kEventKind[e.event] ?? 'o';
      return Btn(
        onTap: () => s.openIpo(e.ipoId),
        child: Container(
          constraints: const BoxConstraints(minHeight: 60),
          padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 16),
          decoration: BoxDecoration(
            border: Border(top: BorderSide(color: p.line)),
          ),
          child: Row(
            children: [
              dot(k, 10),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      e.companyName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                    ),
                    caption('${labels[k] ?? e.event} · ${e.board == 'sme' ? 'SME' : s.l.mainboard}', p),
                  ],
                ),
              ),
              if (e.estimated) ...[const SizedBox(width: 8), const EstTag()],
              const SizedBox(width: 12),
              Ico('right', size: 16, color: p.mut),
            ],
          ),
        ),
      );
    }

    Widget dayBox(String iso, List<CalendarEvent> ev, {bool head = true}) => Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (head)
            Container(
              color: p.surf2,
              padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 16),
              child: Text(
                '${kWd[li][DateTime.parse(iso).weekday - 1]}, ${fd(iso, li)}${iso == s.today ? ' · ${s.l.todayL}' : ''}',
                style: Fonts.body(size: 12, weight: FontWeight.w700, color: iso == s.today ? p.acc : p.mut),
              ),
            ),
          if (ev.isEmpty) Padding(padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16), child: caption(s.l.noEvents, p)),
          ...ev.map(evRow),
        ],
      ),
    );

    final status = [
      if (cal.loading && data == null) const LoadingCards(n: 2, height: 64),
      if (cal.error != null) ErrorBox(cal.error!, onRetry: () => s.loadCal(from, to, force: true), compact: data != null),
    ];

    final Widget body;
    if (s.calView == 'week') {
      final a = DateTime.parse(from);
      final days = [for (var i = 0; i < 7; i++) fdIso(a.add(Duration(days: i)))];
      final busy = data == null ? days : days.where((d) => on(d).isNotEmpty || d == s.today).toList();
      body = Gap(16, [
        Box(
          padding: const EdgeInsets.all(12),
          child: Gap(8, [
            navRow(
              '${fd(from, li)} – ${fd(to, li)}',
              s.l.prevWeek,
              s.l.nextWeek,
              () => s.setCal(week: s.wOff - 1),
              () => s.setCal(week: s.wOff + 1),
            ),
            legend,
          ]),
        ),
        ...status,
        if (data != null) ...[for (final d in busy) dayBox(d, on(d)), if (busy.isEmpty) caption(s.l.wkNone, p, align: TextAlign.center)],
      ]);
    } else {
      final base = DateTime.parse(from);
      final cy = base.year, cm = base.month;
      final lead = base.weekday - 1, dim = DateTime(cy, cm + 1, 0).day;
      Widget cell(int n) {
        final iso = '$cy-${pad2(cm)}-${pad2(n)}', sel = iso == s.day;
        final kinds = {for (final e in on(iso)) kEventKind[e.event] ?? 'o'};
        return Btn(
          onTap: () => s.set(() => s.day = iso),
          selected: sel,
          label: '${fd(iso, li)}: ${on(iso).length}',
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 200),
            height: 48,
            decoration: BoxDecoration(
              color: sel ? p.cta : Colors.transparent,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: !sel && iso == s.today ? p.acc : Colors.transparent),
            ),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Text(
                  '$n',
                  style: Fonts.body(weight: FontWeight.w700, height: 1, color: sel ? p.oncta : p.tx),
                ),
                const SizedBox(height: 4),
                SizedBox(
                  height: 6,
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      for (final (i, k) in kinds.indexed) ...[if (i > 0) const SizedBox(width: 3), dot(k, 6, sel: sel)],
                    ],
                  ),
                ),
              ],
            ),
          ),
        );
      }

      final cells = <Widget>[for (var i = 0; i < lead; i++) const SizedBox(height: 48), for (var n = 1; n <= dim; n++) cell(n)];
      final inMonth = s.day.compareTo(from) >= 0 && s.day.compareTo(to) <= 0;
      body = Gap(16, [
        Box(
          padding: const EdgeInsets.all(12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              navRow(
                '${kMonFull[li][cm - 1]} $cy',
                s.l.prevMonth,
                s.l.nextMonth,
                () => s.setCal(month: s.mOff - 1),
                () => s.setCal(month: s.mOff + 1),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Row(
                  children: [
                    for (final w in kWd[li])
                      Expanded(
                        child: Text(
                          w,
                          textAlign: TextAlign.center,
                          style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.mut),
                        ),
                      ),
                  ],
                ),
              ),
              Grid(cols: 7, gap: 2, rowGap: 2, children: cells),
              Container(
                margin: const EdgeInsets.only(top: 8),
                padding: const EdgeInsets.fromLTRB(4, 12, 4, 4),
                decoration: BoxDecoration(
                  border: Border(top: BorderSide(color: p.line)),
                ),
                child: legend,
              ),
            ],
          ),
        ),
        ...status,
        if (data != null && inMonth) dayBox(s.day, on(s.day)),
      ]);
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.calTitle),
        SegTabs(
          items: [('month', s.l.monthL), ('week', s.l.weekL)],
          cur: s.calView,
          onPick: (k) => s.setCal(view: k),
        ),
        FadeIn(key: ValueKey('${s.calView}$from'), child: body),
        caption(s.l.estNote, p),
      ]),
    );
  }
}
