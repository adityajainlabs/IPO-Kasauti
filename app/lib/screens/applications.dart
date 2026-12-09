import 'package:flutter/services.dart' show Clipboard, ClipboardData;
import 'package:material_ui/material_ui.dart';

import '../api/errors.dart';
import '../api/models.dart';
import '../features.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'allot.dart';
import 'login.dart';

/// Status ka badge rang.
(Color, Color) appColors(String st, Pal p) => switch (st) {
  'applied' => (p.posbg, p.pos),
  'failed' || 'payment_failed' || 'rejected' => (p.negbg, p.neg),
  'cancelled' || 'payment_released' => (p.surf2, p.mut),
  _ => (p.tint, p.acc),
};

/// Status ke hisaab se user ko kya karna hai (docs/api.md ki table).
String appHint(Application a, AppState s) => switch (a.shownStatus) {
  'queued' => a.queuedFor == null ? s.l.apQueuedB0 : s.l.apQueuedB(fd(a.queuedFor!, s.li)),
  'submitting' => s.l.apSubmittingB,
  'submitted' => s.l.apSubmittedB,
  'applied' => s.l.apAppliedB(rupees(a.nse.upiAmountBlocked ?? a.amount)),
  'payment_failed' => s.l.apPayFailedB,
  'payment_released' => s.l.apPayReleasedB,
  'pending' => s.l.apPendingB,
  'failed' => '${a.nse.reason ?? a.message ?? s.l.apFailedB0} ${s.l.apAgain}',
  'cancelled' => s.l.apCancelledB,
  'rejected' => '${s.l.apRejectedB}${a.nse.dpVerReason == null ? '' : ' ${a.nse.dpVerReason}'}',
  _ => a.message ?? s.l.apProcessingB,
};

String bidsText(Application a, AppState s) =>
    [for (final b in a.bids) '${localeIn(b.quantity)} ${s.l.shares} @ ${b.atCutOff ? s.l.cutOff : rupees(b.price)}'].join('\n');

/// My applications: sirf login ke baad. Neeche: doosre broker wala allotment Coming soon.
class ApplicationsScreen extends StatelessWidget {
  const ApplicationsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final other = isOn(Feature.otherBrokerAllotment)
        ? null
        : ComingSoonCard(title: s.l.otherBrokerSoonT, line: s.l.otherBrokerSoonB, icon: 'allot');

    final Widget body;
    if (!s.auth.signedIn) {
      body = SignInCard(title: s.l.signInAppsT, body: s.l.signInAppsB);
    } else {
      final a = s.apps, items = a.data ?? const <Application>[];
      body = Gap(12, [
        if (a.loading && a.data == null) const LoadingCards(n: 3, height: 96),
        if (a.error != null) ErrorBox(a.error!, onRetry: s.loadApps, compact: a.data != null),
        if (a.data != null && items.isEmpty)
          EmptyState(
            icon: 'allot',
            title: s.l.noAppsT,
            body: s.l.noAppsB,
            action: CtaBtn(label: s.l.browseIpos, onTap: () => s.toList('open')),
          ),
        ...items.map((x) => _AppCard(x)),
      ]);
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [PageTitle(s.l.appsTitle), body, caption(s.l.otherBrokerNote, p), ?other, if (s.cfg.mock) const RegistrarDemo()]),
    );
  }
}

