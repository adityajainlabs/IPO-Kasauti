import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../form.dart';
import '../pans/pan_store.dart';
import '../state.dart';
import '../theme.dart';
import '../widgets.dart';

/// Family PANs: sirf is phone me (secure storage). Add, edit, delete. Server par sirf apply ke andar.
class PansScreen extends StatefulWidget {
  const PansScreen({super.key});

  @override
  State<PansScreen> createState() => _PansScreenState();
}

class _PansScreenState extends State<PansScreen> {
  /// null = form band; '' = naya PAN; warna us PAN ki id.
  String? editing;
  String? confirmDelete;
  String dep = '';
  Map<String, String> errs = const {};
  bool saving = false;
  final name = TextEditingController(), pan = TextEditingController(), dp = TextEditingController(), bo = TextEditingController();
  final upi = TextEditingController();

  @override
  void dispose() {
    for (final c in [name, pan, dp, bo, upi]) {
      c.dispose();
    }
    super.dispose();
  }

  void open(SavedPan? x) => setState(() {
    editing = x?.id ?? '';
    confirmDelete = null;
    errs = const {};
    name.text = x?.name ?? '';
    pan.text = x?.pan ?? '';
    dep = x?.depository ?? '';
    dp.text = x?.dpId ?? '';
    bo.text = x?.boId ?? '';
    upi.text = x?.upi ?? '';
  });

  Future<void> save(AppState s) async {
    final id = editing!.isEmpty ? 'p${DateTime.now().microsecondsSinceEpoch}' : editing!;
    final x = SavedPan(
      id,
      name.text.trim(),
      pan.text,
      depository: dep.isEmpty ? null : dep,
      dpId: dep == 'NSDL' ? dp.text : null,
      boId: dep.isEmpty ? null : bo.text,
      upi: upi.text.trim().isEmpty ? null : upi.text.trim(),
    );
    setState(() => saving = true);
    final e = await s.putPan(x);
    if (!mounted) return;
    setState(() {
      saving = false;
      errs = e;
      if (e.isEmpty) editing = null;
    });
    if (e.isEmpty) s.toast(s.l.panSaved);
  }

  String? msg(AppState s, String field) => switch ((field, errs[field])) {
    (_, null) => null,
    ('name', _) => s.l.errName,
    ('pan', 'duplicate') => s.l.errDup,
    ('pan', _) => s.l.errPan,
    ('dp_id', _) => s.l.errDpId,
    ('bo_id', _) => dep == 'NSDL' ? s.l.errNsdlClient : s.l.errCdslBo,
    ('upi', _) => s.l.fUpi,
    _ => null,
  };

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    final topBorder = BoxDecoration(
      border: Border(top: BorderSide(color: p.line)),
    );

    Widget iconBtn(String icon, String label, VoidCallback onTap) => Btn(
      label: label,
      onTap: onTap,
      child: SizedBox(
        width: 44,
        height: 44,
        child: Center(child: Ico(icon, size: 16, color: p.mut)),
      ),
    );

