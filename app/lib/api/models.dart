/// docs/api.md ke JSON shapes. Tareekh `YYYY-MM-DD` string hi rehti hai; paisa `double`, ginti `int`.
/// Jo field `null` ho sakta hai woh yahan bhi nullable hai.
library;

double? _d(Object? v) => v == null ? null : (v as num).toDouble();
int? _i(Object? v) => v == null ? null : (v as num).toInt();
String? _s(Object? v) => v as String?;

class IpoSummary {
  const IpoSummary({
    required this.id,
    required this.companyName,
    required this.board,
    required this.status,
    this.symbol,
    this.priceMin,
    this.priceMax,
    this.lotSize,
    this.minBidQuantity,
    this.openDate,
    this.closeDate,
    this.issueSizeShares,
    this.minInvestment,
    this.registrarName,
    this.expectedAllotmentDate,
    this.expectedListingDate,
  });

  factory IpoSummary.fromJson(Map<String, dynamic> j) => IpoSummary(
    id: j['id'] as String,
    companyName: j['company_name'] as String? ?? '',
    symbol: _s(j['symbol']),
    board: j['board'] as String? ?? 'mainboard',
    status: j['status'] as String? ?? 'upcoming',
    priceMin: _d(j['price_min']),
    priceMax: _d(j['price_max']),
    lotSize: _i(j['lot_size']),
    minBidQuantity: _i(j['min_bid_quantity']),
    openDate: _s(j['open_date']),
    closeDate: _s(j['close_date']),
    issueSizeShares: _i(j['issue_size_shares']),
    minInvestment: _d(j['min_investment']),
    registrarName: _s(j['registrar_name']),
    expectedAllotmentDate: _s(j['expected_allotment_date']),
    expectedListingDate: _s(j['expected_listing_date']),
  );

  final String id, companyName, board, status;
  final String? symbol, openDate, closeDate, registrarName, expectedAllotmentDate, expectedListingDate;
  final double? priceMin, priceMax, minInvestment;
  final int? lotSize, minBidQuantity, issueSizeShares;

  bool get isSme => board == 'sme';

  /// Kam se kam bid (shares): NSE ka min bid, warna 1 lot.
  int? get minBid => minBidQuantity ?? lotSize;
}

class IpoDetail extends IpoSummary {
  const IpoDetail({
    required super.id,
    required super.companyName,
    required super.board,
    required super.status,
    super.symbol,
    super.priceMin,
    super.priceMax,
    super.lotSize,
    super.minBidQuantity,
    super.openDate,
    super.closeDate,
    super.issueSizeShares,
    super.minInvestment,
    super.registrarName,
    super.expectedAllotmentDate,
    super.expectedListingDate,
    this.isin,
    this.issueType,
    this.issuePrice,
    this.faceValue,
    this.freshIssueShares,
    this.ofsShares,
    this.freshIssueAmount,
    this.ofsAmount,
    this.pricingMethod,
    this.allotmentDate,
    this.listingDate,
    this.registrar,
    this.leadManagers,
    this.rhpUrl,
    this.updatedAt,
  });

  factory IpoDetail.fromJson(Map<String, dynamic> j) {
    final b = IpoSummary.fromJson(j);
    return IpoDetail(
      id: b.id,
      companyName: b.companyName,
      symbol: b.symbol,
      board: b.board,
      status: b.status,
      priceMin: b.priceMin,
      priceMax: b.priceMax,
      lotSize: b.lotSize,
      minBidQuantity: b.minBidQuantity,
      openDate: b.openDate,
      closeDate: b.closeDate,
      issueSizeShares: b.issueSizeShares,
      minInvestment: b.minInvestment,
      registrarName: b.registrarName,
      expectedAllotmentDate: b.expectedAllotmentDate,
      expectedListingDate: b.expectedListingDate,
      isin: _s(j['isin']),
      issueType: _s(j['issue_type']),
      issuePrice: _d(j['issue_price']),
      faceValue: _d(j['face_value']),
      freshIssueShares: _i(j['fresh_issue_shares']),
      ofsShares: _i(j['ofs_shares']),
      freshIssueAmount: _d(j['fresh_issue_amount']),
      ofsAmount: _d(j['ofs_amount']),
      pricingMethod: _s(j['pricing_method']),
      allotmentDate: _s(j['allotment_date']),
      listingDate: _s(j['listing_date']),
      registrar: _s(j['registrar']),
      leadManagers: _s(j['lead_managers']),
      rhpUrl: _s(j['rhp_url']),
      updatedAt: _s(j['updated_at']),
    );
  }

