package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/admin"
)

const adminIPO = "11111111-1111-4111-8111-111111111111"

// fakeAdminStore: DB trigger jaisa audit (prefix badle tabhi row).
type fakeAdminStore struct {
	mu       sync.Mutex
	settings map[string]*admin.Settings
	audit    []admin.AuditEntry
	calls    int
	lastBy   string
	series   *admin.Series
}

func (f *fakeAdminStore) SetSeries(_ context.Context, id string, sr *admin.Series, _ string) (*admin.Series, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != adminIPO {
		return nil, false, admin.ErrNotFound
	}
	if (sr == nil) == (f.series == nil) && (sr == nil || *sr == *f.series) {
		return f.series, false, nil
	}
	f.series = sr
	return f.series, true, nil
}

func newFakeAdminStore() *fakeAdminStore {
	return &fakeAdminStore{settings: map[string]*admin.Settings{}}
}

func (f *fakeAdminStore) ListIPOs(_ context.Context, limit int) ([]admin.IPO, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sym, open := "GUJVICTORY", "2026-12-09"
	i := admin.IPO{ID: adminIPO, CompanyName: "Guj Victory Ltd", Symbol: &sym, Status: "open", OpenDate: &open,
		Real: 3, Submitted: 2, Queued: 1}
	if s := f.settings[adminIPO]; s != nil {
		i.Override = s.Prefix
	}
	i.Series = f.series
	return []admin.IPO{i}[:min(limit, 1)], nil
}

func (f *fakeAdminStore) SetPrefix(_ context.Context, id string, p *string, by string) (*admin.Settings, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastBy = by
	if id != adminIPO {
		return nil, false, admin.ErrNotFound
	}
	cur := f.settings[id]
	var old *string
	if cur != nil {
		old = cur.Prefix
	}
	if (old == nil && p == nil) || (old != nil && p != nil && *old == *p) {
		if cur == nil {
			cur = &admin.Settings{IPOID: id}
		}
		return cur, false, nil
	}
	now := time.Now()
	s := &admin.Settings{IPOID: id, Prefix: p, UpdatedAt: &now, UpdatedBy: &by}
	f.settings[id] = s
	f.audit = append([]admin.AuditEntry{{ID: int64(len(f.audit) + 1), At: now, AdminEmail: by,
		Action: "ipo.prefix.update", IPOID: &id, OldValue: old, NewValue: p}}, f.audit...)
	return s, true, nil
}

func (f *fakeAdminStore) Audit(_ context.Context, limit int) ([]admin.AuditEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.audit[:min(limit, len(f.audit))], nil
}

var adminTok = strings.Repeat("a", 40)

func adminApp(t *testing.T, devEmail, admins string) (testApp, *fakeAdminStore) {
	t.Helper()
	env := map[string]string{"APP_ENV": "development", "AUTH_DEV_TOKEN": adminTok, "AUTH_DEV_EMAIL": devEmail,
		"DATABASE_APP_URL": "postgresql://ipo_app:not-a-real-password@127.0.0.1:1/postgres"}
	if admins != "" {
		env["ADMIN_EMAILS"] = admins
	}
	a := newApp(t, env)
	st := newFakeAdminStore()
	if a.Admin != nil {
		a.Admin.Store = st
		a.Admin.DefaultPrefix = "KAS"
	}
	return a, st
}

func (a testApp) send(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminTok)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.Handler.ServeHTTP(rec, req)
	return rec
}

