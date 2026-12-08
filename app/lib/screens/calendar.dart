import 'package:material_ui/material_ui.dart';

import '../data/sample_data.dart';
import '../format.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

class CalendarScreen extends StatelessWidget {
  const CalendarScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, li = s.li;
    final labels = {'o': s.t('eOpen'), 'c': s.t('eClose'), 'a': s.t('eAllot'), 'l': s.t('eList')};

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

    final isMonth = s.calView == 'month';
    final base = DateTime(2026, 12 + s.mOff, 1);
    final cy = base.year, cm = base.month;
    final lead = base.weekday - 1, dim = DateTime(cy, cm + 1, 0).day;

    Widget cell(int n) {
      final iso = '$cy-${pad2(cm)}-${pad2(n)}', sel = iso == s.day;
      final kinds = kEvents.where((e) => e.date == iso).map((e) => e.k).toSet();
      return Btn(
        onTap: () => s.set(() => s.day = iso),
        selected: sel,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 200),
          height: 48,
          decoration: BoxDecoration(
            color: sel ? p.cta : Colors.transparent,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: !sel && iso == today ? p.acc : Colors.transparent),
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

    Widget navBtn(String icon, String label, int delta) => Btn(
      onTap: () => s.set(() => s.mOff += delta),
      label: label,
      child: SizedBox(
        width: 44,
        height: 44,
        child: Center(child: Ico(icon, color: p.tx)),
      ),
    );

    final cells = <Widget>[for (var i = 0; i < lead; i++) const SizedBox(height: 48), for (var n = 1; n <= dim; n++) cell(n)];
    final month = Box(
      padding: const EdgeInsets.all(12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              navBtn('back', 'Previous month', -1),
              Text('${kMonFull[li][cm - 1]} $cy', style: Fonts.head(size: 16, color: p.tx)),
              navBtn('right', 'Next month', 1),
            ],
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
            child: Wrap(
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
            ),
          ),
        ],
      ),
    );

    Widget evRow(CalEvent e) => Btn(
      onTap: () => s.openIpo(e.ipo.id),
      child: Container(
        constraints: const BoxConstraints(minHeight: 60),
        padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 16),
        decoration: BoxDecoration(
          border: Border(top: BorderSide(color: p.line)),
        ),
        child: Row(
          children: [
            dot(e.k, 10),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    e.ipo.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                  ),
                  caption('${labels[e.k]} · ${e.ipo.isMainboard ? s.t('mainboard') : 'SME'}', p),
                ],
              ),
            ),
            const SizedBox(width: 12),
            Ico('right', size: 16, color: p.mut),
          ],
        ),
      ),
    );

    // Month view: events on the picked day. List view: every event from today, grouped by date.
    final groups = <(String, List<CalEvent>)>[];
    if (isMonth) {
      final ev = kEvents.where((e) => e.date == s.day).toList();
      if (ev.isNotEmpty) groups.add(('', ev));
    } else {
      for (final e in kEvents.where((e) => e.date.compareTo(today) >= 0)) {
        if (groups.isEmpty || groups.last.$2.first.date != e.date) groups.add((e.date, []));
        groups.last.$2.add(e);
      }
    }
    final sp = s.day.split('-').map(int.parse).toList();

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.t('calTitle')),
        SegTabs(items: [('month', s.t('month')), ('list', s.t('list'))], cur: s.calView, onPick: (k) => s.set(() => s.calView = k)),
        if (isMonth)
          FadeIn(
            child: Gap(16, [month, Text('${sp[2]} ${kMonFull[li][sp[1] - 1]} ${sp[0]}', style: Fonts.head(size: 15, color: p.tx))]),
          )
        else
          Text(s.t('upcomingEv'), style: Fonts.head(size: 15, color: p.tx)),
        for (final (date, ev) in groups)
          Box(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (!isMonth)
                  Container(
                    color: p.surf2,
                    padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 16),
                    child: Text(
                      '${fd(date, li)}${date == today ? ' · ${li == 1 ? 'आज' : 'Today'}' : ''}',
                      style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.acc),
                    ),
                  ),
                ...ev.map(evRow),
              ],
            ),
          ),
        if (isMonth && groups.isEmpty)
          DashedBox(
            padding: const EdgeInsets.symmetric(vertical: 28, horizontal: 24),
            child: Text(
              s.t('noEvents'),
              textAlign: TextAlign.center,
              style: Fonts.body(size: 13, color: p.mut),
            ),
          ),
      ]),
    );
  }
}