  final String? isin, issueType, pricingMethod, allotmentDate, listingDate, registrar, leadManagers, rhpUrl, updatedAt;
  final double? issuePrice, faceValue, freshIssueAmount, ofsAmount;
  final int? freshIssueShares, ofsShares;

  /// Fresh issue vs OFS dikhane layak data (shares ya amount, dono taraf ka).
  FreshOfs? get freshOfs {
    final fs = freshIssueShares, os = ofsShares;
    if (fs != null && os != null && fs + os > 0) return FreshOfs(fs.toDouble(), os.toDouble(), shares: true);
    final fa = freshIssueAmount, oa = ofsAmount;
    if (fa != null && oa != null && fa + oa > 0) return FreshOfs(fa, oa, shares: false);
    // Sirf ek taraf ka pata ho aur woh poora issue ho (jaise sirf fresh issue).
    if (fs != null && os == null && fs > 0 && fs == issueSizeShares) return FreshOfs(fs.toDouble(), 0, shares: true);
    return null;
  }
}

class FreshOfs {
  const FreshOfs(this.fresh, this.ofs, {required this.shares});
  final double fresh, ofs;

  /// true: shares me, false: rupaye me.
  final bool shares;
  double get freshFrac => fresh / (fresh + ofs);
}

class IpoPage {
  const IpoPage(this.items, this.nextCursor);
  factory IpoPage.fromJson(Map<String, dynamic> j) =>
      IpoPage([for (final i in j['items'] as List) IpoSummary.fromJson(i as Map<String, dynamic>)], _s(j['next_cursor']));

  final List<IpoSummary> items;
  final String? nextCursor;
}

class SubscriptionRow {
  const SubscriptionRow({required this.category, this.subCategory, required this.quantity, this.bidCount, this.capturedAt});
  factory SubscriptionRow.fromJson(Map<String, dynamic> j) => SubscriptionRow(
    category: j['category'] as String,
    subCategory: _s(j['sub_category']),
    quantity: _i(j['quantity']) ?? 0,
    bidCount: _i(j['bid_count']),
    capturedAt: _s(j['captured_at']),
  );

  final String category;
  final String? subCategory, capturedAt;
  final int quantity;
  final int? bidCount;
}

/// Ek category ka jod (sub-categories mila kar).
class CategoryTotal {
  const CategoryTotal(this.category, this.quantity, this.bidCount);
  final String category;
  final int quantity;
  final int? bidCount;
}

class Subscription {
  const Subscription({required this.ipoId, this.capturedAt, this.categories = const []});
  factory Subscription.fromJson(Map<String, dynamic> j) => Subscription(
    ipoId: j['ipo_id'] as String,
    capturedAt: _s(j['captured_at']),
    categories: [for (final c in j['categories'] as List) SubscriptionRow.fromJson(c as Map<String, dynamic>)],
  );

  final String ipoId;
  final String? capturedAt;
  final List<SubscriptionRow> categories;

  bool get isEmpty => categories.isEmpty;

  /// Category-wise jod: category ki apni (sub_category null) line ho to wahi, warna sub-categories ka jod.
  /// Kram: QIB, NII/NIB, RETAIL, phir baaki jaise aaye.
  List<CategoryTotal> get totals {
    final by = <String, List<SubscriptionRow>>{};
    for (final r in categories) {
      by.putIfAbsent(r.category.toUpperCase(), () => []).add(r);
    }
    CategoryTotal sum(String k, List<SubscriptionRow> rows) {
      final own = rows.where((r) => r.subCategory == null).toList();
      final use = own.isNotEmpty ? own : rows;
      final counts = use.map((r) => r.bidCount);
      return CategoryTotal(k, use.fold(0, (a, r) => a + r.quantity), counts.contains(null) ? null : counts.fold<int>(0, (a, c) => a + c!));
    }

    const first = ['QIB', 'NII', 'NIB', 'RETAIL'];
    final keys = [...first.where(by.containsKey), ...by.keys.where((k) => !first.contains(k))];
    return [for (final k in keys) sum(k, by[k]!)];
  }
}

