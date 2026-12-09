import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../api/client.dart';
import '../api/errors.dart';
import '../api/models.dart';
import '../apply/apply_draft.dart';
import '../form.dart';
import '../format.dart';
import '../logic.dart';
import '../pans/pan_store.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'applications.dart' show appHint;
import 'login.dart';

/// Apply (UPI): lots, price ya cut-off, phir saare saved PANs ek saath. Phone lock ke baad bhejte hain.
class ApplyScreen extends StatelessWidget {
  const ApplyScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, x = s.cur, d = s.draft;
    final back = BackHeader(title: s.l.applyT, onBack: () => s.go('detail'));
    Widget page(List<Widget> c) => Padding(padding: const EdgeInsets.fromLTRB(16, 8, 16, 32), child: Gap(16, [back, ...c]));

    if (!s.auth.signedIn) return page([SignInCard(title: s.l.signInApplyT, body: s.l.signInApplyB)]);
    if (x == null || d == null) return page([const LoadingCards(n: 3, height: 80)]);
    if (s.me.data != null && !s.me.data!.canApply) {
      return page([EmptyState(icon: 'lock', title: s.l.applyT, body: s.l.errApplyDisabled)]);
    }
    if (x.status != 'open' && x.status != 'upcoming') {
      return page([EmptyState(icon: 'clock', title: s.l.applyClosedT, body: s.l.applyClosedB)]);
    }
    if (d.sent.isNotEmpty) return page([_Done(x, d)]);
    if (d.lots == 0) {
      d.lots = ApplyDraft.minLots(x); // pehli baar: minimum bid
    }

    final v = SummaryView(x, s), lot = x.lotSize ?? 1, minLots = ApplyDraft.minLots(x);
    String? err(String k) => msg(d.errs[k], k, x, s);

    Widget section(String title, List<Widget> c) => Box(
      padding: const EdgeInsets.all(16),
      child: Gap(12, [Text(title, style: Fonts.head(size: 14, color: p.tx)), ...c]),
    );
    Widget roundBtn(String icon, String label, VoidCallback? onTap) => Btn(
      onTap: onTap,
      label: label,
      child: Container(
        width: 44,
        height: 44,
        decoration: BoxDecoration(
          color: p.surf2,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(color: p.line),
        ),
        child: Center(child: Ico(icon, size: 18, color: onTap == null ? p.mut : p.tx)),
      ),
    );

    final each = d.amount(x), n = d.chosen(s.pans).length;
    final upcoming = x.status == 'upcoming';