    Widget row(SavedPan x) => Container(
      padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
      decoration: topBorder,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Ini(x.name.isEmpty ? '?' : x.name[0].toUpperCase(), radius: 20, fontSize: 14),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      x.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Fonts.head(weight: FontWeight.w600, color: p.tx),
                    ),
                    Text(
                      '${x.masked}${x.hasDemat ? ' · ${x.depository}' : ''}${x.upi == null ? '' : ' · ${x.upi}'}',
                      style: Fonts.body(size: 12, weight: FontWeight.w500, spacing: 1.04, color: p.mut),
                    ),
                    // Demat ya UPI nahi: is PAN se apply nahi hoga.
                    if (!x.hasDemat || x.upi == null) Text(s.l.panIncomplete, style: Fonts.body(size: 12, color: p.neg)),
                  ],
                ),
              ),
              iconBtn('edit', '${s.l.edit} ${x.name}', () => open(x)),
              iconBtn('trash', '${s.l.remove} ${x.name}', () => setState(() => confirmDelete = x.id)),
            ],
          ),
          if (confirmDelete == x.id)
            FadeIn(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(0, 8, 8, 8),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(s.l.removeQ(x.name), style: Fonts.body(size: 12, color: p.tx)),
                    ),
                    LinkBtn(s.l.cancel, () => setState(() => confirmDelete = null)),
                    const SizedBox(width: 8),
                    LinkBtn(s.l.remove, () async {
                      await s.deletePan(x.id);
                      if (mounted) setState(() => confirmDelete = null);
                    }, color: p.neg),
                  ],
                ),
              ),
            ),
        ],
      ),
    );

    Widget form() => FadeIn(
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: topBorder,
        child: Gap(14, [
          Text(editing!.isEmpty ? s.l.addPan : s.l.editPan, style: Fonts.head(size: 14, color: p.tx)),
          LabeledField(label: s.l.nameL, controller: name, hint: s.l.namePh, error: msg(s, 'name')),
          LabeledField(
            label: s.l.panL,
            controller: pan,
            hint: 'ABCDE1234F',
            maxLength: 10,
            mono: true,
            formatters: [UpperAlnum(10)],
            error: msg(s, 'pan'),
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                s.l.dematOpt,
                style: Fonts.body(size: 12, weight: FontWeight.w600, color: p.mut),
              ),
              const SizedBox(height: 6),
              SegTabs(items: [('', s.l.none), ('NSDL', 'NSDL'), ('CDSL', 'CDSL')], cur: dep, onPick: (k) => setState(() => dep = k)),
            ],
          ),
          if (dep == 'NSDL')
            LabeledField(
              label: s.l.dpId,
              controller: dp,
              hint: 'IN301234',
              maxLength: 8,
              mono: true,
              formatters: [UpperAlnum(8)],
              error: msg(s, 'dp_id'),
            ),
          if (dep.isNotEmpty)
            LabeledField(
              label: dep == 'NSDL' ? s.l.clientId : s.l.boId,
              controller: bo,
              hint: dep == 'NSDL' ? '12345678' : '1234567890123456',
              maxLength: dep == 'NSDL' ? 8 : 16,
              mono: true,
              keyboard: TextInputType.number,
              formatters: [FilteringTextInputFormatter.digitsOnly],
              error: msg(s, 'bo_id'),
            ),
          LabeledField(
            label: s.l.upiOpt,
            controller: upi,
            hint: 'name@bank',
            keyboard: TextInputType.emailAddress,
            maxLength: 45,
            help: s.l.upiSaveHint,
            error: msg(s, 'upi'),
          ),
          Row(
            children: [
              Expanded(
                flex: 10,
                child: Btn(
                  onTap: () => setState(() => editing = null),
                  child: Container(
                    height: 48,
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(6),
                      border: Border.all(color: p.line),
                    ),
                    child: Text(s.l.cancel, style: Fonts.head(color: p.tx)),
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                flex: 14,
                child: CtaBtn(label: s.l.save, onTap: saving ? null : () => save(s)),
              ),
            ],
          ),
        ]),
      ),
    );

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      child: Gap(16, [
        BackHeader(title: s.l.savedPans, onBack: () => s.go(s.pBack)),
        Container(
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
          decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(6)),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Ico('lock', size: 16, color: p.acc),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(s.l.pansPrivacy, style: Fonts.body(size: 12, color: p.tx)),
              ),
            ],
          ),
        ),
        Box(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(s.l.savedPans, style: Fonts.head(color: p.tx)),
                    ),
                    Text(
                      '${s.pans.length} PAN',
                      style: Fonts.body(size: 12, weight: FontWeight.w600, color: p.mut),
                    ),
                  ],
                ),
              ),
              if (!s.pansReady) const Padding(padding: EdgeInsets.all(12), child: LoadingCards(n: 1, height: 48)),
              ...s.pans.map(row),
              if (s.pansReady && s.pans.isEmpty)
                Container(
                  padding: const EdgeInsets.symmetric(vertical: 24, horizontal: 24),
                  decoration: topBorder,
                  child: Column(
                    children: [
                      Text(
                        s.l.noPanT,
                        textAlign: TextAlign.center,
                        style: Fonts.head(size: 14, color: p.tx),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        s.l.noPanB2,
                        textAlign: TextAlign.center,
                        style: Fonts.body(size: 12, color: p.mut),
                      ),
                    ],
                  ),
                ),
              if (editing != null)
                form()
              else
                Btn(
                  onTap: () => open(null),
                  child: Container(
                    constraints: const BoxConstraints(minHeight: 52),
                    padding: const EdgeInsets.symmetric(horizontal: 16),
                    decoration: topBorder,
                    child: Row(
                      children: [
                        Ico('plus', size: 16, color: p.acc),
                        const SizedBox(width: 12),
                        Text(s.l.addPan, style: Fonts.head(color: p.acc)),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        ),
      ]),
    );
  }
}
