import 'app_localizations.dart';

/// Labels jinki key data se aati hai (status, category ...), ek jagah.
extension Labels on AppLocalizations {
  String appStatus(String st) => switch (st) {
    'queued' => apQueued,
    'submitting' => apSubmitting,
    'submitted' => apSubmitted,
    'applied' => apApplied,
    'payment_failed' => apPayFailed,
    'payment_released' => apPayReleased,
    'pending' => apPending,
    'failed' => apFailed,
    'cancelled' => apCancelled,
    'rejected' => apRejected,
    _ => apProcessing, // naya status jo is app ko nahi pata
  };

  /// Demat (DP) jaanch: pending | success | failed.
  String dpStatus(String st) => switch (st) {
    'success' => dpOk,
    'failed' => dpFailed,
    _ => dpPending,
  };

  /// UPI payment: mandate_pending | blocked | failed | released.
  String payStatus(String st) => switch (st) {
    'blocked' => payBlocked,
    'failed' => payFailed,
    'released' => payReleased,
    _ => payWaiting,
  };

  String status(String st) => switch (st) {
    'open' => stOpen,
    'upcoming' => stUpcoming,
    'closed' => stClosed,
    'listed' => stListed,
    _ => stArchived,
  };

  String sortBy(String k) => switch (k) {
    'sub' => sSub,
    'size' => sSize,
    _ => sDate,
  };

  /// Notification kinds: open, closing, allot, listing.
  String notifCat(String k) => switch (k) {
    'open' => cOpen,
    'closing' => cClosing,
    'allot' => cAllot,
    _ => cListing,
  };

  /// This-week counts: o(pen), c(lose), a(llotment), l(isting).
  String weekKind(String k) => switch (k) {
    'o' => wkO,
    'c' => wkC,
    'a' => wkA,
    _ => wkL,
  };

  String detailTab(String k) => switch (k) {
    'analysis' => analysis,
    'demand' => demand,
    _ => overview,
  };

  String timeUnit(String k) => switch (k) {
    'days' => days,
    'hrs' => hrs,
    'mins' => mins,
    _ => secs,
  };
}
