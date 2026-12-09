import '../l10n/app_localizations.dart';
import 'client.dart';

/// [ApiException] → user ke liye ek saaf line (docs/api.md ke codes). Logic hamesha `code` par.
String friendlyError(Object e, AppLocalizations l) {
  if (e is! ApiException) return l.errGeneric;
  return switch ((e.status, e.code)) {
    (401, _) => l.errSignInAgain,
    (403, 'sign_in_not_allowed') => l.errSignInNotAllowed,
    (403, 'apply_disabled') => l.errApplyDisabled,
    (403, 'admin_only') => l.adminOnly,
    (403, 'cancel_disabled') => l.errCancelDisabled,
    (409, 'application_exists') => l.errApplicationExists,
    (409, 'cannot_cancel') => l.errCannotCancel,
    // NSE ki wajah server ke message me aati hai.
    (409, 'cancel_rejected') => e.message.isNotEmpty ? e.message : l.errGeneric,
    (409, 'no_allotment') => l.errNoAllotment,
    (404, _) => l.errNotFound,
    (422, 'idempotency_key_reused') => l.errKeyReused,
    (422, _) => l.errCheckFields,
    (0, 'network') => l.errNetwork,
    (0, _) || (429, _) || (503, 'service_unavailable' || 'database_unavailable' || 'cancel_not_sent') => l.errTryLater,
    (503, 'auth_not_configured' || 'database_not_configured') => l.errServerSetup,
    (503, _) => l.errTryLater,
    (500, 'application_number_unavailable') => l.errAppNumber,
    _ => l.errGeneric,
  };
}

/// Bug report ke liye request id (sirf server ki galti par dikhayein).
String? errorRef(Object e) => e is ApiException && e.status >= 500 ? e.requestId : null;
