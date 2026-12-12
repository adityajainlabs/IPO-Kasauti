import 'dart:math' as math;

import '../data/models.dart';
import '../data/sample_data.dart';
import 'client.dart';
import 'models.dart';
import 'repo.dart';

/// MOCK=true aur tests: prototype ka sample data, API ke JSON dhaanche me (wahi parsing chalti hai).
/// Applications memory me rehti hain; NSE ya backend se kuch nahi.
class MockRepo implements Repo {
  MockRepo({this.latency = const Duration(milliseconds: 250)});

  /// Loading dikhane ke liye nakli deri (tests me zero).
  final Duration latency;

  final _apps = <Application>[];
  final _keys = <String, (String, Application)>{}; // idempotency key -> (body, application)
  var _seq = 0;

  Future<T> _later<T>(T Function() f) async {
    if (latency > Duration.zero) await Future<void>.delayed(latency);
    return f();
  }

  static int _rank(String st) => const ['open', 'upcoming', 'closed', 'listed', 'archived'].indexOf(st);

  /// Prototype IPO → `GET /ipos/{id}` jaisa JSON.
  static Map<String, dynamic> json(Ipo x, {bool detail = false}) {
    final sme = !x.isMainboard;
    final minBid = sme ? x.lot.toInt() * 2 : x.lot.toInt();
    final shares = (x.size * 1e7 / x.hi).round();
    return {
      'id': x.id,
      'company_name': x.name,
      'symbol': x.name.split(' ').first.toUpperCase(),
      'board': sme ? 'sme' : 'mainboard',
      'status': x.status,
      'price_min': x.lo,
      'price_max': x.hi,
      'lot_size': x.lot,
      'min_bid_quantity': minBid,
      'open_date': x.openDate,
      'close_date': x.closeDate,
      'issue_size_shares': shares,
      'min_investment': x.hi * minBid,
      'registrar_name': x.registrar,
      'expected_allotment_date': x.allotDate,
      'expected_listing_date': x.listDate,
      if (detail) ...{
        'isin': null,
        'issue_type': 'ipo',
        'issue_price': x.status == 'listed' ? x.hi : null,
        'face_value': 10,
        'fresh_issue_shares': null,
        'ofs_shares': null,
        'fresh_issue_amount': x.fresh * 1e7,
        'ofs_amount': (x.size - x.fresh) * 1e7,
        'pricing_method': 'Book Building',
        'allotment_date': x.status == 'listed' ? x.allotDate : null,
        'listing_date': x.status == 'listed' ? x.listDate : null,
        'registrar': x.registrar.split(' ').first.toUpperCase(),
        'lead_managers': 'Meridian Capital Advisors',
        'rhp_url': null,
        'updated_at': '2026-12-03T17:00:00+05:30',
      },
    };
  }

  static Ipo _find(String id) => kIpos.firstWhere((i) => i.id == id, orElse: () => throw const ApiException(404, 'not_found'));

  @override
  Future<IpoPage> ipos({List<String> status = const [], String? board, String? q, String? cursor, int limit = 20}) => _later(() {
    final ql = q?.trim().toLowerCase() ?? '';
    final st = status.isEmpty ? (ql.isEmpty ? const ['open', 'upcoming', 'closed'] : const <String>[]) : status;
    final all =
        kIpos
            .where(
              (x) =>
                  (st.isEmpty || st.contains(x.status)) &&
                  (board == null || (board == 'sme') != x.isMainboard) &&
                  (ql.isEmpty || x.name.toLowerCase().contains(ql)),
            )
            .toList()
          ..sort((a, b) {
            final r = _rank(a.status).compareTo(_rank(b.status));
            if (r != 0) return r;
            final asc = a.status == 'open' || a.status == 'upcoming';
            return asc ? a.openDate.compareTo(b.openDate) : b.openDate.compareTo(a.openDate);
          });
    final from = int.tryParse(cursor ?? '') ?? 0, to = math.min(from + limit, all.length);
    return IpoPage([for (final x in all.sublist(from, to)) IpoSummary.fromJson(json(x))], to < all.length ? '$to' : null);
  });

  @override
  Future<IpoDetail> ipo(String id) => _later(() => IpoDetail.fromJson(json(_find(id), detail: true)));

  @override
  Future<Subscription> subscription(String id) => _later(() {
    final x = _find(id), sub = x.sub;
    if (sub == null) return Subscription(ipoId: id);
    // Multiple × reserved shares (QIB 50%, NII 15%, Retail 35%) se nakli bid quantity.
    final shares = x.size * 1e7 / x.hi;
    const cats = [('QIB', 0.5, 40), ('NII', 0.15, 2600), ('RETAIL', 0.35, 1)];
    const at = '2026-12-03T17:00:00+05:30';
    return Subscription(
      ipoId: id,
      capturedAt: at,
      categories: [
        for (final (i, (c, share, perBid)) in cats.indexed)
          SubscriptionRow(
            category: c,
            quantity: (sub[i] * share * shares).round(),
            bidCount: c == 'RETAIL' ? (sub[i] * share * shares / x.lot).round() : (sub[i] * perBid).round(),
            capturedAt: at,
          ),
      ],
    );
  });

