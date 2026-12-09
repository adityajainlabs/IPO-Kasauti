package apply

import "time"

// UPI payment ka haal: NSE upiPaymentStatusFlag (EIPO-WEB API v1.20.7, transactions/add ka jawab
// aur apppaystatus callback) se. Application ka status "submitted" hi rehta hai (NSE ne order liya);
// paisa block hua ya nahi, ye alag field hai.
const (
	PayMandatePending = "mandate_pending" // 0, 10 ya abhi kuch nahi: investor ne mandate abhi approve nahi kiya
	PayBlocked        = "blocked"         // 100: investor ne approve kiya, paisa block
	PayFailed         = "failed"          // 1, 11, 12, 13, 21, 22, 31: mandate fail / reject
	PayReleased       = "released"        // 110: block chhoot gaya (order cancel)
)

// PaymentState: flag -> haal. Anjaan code = abhi pending maano (reconciler dekhta rahega).
func PaymentState(flag *int32) string {
	if flag == nil {
		return PayMandatePending
	}
	switch *flag {
	case 100:
		return PayBlocked
	case 110:
		return PayReleased
	case 1, 11, 12, 13, 21, 22, 31:
		return PayFailed
	}
	return PayMandatePending
}

// paymentFinal: is flag ke baad NSE se aur kuch nahi aana (reconciler dekhna band kare).
func paymentFinal(flag *int32) bool { return PaymentState(flag) != PayMandatePending }

// Reconciler kab dekhe (ReconcileTick har ReconcileEvery chalta hai):
//   - bhejne ke reconcileFresh ke andar: har reconcileFreshEvery (mandate aam taur par kuch minute me);
//   - uske baad: har reconcileSlowEvery, IPO band hone ke reconcileGraceDays din baad tak.
const (
	reconcileFresh      = 30 * time.Minute
	reconcileFreshEvery = 100 * time.Second
	reconcileSlowEvery  = 10 * time.Minute
	reconcileGraceDays  = 1
)

// NSE par cancel hui application: block chhootne (110) tak har releaseEvery, cancel ke
// releaseWatchFor baad tak. Mandate fail tha to block hua hi nahi: dekhna nahi.
const (
	releaseEvery    = 20 * time.Minute
	releaseWatchFor = 48 * time.Hour
)

// releaseDue: cancelled application ka "paisa chhoota ya nahi" fetch abhi banta hai?
func releaseDue(upi *int32, cancelReq, checked *time.Time, now time.Time) bool {
	if cancelReq == nil || now.Sub(*cancelReq) > releaseWatchFor {
		return false // queue me cancel hui (NSE gayi hi nahi) ya 2 din beet gaye
	}
	if st := PaymentState(upi); st == PayReleased || st == PayFailed {
		return false
	}
	return checked == nil || now.Sub(*checked) >= releaseEvery
}

// reconcileDue: kya is application ka NSE fetch abhi banta hai? PGStore.PendingForReconcile ki SQL
// yahi niyam likhti hai (IPO band hone wali shart wahan join se; cancelled par wo shart nahi).
func reconcileDue(status string, dryRun bool, upi *int32, sent time.Time, checked, cancelReq *time.Time, now time.Time) bool {
	if !dryRun && status == "cancelled" {
		return releaseDue(upi, cancelReq, checked, now)
	}
	if dryRun || (status != "pending" && status != "submitted") {
		return false
	}
	if status == "submitted" && paymentFinal(upi) {
		return false
	}
	if checked == nil {
		return true
	}
	every := reconcileSlowEvery
	if now.Sub(sent) <= reconcileFresh {
		every = reconcileFreshEvery
	}
	return now.Sub(*checked) >= every
}