func TestAdminNonAdminIs403(t *testing.T) {
	// Dev user ka email list me nahi; aur ADMIN_EMAILS hi nahi.
	for name, admins := range map[string]string{"other admin": "boss@gmail.com", "no admins": ""} {
		t.Run(name, func(t *testing.T) {
			a, st := adminApp(t, "dev@example.com", admins)
			for _, c := range []struct{ m, path, body string }{
				{"GET", "/api/v1/admin/ipos", ""},
				{"PUT", "/api/v1/admin/ipos/" + adminIPO + "/settings", `{"application_number_prefix":"zz9"}`},
				{"GET", "/api/v1/admin/audit", ""},
			} {
				rec := a.send(t, c.m, c.path, c.body)
				// Galat body par bhi 403 (422 nahi): admin jaanch body se pehle.
				if rec.Code != 403 || decodeError(t, rec).Error.Code != "admin_only" {
					t.Fatalf("%s %s: %d %s", c.m, c.path, rec.Code, rec.Body)
				}
			}
			if st.calls != 0 {
				t.Fatal("store touched")
			}
			if strings.Contains(a.logs.String(), "dev@example.com") {
				t.Fatal("email in logs")
			}
		})
	}
	// Bina token (aur AUTH_* nahi): auth pehle rokta hai.
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	if rec := a.get(t, "/api/v1/admin/ipos"); rec.Code != 503 || decodeError(t, rec).Error.Code != "auth_not_configured" || st.calls != 0 {
		t.Fatal(rec.Code)
	}
}

func TestAdminSetPrefixAndAudit(t *testing.T) {
	a, st := adminApp(t, "Dev@Example.com", "boss@gmail.com, DEV@example.com")
	put := func(body string) *httptest.ResponseRecorder {
		return a.send(t, "PUT", "/api/v1/admin/ipos/"+adminIPO+"/settings", body)
	}
	type view struct {
		Data struct {
			Prefix    *string `json:"application_number_prefix"`
			Default   *string `json:"default_prefix"`
			Effective *string `json:"effective_prefix"`
			Changed   bool    `json:"changed"`
			UpdatedBy *string `json:"updated_by"`
		} `json:"data"`
	}
	decode := func(rec *httptest.ResponseRecorder) view {
		t.Helper()
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("cache-control")
		}
		var v view
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Default: override nahi, effective = KAS.
	rec := a.send(t, "GET", "/api/v1/admin/ipos", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"application_number_prefix":null`) ||
		!strings.Contains(rec.Body.String(), `"effective_prefix":"KAS"`) || !strings.Contains(rec.Body.String(), `"real_applications":3`) ||
		!strings.Contains(rec.Body.String(), `"queued_applications":1`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	// Override.
	v := decode(put(`{"application_number_prefix":"AB"}`))
	if *v.Data.Prefix != "AB" || *v.Data.Effective != "AB" || *v.Data.Default != "KAS" || !v.Data.Changed || *v.Data.UpdatedBy != "dev@example.com" {
		t.Fatalf("%+v", v.Data)
	}
	rec = a.send(t, "GET", "/api/v1/admin/ipos", "")
	if !strings.Contains(rec.Body.String(), `"application_number_prefix":"AB"`) || !strings.Contains(rec.Body.String(), `"effective_prefix":"AB"`) {
		t.Fatal(rec.Body.String())
	}
	// Wahi dobara: changed false, audit nahi badha.
	if v := decode(put(`{"application_number_prefix":"AB"}`)); v.Data.Changed {
		t.Fatal("same value changed")
	}
	// null = default par wapas.
	v = decode(put(`{"application_number_prefix":null}`))
	if v.Data.Prefix != nil || *v.Data.Effective != "KAS" || !v.Data.Changed {
		t.Fatalf("%+v", v.Data)
	}
	if st.lastBy != "dev@example.com" {
		t.Fatal(st.lastBy)
	}

	// Audit: naye pehle, old/new sahi, limit.
	rec = a.send(t, "GET", "/api/v1/admin/audit?limit=50", "")
	var audit struct {
		Data []struct {
			Admin string  `json:"admin_email"`
			Old   *string `json:"old_value"`
			New   *string `json:"new_value"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &audit); err != nil || rec.Code != 200 || len(audit.Data) != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if d := audit.Data[0]; *d.Old != "AB" || d.New != nil || d.Admin != "dev@example.com" {
		t.Fatalf("%+v", d)
	}
	if d := audit.Data[1]; d.Old != nil || *d.New != "AB" {
		t.Fatalf("%+v", d)
	}
	if rec := a.send(t, "GET", "/api/v1/admin/audit?limit=1", ""); strings.Count(rec.Body.String(), `"action"`) != 1 {
		t.Fatal(rec.Body.String())
	}
	if rec := a.send(t, "GET", "/api/v1/admin/audit?limit=201", ""); rec.Code != 422 {
		t.Fatal("limit max", rec.Code)
	}
	if strings.Contains(a.logs.String(), "dev@example.com") || !strings.Contains(a.logs.String(), "ipo prefix changed") {
		t.Fatal(a.logs.String())
	}
}

