import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../api/models.dart';
import '../apply/apply_draft.dart';
import '../form.dart';
import '../format.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'applications.dart' show appHint;
import 'login.dart';

/// Apply (UPI): lots, price ya cut-off, saved PAN, demat, UPI. Phone lock ke baad bhejte hain.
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
    if (d.result != null) return page([_Done(d.result!)]);
    if (d.lots == 0) {
      d.lots = ApplyDraft.minLots(x); // pehli baar: minimum bid
    }

    final v = SummaryView(x, s), lot = x.lotSize ?? 1, minLots = ApplyDraft.minLots(x);
    String? err(String k) => _msg(d.errs[k], k, x, d, s);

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

    final amount = d.amount(x);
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
      section(s.l.investorT, [
        if (s.pans.isEmpty) caption(s.l.noPanApply, p),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final pn in s.pans) Chip2(label: '${pn.name} · ${pn.masked}', on: d.panId == pn.id, onTap: () => s.set(() => d.pick(pn))),
          ],
        ),
        if (err('pan') != null) Text(err('pan')!, style: Fonts.body(size: 12, color: p.neg)),
        Align(alignment: Alignment.centerLeft, child: LinkBtn(s.l.managePans, s.openPans)),
        LabeledField(label: s.l.nameOnPan, controller: d.name, hint: s.l.nameOnPanPh, error: err('name')),
        SegTabs(items: const [('CDSL', 'CDSL'), ('NSDL', 'NSDL')], cur: d.dep, onPick: (k) => s.set(() => d.dep = k)),
        if (d.dep == 'NSDL')
          LabeledField(
            label: s.l.dpId,
            controller: d.dp,
            hint: 'IN301234',
            maxLength: 8,
            mono: true,
            formatters: [UpperAlnum(8)],
            error: err('dp'),
          ),
        LabeledField(
          label: d.dep == 'NSDL' ? s.l.clientId : s.l.boId,
          controller: d.bo,
          hint: d.dep == 'NSDL' ? '12345678' : '1234567890123456',
          maxLength: d.dep == 'NSDL' ? 8 : 16,
          mono: true,
          keyboard: TextInputType.number,
          formatters: [FilteringTextInputFormatter.digitsOnly],
          error: err('bo'),
        ),
        LabeledField(
          label: s.l.upiL,
          controller: d.upi,
          hint: 'name@bank',
          keyboard: TextInputType.emailAddress,
          maxLength: 45,
          help: s.l.upiHint,
          error: err('upi'),
        ),
      ]),
      if (err('general') != null) Text(err('general')!, style: Fonts.body(size: 12, color: p.neg)),
      if (d.error != null) ErrorBox(d.error!, compact: true),
      CtaBtn(
        label: s.applying ? s.l.applying : (amount == null ? s.l.applyT : s.l.applyFor(rupees(amount))),
        onTap: s.applying ? null : () => s.submitApply(x),
      ),
      caption(s.l.applyLockNote, p, align: TextAlign.center),
    ]);
  }

  /// Galti ka code → saaf sandesh (client aur server dono ke codes).
  static String? _msg(String? code, String field, IpoSummary x, ApplyDraft d, AppState s) {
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
      'invalid_client_ben_id' => d.dep == 'NSDL' ? l.errNsdlClient : l.errCdslBo,
      'invalid_upi' => l.fUpi,
      _ => l.errCheckFields,
    };
  }
}

/// 201 submitted / 202 queued / 200 replay ka nateeja.
class _Done extends StatelessWidget {
  const _Done(this.r);
  final ApplyResult r;

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, a = r.application;
    final queued = a.status == 'queued', keep = s.draftPan;
    return Box(
      padding: const EdgeInsets.all(20),
      child: Gap(12, [
        Align(alignment: Alignment.centerLeft, child: IconTile(queued ? 'clock' : 'check')),
        Text(
          queued ? s.l.doneQueuedT : s.l.doneT,
          style: Fonts.head(size: 16, weight: FontWeight.w600, color: p.tx),
        ),
        Text(appHint(a, s), style: Fonts.body(color: p.tx)),
        if (a.applicationNumber != null) caption('${s.l.appNo}: ${a.applicationNumber}', p),
        if (r.replayed) caption(s.l.doneReplay, p),
        CtaBtn(label: s.l.viewApp, onTap: () => s.openApp(a.id)),
        // Agli baar dobara na likhna pade.
        if (keep != null)
          Center(
            child: LinkBtn(s.l.rememberFor(keep.name), () async {
              if ((await s.putPan(keep)).isEmpty) s.toast(s.l.panSaved);
            }),
          ),
      ]),
    );
  }
}
