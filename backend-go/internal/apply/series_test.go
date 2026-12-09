package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Series wali IPO: application number series se, aur wahi har bid ke remark me.
func TestSubmitSeriesNumberAndRemark(t *testing.T) {
	nse := &fakeNSE{addFn: success}
	s, st, _ := newService(t, nse)
	r := st.ipos[ipoID]
	r.Series = true
	st.ipos[ipoID] = r
	st.series = []string{"JBL121690001"}

	got, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil {
		t.Fatal(err)
	}
	req := nse.last.Load()
	if got.App.Number != "JBL121690001" || req.ApplicationNumber != "JBL121690001" ||
		req.Bids[0].Remark != "JBL121690001" || req.Bids[1].Remark != "JBL121690001" {
		t.Fatalf("number %q request %+v", got.App.Number, req.Bids)
	}
	// Remark ek jaisa hai phir bhi dono bids apni jagah judi.
	if got.App.Status != "submitted" || got.App.Bids[0].RefNo == nil || got.App.Bids[1].RefNo == nil ||
		*got.App.Bids[0].RefNo == *got.App.Bids[1].RefNo {
		t.Fatalf("%+v", got.App.Bids)
	}

	// Series khatam: prefix + sequence par wapas, remark "b1".
	got, err = s.Submit(context.Background(), bob, "key-00000002", bodyWithPAN("ABCPE9999F"))
	if err != nil {
		t.Fatal(err)
	}
	if got.App.Number != "KAS0000000000001" || nse.last.Load().Bids[0].Remark != "b1" {
		t.Fatalf("fallback %q %+v", got.App.Number, nse.last.Load().Bids)
	}
}

// Dry run series ka number kharch nahi karta.
func TestSubmitSeriesSkippedInDryRun(t *testing.T) {
	s, st, _ := newService(t, &fakeNSE{addFn: success})
	s.DryRun = true
	r := st.ipos[ipoID]
	r.Series = true
	st.ipos[ipoID] = r
	st.series = []string{"JBL121690001"}
	got, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil || got.App.Number != "KAS0000000000001" || len(st.series) != 1 {
		t.Fatalf("%v %+v series=%v", err, got, st.series)
	}
}

// Fetch/cancel ke jawab me bids ka kram badle to bhi bid reference se sahi bid milti hai.
func TestOutcomeMatchesByBidReference(t *testing.T) {
	r1, r2 := int64(111), int64(222)
	bids := []StoredBid{{No: 1, RefNo: &r1}, {No: 2, RefNo: &r2}}
	tr := &eipo.Transaction{Status: "success", Bids: []eipo.Bid{
		{Remark: "JBL121690001", Status: "failed", BidReferenceNumber: eipo.NewNumber(222)},
		{Remark: "JBL121690001", Status: "success", BidReferenceNumber: eipo.NewNumber(111)},
	}}
	o := outcomeFrom(tr, bids)
	if len(o.Bids) != 2 || o.Bids[0].No != 2 || *o.Bids[0].Status != "failed" || o.Bids[1].No != 1 || *o.Bids[1].Status != "success" {
		t.Fatalf("%+v", o.Bids)
	}
}

// Poora UPI sirf apni application par; doosre user ko nahi, log me nahi, aam View me nahi.
func TestFullUPIOnlyForOwner(t *testing.T) {
	s, _, logs := newService(t, &fakeNSE{addFn: success})
	r, err := s.Submit(context.Background(), alice, "key-00000001", body())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.upi(context.Background(), alice, r.App); got == nil || *got != "investor.name@okhdfc" {
		t.Fatalf("owner upi %v", got)
	}
	if got := s.upi(context.Background(), bob, r.App); got != nil {
		t.Fatal("doosre user ko UPI mila")
	}
	if View(r.App).UPI != nil || strings.Contains(logs.String(), "investor.name@okhdfc") {
		t.Fatal("UPI View/log me")
	}
}
