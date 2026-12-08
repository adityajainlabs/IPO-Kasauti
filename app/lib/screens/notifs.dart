import 'package:material_ui/material_ui.dart';

import '../data/models.dart';
import '../data/sample_data.dart';
import '../features.dart';
import '../l10n/labels.dart';
import '../state.dart';
import '../theme.dart';
import '../motion.dart';
import '../widgets.dart';

class NotifsScreen extends StatelessWidget {
  const NotifsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    const icons = {'open': 'trend', 'closing': 'clock', 'allot': 'allot', 'listing': 'flag'};
    // Sample alerts sirf MOCK me; asli mode me server push abhi nahi.
    final list = s.cfg.mock ? kNotifs.where((n) => s.nf == 'all' || n.cat == s.nf).toList() : const <Notif>[];
    final push = isOn(Feature.pushNotifications) ? null : ComingSoonCard(title: s.l.pushSoonT, line: s.l.pushSoonB, icon: 'bell');

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        BackHeader(
          title: s.l.notifs,
          size: 18,
          onBack: () => s.go(s.nBack),
          trailing: s.cfg.mock ? LinkBtn(s.l.markAll, () => s.set(() => s.read.addAll(kNotifs.map((n) => n.id)))) : null,
        ),
        ?push,
        if (s.cfg.mock) ...[
          caption(s.l.sampleOnly, p),
          Bleed(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Row(
                children: [
                  for (final (i, k) in ['all', 'open', 'closing', 'allot', 'listing'].indexed) ...[
                    if (i > 0) const SizedBox(width: 8),
                    Chip2(label: k == 'all' ? s.l.all : s.l.notifCat(k), on: s.nf == k, onTap: () => s.set(() => s.nf = k)),
                  ],
                ],
              ),
            ),
          ),
          LazyColumn(
            gap: 8,
            itemCount: list.length,
            itemBuilder: (_, i) {
              final n = list[i];
              return Builder(
                builder: (_) {
                  final rd = s.read.contains(n.id);
                  return Btn(
                    onTap: () {
                      s.set(() => s.read.add(n.id));
                      n.cat == 'allot' ? s.go('allot') : s.openIpo(n.ipo);
                    },
                    child: Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: rd ? Colors.transparent : p.surf,
                        borderRadius: BorderRadius.circular(16),
                        border: Border.all(color: p.line),
                      ),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          IconTile(icons[n.cat]!, iconSize: 16),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                overline(s.l.notifCat(n.cat), p),
                                Text(
                                  s.L(n.title),
                                  style: Fonts.body(weight: rd ? FontWeight.w500 : FontWeight.w700, color: p.tx),
                                ),
                                Text(s.L(n.body), style: Fonts.body(size: 13, color: p.mut)),
                                const SizedBox(height: 4),
                                caption(s.L(n.time), p),
                              ],
                            ),
                          ),
                          const SizedBox(width: 12),
                          Container(
                            width: 8,
                            height: 8,
                            margin: const EdgeInsets.only(top: 6),
                            decoration: BoxDecoration(shape: BoxShape.circle, color: rd ? Colors.transparent : p.acc),
                          ),
                        ],
                      ),
                    ),
                  );
                },
              );
            },
          ),
          if (list.isEmpty) EmptyState(icon: 'bell', title: s.l.noNotifT, body: s.l.noNotifB),
        ],
      ]),
    );
  }
}
