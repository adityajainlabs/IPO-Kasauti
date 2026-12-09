import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../data/sample_data.dart';
import '../features.dart';
import '../l10n/labels.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'login.dart';

class ProfileScreen extends StatelessWidget {
  const ProfileScreen({super.key});

  /// Play Console me bhi yahi URL diya hai.
  static const privacyUrl = 'https://abhi13027.github.io/playstore-documents/ipo-lagao/privacy-policy.html';

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    Widget group(String title, Widget child) => Gap(8, [Text(title, style: Fonts.head(size: 14, color: p.tx)), child]);

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.profile),
        if (!s.auth.signedIn) SignInCard(title: s.l.signInProfileT, body: s.l.signInProfileB) else _Account(),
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
        if (s.auth.signedIn && (s.me.data?.isAdmin ?? false))
          Btn(
            onTap: () => s.go('admin'),
            child: Box(
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  const IconTile('edit'),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(s.l.adminT, style: Fonts.head(color: p.tx)),
                        caption(s.l.adminSub, p),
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
                child: Text(s.l.notifPrefs, style: Fonts.head(size: 14, color: p.tx)),
              ),
              Padding(padding: const EdgeInsets.fromLTRB(16, 0, 16, 10), child: caption(s.l.remindersSub, p)),
              Btn(
                selected: s.remindersOn,
                label: s.l.remindersAll,
                onTap: () => s.setRemindersOn(!s.remindersOn),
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
                          s.l.remindersAll,
                          style: Fonts.body(weight: FontWeight.w600, color: p.tx),
                        ),
                      ),
                      _Switch(on: s.remindersOn),
                    ],
                  ),
                ),
              ),
              for (final k in ['open', 'closing', 'allot', 'listing'])
                if (s.remindersOn)
                  Btn(
                    selected: s.prefs[k],
                    label: s.l.notifCat(k),
                    onTap: () => s.setPref(k),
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
                                    style: Fonts.body(weight: FontWeight.w600, color: p.tx),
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
                                      child: Text(s.L(l), style: Fonts.body(size: 12, color: p.tx)),
                                    ),
                                  ],
                                ),
                              if (k == 'priv')
                                Btn(
                                  label: s.l.privacyFull,
                                  onTap: () => launchUrl(Uri.parse(privacyUrl), mode: LaunchMode.externalApplication),
                                  child: Padding(
                                    padding: const EdgeInsets.symmetric(vertical: 8),
                                    child: Text(s.l.privacyFull, style: Fonts.head(size: 12, color: p.acc)),
                                  ),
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
        // shortcut: version yahan haath se likha hai (app_en.arb), pubspec badle to ise bhi badlo.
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
      width: 44,
      height: 26,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: on ? p.cta : p.surf2,
        borderRadius: BorderRadius.circular(13),
        border: Border.all(color: on ? p.cta : p.line),
      ),
      child: AnimatedAlign(
        duration: const Duration(milliseconds: 200),
        curve: Curves.ease,
        alignment: on ? Alignment.centerRight : Alignment.centerLeft,
        child: Container(
          width: 18,
          height: 18,
          decoration: BoxDecoration(shape: BoxShape.circle, color: on ? p.oncta : p.mut),
        ),
      ),
    );
  }
}

/// Login ke baad: Google ka naam, photo, email aur logout.
class _Account extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, who = s.auth.profile;
    final email = who?.email ?? s.me.data?.emailMasked;
    final title = who?.name ?? email ?? s.l.signedInL;
    final initial = Text(
      (who?.name ?? email ?? 'U').substring(0, 1).toUpperCase(),
      style: Fonts.body(size: 15, weight: FontWeight.w600, color: Pal.brand),
    );
    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        color: Pal.brand,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: p.brandline),
      ),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            clipBehavior: Clip.antiAlias,
            decoration: const BoxDecoration(color: Pal.lav, shape: BoxShape.circle),
            alignment: Alignment.center,
            // Photo na aaye (offline, link band) to naam ka pehla akshar.
            child: who?.photoUrl == null
                ? initial
                : Image.network(who!.photoUrl!, width: 44, height: 44, fit: BoxFit.cover, errorBuilder: (_, _, _) => initial),
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Fonts.body(size: 14, weight: FontWeight.w600, color: Pal.onhero),
                ),
                Text(
                  title == email || email == null ? s.l.viaGoogle : email,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Fonts.body(size: 12, color: Pal.heromut),
                ),
              ],
            ),
          ),
          Btn(
            onTap: () async {
              if (await confirmDialog(context, s, s.l.logoutQ, s.l.logoutB, yes: s.l.logout, no: s.l.cancel)) await s.signOut();
            },
            label: s.l.logout,
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(6),
                border: Border.all(color: Pal.heroline),
              ),
              child: Text(s.l.logout, style: Fonts.head(size: 12, color: Pal.lav)),
            ),
          ),
        ],
      ),
    );
  }
}