func TestAdminBadPrefixIs422(t *testing.T) {
	a, st := adminApp(t, "dev@example.com", "dev@example.com")
	for _, body := range []string{
		`{"application_number_prefix":"ab"}`, `{"application_number_prefix":"ABCDE"}`,
		`{"application_number_prefix":"A1"}`, `{"application_number_prefix":""}`,
		`{"application_number_prefix":"A B"}`, `{"application_number_prefix":5}`, `{}`, `not json`,
	} {
		rec := a.send(t, "PUT", "/api/v1/admin/ipos/"+adminIPO+"/settings", body)
		e := decodeError(t, rec)
		if rec.Code != 422 || e.Error.Code != "validation_error" {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
		if strings.Contains(string(e.Error.Details), "ABCDE") {
			t.Fatal("input reflected")
		}
	}
	if st.calls != 0 {
		t.Fatal("store called on bad input")
	}
	// Anjaan IPO / galat id: 404.
	for _, id := range []string{"22222222-2222-4222-8222-222222222222", "nahi-hai"} {
		rec := a.send(t, "PUT", "/api/v1/admin/ipos/"+id+"/settings", `{"application_number_prefix":"AB"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d", id, rec.Code)
		}
	}
}

func TestAdminSeries(t *testing.T) {
	a, _ := adminApp(t, "dev@example.com", "dev@example.com")
	put := func(body string) *httptest.ResponseRecorder {
		return a.send(t, "PUT", "/api/v1/admin/ipos/"+adminIPO+"/series", body)
	}
	type series struct {
		Start, End string
		Next       *string
		Total      int64
		Used       int64
		Remaining  int64
	}
	var res struct {
		Data struct {
			Series  *series `json:"series"`
			Changed bool    `json:"changed"`
		} `json:"data"`
	}
	rec := put(`{"start":"JBL121690001","end":"JBL121691001"}`)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if s := res.Data.Series; !res.Data.Changed || s == nil || s.Start != "JBL121690001" || s.End != "JBL121691001" ||
		s.Next == nil || *s.Next != "JBL121690001" || s.Total != 1001 || s.Used != 0 || s.Remaining != 1001 {
		t.Fatalf("%s", rec.Body)
	}
	// Wahi range dobara: kuch nahi badla.
	if rec = put(`{"start":"JBL121690001","end":"JBL121691001"}`); !strings.Contains(rec.Body.String(), `"changed":false`) {
		t.Fatal(rec.Body)
	}
	// List me bhi dikhe.
	if rec = a.send(t, "GET", "/api/v1/admin/ipos", ""); !strings.Contains(rec.Body.String(), `"start":"JBL121690001"`) {
		t.Fatal(rec.Body)
	}
	for _, bad := range []string{
		`{"start":"JBL121690001","end":"JBX121691001"}`,           // prefix alag
		`{"start":"JBL121691001","end":"JBL121690001"}`,           // ulta
		`{"start":"JBL1","end":"JBL121691001"}`,                   // lambai alag
		`{"start":"jbl121690001","end":"jbl121691001"}`,           // chhote akshar
		`{"start":"ABCDEFGH123456789","end":"ABCDEFGH123456790"}`, // 16 se lamba
		`{"start":"JBL121690001","end":null}`,
	} {
		if rec = put(bad); rec.Code != 422 || !strings.Contains(rec.Body.String(), "invalid_series") {
			t.Fatalf("%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if rec = put(`{"start":null,"end":null}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"series":null`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec = a.send(t, "PUT", "/api/v1/admin/ipos/99999999-9999-4999-8999-999999999999/series", `{"start":"A1","end":"A2"}`); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}