    return page([
      Box(
        padding: const EdgeInsets.all(16),
        child: Gap(6, [
          Text(
            x.companyName,
            style: Fonts.head(size: 15, weight: FontWeight.w600, color: p.tx),
          ),
          caption('${v.segL} · ${v.band} · ${s.l.lotOf(localeIn(lot))}', p),
          if (upcoming && x.openDate != null) caption(s.l.applyQueuedNote(fd(x.openDate!, s.li)), p),
        ]),
      ),
      section(s.l.qtyT, [
        Row(
          children: [
            roundBtn('minus', s.l.lessLot, d.lots > minLots ? () => s.set(() => d.lots--) : null),
            Expanded(
              child: Column(
                children: [
                  Text(
                    s.l.lotsN(d.lots),
                    style: Fonts.head(size: 16, weight: FontWeight.w600, color: p.tx),
                  ),
                  caption('${localeIn(d.qty(x))} ${s.l.shares}', p),
                ],
              ),
            ),
            roundBtn('plus', s.l.moreLot, () => s.set(() => d.lots++)),
          ],
        ),
        Text(
          err('qty') ?? s.l.qtyHint(localeIn(x.minBid ?? lot), localeIn(lot)),
          style: Fonts.body(size: 12, color: err('qty') != null ? p.neg : p.mut),
        ),
      ]),
      section(s.l.priceT, [
        SegTabs(
          items: [('cut', s.l.atCutOff), ('price', s.l.myPrice)],
          cur: d.cutOff ? 'cut' : 'price',
          onPick: (k) => s.set(() => d.cutOff = k == 'cut'),
        ),
        if (d.cutOff)
          Text(err('price') ?? s.l.cutOffHint(rupees(x.priceMax)), style: Fonts.body(size: 12, color: err('price') != null ? p.neg : p.mut))
        else
          LabeledField(
            label: s.l.pricePerShare,
            controller: d.price,
            hint: '${x.priceMax ?? ''}',
            keyboard: const TextInputType.numberWithOptions(decimal: true),
            formatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.]'))],
            help: s.l.bandHint(v.band),
            error: err('price'),
            onChanged: (_) => s.set(() {}),
          ),
      ]),
      section(s.l.applyForT, [
        if (s.pans.isEmpty) caption(s.l.noPanApply, p) else caption(s.l.applyForHint, p),
        for (final pn in s.pans) _PanRow(pn, d),
        if (err('pan') != null && s.pans.isNotEmpty) Text(err('pan')!, style: Fonts.body(size: 12, color: p.neg)),
        Align(alignment: Alignment.centerLeft, child: LinkBtn(s.l.managePans, s.openPans)),
      ]),
      if (err('general') != null) Text(err('general')!, style: Fonts.body(size: 12, color: p.neg)),
      if (d.error != null) ErrorBox(d.error!, compact: true),
      CtaBtn(
        label: s.applying
            ? s.l.applying
            : (s.pans.isEmpty ? s.l.addPan : (each == null || n == 0 ? s.l.applyT : s.l.applyForN(n, rupees(each * n)))),
        onTap: s.applying ? null : (s.pans.isEmpty ? s.openPans : () => s.submitApply(x)),
      ),
      caption(s.l.applyLockNote, p, align: TextAlign.center),
    ]);
  }

  /// Galti ka code → saaf sandesh (client aur server dono ke codes).
  static String? msg(String? code, String field, IpoSummary x, AppState s) {
    if (code == null) return null;
    final l = s.l, lot = x.lotSize ?? 1;
    return switch (code) {
      'below_min_bid_quantity' => l.fMinBid(localeIn(x.minBid ?? lot)),
      'not_multiple_of_lot' => l.fLotMultiple(localeIn(lot)),
      'outside_price_band' || 'invalid_price' || 'not_on_tick' => l.fBand(bandOf(x.priceMin, x.priceMax)),
      'cut_off_not_allowed' => l.fCutOff,
      'above_upi_limit' || 'above_apply_max_amount' => l.fUpiLimit,
      'amount_outside_category_bands' || 'above_max_quantity' => l.fCategory,
      'required' when field == 'pan' => l.fPickPan,
      'invalid_pan' => l.errPan,
      'pan_not_individual' => l.fPanInd,
      'invalid_client_name' => l.fName,
      'invalid_dp_id' || 'not_allowed_for_cdsl' => l.errDpId,
      'invalid_client_ben_id' => l.fDemat,
      'invalid_upi' => l.fUpi,
      'no_demat' => l.fNoDemat,
      'no_upi' => l.fNoUpi,
      // IPO / samay ki galti (server ka field ipo_id): form me koi field galat nahi.
      'bidding_closed' => l.fBidClosed,
      'bidding_not_started' => l.fBidNotStarted,
      'outside_bidding_hours' => l.fBidHours,
      'not_open_on_nse' || 'ipo_not_on_nse' || 'unknown_ipo' => l.fNotOnNse,
      'price_band_changed' => l.fBandChanged,
      'issue_type_not_supported' || 'ipo_master_incomplete' || 'discount_not_supported' => l.fNotSupported,
      _ => field == 'general' ? l.fGeneral : l.errCheckFields,
    };
  }
}

