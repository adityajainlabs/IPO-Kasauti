import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:ipolagao/api/client.dart';
import 'package:ipolagao/api/errors.dart';
import 'package:ipolagao/l10n/app_localizations.dart';

void main() {
  final l = lookupAppLocalizations(const Locale('en'));
  String m(int s, String c, [String msg = '']) => friendlyError(ApiException(s, c, message: msg), l);

  test('maps codes to clear messages', () {
    expect(m(401, 'unauthorized'), l.errSignInAgain);
    expect(m(403, 'sign_in_not_allowed'), l.errSignInNotAllowed);
    expect(m(403, 'apply_disabled'), l.errApplyDisabled);
    expect(m(403, 'cancel_disabled'), l.errCancelDisabled);
    expect(m(409, 'application_exists'), l.errApplicationExists);
    expect(m(409, 'cancel_rejected', 'NSE says no'), 'NSE says no');
    expect(m(422, 'validation_error'), l.errCheckFields);
    expect(m(422, 'idempotency_key_reused'), l.errKeyReused);
    for (final (s, c) in [(429, 'rate_limited'), (503, 'service_unavailable'), (503, 'database_unavailable'), (0, 'timeout')]) {
      expect(m(s, c), l.errTryLater, reason: c);
    }
    expect(m(0, 'network'), l.errNetwork);
    expect(m(503, 'auth_not_configured'), l.errServerSetup);
    expect(m(500, 'application_number_unavailable'), l.errAppNumber);
    expect(m(500, 'internal_error'), l.errGeneric);
    expect(friendlyError(StateError('x'), l), l.errGeneric);
  });

  test('request id only for server errors', () {
    expect(errorRef(const ApiException(500, 'internal_error', requestId: 'r1')), 'r1');
    expect(errorRef(const ApiException(422, 'validation_error', requestId: 'r2')), isNull);
  });
}
