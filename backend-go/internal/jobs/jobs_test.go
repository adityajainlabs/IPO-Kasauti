package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

func ist(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, eipo.IST)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSyncScheduleMatchesOldTimer(t *testing.T) {
	// 2026-12-11 = Friday, 12-12 = Saturday.
	cases := []struct{ after, want string }{
		{"2026-12-11 07:00", "2026-12-11 08:00"},
		{"2026-12-11 08:00", "2026-12-11 09:00"}, // strictly after
		{"2026-12-11 09:10", "2026-12-11 09:30"},
		{"2026-12-11 17:30", "2026-12-11 18:00"},
		{"2026-12-11 18:00", "2026-12-11 20:00"},
		{"2026-12-11 20:00", "2026-12-12 08:00"},
		{"2026-12-12 08:00", "2026-12-12 20:00"}, // Saturday: sirf 8 aur 8
		{"2026-12-13 20:30", "2026-12-14 08:00"},
	}
	s := SyncSchedule()
	if len(s) != 21 {
		t.Fatalf("slots = %d, want 21 (18 + 18:00 + 8:00 + 20:00)", len(s))
	}
	for _, c := range cases {
		if got := s.Next(ist(c.after)); !got.Equal(ist(c.want)) {
			t.Errorf("after %s: got %s, want %s", c.after, got.In(eipo.IST).Format("2006-01-02 15:04"), c.want)
		}
	}
}

func TestAllotmentSchedule(t *testing.T) {
	s := AllotmentSchedule()
	for _, c := range []struct{ after, want string }{
		{"2026-12-12 10:00", "2026-12-12 19:30"},
		{"2026-12-12 19:30", "2026-12-12 21:30"},
		{"2026-12-12 22:00", "2026-12-13 19:30"},
	} {
		if got := s.Next(ist(c.after)); !got.Equal(ist(c.want)) {
			t.Errorf("after %s: got %s", c.after, got)
		}
	}
	// UTC me diya waqt bhi IST se.
	if got := s.Next(time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)); !got.Equal(ist("2026-12-12 21:30")) {
		t.Fatalf("utc input: %s", got)
	}
}

// fakeTime: Sleep ghadi aage badhata hai.
type fakeTime struct{ t time.Time }

func (f *fakeTime) Now() time.Time { return f.t }
func (f *fakeTime) Sleep(ctx context.Context, d time.Duration) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.t = f.t.Add(d)
	return nil
}

func TestRunnerOrderOneAtATime(t *testing.T) {
	clock := &fakeTime{t: ist("2026-12-11 19:00")} // Friday
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []string
	var running atomic.Int32
	job := func(name string, took time.Duration) func(context.Context) (Result, error) {
		return func(context.Context) (Result, error) {
			if running.Add(1) != 1 {
				t.Error("do jobs saath chale")
			}
			defer running.Add(-1)
			got = append(got, name+"@"+clock.t.In(eipo.IST).Format("15:04"))
			clock.t = clock.t.Add(took)
			if len(got) == 4 {
				cancel()
			}
			return Result{}, nil
		}
	}
	r := &Runner{Now: clock.Now, Sleep: clock.Sleep, Jobs: []Job{
		{Name: "sync", Schedule: SyncSchedule(), Run: job("sync", 2*time.Minute)},
		// 19:30 wala allotment 45 min chale: 20:00 ka sync uske turant baad, chhoota nahi.
		{Name: "allot", Schedule: AllotmentSchedule(), Run: job("allot", 45*time.Minute)},
	}}
	r.Loop(ctx)
	want := "allot@19:30 sync@20:15 allot@21:30 sync@08:00"
	if strings.Join(got, " ") != want {
		t.Fatalf("got  %v\nwant %s", got, want)
	}
}

