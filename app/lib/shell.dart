import 'package:material_ui/material_ui.dart';

import 'data/sample_data.dart';
import 'motion.dart';
import 'screens/allot.dart';
import 'screens/calendar.dart';
import 'screens/detail.dart';
import 'screens/home.dart';
import 'screens/ipos.dart';
import 'screens/notifs.dart';
import 'screens/profile.dart';
import 'state.dart';
import 'theme.dart';
import 'widgets.dart';

/// The phone frame: sample-data banner, scrolling screen, detail CTA or bottom nav, plus sheet and toast overlays.
class Shell extends StatelessWidget {
  const Shell({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    if (!s.ready) return const _LoadingSkeleton();
    final isDetail = s.screen == 'detail';
    final screen = switch (s.screen) {
      'ipos' => const IposScreen(),
      'detail' => const DetailScreen(),
      'calendar' => const CalendarScreen(),
      'allot' => const AllotScreen(),
      'notifs' => const NotifsScreen(),
      'profile' => const ProfileScreen(),
      _ => const HomeScreen(),
    };

    return DefaultTextStyle(
      style: Fonts.body(color: p.tx),
      child: ColoredBox(
        color: p.bg,
        child: Stack(
          children: [
            Column(
              children: [
                Container(
                  height: 26,
                  color: p.surf2,
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Ico('info', size: 16, color: p.mut),
                      const SizedBox(width: 6),
                      Flexible(
                        child: Text(
                          s.t('sample'),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Fonts.body(size: 12, weight: FontWeight.w500, spacing: 0.24, color: p.mut),
                        ),
                      ),
                    ],
                  ),
                ),
                Expanded(
                  child: SingleChildScrollView(
                    controller: s.scroll,
                    child: FadeIn(key: ValueKey(s.screen + (isDetail ? s.ipoId : '')), child: screen),
                  ),
                ),
                if (isDetail && s.ipo.status != 'listed') _DetailCta(),
                if (!isDetail) _BottomNav(),
              ],
            ),
            if (s.sheet) _BrokerSheet(),
            if (s.celebrate > 0) Positioned.fill(child: Confetti(key: ValueKey(s.celebrate))),
            if (s.toastMsg.isNotEmpty)
              Positioned(
                left: 16,
                right: 16,
                bottom: 92,
                child: FadeIn(
                  child: Semantics(
                    liveRegion: true,
                    child: Container(
                      padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
                      decoration: BoxDecoration(color: Pal.lav, borderRadius: BorderRadius.circular(14), boxShadow: p.shadows),
                      child: Text(
                        s.toastMsg,
                        textAlign: TextAlign.center,
                        style: Fonts.body(size: 13, weight: FontWeight.w700, color: Pal.brand),
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// Glowing placeholder of the home screen, shown while [AppState.ready] is false.
class _LoadingSkeleton extends StatelessWidget {
  const _LoadingSkeleton();

  @override
  Widget build(BuildContext context) {
    final p = App.of(context).pal;
    return Semantics(
      label: 'Loading',
      child: ColoredBox(
        color: p.bg,
        child: Column(
          children: [
            Container(height: 26, color: p.surf2),
            Expanded(
              child: Shimmer(
                child: SingleChildScrollView(
                  physics: const NeverScrollableScrollPhysics(),
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(16, 16, 16, 0),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        const Row(
                          children: [
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [Bone(width: 170, height: 22, radius: 8), SizedBox(height: 8), Bone(width: 210, height: 12)],
                              ),
                            ),
                            Bone(width: 44, height: 44, radius: 14),
                            SizedBox(width: 8),
                            Bone(width: 44, height: 44),
                          ],
                        ),
                        const SizedBox(height: 24),
                        const Bone(height: 48, radius: 14),
                        const SizedBox(height: 24),
                        Container(
                          height: 210,
                          padding: const EdgeInsets.all(16),
                          decoration: BoxDecoration(gradient: Pal.hero, borderRadius: BorderRadius.circular(18)),
                          child: const Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Bone(width: 90, height: 12, color: Pal.heroline),
                              SizedBox(height: 16),
                              Bone(width: 200, height: 18, color: Pal.heroline),
                              SizedBox(height: 16),
                              Bone(width: 150, height: 28, radius: 8, color: Pal.heroline),
                              Spacer(),
                              Bone(height: 44, radius: 12, color: Pal.heroline),
                            ],
                          ),
                        ),
                        const SizedBox(height: 24),
                        const Bone(width: 120, height: 16, radius: 6),
                        const SizedBox(height: 12),
                        const SkeletonCard(),
                        const SizedBox(height: 12),
                        const SkeletonCard(),
                      ],
                    ),
                  ),
                ),
              ),
            ),
            Container(
              height: 78,
              color: Pal.nav,
              child: Row(
                mainAxisAlignment: MainAxisAlignment.spaceAround,
                children: [for (var i = 0; i < 5; i++) const Bone(width: 40, height: 24, color: Pal.navline)],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DetailCta extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, st = s.ipo.status;
    final (label, icon, VoidCallback onTap) = switch (st) {
      'open' => (s.t('apply'), 'ext', () => s.set(() => s.sheet = true)),
      'upcoming' => (s.t('remind'), 'bell', () => s.toast(s.t('remindSet'))),
      _ => (s.t('checkAllot'), 'right', () => s.go('allot')),
    };
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
      decoration: BoxDecoration(
        color: p.bg,
        border: Border(top: BorderSide(color: p.line)),
      ),
      child: CtaBtn(
        label: label,
        onTap: onTap,
        height: 52,
        radius: 14,
        fontSize: 15,
        trailing: Ico(icon, size: 16, color: p.oncta),
      ),
    );
  }
}

class _BottomNav extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final s = App.of(context);
    final tabs = [
      ('home', s.t('home'), 'home'),
      ('ipos', s.t('ipos'), 'trend'),
      ('calendar', s.t('nCal'), 'calendar'),
      ('allot', s.t('nAllot'), 'allot'),
      ('profile', s.t('nProfile'), 'profile'),
    ];
    return Container(
      height: 78,
      padding: const EdgeInsets.fromLTRB(4, 0, 4, 6),
      decoration: const BoxDecoration(
        color: Pal.nav,
        border: Border(top: BorderSide(color: Pal.navline)),
      ),
      child: Row(
        children: [
          for (final (k, label, icon) in tabs)
            Expanded(
              child: Btn(
                onTap: () => s.go(k),
                selected: s.screen == k,
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    AnimatedContainer(
                      duration: const Duration(milliseconds: 200),
                      width: 52,
                      height: 30,
                      decoration: BoxDecoration(
                        color: s.screen == k ? Pal.lav : Colors.transparent,
                        borderRadius: BorderRadius.circular(15),
                      ),
                      alignment: Alignment.center,
                      child: Ico(icon, color: s.screen == k ? Pal.brand : Pal.navmut),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(
                        size: 12,
                        weight: s.screen == k ? FontWeight.w700 : FontWeight.w500,
                        color: s.screen == k ? Pal.lav : Pal.navmut,
                      ),
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _BrokerSheet extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    return Positioned.fill(
      child: Stack(
        children: [
          Positioned.fill(
            child: Semantics(
              button: true,
              label: s.t('close'),
              child: GestureDetector(
                onTap: () => s.set(() => s.sheet = false),
                child: const ColoredBox(color: Pal.scrim),
              ),
            ),
          ),
          Align(
            alignment: Alignment.bottomCenter,
            child: TweenAnimationBuilder<double>(
              tween: Tween(begin: 1, end: 0),
              duration: const Duration(milliseconds: 300),
              curve: const Cubic(0.2, 0.8, 0.2, 1),
              builder: (_, v, child) => FractionalTranslation(translation: Offset(0, v), child: child),
              child: Container(
                padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
                decoration: BoxDecoration(
                  color: p.surf,
                  borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
                ),
                child: Gap(12, [
                  Center(
                    child: Container(
                      width: 40,
                      height: 4,
                      decoration: BoxDecoration(color: p.line, borderRadius: BorderRadius.circular(2)),
                    ),
                  ),
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        s.t('sheetT'),
                        style: Fonts.head(size: 18, weight: FontWeight.w700, color: p.tx),
                      ),
                      const SizedBox(height: 4),
                      Text(s.t('sheetB'), style: Fonts.body(size: 13, color: p.mut)),
                    ],
                  ),
                  Box(
                    color: Colors.transparent,
                    child: Column(
                      children: [
                        for (final n in kBrokers)
                          Btn(
                            onTap: () {
                              s.set(() => s.sheet = false);
                              s.toast('${s.t('wouldOpen')} $n');
                            },
                            child: Container(
                              height: 56,
                              padding: const EdgeInsets.symmetric(horizontal: 16),
                              decoration: BoxDecoration(
                                border: Border(bottom: BorderSide(color: p.line)),
                              ),
                              child: Row(
                                children: [
                                  Ini(n[0], size: 36, radius: 10),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Text(
                                      n,
                                      style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                                    ),
                                  ),
                                  Ico('ext', size: 16, color: p.mut),
                                ],
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Ico('info', size: 16, color: p.mut),
                      const SizedBox(width: 6),
                      caption(s.t('sheetDemo'), p),
                    ],
                  ),
                ]),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
