import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../api/client.dart';
import '../api/models.dart';
import '../pans/pan_store.dart';

/// Apply form ka haal. AppState me rehta hai taaki Saved PANs par jaa kar lautne par bhi bacha rahe.
class ApplyDraft {
  ApplyDraft(this.ipoId);
  final String ipoId;

  int lots = 0; // 0 = abhi minimum par set nahi
  bool cutOff = true;
  final price = TextEditingController();

  /// Chune hue PAN (id). null = user ne chheda nahi: saare taiyaar PAN.
  Set<String>? picked;

  /// Field → galti ka code (form ke keys: qty, price, pan, general).
  Map<String, String> errs = {};

  /// Server ka koi aur error jo sab PAN par lagta hai (friendlyError se dikhta hai).
  Object? error;

  /// Is baar jin PAN (id) ke liye bheja; khaali = abhi form dikh raha hai.
  List<String> sent = [];

  /// PAN id → kamyaab nateeja, ya galti.
  final results = <String, ApplyResult>{};
  final failed = <String, Object>{};

  void dispose() => price.dispose();

  /// Is PAN se apply kyun nahi ho sakta (code), ya null = taiyaar. Details Saved PANs me bharte hain.
  static String? problem(SavedPan p) {
    if (!PanRules.pan.hasMatch(p.pan)) return 'invalid_pan';
    if (p.pan[3] != 'P') return 'pan_not_individual';
    if (!_nameOk.hasMatch(p.name.trim())) return 'invalid_client_name';
    if (!p.hasDemat) return 'no_demat';
    if (p.upi == null) return 'no_upi';
    return null;
  }

  /// Jin PAN se apply hoga: taiyaar aur chune hue.
  List<SavedPan> chosen(List<SavedPan> pans) => [
    for (final p in pans)
      if (problem(p) == null && (picked?.contains(p.id) ?? true)) p,
  ];

  void toggle(SavedPan p, List<SavedPan> pans) {
    final set = picked ??= {for (final c in chosen(pans)) c.id};
    set.contains(p.id) ? set.remove(p.id) : set.add(p.id);
  }

  static int minLots(IpoSummary x) {
    final lot = x.lotSize ?? 1, min = x.minBid ?? lot;
    return max(1, (min + lot - 1) ~/ lot);
  }

  int qty(IpoSummary x) => lots * (x.lotSize ?? 1);

  double? get priceValue => double.tryParse(price.text.trim());

  /// Ek share ka daam: cut-off par upar wala, warna likha hua.
  double? perShare(IpoSummary x) => cutOff ? x.priceMax : priceValue;

  double? amount(IpoSummary x) {
    final p = perShare(x);
    return p == null ? null : p * qty(x);
  }

  static final _nameOk = RegExp(r"^[A-Za-z][A-Za-z .']{0,49}$");

  /// Bhejne se pehle wahi jaanch jo backend karta hai (validate.go). PAN ki jaanch [problem] me.
  Map<String, String> check(IpoSummary x, List<SavedPan> pans) {
    final e = <String, String>{};
    final lot = x.lotSize ?? 1, q = qty(x);
    if (q < (x.minBid ?? lot)) e['qty'] = 'below_min_bid_quantity';
    if (q % lot != 0) e['qty'] = 'not_multiple_of_lot';
    if (!cutOff) {
      final p = priceValue, lo = x.priceMin, hi = x.priceMax;
      if (p == null || p <= 0) {
        e['price'] = 'invalid_price';
      } else if ((lo != null && p < lo) || (hi != null && p > hi)) {
        e['price'] = 'outside_price_band';
      }
    }
    if (chosen(pans).isEmpty) e['pan'] = 'required';
    return e;
  }

  /// Ek PAN ki application: bid sabki ek jaisi, investor us PAN ke saved details.
  ApplyRequest request(IpoSummary x, SavedPan p) => ApplyRequest(
    ipoId: x.id,
    bids: [BidInput(quantity: qty(x), atCutOff: cutOff, price: cutOff ? null : priceValue)],
    investor: InvestorInput(
      pan: p.pan,
      depository: p.depository!,
      dpId: p.depository == 'NSDL' ? p.dpId : null,
      clientBenId: p.boId!,
      upi: p.upi!,
      clientName: p.name.trim(),
    ),
  );

  /// Server ke 422 fields → form ke keys.
  static Map<String, String> fromServer(List<FieldError> fields) {
    String key(String f) => switch (f) {
      _ when f.endsWith('.quantity') || f == 'bids' => 'qty',
      _ when f.endsWith('.price') || f.endsWith('.at_cut_off') => 'price',
      'investor.pan' => 'pan',
      'investor.client_name' => 'name',
      'investor.depository' => 'dep',
      'investor.dp_id' => 'dp',
      'investor.client_ben_id' => 'bo',
      'investor.upi' => 'upi',
      _ => 'general',
    };
    return {for (final f in fields.reversed) key(f.field): f.code};
  }
}

/// Idempotency-Key: 32 hex akshar, secure random (backend: 8–64, A-Z a-z 0-9 _ -).
String newIdemKey([Random? r]) {
  final rnd = r ?? Random.secure();
  return List.generate(16, (_) => rnd.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
}

/// Body ka chhota fingerprint (FNV-1a 32-bit): wahi body = wahi key. Body memory me nahi rakhte.
String bodySig(String json) {
  var h = 0x811c9dc5;
  for (final c in json.codeUnits) {
    h = ((h ^ c) * 0x01000193) & 0xffffffff;
  }
  return '${json.length}-$h';
}