func TestRunnerSurvivesErrorAndPanic(t *testing.T) {
	clock := &fakeTime{t: ist("2026-12-11 07:59")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logs := &bytes.Buffer{}
	n := 0
	r := &Runner{Now: clock.Now, Sleep: clock.Sleep, Log: slog.New(slog.NewTextHandler(logs, nil)), Jobs: []Job{{
		Name: "sync", Schedule: SyncSchedule(), Run: func(context.Context) (Result, error) {
			n++
			switch n {
			case 1:
				return Result{}, &eipo.Error{Op: "ipomaster", Msg: "HTTP 503"}
			case 2:
				panic("boom")
			}
			cancel()
			return Result{}, nil
		}}}}
	r.Loop(ctx)
	out := logs.String()
	if n != 3 || !strings.Contains(out, "eIPO ipomaster: HTTP 503") || !strings.Contains(out, "job panic") {
		t.Fatalf("n=%d\n%s", n, out)
	}
}

func TestRunnerStopCancelsRunningJob(t *testing.T) {
	started := make(chan struct{})
	r := &Runner{
		Now:   func() time.Time { return ist("2026-12-11 07:59") },
		Sleep: func(ctx context.Context, d time.Duration) error { return ctx.Err() },
		Jobs: []Job{{Name: "sync", Schedule: Schedule{{Hour: 7, Min: 59}, {Hour: 8}}, Run: func(ctx context.Context) (Result, error) {
			close(started)
			<-ctx.Done()
			return Result{}, ctx.Err()
		}}},
	}
	stop := r.Start()
	<-started
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stop() chalte job par ruka nahi")
	}
}

// --- sync ---

type nseCount struct{ calls atomic.Int32 }

func (n *nseCount) Login(context.Context) error { n.calls.Add(1); return nil }
func (n *nseCount) IPOMaster(context.Context) ([]eipo.IPOMaster, error) {
	n.calls.Add(1)
	return nil, nil
}
func (n *nseCount) Catwise(context.Context, string) ([]eipo.Catwise, error) {
	n.calls.Add(1)
	return nil, nil
}
func (n *nseCount) Holidays(context.Context, time.Time, time.Time) ([]eipo.Holiday, error) {
	n.calls.Add(1)
	return nil, nil
}

type failBegin struct{ closed bool }

func (f *failBegin) Begin(context.Context) (pgx.Tx, error) { return nil, errors.New("begin fail") }
func (f *failBegin) Close(context.Context) error           { f.closed = true; return nil }

func TestSyncDBFirstNeverTouchesNSE(t *testing.T) {
	nse := &nseCount{}
	url := &config.Secret{}
	s := &Sync{DatabaseURL: url, NSE: nse, Connect: func(context.Context, string) (DBConn, error) {
		return nil, errors.New("connect fail")
	}}
	if _, err := s.Run(context.Background()); err == nil {
		t.Fatal("connect error lost")
	}
	conn := &failBegin{}
	s.Connect = func(context.Context, string) (DBConn, error) { return conn, nil }
	if _, err := s.Run(context.Background()); err == nil || !conn.closed {
		t.Fatalf("begin error: %v closed=%v", err, conn.closed)
	}
	if nse.calls.Load() != 0 {
		t.Fatalf("DB ke bina NSE call: %d", nse.calls.Load())
	}
}

// --- allotment ---

type fakeJobStore struct {
	lastRun *time.Time
	open    *time.Time
	claimOK bool
	saved   *time.Time
}

func (f *fakeJobStore) JobState(context.Context) (*time.Time, *time.Time, error) {
	return nil, f.lastRun, nil
}
func (f *fakeJobStore) OldestOpen(context.Context) (*time.Time, error) { return f.open, nil }
func (f *fakeJobStore) Claim(context.Context, time.Time) (bool, error) { return f.claimOK, nil }
func (f *fakeJobStore) SaveLastTo(_ context.Context, to time.Time) error {
	f.saved = &to
	return nil
}
func (f *fakeJobStore) ApplyAllotment(context.Context, string, string, int64, *int64, time.Time) (bool, error) {
	return true, nil
}

type fakeWindow struct{ calls int }

func (w *fakeWindow) AllotmentWindow(context.Context, time.Time, time.Time) ([]eipo.Allotment, error) {
	w.calls++
	return nil, nil
}

func TestAllotmentJob(t *testing.T) {
	now := ist("2026-12-11 19:30")
	open := now.Add(-48 * time.Hour)
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))

	// Kuch khula nahi: NSE call nahi.
	w := &fakeWindow{}
	a := &Allotment{Store: &fakeJobStore{claimOK: true}, NSE: w, Log: log, Now: func() time.Time { return now }}
	if _, err := a.Run(context.Background()); err != nil || w.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, w.calls)
	}

	// Khuli application: ek window call, last_to save.
	st := &fakeJobStore{claimOK: true, open: &open}
	a.Store = st
	if _, err := a.Run(context.Background()); err != nil || w.calls != 1 || st.saved == nil {
		t.Fatalf("err=%v calls=%d saved=%v", err, w.calls, st.saved)
	}

	// Kisi aur ne abhi claim kiya: error nahi, NSE call nahi.
	a.Store = &fakeJobStore{claimOK: false, open: &open}
	if _, err := a.Run(context.Background()); err != nil || w.calls != 1 {
		t.Fatalf("claimed: err=%v calls=%d", err, w.calls)
	}

	// 15 min ke andar: PlanJob skip.
	recent := now.Add(-5 * time.Minute)
	a.Store = &fakeJobStore{claimOK: true, open: &open, lastRun: &recent}
	if _, err := a.Run(context.Background()); err != nil || w.calls != 1 {
		t.Fatalf("recent: err=%v calls=%d", err, w.calls)
	}
}