class CalendarEvent {
  const CalendarEvent({required this.event, required this.ipoId, this.symbol, required this.companyName, required this.board});
  factory CalendarEvent.fromJson(Map<String, dynamic> j) => CalendarEvent(
    event: j['event'] as String,
    ipoId: j['ipo_id'] as String,
    symbol: _s(j['symbol']),
    companyName: j['company_name'] as String? ?? '',
    board: j['board'] as String? ?? 'mainboard',
  );

  /// `open`, `close`, `expected_allotment`, `expected_listing`.
  final String event, ipoId, companyName, board;
  final String? symbol;

  bool get estimated => event.startsWith('expected_');
}

class CalendarDay {
  const CalendarDay(this.date, this.events);
  factory CalendarDay.fromJson(Map<String, dynamic> j) =>
      CalendarDay(j['date'] as String, [for (final e in j['events'] as List) CalendarEvent.fromJson(e as Map<String, dynamic>)]);

  final String date;
  final List<CalendarEvent> events;
}

class CalendarRange {
  const CalendarRange(this.from, this.to, this.days);
  factory CalendarRange.fromJson(Map<String, dynamic> j) => CalendarRange(j['from'] as String, j['to'] as String, [
    for (final d in j['days'] as List) CalendarDay.fromJson(d as Map<String, dynamic>),
  ]);

  final String from, to;
  final List<CalendarDay> days;

  List<CalendarEvent> on(String date) => days.where((d) => d.date == date).expand((d) => d.events).toList();
}

class Me {
  const Me({required this.userId, this.emailMasked, this.canApply = false, this.isAdmin = false});
  factory Me.fromJson(Map<String, dynamic> j) => Me(
    userId: j['user_id'] as String,
    emailMasked: _s(j['email_masked']),
    canApply: j['can_apply'] as bool? ?? false,
    isAdmin: j['is_admin'] as bool? ?? false,
  );

  final String userId;
  final String? emailMasked;
  final bool canApply;

  /// Sirf admin screen dikhane ke liye; asli rok server ke /admin par hai.
  final bool isAdmin;
}

/// Merchant banker ki application number range (`GET /admin/ipos` ka `series`).
class AdminSeries {
  const AdminSeries({required this.start, required this.end, this.next, required this.total, required this.used, required this.remaining});
  factory AdminSeries.fromJson(Map<String, dynamic> j) => AdminSeries(
    start: j['start'] as String,
    end: j['end'] as String,
    next: _s(j['next']),
    total: (j['total'] as num).toInt(),
    used: (j['used'] as num).toInt(),
    remaining: (j['remaining'] as num).toInt(),
  );

  final String start, end;

  /// Agli application ka number; null = series khatam.
  final String? next;
  final int total, used, remaining;
}

/// Admin list ki ek IPO.
class AdminIpo {
  const AdminIpo({
    required this.id,
    required this.companyName,
    this.symbol,
    required this.status,
    this.effectivePrefix,
    this.realApplications = 0,
    this.series,
  });
  factory AdminIpo.fromJson(Map<String, dynamic> j) => AdminIpo(
    id: j['id'] as String,
    companyName: j['company_name'] as String? ?? '',
    symbol: _s(j['symbol']),
    status: j['status'] as String? ?? '',
    effectivePrefix: _s(j['effective_prefix']),
    realApplications: (j['real_applications'] as num?)?.toInt() ?? 0,
    series: j['series'] == null ? null : AdminSeries.fromJson(j['series'] as Map<String, dynamic>),
  );

  final String id, companyName, status;
  final String? symbol, effectivePrefix;
  final int realApplications;
  final AdminSeries? series;
}

