package apply

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/auth"
)

// Saved investors: the account's saved PANs (family), the same list in the app and on the website.
// Name, PAN, depository, DP id, client/BO id and UPI live only in investor_enc (AES-256-GCM, AAD bound
// to user and row); the database sees only pan_last4 and a keyed PAN hash (one PAN once per user).

// MaxSaved: saved PANs per account.
const MaxSaved = 20

// SavedInvestor: one saved PAN as the owner sees it (full values: the app needs them to apply).
type SavedInvestor struct {
	ID        string    `json:"id" doc:"Chosen by the app/website (UUID), so a save can be repeated safely"`
	Investor            // pan, depository, dp_id, client_ben_id, upi, client_name
	UpdatedAt time.Time `json:"updated_at"`
}

// SavedRow: what the database keeps.
type SavedRow struct {
	ID, UserID string
	Enc        []byte
	PANLast4   string
	PANHMAC    []byte
	UpdatedAt  time.Time
	// limit: the user already has MaxSaved rows, so only an edit may succeed.
	// shortcut: count-then-insert can let two parallel saves pass the limit by one; fine for 20 rows.
	limit bool
}

// SavedStore: saved_investors (ipo_app). Every call is scoped to one user.
type SavedStore interface {
	ListSaved(ctx context.Context, userID string) ([]SavedRow, error)
	CountSaved(ctx context.Context, userID string) (int, error)
	// UpsertSaved: insert, or update the user's own row with this id. ErrSavedPANExists when the
	// user already has this PAN under another id; ErrSavedNotYours when the id belongs to someone else.
	UpsertSaved(ctx context.Context, r SavedRow) (time.Time, error)
	// DeleteSaved: false = no such row for this user.
	DeleteSaved(ctx context.Context, userID, id string) (bool, error)
}