  @override
  Future<CalendarRange> calendar(String from, String to) => _later(() {
    const kinds = {'o': 'open', 'c': 'close', 'a': 'expected_allotment', 'l': 'expected_listing'};
    final days = <String, List<CalendarEvent>>{};
    for (final x in kIpos) {
      for (final MapEntry(key: k, value: ev) in kinds.entries) {
        final d = x.dateOf(k);
        if (d.compareTo(from) < 0 || d.compareTo(to) > 0) continue;
        days
            .putIfAbsent(d, () => [])
            .add(
              CalendarEvent(
                event: ev,
                ipoId: x.id,
                symbol: x.name.split(' ').first.toUpperCase(),
                companyName: x.name,
                board: x.isMainboard ? 'mainboard' : 'sme',
              ),
            );
      }
    }
    const order = ['open', 'close', 'expected_allotment', 'expected_listing'];
    final keys = days.keys.toList()..sort();
    return CalendarRange(from, to, [
      for (final d in keys)
        CalendarDay(
          d,
          days[d]!..sort((a, b) {
            final r = order.indexOf(a.event).compareTo(order.indexOf(b.event));
            return r != 0 ? r : (a.symbol ?? '').compareTo(b.symbol ?? '');
          }),
        ),
    ]);
  });

  @override
  Future<Me> me() => _later(() => const Me(userId: 'demo-user', emailMasked: 'd***@example.com', canApply: true, isAdmin: true));

  @override
  Future<List<Application>> applications() => _later(() => _apps.reversed.toList());

  @override
  Future<Application> application(String id) =>
      _later(() => _apps.firstWhere((a) => a.id == id, orElse: () => throw const ApiException(404, 'not_found')));

  @override
  Future<ApplyResult> apply(ApplyRequest req, String idempotencyKey) => _later(() {
    final body = req.toJson().toString();
    final seen = _keys[idempotencyKey];
    if (seen != null) {
      if (seen.$1 != body) throw const ApiException(422, 'idempotency_key_reused');
      return ApplyResult(200, seen.$2, replayed: true);
    }
    final x = _find(req.ipoId);
    final fields = _validate(x, req);
    if (fields.isNotEmpty) throw ApiException(422, 'validation_error', fields: fields);
    // Server jaisa: ek PAN, ek IPO me ek hi chalti application (ek account kai PAN bhej sakta hai).
    final last4 = req.investor.pan.substring(6);
    if (_apps.any((a) => a.ipoId == x.id && (a.panMasked ?? '').endsWith(last4) && const {'queued', 'submitting', 'pending', 'submitted'}.contains(a.status))) {
      throw const ApiException(409, 'application_exists');
    }
    final queued = x.status == 'upcoming';
    final amounts = [for (final b in req.bids) (b.atCutOff ? x.hi : b.price!) * b.quantity];
    final pan = req.investor.pan, upi = req.investor.upi;
    final app = Application(
      id: 'demo-app-${++_seq}',
      applicationNumber: 'DEMO${_seq.toString().padLeft(12, '0')}',
      ipoId: x.id,
      symbol: x.name.split(' ').first.toUpperCase(),
      status: queued ? 'queued' : 'submitted',
      dryRun: true,
      category: 'IND',
      caCode: 'RETAIL',
      amount: amounts.reduce(math.max).toDouble(),
      panMasked: 'XXXXXX${pan.substring(6)}',
      upiMasked: '${upi.substring(0, math.min(2, upi.length))}***${upi.contains('@') ? upi.substring(upi.indexOf('@')) : ''}',
      queuedFor: queued ? x.openDate : null,
      message: queued ? 'Will be sent when bidding opens; the UPI mandate comes then' : null,
      bids: [
        for (final (i, b) in req.bids.indexed)
          Bid(bidNo: i + 1, quantity: b.quantity, atCutOff: b.atCutOff, price: b.atCutOff ? null : b.price, amount: amounts[i].toDouble()),
      ],
      allotment: const Allotment(status: 'not_available', dryRun: true),
      createdAt: DateTime.now().toUtc().toIso8601String(),
    );
    _apps.add(app);
    _keys[idempotencyKey] = (body, app);
    return ApplyResult(queued ? 202 : 201, app);
  });

  static List<FieldError> _validate(Ipo x, ApplyRequest req) {
    final minBid = x.isMainboard ? x.lot : x.lot * 2;
    return [
      if (req.bids.isEmpty || req.bids.length > 3) const FieldError(field: 'bids', code: 'one_to_three_bids'),
      for (final (i, b) in req.bids.indexed) ...[
        if (b.quantity < minBid) FieldError(field: 'bids[$i].quantity', code: 'below_min_bid_quantity'),
        if (b.quantity % x.lot != 0) FieldError(field: 'bids[$i].quantity', code: 'not_multiple_of_lot'),
        if (!b.atCutOff && (b.price == null || b.price! < x.lo || b.price! > x.hi))
          FieldError(field: 'bids[$i].price', code: 'outside_price_band'),
      ],
    ];
  }

