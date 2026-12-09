import 'package:material_ui/material_ui.dart';

import '../api/client.dart';
import '../api/errors.dart';
import '../api/models.dart';
import '../form.dart';
import '../format.dart';
import '../l10n/labels.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';
import 'login.dart';

/// Admin: har IPO ki application number series (merchant banker ki range).
class AdminScreen extends StatelessWidget {
  const AdminScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, l = s.adminIpos;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        BackHeader(title: s.l.adminT, onBack: () => s.go('profile')),
        if (!s.auth.signedIn)
          SignInCard(title: s.l.signInProfileT, body: s.l.signInProfileB)
        else ...[
          caption(s.l.adminIntro, p),
          if (l.error != null) ErrorBox(l.error!, onRetry: s.loadAdmin),
          if (l.data == null && l.loading) const LoadingCards(n: 3, height: 96),
          for (final x in l.data ?? const <AdminIpo>[]) _IpoSeries(x, key: ValueKey(x.id)),
          if (l.data != null) caption(s.l.seriesKeep, p, align: TextAlign.center),
        ],
      ]),
    );
  }
}

class _IpoSeries extends StatefulWidget {
  const _IpoSeries(this.x, {super.key});
  final AdminIpo x;

  @override
  State<_IpoSeries> createState() => _IpoSeriesState();
}

class _IpoSeriesState extends State<_IpoSeries> {
  final _first = TextEditingController(), _last = TextEditingController();
  bool _open = false, _busy = false;
  String? _err;

  @override
  void dispose() {
    _first.dispose();
    _last.dispose();
    super.dispose();
  }

  void _toggle() => setState(() {
    _open = !_open;
    _err = null;
    _first.text = widget.x.series?.start ?? '';
    _last.text = widget.x.series?.end ?? '';
  });

  Future<void> _save(AppState s, {bool remove = false}) async {
    setState(() {
      _busy = true;
      _err = null;
    });
    final e = await s.saveSeries(widget.x.id, remove ? null : _first.text.trim(), remove ? null : _last.text.trim());
    if (!mounted) return;
    setState(() {
      _busy = false;
      // 422 = range galat: saaf hidayat; baaki server ki aam galti.
      _err = e == null ? null : (e is ApiException && e.status == 422 ? s.l.errSeries : friendlyError(e, s.l));
      if (e == null) _open = false;
    });
    if (e == null) s.toast(remove ? s.l.seriesRemoved : s.l.seriesSaved);
  }

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal, x = widget.x, sr = x.series;
    Widget stat(String label, String value) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        caption(label, p),
        Text(value, style: Fonts.body(weight: FontWeight.w600, color: p.tx)),
      ],
    );
    return Box(
      padding: const EdgeInsets.all(16),
      child: Gap(12, [
        Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(x.companyName, maxLines: 1, overflow: TextOverflow.ellipsis, style: Fonts.head(size: 14, color: p.tx)),
                  caption([?x.symbol, s.l.status(x.status)].join(' · '), p),
                ],
              ),
            ),
            LinkBtn(sr == null ? s.l.seriesSet : s.l.seriesEdit, _toggle),
          ],
        ),
        if (sr == null)
          caption(s.l.seriesNone(x.effectivePrefix ?? '—'), p)
        else ...[
          Text('${sr.start} – ${sr.end}', style: Fonts.body(weight: FontWeight.w600, spacing: 0.4, color: p.tx)),
          Bar(sr.total == 0 ? 0 : sr.used / sr.total),
          Grid(
            cols: 3,
            gap: 8,
            children: [
              stat(s.l.seriesUsed, localeIn(sr.used)),
              stat(s.l.seriesLeft, localeIn(sr.remaining)),
              stat(s.l.seriesNext, sr.next ?? '—'),
            ],
          ),
          if (sr.next == null) Text(s.l.seriesDone, style: Fonts.body(size: 12, color: p.neg)),
        ],
        if (_open) ...[
          LabeledField(label: s.l.seriesFirst, controller: _first, hint: 'JBL121690001', maxLength: 16, mono: true, formatters: [UpperAlnum(16)]),
          LabeledField(label: s.l.seriesLast, controller: _last, hint: 'JBL121691001', maxLength: 16, mono: true, formatters: [UpperAlnum(16)]),
          if (_err != null) Text(_err!, style: Fonts.body(size: 12, color: p.neg)),
          CtaBtn(label: _busy ? s.l.loadingL : s.l.seriesSave, onTap: _busy ? null : () => _save(s)),
          if (sr != null) Center(child: LinkBtn(s.l.seriesRemove, () async {
            if (_busy || !await confirmDialog(context, s, s.l.seriesRemoveQ, s.l.seriesRemoveB, yes: s.l.remove, no: s.l.cancel)) return;
            await _save(s, remove: true);
          }, color: p.neg)),
        ],
      ]),
    );
  }
}
