import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/mock_repo.dart';
import 'package:ipolagao/api/models.dart';
import 'package:ipolagao/main.dart';
import 'package:ipolagao/state.dart';

import 'features_test.dart' show real;

/// MockRepo jiska detail/subscription test tay karta hai.
class FixedRepo extends MockRepo {
  FixedRepo(this.detail, this.sub) : super(latency: Duration.zero);
  final Map<String, dynamic> detail;
  final Subscription sub;

  @override
  Future<IpoDetail> ipo(String id) async => IpoDetail.fromJson({...detail, 'id': id});

  @override
  Future<Subscription> subscription(String id) async => sub;
}

Map<String, dynamic> base({Map<String, dynamic> over = const {}}) => {
  'id': 'x',
  'company_name': 'Saffron Tiles Ltd',
  'symbol': 'SAFFTILE',
  'board': 'mainboard',
  'status': 'open',
  'price_min': 95,
  'price_max': 100.50,
  'lot_size': 148,
  'min_bid_quantity': 148,
  'open_date': '2026-12-07',
  'close_date': '2026-12-09',
  'issue_size_shares': 12500000,
  'min_investment': 14874.0,
  'registrar_name': 'KFin Technologies',
  'face_value': 10,
  'expected_allotment_date': '2026-12-10',
  'expected_listing_date': '2026-12-14',
  'allotment_date': null,
  'listing_date': null,
  'lead_managers': null,
  'fresh_issue_shares': null,
  'ofs_shares': null,
  ...over,
};

Future<AppState> open(WidgetTester tester, FixedRepo repo, {String tab = 'overview'}) async {
  tester.view.physicalSize = const Size(390, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final s = AppState(cfg: real, repo: repo, startScreen: 'detail')..ipoId = 'x';
  await tester.pumpWidget(IpoLagaoApp(state: s));
  s.openIpo('x', tab);
  await tester.pumpAndSettle();
  return s;
}

void main() {
  testWidgets('overview: real fields, estimated dates, no lead managers or fresh/OFS when missing', (tester) async {
    await open(tester, FixedRepo(base(), const Subscription(ipoId: 'x')));
    for (final t in ['₹95–100.50', '148 shares', '₹14,874', '1.25 Cr shares', '₹10', 'KFin Technologies', '10 Dec', '14 Dec']) {
      expect(find.text(t), findsWidgets, reason: t);
    }
    expect(find.text('Est.'), findsNWidgets(2));
    expect(find.text('Lead manager'), findsNothing);
    expect(find.text('Fresh Issue vs OFS'), findsOneWidget); // Coming soon card ka title
    expect(find.text('Coming soon'), findsOneWidget);
  });

  testWidgets('overview: lead managers and fresh vs OFS when present; real allotment date has no Est.', (tester) async {
    await open(
      tester,
      FixedRepo(
        base(
          over: {
            'lead_managers': 'Example Capital Ltd',
            'fresh_issue_shares': 10000000,
            'ofs_shares': 2500000,
            'allotment_date': '2026-12-10',
          },
        ),
        const Subscription(ipoId: 'x'),
      ),
    );
    expect(find.text('Example Capital Ltd'), findsOneWidget);
    expect(find.text('1 Cr shares · 80%'), findsOneWidget);
    expect(find.text('Est.'), findsOneWidget); // sirf listing
    expect(find.text('Coming soon'), findsNothing);
  });

  testWidgets('analysis is coming soon; demand shows coming soon when empty, bars when data comes', (tester) async {
    final s = await open(tester, FixedRepo(base(), const Subscription(ipoId: 'x')), tab: 'analysis');
    expect(find.text('Coming soon'), findsNWidgets(3));

    s.set(() => s.dtab = 'demand');
    await tester.pumpAndSettle();
    expect(find.text('Subscription data'), findsOneWidget);
  });

  testWidgets('demand bars from subscription data', (tester) async {
    await open(
      tester,
      FixedRepo(
        base(),
        const Subscription(
          ipoId: 'x',
          capturedAt: '2026-12-08T16:00:00+05:30',
          categories: [
            SubscriptionRow(category: 'QIB', quantity: 1250000, bidCount: 34),
            SubscriptionRow(category: 'RETAIL', subCategory: 'IND', quantity: 5480000, bidCount: 41200),
          ],
        ),
      ),
      tab: 'demand',
    );
    expect(find.text('67.3 L'), findsOneWidget); // kul
    expect(find.text('QIB · Institutions'), findsOneWidget);
    expect(find.text('Retail · Individuals'), findsOneWidget);
    expect(find.text('41,200 bids'), findsOneWidget);
    expect(find.text('Updated 8 Dec, 4:00 PM'), findsOneWidget);
  });
}
