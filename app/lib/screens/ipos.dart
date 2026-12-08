import 'package:material_ui/material_ui.dart';

import '../api/models.dart';
import '../l10n/labels.dart';
import '../logic.dart';
import '../motion.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'home.dart';

/// IPO list: Upcoming / Open / Closed / Listed tabs, Mainboard/SME, search (q) aur
/// `next_cursor` se neeche scroll par aur. Kram server ka (docs/api.md).
class IposScreen extends StatelessWidget {
  const IposScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, l = s.list;
    final typed = s.q.text.trim();

    Widget body;
    if (l.items.isEmpty && l.loading) {
      body = const LoadingCards(n: 4, height: 150);
    } else if (l.items.isEmpty && l.error != null) {
      body = ErrorBox(l.error!, onRetry: s.reloadList);
    } else if (l.items.isEmpty) {
      body = EmptyState(
        icon: 'search',
        title: s.l.emptyT,
        body: s.l.emptyB,
        action: CtaBtn(
          label: s.l.clear,
          height: 44,
          onTap: () {
            s.q.clear();
            s.setListFilter(seg: 'all');
          },
        ),
      );
    } else {
      body = NearBottom(
        enabled: !l.done && !l.loading && l.error == null,
        onNear: s.moreList,
        child: Gap(12, [
          for (final (i, x) in l.items.indexed) SlideIn(index: i % 10, child: IpoCard(x)),
          if (l.loading) const LoadingCards(n: 1, height: 150),
          if (l.error != null && !l.loading) ErrorBox(l.error!, onRetry: s.moreList, compact: true),
          if (l.done) caption(s.l.endOfList, p, align: TextAlign.center),
        ]),
      );
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.ipos),
        SearchField(controller: s.q, hint: s.l.searchPh, weight: FontWeight.w500),
        if (typed.length == 1) caption(s.l.searchMin, p),
        SegTabs(
          items: [
            for (final k in ['upcoming', 'open', 'closed', 'listed']) (k, s.l.status(k)),
          ],
          cur: s.ltab,
          onPick: (k) => s.setListFilter(tab: k),
        ),
        Row(
          children: [
            for (final (k, lb) in [('all', s.l.all), ('main', s.l.mainboard), ('sme', 'SME')]) ...[
              Chip2(
                label: lb,
                on: s.seg == k,
                onTap: () => s.setListFilter(seg: k),
              ),
              const SizedBox(width: 8),
            ],
          ],
        ),
        body,
      ]),
    );
  }
}

/// List ka card: naam, board, status, price band, lot, min investment, tareekhein.
class IpoCard extends StatelessWidget {
  const IpoCard(this.x, {super.key});
  final IpoSummary x;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, v = SummaryView(x, s);
    Widget stat(String l, String val) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        caption(l, p),
        Text(val, style: Fonts.head(size: 15, color: p.tx)),
      ],
    );
    return Btn(
      onTap: () => s.openIpo(x.id),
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
                      x.companyName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(size: 15, weight: FontWeight.w700, color: p.tx),
                    ),
                    const SizedBox(height: 4),
                    SummaryBadges(v),
                  ],
                ),
              ),
              Ico('right', size: 16, color: p.mut),
            ],
          ),
          Grid(cols: 3, gap: 8, children: [stat(s.l.priceBand, v.band), stat(s.l.lotSize, v.lotL), stat(s.l.minInvShort, v.minL)]),
          Container(
            padding: const EdgeInsets.only(top: 12),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: p.line)),
            ),
            child: Row(
              children: [
                Ico('calendar', size: 16, color: p.mut),
                const SizedBox(width: 6),
                Expanded(child: caption(v.dates, p)),
                caption(v.when, p),
              ],
            ),
          ),
        ]),
      ),
    );
  }
}
