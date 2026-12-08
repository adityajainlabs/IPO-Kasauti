import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import '../data/sample_data.dart';
import '../format.dart';
import '../logic.dart';
import '../state.dart';
import '../theme.dart';
import '../motion.dart';
import '../widgets.dart';

class AllotScreen extends StatelessWidget {
  const AllotScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final s = App.of(context), p = s.pal;
    // Registrar wala check abhi backend me nahi: asli mode me Coming soon, sample sirf MOCK me.
    if (!s.cfg.mock) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
        child: Gap(16, [PageTitle(s.l.appsTitle), ComingSoonCard(title: s.l.otherBrokerSoonT, line: s.l.otherBrokerSoonB, icon: 'allot')]),
      );
    }
    final busy = s.run.values.contains('load');
    final topBorder = BoxDecoration(
      border: Border(top: BorderSide(color: p.line)),
    );

    InputDecoration field(String hint) => InputDecoration(
      hintText: hint,
      hintStyle: Fonts.body(weight: FontWeight.w500, color: p.mut),
      filled: true,
      fillColor: p.surf2,
      isDense: true,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 15),
      counterText: '',
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: p.line),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: p.acc, width: 2),
      ),
    );
    Text label(String t) => Text(
      t,
      style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.mut),
    );

    final privacy = Container(
      padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
      decoration: BoxDecoration(color: p.tint, borderRadius: BorderRadius.circular(16)),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 36,
            height: 36,
            decoration: BoxDecoration(color: Pal.brand, borderRadius: BorderRadius.circular(12)),
            alignment: Alignment.center,
            child: const Ico('lock', size: 16, color: Pal.lav),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  s.l.privT,
                  style: Fonts.body(weight: FontWeight.w700, color: p.acc),
                ),
                const SizedBox(height: 2),
                Text(s.l.privB, style: Fonts.body(size: 12, color: p.tx)),
              ],
            ),
          ),
        ],
      ),
    );

    final saved = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                Expanded(
                  child: Text(s.l.savedPans, style: Fonts.head(size: 15, color: p.tx)),
                ),
                Text(
                  '${s.pans.length} PAN',
                  style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.mut),
                ),
              ],
            ),
          ),
          for (final pn in s.pans)
            Container(
              padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
              decoration: topBorder,
              child: Row(
                children: [
                  Ini(pn.name[0].toUpperCase(), radius: 20, fontSize: 14),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          pn.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                        ),
                        Text(
                          maskPan(pn.pan),
                          style: Fonts.body(size: 13, weight: FontWeight.w500, spacing: 1.04, color: p.mut),
                        ),
                      ],
                    ),
                  ),
                  Btn(
                    label: '${s.l.remove} ${pn.name}',
                    onTap: () => s.set(() => s.pans.remove(pn)),
                    child: SizedBox(
                      width: 44,
                      height: 44,
                      child: Center(child: Ico('trash', size: 16, color: p.mut)),
                    ),
                  ),
                ],
              ),
            ),
          if (s.pans.isEmpty)
            Container(
              padding: const EdgeInsets.symmetric(vertical: 28, horizontal: 24),
              decoration: topBorder,
              child: Column(
                children: [
                  const IconTile('profile', size: 56, radius: 18),
                  const SizedBox(height: 8),
                  Text(
                    s.l.noPanT,
                    textAlign: TextAlign.center,
                    style: Fonts.head(size: 16, color: p.tx),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    s.l.noPanB,
                    textAlign: TextAlign.center,
                    style: Fonts.body(size: 13, color: p.mut),
                  ),
                ],
              ),
            ),
          if (!s.addOpen)
            Btn(
              onTap: () => s.set(() {
                s.addOpen = true;
                s.nErr = '';
              }),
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
            )
          else
            FadeIn(
              child: Container(
                padding: const EdgeInsets.all(16),
                decoration: topBorder,
                child: Gap(12, [
                  Gap(6, [
                    label(s.l.nameL),
                    TextField(
                      controller: s.nName,
                      autocorrect: false,
                      cursorColor: p.acc,
                      style: Fonts.body(weight: FontWeight.w500, color: p.tx),
                      decoration: field(s.l.namePh),
                    ),
                  ]),
                  Gap(6, [
                    label(s.l.panL),
                    TextField(
                      controller: s.nPan,
                      autocorrect: false,
                      maxLength: 10,
                      cursorColor: p.acc,
                      textCapitalization: TextCapitalization.characters,
                      inputFormatters: [_PanFormatter()],
                      style: Fonts.body(weight: FontWeight.w700, spacing: 1.68, color: p.tx),
                      decoration: field('ABCDE1234F'),
                    ),
                  ]),
                  if (s.nErr.isNotEmpty)
                    Text(
                      s.nErr,
                      style: Fonts.body(size: 12, weight: FontWeight.w500, color: p.neg),
                    ),
                  Row(
                    children: [
                      Expanded(
                        flex: 10,
                        child: Btn(
                          onTap: s.cancelAdd,
                          child: Container(
                            height: 48,
                            alignment: Alignment.center,
                            decoration: BoxDecoration(
                              borderRadius: BorderRadius.circular(12),
                              border: Border.all(color: p.line),
                            ),
                            child: Text(s.l.cancel, style: Fonts.head(color: p.tx)),
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        flex: 14,
                        child: CtaBtn(label: s.l.save, onTap: s.savePan),
                      ),
                    ],
                  ),
                ]),
              ),
            ),
        ],
      ),
    );

    final checkBtn = Container(
      decoration: BoxDecoration(borderRadius: BorderRadius.circular(16), boxShadow: p.shadows),
      child: CtaBtn(
        label: busy
            ? s.l.checking
            : s.ran
            ? s.l.recheck
            : s.l.checkAll,
        onTap: busy || s.pans.isEmpty ? null : s.check,
        height: 56,
        radius: 16,
        fontSize: 16,
        leading: busy ? Spinner(size: 18, color: p.oncta) : null,
      ),
    );

    Widget pill(
      String text,
      Color bg,
      Color fg, {
      Widget? leading,
      EdgeInsets pad = const EdgeInsets.symmetric(vertical: 4, horizontal: 10),
    }) => Container(
      padding: pad,
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(999)),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (leading != null) ...[leading, const SizedBox(width: 6)],
          Text(
            text,
            style: Fonts.body(size: 12, weight: FontWeight.w700, color: fg, height: 1.2),
          ),
        ],
      ),
    );

    const ids = ['orbit', 'vindhya', 'mithila', 'nimbus'];
    final ipos = ids.map((id) => kIpos.firstWhere((i) => i.id == id)).toList();

    final idle = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
            child: Text(s.l.readyT, style: Fonts.head(size: 15, color: p.tx)),
          ),
          for (final ipo in ipos)
            Container(
              padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
              decoration: topBorder,
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          ipo.name,
                          style: Fonts.body(weight: FontWeight.w700, color: p.tx),
                        ),
                        caption(ipo.registrar, p),
                      ],
                    ),
                  ),
                  ipo.id == 'nimbus'
                      ? pill(s.l.pending, p.tint, p.acc, pad: const EdgeInsets.symmetric(vertical: 3, horizontal: 10))
                      : pill(s.l.declared, p.posbg, p.pos, pad: const EdgeInsets.symmetric(vertical: 3, horizontal: 10)),
                ],
              ),
            ),
        ],
      ),
    );

    final meta = {
      'a': (s.l.allotted, 'check', p.posbg, p.pos),
      'n': (s.l.notAllotted, 'x', p.negbg, p.neg),
      'x': (s.l.noApp, 'minus', p.surf2, p.mut),
    };
    final chips = {
      'load': (s.l.loading, p.surf2, p.tx),
      'done': (s.l.fetched, p.posbg, p.pos),
      'err': (s.l.unavailable, p.negbg, p.neg),
      'pend': (s.l.pending, p.tint, p.acc),
    };
    final cards = <Widget>[];
    for (final ipo in ipos) {
      final pend = ipo.id == 'nimbus', st = pend ? 'pend' : s.run[ipo.id];
      final chip = chips[st];
      Widget body = const SizedBox();
      if (st == 'load') {
        body = Column(
          children: [
            for (final _ in s.pans)
              Shimmer(
                child: Container(
                  padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
                  decoration: topBorder,
                  child: Row(
                    children: [
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [_bone(110, 12, p), const SizedBox(height: 8), _bone(76, 10, p)],
                        ),
                      ),
                      _bone(84, 24, p),
                    ],
                  ),
                ),
              ),
          ],
        );
      } else if (st == 'done') {
        body = FadeIn(
          child: Column(
            children: [
              for (final pn in s.pans)
                Builder(
                  builder: (_) {
                    final r = resultOf(pn, ipo);
                    final m = meta[r]!;
                    return Container(
                      padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
                      decoration: topBorder,
                      child: Row(
                        children: [
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  pn.name,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: Fonts.head(weight: FontWeight.w700, color: p.tx),
                                ),
                                Text(maskPan(pn.pan), style: Fonts.body(size: 12, spacing: 0.96, color: p.mut)),
                              ],
                            ),
                          ),
                          Column(
                            crossAxisAlignment: CrossAxisAlignment.end,
                            children: [
                              if (r == 'a')
                                PopIn(
                                  child: pill(m.$1, m.$3, m.$4, leading: Ico(m.$2, size: 12, stroke: 3, color: m.$4)),
                                )
                              else
                                pill(m.$1, m.$3, m.$4, leading: Ico(m.$2, size: 12, stroke: 3, color: m.$4)),
                              if (r == 'a')
                                Padding(padding: const EdgeInsets.only(top: 2), child: caption('${localeIn(ipo.lot)} ${s.l.shares}', p)),
                            ],
                          ),
                        ],
                      ),
                    );
                  },
                ),
            ],
          ),
        );
      } else if (st == 'err') {
        body = FadeIn(
          child: Container(
            padding: const EdgeInsets.all(16),
            decoration: topBorder,
            child: Gap(12, [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Ico('info', size: 16, color: p.neg),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(s.l.regDown, style: Fonts.body(size: 13, color: p.tx)),
                  ),
                ],
              ),
              Btn(
                onTap: s.retry,
                child: Container(
                  height: 44,
                  decoration: BoxDecoration(
                    color: p.surf2,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: p.line),
                  ),
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      Ico('refresh', size: 16, color: p.tx),
                      const SizedBox(width: 8),
                      Text(s.l.retry, style: Fonts.head(color: p.tx)),
                    ],
                  ),
                ),
              ),
            ]),
          ),
        );
      } else if (pend) {
        body = Container(
          padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
          decoration: topBorder,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Ico('clock', size: 16, color: p.mut),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text('${s.l.pendB} ${fd(ipo.allotDate, s.li)}.', style: Fonts.body(size: 13, color: p.mut)),
              ),
            ],
          ),
        );
      }
      cards.add(
        Box(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(ipo.name, style: Fonts.head(size: 15, color: p.tx)),
                          caption('${s.l.registrar}: ${ipo.registrar}', p),
                        ],
                      ),
                    ),
                    if (chip != null)
                      pill(
                        chip.$1,
                        chip.$2,
                        chip.$3,
                        leading: st == 'load' ? Spinner(size: 10, width: 2, color: p.acc, track: p.line, halfArc: false) : null,
                      ),
                  ],
                ),
              ),
              body,
            ],
          ),
        ),
      );
    }
    var allottedN = 0;
    for (final ipo in ipos) {
      if (s.run[ipo.id] == 'done') allottedN += s.pans.where((pn) => resultOf(pn, ipo) == 'a').length;
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      child: Gap(16, [
        PageTitle(s.l.allotTitle),
        privacy,
        saved,
        checkBtn,
        if (!s.ran) idle,
        if (s.ran)
          FadeIn(
            child: Gap(12, [
              Row(
                crossAxisAlignment: CrossAxisAlignment.baseline,
                textBaseline: TextBaseline.alphabetic,
                children: [
                  Expanded(
                    child: Text(s.l.results, style: Fonts.head(size: 16, color: p.tx)),
                  ),
                  if (!busy)
                    Text(
                      s.li == 1 ? '$allottedN अलॉटमेंट · ${s.pans.length} PAN' : '$allottedN allotted · ${s.pans.length} PANs',
                      style: Fonts.body(size: 12, weight: FontWeight.w700, color: p.acc),
                    ),
                ],
              ),
              ...cards,
              caption(s.l.demoRes, p, align: TextAlign.center),
            ]),
          ),
      ]),
    );
  }
}

Widget _bone(double w, double h, Pal p) => Container(
  width: w,
  height: h,
  decoration: BoxDecoration(color: p.surf2, borderRadius: BorderRadius.circular(h / 2)),
);

/// Uppercase letters and digits only, like the prototype's PAN input.
class _PanFormatter extends TextInputFormatter {
  @override
  TextEditingValue formatEditUpdate(TextEditingValue oldValue, TextEditingValue newValue) {
    final t = newValue.text.toUpperCase().replaceAll(RegExp('[^A-Z0-9]'), '');
    final clipped = t.length > 10 ? t.substring(0, 10) : t;
    return TextEditingValue(
      text: clipped,
      selection: TextSelection.collapsed(offset: clipped.length),
    );
  }
}