class _AppCard extends StatelessWidget {
  const _AppCard(this.a);
  final Application a;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final (bg, fg) = appColors(a.shownStatus, p);
    final qty = a.bids.fold<int>(0, (n, b) => n + b.quantity);
    final allot = a.allotment;
    return Btn(
      onTap: () => s.openApp(a.id),
      label: '${s.nameOf(a.ipoId) ?? a.symbol ?? ''}, ${s.l.appStatus(a.shownStatus)}',
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: p.surf,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: p.line),
        ),
        child: Gap(8, [
          Row(
            children: [
              Expanded(
                child: Text(
                  s.nameOf(a.ipoId) ?? a.symbol ?? '—',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Fonts.head(size: 14, weight: FontWeight.w600, color: p.tx),
                ),
              ),
              const SizedBox(width: 8),
              Bdg(s.l.appStatus(a.shownStatus), bg: bg, fg: fg),
            ],
          ),
          caption(
            [
              if (qty > 0) '${localeIn(qty)} ${s.l.shares}',
              if (a.amount != null) rupees(a.amount),
              if (a.createdAt != null) fdTime(a.createdAt!),
            ].join(' · '),
            p,
          ),
          if (a.status == 'queued' && a.queuedFor != null) caption(s.l.apQueuedB(fd(a.queuedFor!, s.li)), p),
          if (allot != null && allot.status != 'not_available') caption(allotText(allot, s), p),
        ]),
      ),
    );
  }
}

String allotText(Allotment a, AppState s) => switch (a.status) {
  'allotted' => s.l.alAllotted(localeIn(a.allottedQuantity ?? 0)),
  'not_allotted' => s.l.alNotAllotted,
  _ => s.l.alNotAvailable,
};

/// Ek application: haal, bids, cancel, allotment.
class ApplicationScreen extends StatefulWidget {
  const ApplicationScreen({super.key});

  @override
  State<ApplicationScreen> createState() => _ApplicationScreenState();
}

class _ApplicationScreenState extends State<ApplicationScreen> {
  bool confirm = false;

