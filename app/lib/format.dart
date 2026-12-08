/// Number and date formatting that matches the prototype's JavaScript output.
library;

import 'data/sample_data.dart';

const today = '2026-12-03';

/// JS-style number to string: 148 → "148", 0.82 → "0.82", 2.0 → "2".
String jsNum(num n) => n == n.roundToDouble() ? n.round().toString() : n.toString();

/// `Number.toLocaleString('en-IN')`: Indian digit grouping (1,23,456.7).
String localeIn(num n) {
  final neg = n < 0;
  final a = n.abs();
  final whole = a.truncate();
  var frac = '';
  if (a != whole) {
    frac = (a - whole).toStringAsFixed(3).substring(1).replaceFirst(RegExp(r'0+$'), '');
    if (frac == '.') frac = '';
  }
  final s = whole.toString();
  String grouped;
  if (s.length <= 3) {
    grouped = s;
  } else {
    final head = s.substring(0, s.length - 3);
    final parts = <String>[];
    for (var i = head.length; i > 0; i -= 2) {
      parts.insert(0, head.substring(i - 2 < 0 ? 0 : i - 2, i));
    }
    grouped = '${parts.join(',')},${s.substring(s.length - 3)}';
  }
  return '${neg ? '-' : ''}$grouped$frac';
}

String inr(num n) => '₹${localeIn(n)}';
String cr(num n) => '${inr(n)} Cr';
String mult(num n) => '${n.toStringAsFixed(2)}x';
String pctS(num n) => '${jsNum((n * 10).round() / 10)}%';
String gainL(num g) => '${g > 0 ? '+' : ''}${g.toStringAsFixed(1)}%';

/// Weighted total subscription from [QIB, NII, Retail].
double tot(List<num> sub) => ((sub[0] * 0.5 + sub[1] * 0.15 + sub[2] * 0.35) * 100).round() / 100;

/// '2026-12-04' → '4 Dec' (or Hindi month).
String fd(String iso, int li) {
  final p = iso.split('-').map(int.parse).toList();
  return '${p[2]} ${kMon[li][p[1] - 1]}';
}

String initials(String name) => name.split(' ').where((w) => w.isNotEmpty).take(2).map((w) => w[0]).join();

String pad2(int n) => n < 10 ? '0$n' : '$n';

String maskPan(String p) => '${p.substring(0, 2)}••••••${p.substring(p.length - 2)}';

final _appStart = DateTime.now();

/// Sample data 3 Dec 2026 par ruka hai: MOCK me ghadi us din dopahar 12 baje (IST) se chalti hai.
DateTime demoNow() => DateTime.utc(2026, 12, 3, 6, 30).add(DateTime.now().difference(_appStart));

/// App ki ghadi: asli mode me DateTime.now, MOCK me [demoNow] (AppState set karta hai).
DateTime Function() appNow = DateTime.now;

const _ist = Duration(hours: 5, minutes: 30);

/// Kisi pal ka IST wala date/time (fields IST ke; timezone ka naam nahi).
DateTime ist(DateTime t) => t.toUtc().add(_ist);

/// Aaj ki tareekh IST me, '2026-12-09'.
String istToday() => fdIso(ist(appNow()));

/// IST me [iso] din ka [hour]:[minute] (asli pal, UTC me).
DateTime istAt(String iso, int hour, [int minute = 0]) {
  final d = DateTime.parse(iso);
  return DateTime.utc(d.year, d.month, d.day, hour, minute).subtract(_ist);
}

/// When bidding opens (10:00 IST) or closes (17:00 IST) on an ISO date.
DateTime biddingOpens(String iso) => istAt(iso, 10);
DateTime biddingCloses(String iso) => istAt(iso, 17);

/// Price/paisa: poora ho to bina decimal, warna 2 decimal ('100.50'), Indian grouping.
String money(num v) {
  if (v == v.roundToDouble()) return localeIn(v.round());
  final s = v.abs().toStringAsFixed(2), dot = s.indexOf('.');
  return '${v < 0 ? '-' : ''}${localeIn(int.parse(s.substring(0, dot)))}${s.substring(dot)}';
}

String rupees(num? v) => v == null ? '—' : '₹${money(v)}';

/// Price band '₹95–100.50'; ek hi ho to woh; dono null to '—'.
String bandOf(num? lo, num? hi) {
  if (lo == null && hi == null) return '—';
  if (lo == null || hi == null || lo == hi) return '₹${money((lo ?? hi)!)}';
  return '₹${money(lo)}–${money(hi)}';
}

/// Bade number chhote: 1.25 Cr, 48 L, 9,500.
String shortNum(num n) {
  String two(double x) => x.toStringAsFixed(2).replaceFirst(RegExp(r'\.?0+$'), '');
  if (n >= 1e7) return '${two(n / 1e7)} Cr';
  if (n >= 1e5) return '${two(n / 1e5)} L';
  return localeIn(n.round());
}

/// ₹ me bade amount: ₹1,240 Cr / ₹48 L.
String rupeesShort(num n) => '₹${shortNum(n)}';

/// 1d 04h 32m 05s (days are left out when zero).
String countdownLabel(Duration d) {
  final dd = d.inDays, h = d.inHours % 24, m = d.inMinutes % 60, sec = d.inSeconds % 60;
  return '${dd > 0 ? '${dd}d ' : ''}${pad2(h)}h ${pad2(m)}m ${pad2(sec)}s';
}

/// DateTime → '2026-12-09'.
String fdIso(DateTime d) => '${d.year}-${pad2(d.month)}-${pad2(d.day)}';

/// ISO timestamp → IST '8 Dec, 4:00 PM'.
String fdTime(String isoTs) {
  final t = DateTime.tryParse(isoTs);
  if (t == null) return isoTs;
  final d = ist(t), h = d.hour % 12 == 0 ? 12 : d.hour % 12;
  return '${d.day} ${kMon[0][d.month - 1]}, $h:${pad2(d.minute)} ${d.hour < 12 ? 'AM' : 'PM'}';
}