  @override
  Future<ApplyResult> cancel(String id) => _later(() {
    final i = _apps.indexWhere((a) => a.id == id);
    if (i < 0) throw const ApiException(404, 'not_found');
    final a = _apps[i];
    if (a.status == 'cancelled') return ApplyResult(200, a);
    // Server jaisa: queued turant cancel; baaki par abhi cancel band.
    if (a.status != 'queued') throw const ApiException(403, 'cancel_disabled');
    final c = Application.fromJson({..._toJson(a), 'status': 'cancelled'});
    _apps[i] = c;
    return ApplyResult(200, c);
  });

  @override
  Future<Allotment> allotment(String id) => _later(() {
    final a = _apps.firstWhere((a) => a.id == id, orElse: () => throw const ApiException(404, 'not_found'));
    if (a.status != 'submitted') throw const ApiException(409, 'no_allotment');
    final x = _find(a.ipoId);
    if (x.status == 'open' || x.status == 'upcoming') return const Allotment(status: 'not_available', dryRun: true);
    // dry run jaisa: pehli bid poori allot.
    final b = a.bids.first;
    final res = Allotment(
      status: 'allotted',
      allottedQuantity: b.quantity,
      price: x.hi.toDouble(),
      amount: b.quantity * x.hi.toDouble(),
      checkedAt: DateTime.now().toUtc().toIso8601String(),
      dryRun: true,
    );
    _apps[_apps.indexOf(a)] = a.withAllotment(res);
    return res;
  });

  static Map<String, dynamic> _toJson(Application a) => {
    'id': a.id,
    'application_number': a.applicationNumber,
    'ipo_id': a.ipoId,
    'symbol': a.symbol,
    'status': a.status,
    'dry_run': a.dryRun,
    'category': a.category,
    'ca_code': a.caCode,
    'amount': a.amount,
    'pan_masked': a.panMasked,
    'upi_masked': a.upiMasked,
    'queued_for': a.queuedFor,
    'created_at': a.createdAt,
    'bids': [
      for (final b in a.bids) {'bid_no': b.bidNo, 'quantity': b.quantity, 'at_cut_off': b.atCutOff, 'price': b.price, 'amount': b.amount},
    ],
  };

  // Admin: sample IPOs, series memory me.
  final _series = <String, AdminSeries>{
    'nimbus': const AdminSeries(start: 'JBL121690001', end: 'JBL121691001', next: 'JBL121690043', total: 1001, used: 42, remaining: 959),
  };

  @override
  Future<List<AdminIpo>> adminIpos() => _later(
    () => [
      for (final (id, name, sym, st) in [
        ('nimbus', 'Nimbus Precision Tools', 'NIMBUS', 'open'),
        ('aarohan', 'Aarohan Renewables', 'AAROHAN', 'open'),
        ('sahyadri', 'Sahyadri Logistics Parks', 'SAHYADRI', 'upcoming'),
      ])
        AdminIpo(id: id, companyName: name, symbol: sym, status: st, effectivePrefix: 'KAS', realApplications: _series[id]?.used ?? 0, series: _series[id]),
    ],
  );

  static final _seriesRe = RegExp(r'^([A-Z]{0,8})([0-9]{1,16})$');

  @override
  Future<void> setSeries(String ipoId, String? start, String? end) => _later(() {
    if (start == null && end == null) {
      _series.remove(ipoId);
      return;
    }
    final a = _seriesRe.firstMatch(start ?? ''), b = _seriesRe.firstMatch(end ?? '');
    final from = int.tryParse(a?[2] ?? ''), to = int.tryParse(b?[2] ?? '');
    if (a == null || b == null || a[1] != b[1] || a[2]!.length != b[2]!.length || start!.length > 16 || from == null || to == null || to < from) {
      throw const ApiException(422, 'validation_error');
    }
    _series[ipoId] = AdminSeries(start: start, end: end!, next: start, total: to - from + 1, used: 0, remaining: to - from + 1);
  });

  // Saved PANs (MOCK: memory; one PAN once, like the server).
  final _saved = <String, Map<String, dynamic>>{};

  @override
  Future<List<Map<String, dynamic>>> savedPans() => _later(() => [for (final v in _saved.values) {...v}]);

  @override
  Future<Map<String, dynamic>> putSavedPan(String id, Map<String, Object?> investor) => _later(() {
    if (_saved.entries.any((e) => e.key != id && e.value['pan'] == investor['pan'])) {
      throw const ApiException(409, 'pan_already_saved');
    }
    return _saved[id] = {...investor, 'id': id};
  });

  @override
  Future<void> deleteSavedPan(String id) => _later(() {
    if (_saved.remove(id) == null) throw const ApiException(404, 'not_found');
  });
}
