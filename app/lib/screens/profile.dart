import 'package:material_ui/material_ui.dart';

import '../data/sample_data.dart';
import '../features.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

class ProfileScreen extends StatelessWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    Widget group(String title, Widget child) => Gap(8, [Text(title, style: Fonts.head(size: 15, color: p.tx)), child]);

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.profile),
        Container(
          padding: const EdgeInsets.all(20),
          decoration: BoxDecoration(
            color: Pal.brand,
            borderRadius: BorderRadius.circular(18),
            border: Border.all(color: p.brandline),
          ),
          child: Row(
            children: [
              Container(
                width: 52,
                height: 52,
                decoration: const BoxDecoration(color: Pal.lav, shape: BoxShape.circle),
                alignment: Alignment.center,
                child: Text(
                  initials(s.userName),
                  style: Fonts.body(size: 17, weight: FontWeight.w700, color: Pal.brand),
                ),
              ),
              const SizedBox(width: 16),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      s.userName,
                      style: Fonts.body(size: 17, weight: FontWeight.w700, color: Pal.onhero),
                    ),
                    Text(s.l.guestB, style: Fonts.body(size: 12, color: Pal.heromut)),
                  ],
                ),
              ),
            ],
          ),
        ),
        Btn(
          onTap: s.openPans,
          child: Box(
            padding: const EdgeInsets.all(16),
            child: Row(
              children: [
                const IconTile('profile'),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(s.l.savedPans, style: Fonts.head(color: p.tx)),
                      caption(s.pansReady ? '${s.pans.length} PAN · ${s.l.onThisPhone}' : s.l.loadingL, p),
                    ],
                  ),
                ),
                Ico('right', size: 16, color: p.mut),
              ],
            ),
          ),
        ),
        Box(
          padding: const EdgeInsets.all(16),
          child: Gap(16, [
            group(
              s.l.appearance,
              SegTabs(items: [('dark', s.l.dark), ('light', s.l.light)], cur: s.theme, onPick: (k) => s.set(() => s.theme = k)),
            ),
            group(
              s.l.language,
              isOn(Feature.hindi)
                  ? SegTabs(items: const [('en', 'English'), ('hi', 'हिन्दी')], cur: s.lang, onPick: (k) => s.set(() => s.lang = k))
                  : ComingSoonCard(title: s.l.hindiSoonT, line: s.l.hindiSoonB, icon: 'info'),
            ),
          ]),
        ),
        Box(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 14, 16, 6),
                child: Text(s.l.notifPrefs, style: Fonts.head(size: 15, color: p.tx)),
              ),
              for (final k in ['open', 'closing', 'allot', 'listing'])
                Btn(
                  selected: s.prefs[k],
                  label: s.l.notifCat(k),
                  onTap: () => s.set(() => s.prefs[k] = !s.prefs[k]!),
                  child: Container(
                    height: 56,
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    decoration: BoxDecoration(
                      border: Border(top: BorderSide(color: p.line)),
                    ),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            s.l.notifCat(k),
                            style: Fonts.body(weight: FontWeight.w500, color: p.tx),
                          ),
                        ),
                        _Switch(on: s.prefs[k]!),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        ),
        Box(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (k, title, icon, lines) in [('priv', s.l.privacy, 'lock', kPrivacy), ('about', s.l.about, 'info', kAbout)])
                Container(
                  decoration: BoxDecoration(
                    border: Border(bottom: BorderSide(color: p.line)),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Btn(
                        onTap: () => s.set(() => s.info[k] = !s.info[k]!),
                        child: SizedBox(
                          height: 56,
                          child: Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 16),
                            child: Row(
                              children: [
                                Ico(icon, size: 16, color: p.acc),
                                const SizedBox(width: 12),
                                Expanded(
                                  child: Text(
                                    title,
                                    style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                                  ),
                                ),
                                Chevron(s.info[k]!, size: 16),
                              ],
                            ),
                          ),
                        ),
                      ),
                      if (s.info[k]!)
                        FadeIn(
                          child: Padding(
                            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                            child: Gap(8, [
                              for (final l in lines)
                                Row(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Container(
                                      width: 6,
                                      height: 6,
                                      margin: const EdgeInsets.only(top: 7),
                                      decoration: BoxDecoration(color: p.acc, shape: BoxShape.circle),
                                    ),
                                    const SizedBox(width: 10),
                                    Expanded(
                                      child: Text(s.L(l), style: Fonts.body(size: 13, color: p.tx)),
                                    ),
                                  ],
                                ),
                            ]),
                          ),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: caption(s.l.disclaimer, p, align: TextAlign.center),
        ),
        caption(s.l.version, p, align: TextAlign.center),
      ]),
    );
  }
}

/// The prototype's custom toggle: brand track with a lavender knob when on.
class _Switch extends StatelessWidget {
  const _Switch({required this.on});
  final bool on;

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return AnimatedContainer(
      duration: const Duration(milliseconds: 200),
      width: 48,
      height: 28,
      padding: const EdgeInsets.all(2),
      decoration: BoxDecoration(
        color: on ? Pal.brand : p.surf2,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: on ? p.acc : p.line),
      ),
      child: AnimatedAlign(
        duration: const Duration(milliseconds: 200),
        curve: Curves.ease,
        alignment: on ? Alignment.centerRight : Alignment.centerLeft,
        child: Container(
          width: 22,
          height: 22,
          decoration: BoxDecoration(shape: BoxShape.circle, color: on ? Pal.lav : p.mut),
        ),
      ),
    );
  }
}