// Env wala schedule: sync 09:00/18:00, allotment 09:00/20:00, roz (Sat/Sun bhi). Khaali = default.
func TestDailyScheduleFromEnv(t *testing.T) {
	syncS := Daily([]config.JobTime{{Hour: 9}, {Hour: 18}}, SyncSchedule())
	allotS := Daily([]config.JobTime{{Hour: 9}, {Hour: 20}}, AllotmentSchedule())
	if syncS.String() != "09:00,18:00" || allotS.String() != "09:00,20:00" {
		t.Fatalf("%s / %s", syncS, allotS)
	}
	for _, c := range []struct {
		s           Schedule
		after, want string
	}{
		{syncS, "2026-12-11 08:59", "2026-12-11 09:00"},
		{syncS, "2026-12-11 09:00", "2026-12-11 18:00"}, // 09:30 wala purana slot nahi
		{syncS, "2026-12-11 18:00", "2026-12-12 09:00"}, // Saturday bhi
		{allotS, "2026-12-12 09:00", "2026-12-12 20:00"},
		{allotS, "2026-12-12 20:00", "2026-12-13 09:00"},
	} {
		if got := c.s.Next(ist(c.after)); !got.Equal(ist(c.want)) {
			t.Errorf("after %s: got %s, want %s", c.after, got.In(eipo.IST).Format("2006-01-02 15:04"), c.want)
		}
	}
	if got := Daily(nil, AllotmentSchedule()).String(); got != "19:30,21:30" {
		t.Fatalf("default: %s", got)
	}
}

// Dono jobs 09:00 par: ek ke baad ek, usi client se, NSE login EK hi baar.
func TestSameSlotOneLogin(t *testing.T) {
	var logins, masters atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/login"):
			logins.Add(1)
			_, _ = w.Write([]byte(`{"status":"success","token":"tok-1","currentTime":"11-12-2026 09:00:00"}`))
		default:
			masters.Add(1)
			_, _ = w.Write([]byte(`{"status":"success","data":[]}`))
		}
	}))
	defer srv.Close()
	cfg, err := config.EIPOFromLookup(func(name string) (string, bool) {
		v, ok := map[string]string{"EIPO_ENV": "uat", "NSE_MEMBER": "M0001", "NSE_LOGIN_ID": "U0001",
			"NSE_PASSWORD": "not-a-real-password"}[name]
		return v, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.BaseURL = srv.URL + "/eipo"
	c, err := eipo.New(cfg, eipo.WithMinInterval(0))
	if err != nil {
		t.Fatal(err)
	}
	nse := Session{C: c}

	clock := &fakeTime{t: ist("2026-12-11 08:50")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []string
	var running atomic.Int32
	job := func(name string, last bool) func(context.Context) (Result, error) {
		return func(ctx context.Context) (Result, error) {
			if running.Add(1) != 1 {
				t.Error("do jobs saath chale")
			}
			defer running.Add(-1)
			got = append(got, name+"@"+clock.t.In(eipo.IST).Format("15:04"))
			if err := nse.Login(ctx); err != nil { // dono job shuru me Login bulate hain
				t.Errorf("%s login: %v", name, err)
			}
			if last {
				cancel()
			}
			return Result{}, nil
		}
	}
	at9 := []config.JobTime{{Hour: 9}}
	r := &Runner{Now: clock.Now, Sleep: clock.Sleep, Jobs: []Job{
		{Name: "sync", Schedule: Daily(at9, nil), Run: job("sync", false)},
		{Name: "allotment", Schedule: Daily(at9, nil), Run: job("allotment", true)},
	}}
	r.Loop(ctx)
	if strings.Join(got, " ") != "sync@09:00 allotment@09:00" || logins.Load() != 1 {
		t.Fatalf("got %v, logins %d", got, logins.Load())
	}
}
