package apply

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

// memSaved: in-memory SavedStore with the same rules as the table (one PAN per user, id owner).
type memSaved struct {
	mu   sync.Mutex
	rows []SavedRow
}

func (m *memSaved) ListSaved(_ context.Context, userID string) ([]SavedRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []SavedRow
	for _, r := range m.rows {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memSaved) CountSaved(ctx context.Context, userID string) (int, error) {
	l, _ := m.ListSaved(ctx, userID)
	return len(l), nil
}

func (m *memSaved) UpsertSaved(_ context.Context, r SavedRow) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for i, x := range m.rows {
		if x.UserID == r.UserID && x.ID != r.ID && bytes.Equal(x.PANHMAC, r.PANHMAC) {
			return now, ErrSavedPANExists
		}
		if x.ID == r.ID {
			if x.UserID != r.UserID {
				return now, ErrSavedNotYours
			}
			r.UpdatedAt = now
			m.rows[i] = r
			return now, nil
		}
	}
	if r.limit {
		return now, errSavedLimit
	}
	r.UpdatedAt = now
	m.rows = append(m.rows, r)
	return now, nil
}

func (m *memSaved) DeleteSaved(_ context.Context, userID, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, x := range m.rows {
		if x.ID == id && x.UserID == userID {
			m.rows = append(m.rows[:i], m.rows[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func savedSvc(t *testing.T) (*Service, *memSaved) {
	t.Helper()
	k, err := NewKeys(testKey)
	if err != nil {
		t.Fatal(err)
	}
	m := &memSaved{}
	return &Service{Saved: m, Keys: k}, m
}

func httpStatus(err error) int {
	var e *apierr.Error
	if errors.As(err, &e) {
		return e.GetStatus()
	}
	return 0
}

var (
	asha  = auth.User{ID: "11111111-1111-4111-8111-111111111111", Email: "asha@gmail.com"}
	ravi  = auth.User{ID: "22222222-2222-4222-8222-222222222222", Email: "ravi@gmail.com"}
	idOne = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	idTwo = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func nsdl() Investor {
	return Investor{PAN: "abcpe1234f", Depository: "nsdl", DPID: "in301234", ClientBenID: "12345678", UPI: "asha@okhdfc", ClientName: " Asha  Verma "}
}

func TestSavedRoundTripAndEncryption(t *testing.T) {
	s, m := savedSvc(t)
	ctx := context.Background()
	v, err := s.SaveInvestor(ctx, asha, idOne, nsdl())
	if err != nil {
		t.Fatal(err)
	}
	if v.PAN != "ABCPE1234F" || v.DPID != "IN301234" || v.ClientName != "Asha Verma" {
		t.Fatalf("not normalised: %+v", v.Investor)
	}
	// The database row holds no readable PAN, BO id, UPI or name.
	r := m.rows[0]
	for _, secret := range []string{"ABCPE1234F", "12345678", "asha@okhdfc", "Asha"} {
		if strings.Contains(string(r.Enc), secret) {
			t.Fatalf("%q stored in clear", secret)
		}
	}
	if r.PANLast4 != "234F" || len(r.PANHMAC) != 32 {
		t.Fatalf("clear columns: %q %d", r.PANLast4, len(r.PANHMAC))
	}
	list, err := s.ListSaved(ctx, asha)
	if err != nil || len(list) != 1 || list[0].Investor != v.Investor || list[0].ID != idOne {
		t.Fatalf("list: %+v %v", list, err)
	}
	// Another user sees nothing, and a row copied to another user cannot be decrypted (AAD).
	if l, _ := s.ListSaved(ctx, ravi); len(l) != 0 {
		t.Fatal("ravi sees asha's PAN")
	}
	m.rows = append(m.rows, SavedRow{ID: idTwo, UserID: ravi.ID, Enc: r.Enc, PANLast4: r.PANLast4, PANHMAC: r.PANHMAC})
	if l, _ := s.ListSaved(ctx, ravi); len(l) != 0 {
		t.Fatal("copied ciphertext decrypted for another user")
	}
}

func TestSavedValidationDuplicatesAndOwnership(t *testing.T) {
	s, _ := savedSvc(t)
	ctx := context.Background()
	in := nsdl()
	in.ClientName = ""
	if _, err := s.SaveInvestor(ctx, asha, idOne, in); httpStatus(err) != 422 {
		t.Fatalf("name required: %v", err)
	}
	if _, err := s.SaveInvestor(ctx, asha, "not-a-uuid", nsdl()); httpStatus(err) != 422 {
		t.Fatalf("bad id: %v", err)
	}
	// PAN alone (demat and UPI added later in the app) is fine; half a demat is not.
	panOnly := Investor{PAN: "BXTPM5678L", ClientName: "Dev"}
	if _, err := s.SaveInvestor(ctx, asha, idTwo, panOnly); err != nil {
		t.Fatalf("pan only: %v", err)
	}
	if err := s.DeleteInvestor(ctx, asha, idTwo); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInvestor(ctx, asha, idTwo, Investor{PAN: "BXTPM5678L", ClientName: "Dev", ClientBenID: "12345678"}); httpStatus(err) != 422 {
		t.Fatalf("client id without depository: %v", err)
	}
	cdsl := Investor{PAN: "ABCPE1234F", Depository: "CDSL", ClientBenID: "1234567812345678", UPI: "asha@ybl", ClientName: "Asha"}
	if _, err := s.SaveInvestor(ctx, asha, idOne, cdsl); err != nil {
		t.Fatalf("cdsl: %v", err)
	}
	// Same PAN under a new id = 409; editing the same id is fine.
	if _, err := s.SaveInvestor(ctx, asha, idTwo, nsdl()); httpStatus(err) != 409 {
		t.Fatalf("duplicate PAN: %v", err)
	}
	if _, err := s.SaveInvestor(ctx, asha, idOne, nsdl()); err != nil {
		t.Fatalf("edit: %v", err)
	}
	// Ravi cannot overwrite Asha's row by guessing its id, nor delete it.
	if _, err := s.SaveInvestor(ctx, ravi, idOne, nsdl()); httpStatus(err) != 404 {
		t.Fatalf("other user's id: %v", err)
	}
	if err := s.DeleteInvestor(ctx, ravi, idOne); httpStatus(err) != 404 {
		t.Fatalf("other user delete: %v", err)
	}
	if err := s.DeleteInvestor(ctx, asha, idOne); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteInvestor(ctx, asha, idOne); httpStatus(err) != 404 {
		t.Fatalf("second delete: %v", err)
	}
}

func TestSavedLimit(t *testing.T) {
	s, m := savedSvc(t)
	ctx := context.Background()
	for i := range MaxSaved {
		m.rows = append(m.rows, SavedRow{ID: string(rune('a'+i)) + idOne[1:], UserID: asha.ID, PANHMAC: []byte{byte(i)}})
	}
	if _, err := s.SaveInvestor(ctx, asha, idTwo, nsdl()); httpStatus(err) != 422 {
		t.Fatalf("21st PAN: %v", err)
	}
}

func TestSavedDisabled(t *testing.T) {
	s := &Service{}
	if _, err := s.ListSaved(context.Background(), asha); httpStatus(err) != 403 {
		t.Fatalf("no store: %v", err)
	}
}

func TestSavedMigrationText(t *testing.T) {
	sql := sqlText(t, "../../../supabase/migrations/20261218000000_saved_investors.sql")
	for _, want := range []string{
		"create table public.saved_investors",
		"investor_enc bytea not null",
		"constraint saved_investors_one_pan_per_user unique (user_id, pan_hmac)",
		"alter table public.saved_investors enable row level security",
		"revoke all on public.saved_investors from public, anon, authenticated, ipo_api, ipo_app, service_role",
		"grant select, insert, update, delete on public.saved_investors to ipo_app",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("migration missing %q", want)
		}
	}
	for _, bad := range []string{"pan text", " upi text", "client_ben_id", "to authenticated", "to anon"} {
		if strings.Contains(sql, bad) {
			t.Errorf("migration must not contain %q", bad)
		}
	}
	rb := sqlText(t, "../../../supabase/scripts/rollback_20261218000000_saved_investors.sql")
	if !strings.Contains(rb, "ipo_kasauti.drop_saved_investors") || !strings.Contains(rb, "drop table public.saved_investors") {
		t.Error("rollback needs the guard and the drop")
	}
}

// HTTP: PAN alone is accepted (demat/UPI not required by the schema), full list, delete, auth.
func TestSavedHTTP(t *testing.T) {
	s, _ := savedSvc(t)
	_, api := humatest.New(t)
	g := huma.NewGroup(api, "/api/v1")
	tok := strings.Repeat("d", 40)
	auth.Protect(api, g, func() *auth.Verifier { return nil }, &auth.DevLogin{Token: tok, User: asha})
	RegisterSaved(g, func() *Service { return s })
	authz := "Authorization: Bearer " + tok

	if r := api.Put("/api/v1/me/investors/"+idOne, authz, map[string]any{"client_name": "Dev", "pan": "BXTPM5678L"}); r.Code != 200 {
		t.Fatal("pan only:", r.Code, r.Body.String())
	}
	full := map[string]any{"client_name": "Asha", "pan": "ABCPE1234F", "depository": "NSDL", "dp_id": "IN301234", "client_ben_id": "12345678", "upi": "asha@okhdfc"}
	if r := api.Put("/api/v1/me/investors/"+idTwo, authz, full); r.Code != 200 {
		t.Fatal("full:", r.Code, r.Body.String())
	}
	r := api.Get("/api/v1/me/investors", authz)
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"client_ben_id":"12345678"`) || r.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("list:", r.Code, r.Body.String())
	}
	if r := api.Put("/api/v1/me/investors/"+idTwo, authz, map[string]any{"client_name": "Asha", "pan": "BXTPM5678L"}); r.Code != 409 {
		t.Fatal("duplicate:", r.Code)
	}
	if r := api.Delete("/api/v1/me/investors/"+idOne, authz); r.Code != 200 {
		t.Fatal("delete:", r.Code)
	}
	if r := api.Get("/api/v1/me/investors"); r.Code == 200 {
		t.Fatal("no token must not list")
	}
}
