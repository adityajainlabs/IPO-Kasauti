import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/models.dart';

/// docs/api.md ke examples (nakli data), `{"data": ...}` ke andar ka hissa.
Map<String, dynamic> fixture(String name) =>
    (jsonDecode(File('test/fixtures/$name.json').readAsStringSync()) as Map<String, dynamic>)['data'] as Map<String, dynamic>;

void main() {
  test('IPO list page', () {
    final p = IpoPage.fromJson(fixture('ipo_list'));
    expect(p.items, hasLength(2));
    expect(p.nextCursor, startsWith('eyJ2'));
    final a = p.items.first, b = p.items.last;
    expect((a.companyName, a.board, a.status, a.priceMin, a.priceMax), ('Saffron Tiles Ltd', 'mainboard', 'open', 95.0, 100.5));
    expect((a.lotSize, a.minBid, a.minInvestment), (148, 148, 14874.0));
    expect((b.isSme, b.minBid, b.expectedListingDate), (true, 3200, '2026-12-21'));
  });

  test('IPO detail, fresh vs OFS', () {
    final d = IpoDetail.fromJson(fixture('ipo_detail'));
    expect((d.faceValue, d.issuePrice, d.listingDate, d.registrar, d.registrarName), (10.0, null, null, 'KARVY', 'KFin Technologies'));
    expect(d.leadManagers, 'Example Capital Ltd');
    final f = d.freshOfs!;
    expect((f.shares, f.freshFrac), (true, 0.8));

    final none = IpoDetail.fromJson({...fixture('ipo_detail'), 'fresh_issue_shares': null, 'ofs_shares': null});
    expect(none.freshOfs, isNull);
    final amounts = IpoDetail.fromJson({
      ...fixture('ipo_detail'),
      'fresh_issue_shares': null,
      'ofs_shares': null,
      'fresh_issue_amount': 300.0,
      'ofs_amount': 100.0,
    });
    expect((amounts.freshOfs!.shares, amounts.freshOfs!.freshFrac), (false, 0.75));
  });

  test('missing values stay null', () {
    final s = IpoSummary.fromJson({
      'id': 'x',
      'company_name': 'X',
      'board': 'sme',
      'status': 'upcoming',
      'price_max': null,
      'lot_size': null,
    });
    expect((s.priceMax, s.lotSize, s.minBid, s.minInvestment), (null, null, null, null));
  });

  test('subscription totals by category', () {
    final s = Subscription.fromJson(fixture('subscription'));
    expect(s.isEmpty, isFalse);
    expect(s.totals.map((t) => (t.category, t.quantity, t.bidCount)), [('QIB', 1250000, 34), ('RETAIL', 5480000, 41200)]);

    final mixed = Subscription(
      ipoId: 'x',
      categories: [
        SubscriptionRow(category: 'EMP', quantity: 5),
        SubscriptionRow(category: 'NII', subCategory: 'BNII', quantity: 10, bidCount: 1),
        SubscriptionRow(category: 'NII', subCategory: 'SNII', quantity: 20, bidCount: 2),
        SubscriptionRow(category: 'QIB', quantity: 7, bidCount: 3),
        SubscriptionRow(category: 'QIB', subCategory: 'FI', quantity: 4, bidCount: 1),
      ],
    );
    // QIB ki apni line (7) hi; NII = 10 + 20; EMP aakhir me.
    expect(mixed.totals.map((t) => (t.category, t.quantity)), [('QIB', 7), ('NII', 30), ('EMP', 5)]);
    expect(Subscription.fromJson({'ipo_id': 'x', 'captured_at': null, 'categories': []}).isEmpty, isTrue);
  });

  test('calendar range', () {
    final c = CalendarRange.fromJson(fixture('calendar'));
    expect(c.days, hasLength(4));
    expect(c.on('2026-12-10').single.estimated, isTrue);
    expect(c.on('2026-12-09').single.event, 'close');
    expect(c.on('2026-12-11'), isEmpty);
  });

  test('submitted application shows the UPI payment state', () {
    Application withNse(Map<String, dynamic> nse, {String status = 'submitted'}) {
      final j = fixture('application');
      return Application.fromJson({...j, 'status': status, 'nse': {...j['nse'] as Map<String, dynamic>, ...nse}});
    }

    expect(withNse({'payment_state': null}).shownStatus, 'submitted'); // purana server
    expect(withNse({'payment_state': 'mandate_pending'}).shownStatus, 'submitted');
    final blocked = withNse({'payment_state': 'blocked', 'upi_payment_status': 100, 'upi_amount_blocked': 14896});
    expect((blocked.shownStatus, blocked.status, blocked.nse.upiAmountBlocked), ('applied', 'submitted', 14896.0));
    expect((blocked.cancellable, blocked.allotmentCheckable), (true, true));
    expect(withNse({'payment_state': 'failed'}).shownStatus, 'payment_failed');
    expect(withNse({'payment_state': 'released'}).shownStatus, 'payment_released');
    // Demat jaanch fail: rejected (payment block hua ho tab bhi).
    expect(withNse({'payment_state': 'blocked', 'dp_verification': 'failed'}).shownStatus, 'rejected');
    // Anjaan payment_state / status: crash nahi.
    expect(withNse({'payment_state': 'something_new'}).shownStatus, 'submitted');
    expect(withNse({}, status: 'brand_new_status').shownStatus, 'brand_new_status');
    // Sirf submitted par: baaki status jaise ke taise.
    expect(withNse({'payment_state': 'blocked'}, status: 'pending').shownStatus, 'pending');
  });

  test('application, bids and allotment', () {
    final a = Application.fromJson(fixture('application'));
    expect((a.status, a.applicationNumber, a.amount, a.panMasked), ('submitted', 'KAS0000000000042', 29400.0, 'XXXXXX234F'));
    expect(a.bids.map((b) => (b.atCutOff, b.price, b.bidReferenceNumber)), [
      (true, null, '2026120900000011'),
      (false, 150.0, '2026120900000012'),
    ]);
    expect((a.allotment!.status, a.allotment!.allottedQuantity), ('allotted', 98));
    expect((a.cancellable, a.allotmentCheckable), (true, true));

    final q = Application.fromJson(fixture('application_queued'));
    expect((q.status, q.queuedFor, q.allotment, q.allotmentCheckable), ('queued', '2026-12-09', null, false));
  });

  test('apply body: cut-off has no price, CDSL has no dp_id, PAN never in toString', () {
    const nsdl = InvestorInput(
      pan: 'ABCPE1234F',
      depository: 'NSDL',
      dpId: 'IN301234',
      clientBenId: '12345678',
      upi: 'name@okhdfc',
      clientName: 'Asha Verma',
    );
    const req = ApplyRequest(
      ipoId: 'ipo-1',
      bids: [BidInput(quantity: 98, atCutOff: true, price: 150), BidInput(quantity: 196, atCutOff: false, price: 150)],
      investor: nsdl,
    );
    final j = req.toJson();
    expect(j['bids'], [
      {'quantity': 98, 'at_cut_off': true},
      {'quantity': 196, 'at_cut_off': false, 'price': 150.0},
    ]);
    expect((j['investor'] as Map)['dp_id'], 'IN301234');

    const cdsl = InvestorInput(
      pan: 'ABCPE1234F',
      depository: 'CDSL',
      dpId: 'IN301234',
      clientBenId: '1234567890123456',
      upi: 'name@okhdfc',
      clientName: 'Asha Verma',
    );
    expect(cdsl.toJson().containsKey('dp_id'), isFalse);
    expect('$req $nsdl', isNot(contains('ABCPE1234F')));
    expect('$req $nsdl', isNot(contains('okhdfc')));
  });
}
