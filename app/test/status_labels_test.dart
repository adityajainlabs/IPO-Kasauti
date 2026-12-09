import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/l10n/app_localizations.dart';
import 'package:ipolagao/l10n/labels.dart';

// Status ke label: naye status jo app ko nahi pata, "Processing" (crash / kaccha naam nahi).
void main() {
  final l = lookupAppLocalizations(const Locale('en'));

  test('application status labels', () {
    expect(l.appStatus('submitted'), 'Submitted');
    expect(l.appStatus('applied'), 'Applied');
    expect(l.appStatus('payment_failed'), 'Payment failed');
    expect(l.appStatus('payment_released'), 'Payment released');
    expect(l.appStatus('rejected'), 'Rejected');
    expect(l.appStatus('brand_new_status'), 'Processing');
    expect(l.appStatus(''), 'Processing');
  });

  test('demat and payment labels fall back safely', () {
    expect((l.dpStatus('success'), l.dpStatus('failed'), l.dpStatus('pending'), l.dpStatus('x')),
        ('Verified', 'Failed', 'In progress', 'In progress'));
    expect((l.payStatus('blocked'), l.payStatus('failed'), l.payStatus('released'), l.payStatus('mandate_pending'), l.payStatus('x')),
        ('Amount blocked', 'Failed', 'Released', 'Waiting for mandate approval', 'Waiting for mandate approval'));
  });
}