var (
	ErrSavedPANExists = errors.New("this PAN is already saved")
	ErrSavedNotYours  = errors.New("saved investor id belongs to another user")
	uuidRe            = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func savedAAD(userID, id string) string { return "saved:" + userID + ":" + id }

func (s *Service) savedReady() error {
	if s.Saved == nil || s.Keys == nil {
		return apierr.New(http.StatusForbidden, "saved_disabled", "Saved PANs are not available right now.", nil)
	}
	return nil
}

// ListSaved: the user's saved PANs, oldest first, decrypted. A row that cannot be decrypted is skipped
// (logged without values) rather than failing the whole list.
func (s *Service) ListSaved(ctx context.Context, u auth.User) ([]SavedInvestor, error) {
	if err := s.savedReady(); err != nil {
		return nil, err
	}
	rows, err := s.Saved.ListSaved(ctx, u.ID)
	if err != nil {
		s.log().ErrorContext(ctx, "saved: list failed", "error", err.Error())
		return nil, apierr.Internal()
	}
	out := make([]SavedInvestor, 0, len(rows))
	for _, r := range rows {
		plain, err := s.Keys.Open(savedAAD(u.ID, r.ID), r.Enc)
		var inv Investor
		if err == nil {
			err = json.Unmarshal(plain, &inv)
		}
		if err != nil {
			s.log().ErrorContext(ctx, "saved: row could not be read", "id", r.ID)
			continue
		}
		out = append(out, SavedInvestor{ID: r.ID, Investor: inv, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// SaveInvestor: add or edit one saved PAN (name required). Same id again = edit.
func (s *Service) SaveInvestor(ctx context.Context, u auth.User, id string, in Investor) (*SavedInvestor, error) {
	if err := s.savedReady(); err != nil {
		return nil, err
	}
	if !uuidRe.MatchString(id) {
		return nil, errValidation([]FieldError{{Field: "id", Code: "invalid_id"}})
	}
	in = in.normalise()
	if errs := in.validateSaved(); len(errs) > 0 {
		return nil, errValidation(errs)
	}
	plain, err := json.Marshal(in)
	if err != nil {
		return nil, apierr.Internal()
	}
	enc, err := s.Keys.Seal(savedAAD(u.ID, id), plain)
	if err != nil {
		return nil, apierr.Internal()
	}
	// Limit counts rows before this save; editing an existing row never hits it.
	n, err := s.Saved.CountSaved(ctx, u.ID)
	if err != nil {
		return nil, apierr.Internal()
	}
	at, err := s.Saved.UpsertSaved(ctx, SavedRow{ID: id, UserID: u.ID, Enc: enc, PANLast4: in.PAN[6:], PANHMAC: s.Keys.PANHash(in.PAN), limit: n >= MaxSaved})
	switch {
	case errors.Is(err, ErrSavedPANExists):
		return nil, apierr.New(http.StatusConflict, "pan_already_saved", "This PAN is already saved.", nil)
	case errors.Is(err, ErrSavedNotYours):
		return nil, apierr.NotFound("Saved PAN not found.")
	case errors.Is(err, errSavedLimit):
		return nil, apierr.New(http.StatusUnprocessableEntity, "too_many_saved", "You can save up to 20 PANs.", nil)
	case err != nil:
		s.log().ErrorContext(ctx, "saved: save failed", "error", err.Error())
		return nil, apierr.Internal()
	}
	return &SavedInvestor{ID: id, Investor: in, UpdatedAt: at}, nil
}

// DeleteInvestor: remove one saved PAN.
func (s *Service) DeleteInvestor(ctx context.Context, u auth.User, id string) error {
	if err := s.savedReady(); err != nil {
		return err
	}
	if !uuidRe.MatchString(id) {
		return apierr.NotFound("Saved PAN not found.")
	}
	ok, err := s.Saved.DeleteSaved(ctx, u.ID, id)
	if err != nil {
		return apierr.Internal()
	}
	if !ok {
		return apierr.NotFound("Saved PAN not found.")
	}
	return nil
}

var errSavedLimit = errors.New("too many saved investors")

// validateSaved: name and PAN required; demat and UPI optional (the app can save a PAN alone and add
// them later), but checked like an application when given.
func (in Investor) validateSaved() []FieldError {
	var out []FieldError
	for _, e := range in.validate() {
		switch {
		case in.Depository == "" && (e.Field == "investor.depository" || e.Field == "investor.dp_id" || e.Field == "investor.client_ben_id"):
		case in.UPI == "" && e.Field == "investor.upi":
		default:
			out = append(out, e)
		}
	}
	if in.Depository == "" && (in.DPID != "" || in.ClientBenID != "") {
		out = append(out, FieldError{Field: "investor.depository", Code: "invalid_depository"})
	}
	if in.ClientName == "" {
		out = append(out, FieldError{Field: "investor.client_name", Code: "required"})
	}
	return out
}

// --- Postgres (ipo_app) ------------------------------------------------------------------------

func (s *PGStore) ListSaved(ctx context.Context, userID string) ([]SavedRow, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select id::text, investor_enc, pan_last4, updated_at
		from public.saved_investors where user_id = $1 order by created_at, id limit $2`, userID, MaxSaved)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SavedRow, error) {
		x := SavedRow{UserID: userID}
		err := r.Scan(&x.ID, &x.Enc, &x.PANLast4, &x.UpdatedAt)
		return x, err
	})
}

func (s *PGStore) CountSaved(ctx context.Context, userID string) (int, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from public.saved_investors where user_id = $1`, userID).Scan(&n)
	return n, err
}

func (s *PGStore) UpsertSaved(ctx context.Context, r SavedRow) (time.Time, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	// Update only the caller's own row; a new row only while under the limit.
	var at time.Time
	err := s.Pool.QueryRow(ctx, `update public.saved_investors
		set investor_enc = $3, pan_last4 = $4, pan_hmac = $5, updated_at = now()
		where id = $1 and user_id = $2 returning updated_at`, r.ID, r.UserID, r.Enc, r.PANLast4, r.PANHMAC).Scan(&at)
	if err == nil {
		return at, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return at, savedErr(err)
	}
	if r.limit {
		return at, errSavedLimit
	}
	err = s.Pool.QueryRow(ctx, `insert into public.saved_investors (id, user_id, investor_enc, pan_last4, pan_hmac)
		values ($1, $2, $3, $4, $5) returning updated_at`, r.ID, r.UserID, r.Enc, r.PANLast4, r.PANHMAC).Scan(&at)
	return at, savedErr(err)
}

func (s *PGStore) DeleteSaved(ctx context.Context, userID, id string) (bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	t, err := s.Pool.Exec(ctx, `delete from public.saved_investors where id = $1 and user_id = $2`, id, userID)
	return t.RowsAffected() == 1, err
}

func savedErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		switch pg.ConstraintName {
		case "saved_investors_one_pan_per_user":
			return ErrSavedPANExists
		case "saved_investors_pkey":
			return ErrSavedNotYours // the id exists for another user
		}
	}
	return err
}

// --- HTTP: /me/investors (protected group) -------------------------------------------------------

type savedListOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[[]SavedInvestor]
}

type savedPutInput struct {
	ID   string `path:"id" maxLength:"36"`
	Body SavedBody
}

// SavedBody: PUT body. Name and PAN required; demat and UPI optional (omitempty keeps them out of the
// schema's required list; the app can save a PAN alone). Values are checked by validateSaved.
type SavedBody struct {
	ClientName  string `json:"client_name" maxLength:"64"`
	PAN         string `json:"pan" maxLength:"16"`
	Depository  string `json:"depository,omitempty" maxLength:"8"`
	DPID        string `json:"dp_id,omitempty" maxLength:"16"`
	ClientBenID string `json:"client_ben_id,omitempty" maxLength:"24"`
	UPI         string `json:"upi,omitempty" maxLength:"64"`
}

func (b SavedBody) String() string { return "****" }

func (b SavedBody) investor() Investor {
	return Investor{PAN: b.PAN, Depository: b.Depository, DPID: b.DPID, ClientBenID: b.ClientBenID, UPI: b.UPI, ClientName: b.ClientName}
}

type savedOneOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[SavedInvestor]
}

