import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/sample_data.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../motion.dart';
import '../widgets.dart';
import 'home.dart';

class IposScreen extends StatelessWidget {
  const IposScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    const sorts = ['date', 'sub', 'size'];

    Widget stat(String l, String v, {Color? c, bool head = true}) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        caption(l, p),
        Text(
          v,
          style: head ? Fonts.head(size: 15, color: c ?? p.tx) : Fonts.body(weight: FontWeight.w700, color: c ?? p.tx),
        ),
      ],
    );

    Widget card(IpoView v) => Btn(
      onTap: () => s.openIpo(v.x.id),
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: p.surf,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: p.line),
        ),
        child: Gap(14, [
          Row(
            children: [
              Ini(v.ini, size: 44, fontSize: 14),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      v.n,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(size: 15, weight: FontWeight.w700, color: p.tx),
                    ),
                    const SizedBox(height: 4),
                    IpoBadges(v),
                  ],
                ),
              ),
              Ico('right', size: 16, color: p.mut),
            ],
          ),
          Grid(
            cols: 3,
            gap: 8,
            children: [
              stat(s.l.priceBand, v.band),
              stat(s.l.issueSize, v.sizeL),
              stat(v.k3L, v.k3V, c: v.k3C, head: false),
            ],
          ),
          Container(
            padding: const EdgeInsets.only(top: 12),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: p.line)),
            ),
            child: Row(
              children: [
                Ico('calendar', size: 16, color: p.mut),
                const SizedBox(width: 6),
                caption(v.dates, p),
              ],
            ),
          ),
        ]),
      ),
    );

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.ipos),
        SearchField(controller: s.q, hint: s.l.searchPh, weight: FontWeight.w500),
        SegTabs(
          items: [
            for (final k in ['upcoming', 'open', 'closed', 'listed']) (k, s.l.status(k)),
          ],
          cur: s.ltab,
          onPick: (k) => s.set(() => s.ltab = k),
        ),
        Row(
          children: [
            for (final c in segChips(s)) ...[c, const SizedBox(width: 8)],
            const Spacer(),
            Btn(
              onTap: () => s.set(() => s.sort = sorts[(sorts.indexOf(s.sort) + 1) % 3]),
              child: Container(
                height: 44,
                padding: const EdgeInsets.symmetric(horizontal: 12),
                decoration: BoxDecoration(
                  color: p.surf,
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(color: p.line),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Ico('sort', size: 16, color: p.tx),
                    const SizedBox(width: 6),
                    Text(s.l.sortBy(s.sort), style: Fonts.head(size: 13, color: p.tx)),
                  ],
                ),
              ),
            ),
          ],
        ),
        // Only the list listens to the search box, and it builds 10 cards first, more as you scroll.
        ListenableBuilder(
          listenable: s.q,
          builder: (context, _) {
            final ql = s.q.text.trim().toLowerCase();
            final dir = s.ltab == 'open' || s.ltab == 'upcoming' ? 1 : -1;
            num subOf(Ipo x) => x.sub != null ? tot(x.sub!) : -1;
            final lst =
                kIpos
                    .where(
                      (x) =>
                          x.status == s.ltab &&
                          (s.seg == 'all' || (s.seg == 'main') == x.isMainboard) &&
                          (ql.isEmpty || x.name.toLowerCase().contains(ql)),
                    )
                    .toList()
                  ..sort(
                    (a, b) => switch (s.sort) {
                      'size' => b.size.compareTo(a.size),
                      'sub' => subOf(b).compareTo(subOf(a)),
                      _ => dir * a.closeDate.compareTo(b.closeDate),
                    },
                  );
            if (lst.isEmpty) {
              return EmptyState(
                icon: 'search',
                title: s.l.emptyT,
                body: s.l.emptyB,
                action: CtaBtn(
                  label: s.l.clear,
                  height: 44,
                  onTap: () => s.set(() {
                    s.q.clear();
                    s.seg = 'all';
                  }),
                ),
              );
            }
            return LazyColumn(
              key: ValueKey('${s.ltab}|${s.seg}|${s.sort}'),
              itemCount: lst.length,
              itemBuilder: (_, i) => card(IpoView(lst[i], s)),
            );
          },
        ),
      ]),
    );
  }
}
