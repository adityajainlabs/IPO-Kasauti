package apply

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

type fakeJob struct {
	lastTo, lastRun, oldest *time.Time
	claimFails              bool
	ours                    map[string]bool
	saved                   map[string]int64
	savedTo                 *time.Time
}

func (f *fakeJob) JobState(context.Context) (*time.Time, *time.Time, error) {
	return f.lastTo, f.lastRun, nil
}
func (f *fakeJob) OldestOpen(context.Context) (*time.Time, error) { return f.oldest, nil }
func (f *fakeJob) Claim(_ context.Context, now time.Time) (bool, error) {
	if f.claimFails {
		return false, nil
	}
	f.lastRun = &now
	return true, nil
}
func (f *fakeJob) SaveLastTo(_ context.Context, to time.Time) error { f.savedTo = &to; return nil }
func (f *fakeJob) ApplyAllotment(_ context.Context, _, number string, qty int64, _ *int64, _ time.Time) (bool, error) {
	if !f.ours[number] {
		return false, nil
	}
	if f.saved == nil {
		f.saved = map[string]int64{}
	}
	f.saved[number] = qty
	return true, nil
}

type fakeWindow struct {
	calls    int
	from, to time.Time
	rows     []eipo.Allotment
	err      error
}

func (w *fakeWindow) AllotmentWindow(_ context.Context, from, to time.Time) ([]eipo.Allotment, error) {
	w.calls++
	w.from, w.to = from, to
	return w.rows, w.err
}

func at(d time.Duration) *time.Time { t := openTime.Add(d); return &t }

func TestPlanJob(t *testing.T) {
	ctx := context.Background()
	if p, _ := PlanJob(ctx, &fakeJob{oldest: at(-48 * time.Hour), lastRun: at(-10 * time.Minute)}, openTime); p.Skip == "" {
		t.Fatal("ran within 15 min")
	}
	if p, _ := PlanJob(ctx, &fakeJob{}, openTime); p.Skip == "" {
		t.Fatal("ran with nothing open")
	}
	p, _ := PlanJob(ctx, &fakeJob{oldest: at(-48 * time.Hour), lastRun: at(-16 * time.Minute)}, openTime)
	if p.Skip != "" || !p.From.Equal(*at(-48 * time.Hour)) || !p.To.Equal(openTime) {
		t.Fatalf("%+v", p)
	}
	p, _ = PlanJob(ctx, &fakeJob{oldest: at(-48 * time.Hour), lastTo: at(-time.Hour)}, openTime)
	if !p.From.Equal(*at(-time.Hour)) {
		t.Fatalf("from should be last_to: %+v", p)
	}
}

func TestRunJobSavesOnlyOurs(t *testing.T) {
	st := &fakeJob{ours: map[string]bool{"KAS0000000000001": true, "KAS0000000000002": true}}
	w := &fakeWindow{rows: []eipo.Allotment{
		{Symbol: "GUJVICTORY", ApplicationNumber: "KAS0000000000001", AllotedQuantity: eipo.NewNumber(98), Price: eipo.NewNumber(152)},
		{Symbol: "GUJVICTORY", ApplicationNumber: "KAS0000000000002", AllotedQuantity: eipo.NewNumber(0), Price: eipo.NewNumber(152)},
		{Symbol: "GUJVICTORY", ApplicationNumber: "OTHERCHANNEL001", AllotedQuantity: eipo.NewNumber(98), Price: eipo.NewNumber(152)},
	}}
	plan := JobPlan{From: *at(-time.Hour), To: openTime}
	sum, err := RunJob(context.Background(), st, w, plan, openTime, false)
	if err != nil || w.calls != 1 || sum.Ours != 2 || sum.Allotted != 1 || sum.Others != 1 || st.saved["KAS0000000000001"] != 98 {
		t.Fatalf("%v %+v", err, sum)
	}
	if st.savedTo == nil || !st.savedTo.Equal(openTime) {
		t.Fatal("last_to")
	}

	st2 := &fakeJob{ours: st.ours}
	if _, err := RunJob(context.Background(), st2, w, plan, openTime, true); err != nil || len(st2.saved) != 0 || st2.savedTo != nil || st2.lastRun == nil {
		t.Fatal("dry run saved something (or did not count the call)")
	}
}

func TestRunJobClaimTruncateAndError(t *testing.T) {
	plan := JobPlan{From: *at(-time.Hour), To: openTime}
	w := &fakeWindow{}
	if _, err := RunJob(context.Background(), &fakeJob{claimFails: true}, w, plan, openTime, false); !errors.Is(err, ErrClaimed) || w.calls != 0 {
		t.Fatal("claim lost must not call NSE")
	}
	w.rows = make([]eipo.Allotment, WindowMaxRows)
	st := &fakeJob{}
	sum, err := RunJob(context.Background(), st, w, plan, openTime, false)
	if err != nil || !sum.Truncated || st.savedTo != nil {
		t.Fatal("truncated window must not advance last_to")
	}
	w.rows, w.err = nil, &eipo.Error{Op: "allotment-window", Msg: "HTTP 500"}
	st = &fakeJob{}
	if _, err := RunJob(context.Background(), st, w, plan, openTime, false); err == nil || st.lastRun == nil || st.savedTo != nil {
		t.Fatal("failed call still counts, last_to stays")
	}
}