/// Ek saved PAN: taiyaar ho to tick karke chuno; adhoora ho to wajah aur Saved PANs ka raasta.
class _PanRow extends StatelessWidget {
  const _PanRow(this.pn, this.d);
  final SavedPan pn;
  final ApplyDraft d;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, x = s.cur!;
    final why = ApplyDraft.problem(pn), on = why == null && d.chosen(s.pans).contains(pn);
    return Btn(
      onTap: why == null ? () => s.set(() => d.toggle(pn, s.pans)) : s.openPans,
      selected: on,
      label: pn.name,
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: on ? p.surf2 : null,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(color: on ? p.acc : p.line),
        ),
        child: Row(
          children: [
            Container(
              width: 22,
              height: 22,
              decoration: BoxDecoration(
                color: on ? p.acc : null,
                borderRadius: BorderRadius.circular(4),
                border: Border.all(color: on ? p.acc : p.mut),
              ),
              child: on ? Center(child: Ico('check', size: 14, stroke: 2.5, color: p.bg)) : null,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    pn.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Fonts.head(weight: FontWeight.w600, color: p.tx),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    why == null ? '${pn.masked} · ${pn.upi}' : '${pn.masked} · ${ApplyScreen.msg(why, 'pan', x, s)}',
                    style: Fonts.body(size: 12, color: why == null ? p.mut : p.neg),
                  ),
                ],
              ),
            ),
            if (why != null) Ico('edit', size: 16, color: p.acc),
          ],
        ),
      ),
    );
  }
}

/// Har PAN ka nateeja: submitted / queued / galti. Galti wale dobara bheje ja sakte hain.
class _Done extends StatelessWidget {
  const _Done(this.x, this.d);
  final IpoSummary x;
  final ApplyDraft d;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final ok = d.results.length, left = d.sent.length - ok;
    final queued = d.results.values.any((r) => r.application.status == 'queued');

    Widget row(String id) {
      final pn = s.pans.where((o) => o.id == id).firstOrNull, r = d.results[id], e = d.failed[id];
      final (icon, color, text) = switch ((r, e)) {
        (final ApplyResult r, _) => ('check', p.pos, appHint(r.application, s)),
        (_, final Object e) => ('x', p.neg, _why(e, s)),
        _ => ('clock', p.mut, s.l.notSentYet),
      };
      return Btn(
        onTap: r == null ? null : () => s.openApp(r.application.id),
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: 10),
          decoration: BoxDecoration(
            border: Border(top: BorderSide(color: p.line)),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Ico(icon, size: 16, stroke: 2.25, color: color),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '${pn?.name ?? ''} · ${pn?.masked ?? ''}',
                      style: Fonts.head(weight: FontWeight.w600, color: p.tx),
                    ),
                    const SizedBox(height: 2),
                    Text(text, style: Fonts.body(size: 12, color: r == null && e != null ? p.neg : p.mut)),
                    if (r?.application.applicationNumber != null) caption('${s.l.appNo}: ${r!.application.applicationNumber}', p),
                  ],
                ),
              ),
              if (r != null) Ico('right', size: 16, color: p.mut),
            ],
          ),
        ),
      );
    }

    return Box(
      padding: const EdgeInsets.all(20),
      child: Gap(12, [
        Align(alignment: Alignment.centerLeft, child: IconTile(ok == 0 ? 'info' : (queued ? 'clock' : 'check'))),
        Text(
          ok == 0 ? s.l.doneNoneT : (left > 0 ? s.l.doneSomeT(ok, d.sent.length) : (queued ? s.l.doneQueuedN(ok) : s.l.doneN(ok))),
          style: Fonts.head(size: 16, weight: FontWeight.w600, color: p.tx),
        ),
        Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [for (final id in d.sent) row(id)]),
        if (left > 0)
          CtaBtn(label: s.applying ? s.l.applying : s.l.retryFailed(left), onTap: s.applying ? null : () => s.submitApply(x))
        else
          CtaBtn(label: s.l.viewApps, onTap: () => s.go('allot')),
        if (left > 0) ...[
          Center(child: LinkBtn(s.l.managePans, s.openPans)),
          if (ok > 0) Center(child: LinkBtn(s.l.viewApps, () => s.go('allot'))),
        ],
      ]),
    );
  }

  /// Ek PAN ki galti: investor field ka naam ho to wahi, warna aam sandesh.
  String _why(Object e, AppState s) {
    if (e is ApiException && e.status == 422 && e.fields.isNotEmpty) {
      final f = ApplyDraft.fromServer(e.fields).entries.first;
      return ApplyScreen.msg(f.value, f.key, x, s) ?? s.l.errCheckFields;
    }
    return friendlyError(e, s.l);
  }
}