  Future<void> cancel(AppState s, Application a) async {
    final e = await s.cancelApp(a.id);
    if (!mounted) return;
    setState(() => confirm = false);
    if (e != null) return s.toast(friendlyError(e, s.l));
    final now = s.appOf(a.id).data;
    s.toast(now?.status == 'cancelled' ? s.l.cancelledT : s.l.cancelReqT);
  }

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, one = s.appOf(s.appId);
    final a = one.data ?? s.apps.data?.where((x) => x.id == s.appId).firstOrNull;
    final back = BackHeader(title: s.l.appsTitle, onBack: () => s.go('allot'));
    if (!s.auth.signedIn) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        child: Gap(16, [back, SignInCard(title: s.l.signInAppsT, body: s.l.signInAppsB)]),
      );
    }
    if (a == null) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        child: Gap(16, [
          back,
          if (one.error != null) ErrorBox(one.error!, onRetry: () => s.loadApp(s.appId)) else const LoadingCards(n: 2, height: 96),
        ]),
      );
    }

    final (bg, fg) = appColors(a.shownStatus, p);
    final rows = <(String, String)>[
      if (a.applicationNumber != null) (s.l.appNo, a.applicationNumber!),
      if (a.bids.isNotEmpty) (s.l.bidsL, bidsText(a, s)),
      if (a.amount != null) (s.l.amountL, rupees(a.amount)),
      if (a.panMasked != null) (s.l.panL, a.panMasked!),
      if ((a.upi ?? a.upiMasked) != null) (s.l.upiL, (a.upi ?? a.upiMasked)!),
      if (a.category != null) (s.l.categoryL, a.category!),
      if (a.queuedFor != null) (s.l.queuedForL, fd(a.queuedFor!, s.li)),
      if (a.nse.status != null) (s.l.nseStatus, a.nse.status!),
      if (a.nse.dpVerification != null) (s.l.dpL, s.l.dpStatus(a.nse.dpVerification!)),
      if (a.nse.paymentState != null) (s.l.payL, s.l.payStatus(a.nse.paymentState!)),
      for (final b in a.bids)
        if (b.bidReferenceNumber != null) ('${s.l.bidRef} ${b.bidNo}', b.bidReferenceNumber!),
      if (a.createdAt != null) (s.l.appliedOn, fdTime(a.createdAt!)),
    ];

    // In par tap = copy (merchant banker/support ko bhejne ke liye).
    final copyable = {s.l.appNo, if (a.upi != null) s.l.upiL};

    final al = s.allotOf(a.id), result = al.data ?? a.allotment;
    final allotBox = !a.allotmentCheckable
        ? null
        : Box(
            padding: const EdgeInsets.all(16),
            child: Gap(10, [
              Text(s.l.allotL, style: Fonts.head(size: 14, color: p.tx)),
              if (result != null)
                Text(
                  allotText(result, s),
                  style: Fonts.body(weight: FontWeight.w600, color: result.status == 'allotted' ? p.pos : p.tx),
                ),
              if (result?.dryRun ?? false) caption(s.l.dryRunNote, p),
              if (result?.checkedAt != null) caption(s.l.updatedAt(fdTime(result!.checkedAt!)), p),
              if (al.error != null) ErrorBox(al.error!, compact: true),
              if (result == null || result.status == 'not_available')
                CtaBtn(
                  label: al.loading ? s.l.loadingL : s.l.checkAllotL,
                  onTap: al.loading ? null : () => s.checkAllotment(a.id),
                ),
            ]),
          );

    final busy = s.cancelling.contains(a.id);
    final cancelBox = !a.cancellable
        ? null
        : confirm
        ? Box(
            padding: const EdgeInsets.all(16),
            child: Gap(12, [
              Text(s.l.cancelQ, style: Fonts.body(color: p.tx)),
              Row(
                children: [
                  Expanded(
                    child: Btn(
                      onTap: () => setState(() => confirm = false),
                      child: Container(
                        height: 44,
                        alignment: Alignment.center,
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: p.line),
                        ),
                        child: Text(s.l.keepIt, style: Fonts.head(color: p.tx)),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: CtaBtn(label: busy ? s.l.loadingL : s.l.cancelApp, onTap: busy ? null : () => cancel(s, a)),
                  ),
                ],
              ),
            ]),
          )
        : Center(child: LinkBtn(s.l.cancelApp, () => setState(() => confirm = true), color: p.neg));

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        back,
        Box(
          padding: const EdgeInsets.all(16),
          child: Gap(10, [
            Row(
              children: [
                Expanded(
                  child: Text(
                    s.nameOf(a.ipoId) ?? a.symbol ?? '—',
                    style: Fonts.head(size: 16, weight: FontWeight.w600, color: p.tx),
                  ),
                ),
                const SizedBox(width: 8),
                Bdg(s.l.appStatus(a.shownStatus), bg: bg, fg: fg),
              ],
            ),
            Text(appHint(a, s), style: Fonts.body(size: 12, color: p.tx)),
            if (a.dryRun) caption(s.l.dryRunNote, p),
          ]),
        ),
        ?allotBox,
        Box(
          padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 16),
          child: Column(
            children: [
              for (final (l, v) in rows)
                Container(
                  padding: const EdgeInsets.symmetric(vertical: 12),
                  decoration: BoxDecoration(
                    border: Border(bottom: BorderSide(color: p.line)),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(l, style: Fonts.body(color: p.mut)),
                      const SizedBox(width: 16),
                      Expanded(
                        child: Text(
                          v,
                          textAlign: TextAlign.right,
                          style: Fonts.body(weight: FontWeight.w600, color: p.tx),
                        ),
                      ),
                      if (copyable.contains(l))
                        Btn(
                          label: '${s.l.copy} $l',
                          onTap: () async {
                            await Clipboard.setData(ClipboardData(text: v));
                            s.toast(s.l.copied(l));
                          },
                          child: Padding(
                            padding: const EdgeInsets.only(left: 10, top: 1),
                            child: Ico('copy', size: 16, color: p.acc),
                          ),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
        ?cancelBox,
        if (one.error != null && one.data != null) ErrorBox(one.error!, onRetry: () => s.loadApp(a.id), compact: true),
      ]),
    );
  }
}