class Bid {
  const Bid({
    required this.bidNo,
    required this.quantity,
    required this.atCutOff,
    this.price,
    this.amount,
    this.bidReferenceNumber,
    this.status,
    this.reasonCode,
    this.reason,
  });
  factory Bid.fromJson(Map<String, dynamic> j) => Bid(
    bidNo: _i(j['bid_no']) ?? 0,
    quantity: _i(j['quantity']) ?? 0,
    atCutOff: j['at_cut_off'] as bool? ?? false,
    price: _d(j['price']),
    amount: _d(j['amount']),
    bidReferenceNumber: _s(j['bid_reference_number']),
    status: _s(j['status']),
    reasonCode: _i(j['reason_code']),
    reason: _s(j['reason']),
  );

  final int bidNo, quantity;
  final bool atCutOff;
  final double? price, amount;

  /// 16 ank, string hi (JS number me toot-ta hai).
  final String? bidReferenceNumber, status, reason;
  final int? reasonCode;
}

class NseStatus {
  const NseStatus({
    this.status,
    this.reasonCode,
    this.reason,
    this.dpVerification,
    this.dpVerReason,
    this.upiPaymentStatus,
    this.paymentState,
    this.upiAmountBlocked,
    this.checkedAt,
  });
  factory NseStatus.fromJson(Map<String, dynamic>? j) => j == null
      ? const NseStatus()
      : NseStatus(
          status: _s(j['status']),
          reasonCode: _i(j['reason_code']),
          reason: _s(j['reason']),
          dpVerification: _s(j['dp_verification']),
          dpVerReason: _s(j['dp_ver_reason']),
          upiPaymentStatus: j['upi_payment_status']?.toString(),
          paymentState: _s(j['payment_state']),
          upiAmountBlocked: (j['upi_amount_blocked'] as num?)?.toDouble(),
          checkedAt: _s(j['checked_at']),
        );

  final String? status, reason, dpVerification, dpVerReason, upiPaymentStatus, checkedAt;

  /// Server ka nichod (sirf submitted par): mandate_pending | blocked | failed | released.
  final String? paymentState;
  final double? upiAmountBlocked;
  final int? reasonCode;
}

class Allotment {
  const Allotment({required this.status, this.allottedQuantity, this.price, this.amount, this.checkedAt, this.dryRun = false});
  factory Allotment.fromJson(Map<String, dynamic> j) => Allotment(
    status: j['status'] as String,
    allottedQuantity: _i(j['allotted_quantity']),
    price: _d(j['price']),
    amount: _d(j['amount']),
    checkedAt: _s(j['checked_at']),
    dryRun: j['dry_run'] as bool? ?? false,
  );

  /// `allotted`, `not_allotted`, `not_available`.
  final String status;
  final int? allottedQuantity;
  final double? price, amount;
  final String? checkedAt;
  final bool dryRun;
}

class Application {
  const Application({
    required this.id,
    required this.ipoId,
    required this.status,
    this.applicationNumber,
    this.symbol,
    this.dryRun = false,
    this.category,
    this.caCode,
    this.amount,
    this.panMasked,
    this.upiMasked,
    this.upi,
    this.nse = const NseStatus(),
    this.bids = const [],
    this.createdAt,
    this.updatedAt,
    this.queuedFor,
    this.message,
    this.failCode,
    this.allotment,
    this.cancelRequestedAt,
  });

  factory Application.fromJson(Map<String, dynamic> j) => Application(
    id: j['id'] as String,
    applicationNumber: _s(j['application_number']),
    ipoId: j['ipo_id'] as String? ?? '',
    symbol: _s(j['symbol']),
    status: j['status'] as String? ?? 'pending',
    dryRun: j['dry_run'] as bool? ?? false,
    category: _s(j['category']),
    caCode: _s(j['ca_code']),
    amount: _d(j['amount']),
    panMasked: _s(j['pan_masked']),
    upiMasked: _s(j['upi_masked']),
    upi: _s(j['upi']),
    nse: NseStatus.fromJson(j['nse'] as Map<String, dynamic>?),
    bids: [for (final b in (j['bids'] as List?) ?? const []) Bid.fromJson(b as Map<String, dynamic>)],
    createdAt: _s(j['created_at']),
    updatedAt: _s(j['updated_at']),
    queuedFor: _s(j['queued_for']),
    message: _s(j['message']),
    failCode: _s(j['fail_code']),
    allotment: j['allotment'] is Map<String, dynamic> ? Allotment.fromJson(j['allotment'] as Map<String, dynamic>) : null,
    cancelRequestedAt: _s(j['cancel_requested_at']),
  );

