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
  String? panId;
  String dep = 'CDSL';
  final price = TextEditingController(), name = TextEditingController(), dp = TextEditingController();
  final bo = TextEditingController(), upi = TextEditingController();

  /// Field → galti ka code (form ke keys: qty, price, pan, name, dep, dp, bo, upi, general).
  Map<String, String> errs = {};

  /// Server ka koi aur error (friendlyError se dikhta hai).
  Object? error;

  /// Kamyaab apply ka nateeja.
  ApplyResult? result;

  void dispose() {
    for (final c in [price, name, dp, bo, upi]) {
      c.dispose();
    }
  }

  /// Saved PAN chuna: naam aur demat bhar do (user badal sakta hai).
  void pick(SavedPan p) {
    panId = p.id;
    name.text = _nameOk.hasMatch(p.name) ? p.name : '';
    if (p.hasDemat) {
      dep = p.depository!;
      dp.text = p.dpId ?? '';
      bo.text = p.boId ?? '';
    }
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

  static final _pan = RegExp(r'^[A-Z]{5}[0-9]{4}[A-Z]$');
  static final _upi = RegExp(r'^[A-Za-z0-9._-]{2,40}@[A-Za-z][A-Za-z0-9]{1,19}$');
  static final _nameOk = RegExp(r"^[A-Za-z][A-Za-z .']{0,49}$");

  /// Bhejne se pehle wahi jaanch jo backend karta hai (validate.go, investor.go).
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
    final pan = pans.where((p) => p.id == panId).firstOrNull?.pan;
    if (pan == null) {
      e['pan'] = 'required';
    } else if (!_pan.hasMatch(pan)) {
      e['pan'] = 'invalid_pan';
    } else if (pan[3] != 'P') {
      e['pan'] = 'pan_not_individual';
    }
    if (!_nameOk.hasMatch(name.text.trim())) e['name'] = 'invalid_client_name';
    if (dep == 'NSDL' && !PanRules.nsdlDp.hasMatch(dp.text)) e['dp'] = 'invalid_dp_id';
    final boOk = dep == 'NSDL' ? PanRules.nsdlClient.hasMatch(bo.text) : PanRules.cdslBo.hasMatch(bo.text);
    if (!boOk) e['bo'] = 'invalid_client_ben_id';
    final u = upi.text.trim();
    if (u.length > 45 || !_upi.hasMatch(u)) e['upi'] = 'invalid_upi';
    return e;
  }

  ApplyRequest request(IpoSummary x, List<SavedPan> pans) => ApplyRequest(
    ipoId: x.id,
    bids: [BidInput(quantity: qty(x), atCutOff: cutOff, price: cutOff ? null : priceValue)],
    investor: InvestorInput(
      pan: pans.firstWhere((p) => p.id == panId).pan,
      depository: dep,
      dpId: dep == 'NSDL' ? dp.text : null,
      clientBenId: bo.text,
      upi: upi.text.trim(),
      clientName: name.text.trim(),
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
