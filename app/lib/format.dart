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

String initials(String name) => name.split(' ').take(2).map((w) => w[0]).join();

String pad2(int n) => n < 10 ? '0$n' : '$n';

String maskPan(String p) => '${p.substring(0, 2)}••••••${p.substring(p.length - 2)}';

final _appStart = DateTime.now();

/// The app's clock. shortcut: the sample data is pinned to 3 Dec 2026, so time starts at noon that day
/// and then runs normally; switch to DateTime.now() once the data is live.
DateTime demoNow() => DateTime(2026, 12, 3, 12).add(DateTime.now().difference(_appStart));

/// When bidding opens (10:00) or closes (17:00) on an ISO date.
DateTime biddingOpens(String iso) => DateTime.parse(iso).add(const Duration(hours: 10));
DateTime biddingCloses(String iso) => DateTime.parse(iso).add(const Duration(hours: 17));

/// 1d 04h 32m 05s (days are left out when zero).
String countdownLabel(Duration d) {
  final dd = d.inDays, h = d.inHours % 24, m = d.inMinutes % 60, sec = d.inSeconds % 60;
  return '${dd > 0 ? '${dd}d ' : ''}${pad2(h)}h ${pad2(m)}m ${pad2(sec)}s';
}

/// DateTime → '2026-12-09'.
String fdIso(DateTime d) => '${d.year}-${pad2(d.month)}-${pad2(d.day)}';