type savedDeleteInput struct {
	ID string `path:"id" maxLength:"36"`
}

type savedDeleteOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[map[string]bool]
}

// RegisterSaved: GET /me/investors, PUT /me/investors/{id}, DELETE /me/investors/{id}.
// svc nil = 403 (apply off on this server).
func RegisterSaved(g huma.API, svc func() *Service) {
	ready := func(ctx context.Context) (*Service, auth.User, error) {
		u, ok := auth.FromContext(ctx)
		if !ok {
			return nil, u, apierr.New(http.StatusUnauthorized, "unauthorized", "Sign in again.", nil)
		}
		x := svc()
		if x == nil {
			return nil, u, apierr.New(http.StatusForbidden, "saved_disabled", "Saved PANs are not available right now.", nil)
		}
		return x, u, nil
	}
	errs := []int{http.StatusForbidden, http.StatusInternalServerError}

	huma.Register(g, huma.Operation{
		OperationID: "list-saved-investors", Method: http.MethodGet, Path: "/me/investors",
		Summary: "My saved PANs (full values, decrypted for the owner only)", Tags: []string{"saved"}, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*savedListOutput, error) {
		x, u, err := ready(ctx)
		if err != nil {
			return nil, err
		}
		list, err := x.ListSaved(ctx, u)
		if err != nil {
			return nil, err
		}
		return &savedListOutput{CacheControl: "private, no-store", Body: apierr.Envelope[[]SavedInvestor]{Data: list}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "save-investor", Method: http.MethodPut, Path: "/me/investors/{id}",
		Summary: "Add or edit a saved PAN", Tags: []string{"saved"}, MaxBodyBytes: 4 * 1024,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *savedPutInput) (*savedOneOutput, error) {
		x, u, err := ready(ctx)
		if err != nil {
			return nil, err
		}
		v, err := x.SaveInvestor(ctx, u, in.ID, in.Body.investor())
		if err != nil {
			return nil, err
		}
		return &savedOneOutput{CacheControl: "private, no-store", Body: apierr.Envelope[SavedInvestor]{Data: *v}}, nil
	})

	huma.Register(g, huma.Operation{
		OperationID: "delete-saved-investor", Method: http.MethodDelete, Path: "/me/investors/{id}",
		Summary: "Remove a saved PAN", Tags: []string{"saved"},
		Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *savedDeleteInput) (*savedDeleteOutput, error) {
		x, u, err := ready(ctx)
		if err != nil {
			return nil, err
		}
		if err := x.DeleteInvestor(ctx, u, in.ID); err != nil {
			return nil, err
		}
		return &savedDeleteOutput{CacheControl: "private, no-store", Body: apierr.Envelope[map[string]bool]{Data: map[string]bool{"deleted": true}}}, nil
	})
}
