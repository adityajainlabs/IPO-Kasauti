/// An IPO and its RHP figures. Field names follow the prototype's sample data.
class Ipo {
  const Ipo(
    this.id,
    this.name,
    this.seg, // 'M' mainboard, 'S' SME
    this.status, // open | upcoming | closed | listed
    this.openDate,
    this.closeDate,
    this.allotDate,
    this.listDate,
    this.lo,
    this.hi,
    this.lot,
    this.size, // ₹ crore
    this.fresh, // ₹ crore
    this.registrar,
    this.revenue, // FY24..FY26, ₹ crore
    this.pat, // FY24..FY26, ₹ crore
    this.debt,
    this.de,
    this.promoter,
    this.pe,
    this.peerPe,
    this.sub, // [QIB, NII, Retail] subscription multiples
    this.days,
    this.gain, // listing gain %
    this.about, // [English, Hindi]
  );

  final String id, name, seg, status, openDate, closeDate, allotDate, listDate, registrar;
  final num lo, hi, lot, size, fresh, debt, promoter;
  final num? de, pe, peerPe, gain;
  final List<num> revenue, pat;
  final List<num>? sub;
  final int days;
  final List<String> about;

  bool get isMainboard => seg == 'M';

  /// The date of an event kind: o(pen), c(lose), a(llotment), l(isting).
  String dateOf(String k) => switch (k) {
    'o' => openDate,
    'c' => closeDate,
    'a' => allotDate,
    _ => listDate,
  };
}

class CheckDef {
  const CheckDef({required this.t, required this.e});
  final List<String> t, e;
}

class Notif {
  const Notif({required this.id, required this.cat, required this.ipo, required this.title, required this.body, required this.time});
  final String id, cat, ipo;
  final List<String> title, body, time;
}

class SavedPan {
  const SavedPan(this.id, this.name, this.pan);
  final String id, name, pan;
}
