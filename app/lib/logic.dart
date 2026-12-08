import 'dart:math' as math;
import 'dart:ui';

import 'api/models.dart';
import 'data/models.dart';
import 'data/sample_data.dart';
import 'format.dart';
import 'l10n/labels.dart';
import 'state.dart';
import 'theme.dart';

/// Badge colors for an IPO status.
(Color, Color) statusColors(String st, Pal p) => switch (st) {
  'open' => (p.posbg, p.pos),
  'upcoming' => (p.tint, p.acc),
  'closed' => (p.surf2, p.mut),
  _ => (p.surf2, p.tx),
};

Color gainColor(num g, Pal p) => g >= 0 ? p.pos : p.neg;

/// Display values for one IPO, the prototype's `V(x)`.
class IpoView {
  IpoView(this.x, AppState s) {
    final p = s.pal, li = s.li;
    final tt = x.sub != null ? tot(x.sub!) : null;
    segL = x.isMainboard ? s.l.mainboard : 'SME';
    stL = s.l.status(x.status);
    final (bg, fg) = statusColors(x.status, p);
    stBg = bg;
    stFg = fg;
    band = '₹${x.lo}–${x.hi}';
    dates = '${fd(x.openDate, li)} – ${fd(x.closeDate, li)}';
    sizeL = cr(x.size);
    minL = inr(x.hi * x.lot);
    closeL = x.closeDate == today ? s.l.closesToday : '${s.l.closesOn} ${fd(x.closeDate, li)}';
    subL = tt != null ? mult(tt) : '—';
    subFrac = tt != null ? math.max(6, math.min(100, tt / 6 * 100)) / 100 : 0;
    if (x.status == 'upcoming') {
      k3L = s.l.opens;
      k3V = fd(x.openDate, li);
      r1 = band;
      r2 = '${s.l.opens} ${fd(x.openDate, li)}';
    } else if (x.status == 'listed') {
      k3L = s.l.listGain;
      k3V = r1 = gainL(x.gain!);
      k3C = r1C = gainColor(x.gain!, p);
      r2 = '${s.l.stListed} ${fd(x.listDate, li)}';
    } else {
      k3L = r2 = s.l.subscription;
      k3V = r1 = subL;
    }
  }

  final Ipo x;
  String get n => x.name;
  String get ini => initials(x.name);
  late final String segL, stL, band, dates, sizeL, minL, closeL, subL, k3L, k3V, r1, r2;
  late final Color stBg, stFg;
  Color? k3C, r1C;
  late final double subFrac;
}

class CheckResult {
  CheckResult(this.st, this.val);
  final String st; // pass | fail | na
  final String val;
}

/// The seven transparent IPO checks.
List<CheckResult> runChecks(Ipo x, AppState s) {
  final m0 = x.pat[0] / x.revenue[0] * 100, m2 = x.pat[2] / x.revenue[2] * 100, fp = x.fresh / x.size * 100;
  final naV = s.l.notDisc;
  final r = x.revenue;
  String pe() {
    if (x.pe == null) return naV;
    if (x.peerPe == null) return '${jsNum(x.pe!)}x · $naV';
    return '${jsNum(x.pe!)}x vs ${jsNum(x.peerPe!)}x';
  }

  return [
    CheckResult(r[2] > r[1] && r[1] > r[0] ? 'pass' : 'fail', 'FY24 ${cr(r[0])} → FY26 ${cr(r[2])}'),
    CheckResult(
      x.pat.every((v) => v > 0) ? 'pass' : 'fail',
      '${x.pat.map((v) => '${v < 0 ? '−' : ''}₹${localeIn(v.abs())}').join(' · ')} Cr',
    ),
    CheckResult(m2 > m0 ? 'pass' : 'fail', '${pctS(m0)} → ${pctS(m2)}'),
    CheckResult(x.de == null ? 'na' : (x.de! < 1 ? 'pass' : 'fail'), x.de == null ? naV : '${jsNum(x.de!)}x'),
    CheckResult(fp >= 50 ? 'pass' : 'fail', '${pctS(fp)} ${s.l.fresh.toLowerCase()}'),
    CheckResult(x.promoter >= 50 ? 'pass' : 'fail', pctS(x.promoter)),
    CheckResult(x.pe == null || x.peerPe == null ? 'na' : (x.pe! <= x.peerPe! ? 'pass' : 'fail'), pe()),
  ];
}

