import 'package:material_ui/material_ui.dart';

import 'api/models.dart';
import 'motion.dart';
import 'screens/admin.dart';
import 'screens/applications.dart';
import 'screens/apply.dart';
import 'screens/calendar.dart';
import 'screens/detail.dart';
import 'screens/home.dart';
import 'screens/ipos.dart';
import 'screens/notifs.dart';
import 'screens/onboarding.dart';
import 'screens/pans.dart';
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
    if (s.showIntro == null) return ColoredBox(color: p.bg, child: const SizedBox.expand());
    if (s.showIntro!) return const OnboardingScreen();
    if (!s.ready) return const _LoadingSkeleton();
    final isDetail = s.screen == 'detail';
    final cur = isDetail ? s.cur : null;
    final screen = switch (s.screen) {
      'ipos' => const IposScreen(),
      'detail' => const DetailScreen(),
      'calendar' => const CalendarScreen(),
      'allot' => const ApplicationsScreen(),
      'app' => const ApplicationScreen(),
      'notifs' => const NotifsScreen(),
      'profile' => const ProfileScreen(),
      'pans' => const PansScreen(),
      'admin' => const AdminScreen(),
      'apply' => const ApplyScreen(),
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
                if (s.cfg.mock)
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
                            s.l.sample,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: Fonts.body(size: 12, weight: FontWeight.w500, spacing: 0.24, color: p.mut),
                          ),
                        ),
                      ],
                    ),
                  ),
                Expanded(
                  child: RefreshIndicator(
                    onRefresh: s.refreshScreen,
                    color: p.acc,
                    backgroundColor: p.surf,
                    child: SingleChildScrollView(
                      controller: s.scroll,
                      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
                      physics: const AlwaysScrollableScrollPhysics(),
                      child: FadeIn(key: ValueKey(s.screen + (isDetail ? s.ipoId : '')), child: screen),
                    ),
                  ),
                ),
                if (cur != null) _DetailCta(cur),
                if (!isDetail) _BottomNav(),
              ],
            ),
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
                      decoration: BoxDecoration(color: Pal.lav, borderRadius: BorderRadius.circular(6), boxShadow: p.shadows),
                      child: Text(
                        s.toastMsg,
                        textAlign: TextAlign.center,
                        style: Fonts.body(size: 12, weight: FontWeight.w600, color: Pal.brand),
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
                                children: [Bone(width: 170, height: 22, radius: 4), SizedBox(height: 8), Bone(width: 210, height: 12)],
                              ),
                            ),
                            Bone(width: 44, height: 44, radius: 6),
                            SizedBox(width: 8),
                            Bone(width: 44, height: 44),
                          ],
                        ),
                        const SizedBox(height: 24),
                        const Bone(height: 48, radius: 6),
                        const SizedBox(height: 24),
                        Container(
                          height: 210,
                          padding: const EdgeInsets.all(16),
                          decoration: BoxDecoration(gradient: Pal.hero, borderRadius: BorderRadius.circular(10)),
                          child: const Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Bone(width: 90, height: 12, color: Pal.heroline),
                              SizedBox(height: 16),
                              Bone(width: 200, height: 18, color: Pal.heroline),
                              SizedBox(height: 16),
                              Bone(width: 150, height: 28, radius: 4, color: Pal.heroline),
                              Spacer(),
                              Bone(height: 44, radius: 6, color: Pal.heroline),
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
            SizedBox(
              height: 60,
              child: Row(
                mainAxisAlignment: MainAxisAlignment.spaceAround,
                children: [for (var i = 0; i < 5; i++) const Bone(width: 40, height: 24)],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DetailCta extends StatelessWidget {
  const _DetailCta(this.x);
  final IpoSummary x;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, on = s.isReminded(x.id);
    final canApply = x.status == 'open' || x.status == 'upcoming';
    final canRemind = canApply || x.status == 'closed';
    final bell = Btn(
      onTap: () => s.toggleRemind(x),
      label: on ? s.l.remindOn : s.l.remind,
      selected: on,
      child: Container(
        width: 44,
        height: 44,
        decoration: BoxDecoration(
          color: on ? p.tint : p.surf,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(color: on ? Colors.transparent : p.line),
        ),
        child: Center(child: Ico(on ? 'check' : 'bell', color: on ? p.acc : p.tx)),
      ),
    );
    final main = canApply
        ? CtaBtn(
            label: s.l.applyT,
            onTap: s.openApply,
            trailing: Ico('right', size: 16, color: p.oncta),
          )
        : canRemind
        ? CtaBtn(label: on ? s.l.remindOn : s.l.remind, onTap: () => s.toggleRemind(x))
        : CtaBtn(
            label: s.l.appsTitle,
            onTap: () => s.go('allot'),
            trailing: Ico('right', size: 16, color: p.oncta),
          );
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
      decoration: BoxDecoration(
        color: p.bg,
        border: Border(top: BorderSide(color: p.line)),
      ),
      child: Row(
        children: [
          if (canApply) ...[bell, const SizedBox(width: 10)],
          Expanded(child: main),
        ],
      ),
    );
  }
}

class _BottomNav extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final s = App.of(context);
    final tabs = [
      ('home', s.l.home, 'home'),
      ('ipos', s.l.ipos, 'trend'),
      ('pans', s.l.nPans, 'card'),
      ('allot', s.l.applied, 'allot'),
      ('profile', s.l.nProfile, 'profile'),
    ];
    // Andar ki screens apne tab ko roshan rakhti hain.
    bool on(String k) => s.screen == k || (k == 'allot' && s.screen == 'app') || (k == 'profile' && s.screen == 'admin');
    final p = s.pal;
    return Container(
      height: 60,
      padding: const EdgeInsets.symmetric(horizontal: 4),
      decoration: BoxDecoration(
        color: p.bg,
        border: Border(top: BorderSide(color: p.line)),
      ),
      child: Row(
        children: [
          for (final (k, label, icon) in tabs)
            Expanded(
              child: Btn(
                onTap: () => k == 'pans' ? s.openPans() : s.go(k),
                selected: on(k),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Ico(icon, size: 20, stroke: 1.75, color: on(k) ? p.acc : p.mut),
                    const SizedBox(height: 5),
                    Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.body(size: 11, weight: FontWeight.w500, height: 1.2, color: on(k) ? p.acc : p.mut),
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