  final String id, ipoId, status;
  final String? applicationNumber, symbol, category, caCode, panMasked, upiMasked;

  /// Poora UPI ID: sirf ek application ke detail me aata hai (list me null).
  final String? upi;
  final String? createdAt, updatedAt, queuedFor, message, failCode, cancelRequestedAt;
  final bool dryRun;
  final double? amount;
  final NseStatus nse;
  final List<Bid> bids;
  final Allotment? allotment;

  /// Server allow kare tab: queued hamesha, submitted bidding ke samay (warna server 403/409/422 batata hai).
  bool get cancellable => status == 'queued' || status == 'submitted';

  /// Jo user ko dikhana hai: submitted ke andar demat jaanch aur UPI payment ka haal bhi.
  /// Demat jaanch fail = 'rejected'; blocked = 'applied' (mandate approve, paisa block);
  /// payment failed / released alag. Anjaan status jaisa aaya waisa (label 'Processing' dikhata hai).
  String get shownStatus => status != 'submitted'
      ? status
      : nse.dpVerification == 'failed'
      ? 'rejected'
      : switch (nse.paymentState) {
          'blocked' => 'applied',
          'failed' => 'payment_failed',
          'released' => 'payment_released',
          _ => 'submitted',
        };

  /// Allotment sirf NSE tak pahunchi application ka.
  bool get allotmentCheckable => status == 'submitted';

  Application withAllotment(Allotment a) => Application(
    id: id,
    ipoId: ipoId,
    status: status,
    applicationNumber: applicationNumber,
    symbol: symbol,
    dryRun: dryRun,
    category: category,
    caCode: caCode,
    amount: amount,
    panMasked: panMasked,
    upiMasked: upiMasked,
    upi: upi,
    nse: nse,
    bids: bids,
    createdAt: createdAt,
    updatedAt: updatedAt,
    queuedFor: queuedFor,
    message: message,
    failCode: failCode,
    allotment: a,
    cancelRequestedAt: cancelRequestedAt,
  );
}

/// `POST /applications` ki ek bid. Cut-off par price nahi jaata.
class BidInput {
  const BidInput({required this.quantity, required this.atCutOff, this.price});
  final int quantity;
  final bool atCutOff;
  final double? price;

  Map<String, Object> toJson() => {'quantity': quantity, 'at_cut_off': atCutOff, if (!atCutOff && price != null) 'price': price!};
}

/// Investor ki jaankari. Sirf apply ki body me jaati hai; kabhi log ya store (server par) nahi.
class InvestorInput {
  const InvestorInput({
    required this.pan,
    required this.depository,
    this.dpId,
    required this.clientBenId,
    required this.upi,
    required this.clientName,
  });
  final String pan, depository, clientBenId, upi, clientName;

  /// Sirf NSDL; CDSL par nahi bhejte.
  final String? dpId;

  Map<String, Object> toJson() => {
    'pan': pan,
    'depository': depository,
    if (depository == 'NSDL' && dpId != null) 'dp_id': dpId!,
    'client_ben_id': clientBenId,
    'upi': upi,
    'client_name': clientName,
  };

  @override
  String toString() => 'InvestorInput(<hidden>)';
}

class ApplyRequest {
  const ApplyRequest({required this.ipoId, required this.bids, required this.investor});
  final String ipoId;
  final List<BidInput> bids;
  final InvestorInput investor;

  Map<String, Object> toJson() => {
    'ipo_id': ipoId,
    'bids': [for (final b in bids) b.toJson()],
    'investor': investor.toJson(),
  };

  @override
  String toString() => 'ApplyRequest($ipoId, ${bids.length} bids)';
}

/// Apply/cancel ka nateeja: HTTP status ke saath (201 submitted, 202 queued/pending, 200 replay ya cancelled).
class ApplyResult {
  const ApplyResult(this.httpStatus, this.application, {this.replayed = false});
  final int httpStatus;
  final Application application;
  final bool replayed;
}
