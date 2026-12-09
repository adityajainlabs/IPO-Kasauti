package apply

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// NSE: jo *eipo.Client deta hai. Dry run me DryRunNSE.
type NSE interface {
	AddTransaction(ctx context.Context, r *eipo.AddRequest) (*eipo.Transaction, error)
	FetchTransactions(ctx context.Context, symbol, applicationNumber string) ([]eipo.Transaction, error)
	FetchAllotment(ctx context.Context, symbol, applicationNumber string) ([]eipo.Allotment, error)
}

// DryRunNSE: NSE ko KUCH nahi bhejta. Request ki wahi jaanch (Check) jo asli add karta, phir nakli
// "success" jawab. Fetch hamesha khaali (dry run rows reconcile nahi hoti).
type DryRunNSE struct {
	Now func() time.Time
	seq atomic.Int64
}

func (d *DryRunNSE) AddTransaction(_ context.Context, r *eipo.AddRequest) (*eipo.Transaction, error) {
	if err := r.Check(); err != nil {
		return nil, err
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	t := &eipo.Transaction{
		Symbol: eipo.Text(r.Symbol), ApplicationNumber: eipo.Text(r.ApplicationNumber), Category: eipo.Text(r.Category),
		Status: "success", Reason: "DRY RUN: NSE ko nahi bheja", DPVerStatusFlag: "P",
		Timestamp: eipo.Text(now().In(eipo.IST).Format(eipo.DateTimeLayout)),
	}
	for _, b := range r.Bids {
		if b.ActivityType == "cancel" { // NSE doc: cancel hui bid jawab me nahi aati
			continue
		}
		t.Bids = append(t.Bids, eipo.Bid{
			ActivityType: eipo.Text(b.ActivityType), Remark: eipo.Text(b.Remark), Status: "success",
			BidReferenceNumber: eipo.NewNumber(float64(9_000_000_000 + d.seq.Add(1))),
		})
	}
	return t, nil
}

// FetchAllotment: dry run me kabhi nahi bulaya jaata (Service nakli nateeja khud banata hai).
func (d *DryRunNSE) FetchAllotment(context.Context, string, string) ([]eipo.Allotment, error) {
	return nil, nil
}

func (d *DryRunNSE) FetchTransactions(context.Context, string, string) ([]eipo.Transaction, error) {
	return nil, nil
}

// outcomeFrom: NSE ka jawab -> row ka haal. Sab success = submitted; application failed aur koi bid
// success nahi = failed; baaki (adhura) = pending (fetch se pakka hoga).
func outcomeFrom(t *eipo.Transaction, bids []StoredBid) Outcome {
	o := Outcome{}
	anyOK, allOK := false, true
	matched := map[int16]bool{}
	for i, rb := range t.Bids {
		no := bidNo(string(rb.Remark))
		if ref, ok := rb.BidReferenceNumber.Int64(); no == 0 && ok && ref > 0 {
			// Series wala remark sab bids par ek hi hai: pehle NSE ke bid reference se milao.
			for _, sb := range bids {
				if sb.RefNo != nil && *sb.RefNo == ref {
					no = sb.No
				}
			}
		}
		if no == 0 && i < len(bids) {
			no = bids[i].No
		}
		if no == 0 || matched[no] {
			continue
		}
		matched[no] = true
		bo := BidOutcome{No: no, Status: statusOf(string(rb.Status)), Reason: reasonOf(string(rb.Reason))}
		if ref, ok := rb.BidReferenceNumber.Int64(); ok && ref > 0 {
			bo.RefNo = &ref
		}
		bo.ReasonCode = int32Of(rb.ReasonCode)
		if bo.Status != nil && *bo.Status == "success" {
			anyOK = true
		} else {
			allOK = false
		}
		o.Bids = append(o.Bids, bo)
	}
	if len(matched) < len(bids) {
		allOK = false
	}
	o.NSEStatus = statusOf(string(t.Status))
	o.NSEReasonCode = int32Of(t.ReasonCode)
	o.NSEReason = reasonOf(string(t.Reason))
	if f := strings.ToUpper(strings.TrimSpace(string(t.DPVerStatusFlag))); f == "P" || f == "S" || f == "F" {
		o.DPVerStatus = &f
	}
	o.DPVerFailCode = clip(strings.TrimSpace(string(t.DPVerFailCode)), 20)
	o.DPVerReason = reasonOf(string(t.DPVerReason))
	o.UPIPaymentStatus = int32Of(t.UPIPaymentStatusFlag)
	if p, ok := numberPaise(t.UPIAmtBlocked); ok {
		o.UPIAmtBlockedPaise = &p
	}
	o.NSETimestamp = clip(strings.TrimSpace(string(t.Timestamp)), 32)
	switch {
	case t.Succeeded() && allOK:
		o.Status = "submitted"
	case !t.Succeeded() && !anyOK:
		o.Status = "failed"
	default:
		o.Status = "pending"
	}
	return o
}

func bidNo(remark string) int16 {
	switch strings.TrimSpace(remark) {
	case "b1":
		return 1
	case "b2":
		return 2
	case "b3":
		return 3
	}
	return 0
}

func statusOf(s string) *string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "success" || s == "failed" {
		return &s
	}
	return nil
}

func reasonOf(s string) *string { return clip(eipo.CleanReason(s), 200) }

func clip(s string, n int) *string {
	if s == "" {
		return nil
	}
	r := []rune(s)
	if len(r) > n {
		s = string(r[:n])
	}
	return &s
}

func int32Of(n eipo.Number) *int32 {
	v, ok := n.Int64()
	if !ok || v < -1<<31 || v > 1<<31-1 {
		return nil
	}
	x := int32(v)
	return &x
}