int passedCount(Ipo x, AppState s) => runChecks(x, s).where((c) => c.st == 'pass').length;

String scoreLabel(int p, AppState s) => s.li == 1 ? '7 में से $p जाँच पास' : '$p of 7 checks passed';

/// Up to four risks that apply to this IPO.
List<String> risksFor(Ipo x, AppState s) {
  final fp = x.fresh / x.size * 100;
  return [
    if (x.pat.any((v) => v < 0)) 'loss',
    if (x.de != null && x.de! >= 1) 'debt',
    if (fp < 50) 'ofs',
    if (x.pe != null && x.peerPe != null && x.pe! > x.peerPe!) 'pe',
    if (!x.isMainboard) 'sme',
    'conc',
    'reg',
  ].take(4).map((k) => s.L(kRisks[k]!)).toList();
}

/// Demo allotment result for a PAN: a(llotted), n(ot allotted) or x (no application).
String resultOf(SavedPan pan, Ipo ipo) {
  final r = kResults[pan.id]?[ipo.id];
  if (r != null) return r;
  final h = (pan.pan + ipo.id).codeUnits.fold<int>(0, (a, c) => a + c) % 4;
  return h == 0
      ? 'a'
      : h == 3
      ? 'x'
      : 'n';
}

class CalEvent {
  CalEvent(this.date, this.k, this.ipo);
  final String date, k; // k: o | c | a | l
  final Ipo ipo;
}

final List<CalEvent> _unsorted = [
  for (final i in kIpos)
    for (final k in ['o', 'c', 'a', 'l']) CalEvent(i.dateOf(k), k, i),
];

/// All IPO events by date; ties keep data order (Dart's sort is not stable).
final List<CalEvent> kEvents = [..._unsorted]
  ..sort((a, b) {
    final c = a.date.compareTo(b.date);
    return c != 0 ? c : _unsorted.indexOf(a) - _unsorted.indexOf(b);
  });

/// API IPO ke display values (list card, rows, detail header).
class SummaryView {
  SummaryView(this.x, AppState s) {
    final p = s.pal, li = s.li;
    segL = x.isSme ? 'SME' : s.l.mainboard;
    stL = s.l.status(x.status);
    final (bg, fg) = statusColors(x.status, p);
    stBg = bg;
    stFg = fg;
    band = bandOf(x.priceMin, x.priceMax);
    final o = x.openDate, c = x.closeDate;
    dates = o == null || c == null ? s.l.datesTba : '${fd(o, li)} – ${fd(c, li)}';
    minL = rupees(x.minInvestment);
    lotL = x.lotSize == null ? '—' : '${localeIn(x.lotSize!)} ${s.l.shares}';
    when = switch (x.status) {
      'upcoming' when o != null => '${s.l.opens} ${fd(o, li)}',
      'open' when c != null => c == s.today ? s.l.closesToday : '${s.l.closesOn} ${fd(c, li)}',
      'listed' when x.expectedListingDate != null => '${s.l.stListed} ${fd(x.expectedListingDate!, li)}',
      'closed' when x.expectedAllotmentDate != null => '${s.l.eAllot} ${fd(x.expectedAllotmentDate!, li)}',
      _ => stL,
    };
  }

  final IpoSummary x;
  String get ini => initials(x.companyName.isEmpty ? '?' : x.companyName);
  late final String segL, stL, band, dates, minL, lotL, when;
  late final Color stBg, stFg;
}
