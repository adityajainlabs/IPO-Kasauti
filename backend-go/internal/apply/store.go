package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nsecal"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrDuplicateKey = errors.New("idempotency key already used")
	ErrActiveExists = errors.New("active application exists")
	// ErrNumberUnavailable: prefix galat, ya prefix + sequence 16 se lamba (NSE String(16)).
	// Create transaction rollback hota hai; NSE tak kuch nahi jaata.
	ErrNumberUnavailable = errors.New("application number unavailable")
)

// IPORef: ipo_public se (API sirf view padhta hai). Prefix: ipo_settings ka override, nil = default.
// Series: is IPO ki number series set hai (merchant banker ki range).
type IPORef struct {
	ID     string
	Symbol string
	Prefix *string
	Series bool
}

// StoredBid: application_bids ki row.
type StoredBid struct {
	No          int16
	Quantity    int64
	AtCutOff    bool
	PricePaise  *int64
	AmountPaise int64
	RefNo       *int64
	Status      *string
	ReasonCode  *int32
	Reason      *string
	Remark      string // NSE ko gaya remark: "b1".. ya series ka application number
}

// Application: applications ki row (investor_enc/pan_hmac ke bina).
type Application struct {
	ID                 string
	UserID             string
	IPOID              string
	Symbol             string
	Number             string
	CaCode             string
	Status             string
	DryRun             bool
	AmountPaise        int64
	NSEStatus          *string
	NSEReasonCode      *int32
	NSEReason          *string
	DPVerStatus        *string
	DPVerFailCode      *string
	DPVerReason        *string
	UPIPaymentStatus   *int32
	UPIPayReason       *string
	UPIAmtBlockedPaise *int64
	NSETimestamp       *string
	NSECheckedAt       *time.Time
	CancelRequestedAt  *time.Time
	AllottedQuantity   *int64
	AllotmentPaise     *int64 // allotment price
	AllotmentCheckedAt *time.Time
	PANLast4           string
	UPIMasked          string
	RequestHash        []byte
	QueuedFor          *time.Time // queued: agla bidding din (date, UTC aadhi raat jaisa pgx deta hai)
	SentAt             *time.Time // sender ka claim (queue se NSE add ki koshish)
	FailCode           *string    // hamari taraf ka fail code (jaise price_band_changed)
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Bids               []StoredBid
}

// NewApplication: insert ke liye. Number store banata hai (prefix + sequence, kul 16).
type NewApplication struct {
	ID          string
	UserID      string
	IPOID       string
	Symbol      string
	CaCode      string
	AmountPaise int64
	IdemKey     string
	RequestHash []byte
	InvestorEnc []byte
	PANLast4    string
	PANHMAC     []byte
	UPIMasked   string
	DryRun      bool
	Prefix      string
	// Series: number IPO ki series se lo (khatam ho to Prefix + sequence). Dry run me false.
	Series bool
	Bids   []PlanBid
	Event  map[string]any // "application.created" ka masked payload
	// Queued: true = status "queued" (NSE ko abhi nahi), QueuedFor = agla bidding din (IST).
	Queued    bool
	QueuedFor time.Time
}

// BidOutcome: NSE jawab ki ek bid.
type BidOutcome struct {
	No         int16
	RefNo      *int64
	Status     *string
	ReasonCode *int32
	Reason     *string
}

// Outcome: NSE jawab (add ya fetch) se row ka naya haal.
type Outcome struct {
	Status             string // pending | submitted | failed
	NSEStatus          *string
	NSEReasonCode      *int32
	NSEReason          *string
	DPVerStatus        *string
	DPVerFailCode      *string
	DPVerReason        *string
	UPIPaymentStatus   *int32
	UPIPayReason       *string
	UPIAmtBlockedPaise *int64
	NSETimestamp       *string
	Bids               []BidOutcome
}

// Store: applications ka DB. Asli: ipo_app role (DATABASE_APP_URL). Tests me fake.
type Store interface {
	IPO(ctx context.Context, id string) (*IPORef, error)
	FindByKey(ctx context.Context, userID, key string) (*Application, error) // nil = nahi
	Create(ctx context.Context, n NewApplication) (*Application, error)
	SaveOutcome(ctx context.Context, id string, o Outcome, checkedAt time.Time) error
	Touch(ctx context.Context, id string, checkedAt time.Time) error // sirf nse_checked_at
	Get(ctx context.Context, userID, id string) (*Application, error)
	List(ctx context.Context, userID string, limit int) ([]Application, error)
	AddEvent(ctx context.Context, appID string, kind string, httpStatus int, payload map[string]any) error
	// InvestorEnc: cancel ke liye investor_enc (sirf apni application).
	InvestorEnc(ctx context.Context, userID, id string) ([]byte, error)
	// SetCancelRequested: at nil = hatao (cancel pakka fail).
	SetCancelRequested(ctx context.Context, id string, at *time.Time) error
	// SaveAllotment: qty nil = NSE ke paas abhi nahi (sirf checked_at).
	SaveAllotment(ctx context.Context, id string, qty, pricePaise *int64, at time.Time) error
	// PendingForReconcile: saare users ki asli (dry run nahi) pending applications, since ke baad
	// bani, purani pehle, zyada se zyada limit.
	PendingForReconcile(ctx context.Context, now time.Time, limit int) ([]PendingRef, error)
	// SavePayStatus: sirf UPI payment ka haal aur nse_checked_at (status/bids nahi chhuta).
	SavePayStatus(ctx context.Context, id string, status int32, blockedPaise *int64, checkedAt time.Time) error
	// Holidays: nse_holidays ki IPO chhuttiyan. Table khaali = nil (chhuttiyan pata nahi).
	Holidays(ctx context.Context) (nsecal.Holidays, error)
	// CancelQueued: sirf status queued ho to cancelled. false = queued nahi (jaise sender le gaya).
	CancelQueued(ctx context.Context, id string) (bool, error)

	// --- queue sender ---
	// DueQueued: status queued, queued_for <= day, (created_at, id) cursor ke baad, purani pehle.
	DueQueued(ctx context.Context, day time.Time, after QueueCursor, limit int) ([]QueuedRef, error)
	// CountDueQueued: abhi bachi (queued, queued_for <= day).
	CountDueQueued(ctx context.Context, day time.Time) (int, error)
	// ClaimQueued: queued -> submitting + sent_at. false = koi aur le gaya / queued nahi.
	ClaimQueued(ctx context.Context, id string, at time.Time) (bool, error)
	// FailQueued: queued ya submitting -> failed + fail_code (+ event). false = in dono me nahi.
	FailQueued(ctx context.Context, id, code string) (bool, error)
	// Requeue: queued ka queued_for badlo (jaise server us din band tha).
	Requeue(ctx context.Context, id string, day time.Time) error
	// MarkPending: submitting -> pending (NSE ka jawab pakka nahi; reconcile dekhega). Warna no-op.
	MarkPending(ctx context.Context, id string) error
	// SweepSubmitting: sent_at before se purani submitting -> pending (sender beech me ruka).
	SweepSubmitting(ctx context.Context, before time.Time) (int, error)
}

// QueueCursor: DueQueued ka keyset (zero = shuru se).
type QueueCursor struct {
	CreatedAt time.Time
	ID        string
}

// QueuedRef: sender ke liye (investor_enc nahi).
type QueuedRef struct {
	ID, UserID string
	CreatedAt  time.Time
}

// PendingRef: background reconcile ke liye (investor_enc nahi).
type PendingRef struct{ ID, UserID string }

// PGStore: pgx pool (ipo_app).
type PGStore struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

func (s *PGStore) ctx(ctx context.Context) (context.Context, context.CancelFunc) {
	t := s.Timeout
	if t <= 0 {
		t = 5 * time.Second
	}
	return context.WithTimeout(ctx, t)
}

func (s *PGStore) IPO(ctx context.Context, id string) (*IPORef, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var r IPORef
	err := s.Pool.QueryRow(ctx, `select p.id::text, coalesce(p.symbol, ''), st.application_number_prefix,
		st.series_start is not null
		from public.ipo_public p left join public.ipo_settings st on st.ipo_id = p.id where p.id = $1`, id).
		Scan(&r.ID, &r.Symbol, &r.Prefix, &r.Series)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &r, err
}

const appColumns = `a.id::text, a.user_id::text, a.ipo_id::text, a.symbol, a.application_number, a.ca_code,
	a.status, a.dry_run, (a.amount * 100)::bigint, a.nse_status, a.nse_reason_code, a.nse_reason,
	a.dp_ver_status, a.dp_ver_fail_code, a.dp_ver_reason, a.upi_payment_status, a.upi_pay_reason,
	(a.upi_amt_blocked * 100)::bigint, a.nse_timestamp, a.nse_checked_at, a.cancel_requested_at, a.allotted_quantity,
	(a.allotment_price * 100)::bigint, a.allotment_checked_at, a.pan_last4, a.upi_masked,
	a.request_hash, a.queued_for, a.sent_at, a.fail_code, a.created_at, a.updated_at`

func scanApp(row pgx.Row) (*Application, error) {
	var a Application
	err := row.Scan(&a.ID, &a.UserID, &a.IPOID, &a.Symbol, &a.Number, &a.CaCode, &a.Status, &a.DryRun,
		&a.AmountPaise, &a.NSEStatus, &a.NSEReasonCode, &a.NSEReason, &a.DPVerStatus, &a.DPVerFailCode,
		&a.DPVerReason, &a.UPIPaymentStatus, &a.UPIPayReason, &a.UPIAmtBlockedPaise, &a.NSETimestamp,
		&a.NSECheckedAt, &a.CancelRequestedAt, &a.AllottedQuantity, &a.AllotmentPaise,
		&a.AllotmentCheckedAt, &a.PANLast4, &a.UPIMasked, &a.RequestHash, &a.QueuedFor, &a.SentAt, &a.FailCode,
		&a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadBids(ctx context.Context, q querier, apps []*Application) error {
	if len(apps) == 0 {
		return nil
	}
	ids := make([]string, len(apps))
	byID := map[string]*Application{}
	for i, a := range apps {
		ids[i] = a.ID
		byID[a.ID] = a
	}
	rows, err := q.Query(ctx, `select application_id::text, bid_no, quantity, at_cut_off, (price * 100)::bigint,
		(amount * 100)::bigint, bid_reference_number, status, reason_code, reason, coalesce(remark, '')
		from public.application_bids where application_id = any($1::uuid[]) order by application_id, bid_no`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b StoredBid
		if err := rows.Scan(&id, &b.No, &b.Quantity, &b.AtCutOff, &b.PricePaise, &b.AmountPaise, &b.RefNo,
			&b.Status, &b.ReasonCode, &b.Reason, &b.Remark); err != nil {
			return err
		}
		if a := byID[id]; a != nil {
			a.Bids = append(a.Bids, b)
		}
	}
	return rows.Err()
}

func (s *PGStore) one(ctx context.Context, where string, args ...any) (*Application, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	a, err := scanApp(s.Pool.QueryRow(ctx, `select `+appColumns+` from public.applications a where `+where, args...))
	if err != nil {
		return nil, err
	}
	if err := loadBids(ctx, s.Pool, []*Application{a}); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *PGStore) FindByKey(ctx context.Context, userID, key string) (*Application, error) {
	a, err := s.one(ctx, `a.user_id = $1 and a.idempotency_key = $2`, userID, key)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return a, err
}

func (s *PGStore) Get(ctx context.Context, userID, id string) (*Application, error) {
	return s.one(ctx, `a.user_id = $1 and a.id = $2`, userID, id)
}

func (s *PGStore) List(ctx context.Context, userID string, limit int) ([]Application, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	rows, err := s.Pool.Query(ctx, `select `+appColumns+` from public.applications a where a.user_id = $1
		order by a.created_at desc, a.id limit $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	var apps []*Application
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		apps = append(apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := loadBids(ctx, s.Pool, apps); err != nil {
		return nil, err
	}
	out := make([]Application, len(apps))
	for i, a := range apps {
		out[i] = *a
	}
	return out, nil
}

// NumberWidth: NSE applicationNumber ki lambai (prefix samet).
const NumberWidth = 16

var prefixRe = regexp.MustCompile(`^[A-Z]{1,4}$`)

// ValidPrefix: application number ka prefix, 1-4 capital letters.
func ValidPrefix(p string) bool { return prefixRe.MatchString(p) }

// applicationNumber: prefix + zero-padded sequence, theek 16. Zyada lamba = ErrNumberUnavailable.
func applicationNumber(prefix string, seq int64) (string, error) {
	if !ValidPrefix(prefix) || seq <= 0 {
		return "", ErrNumberUnavailable
	}
	n := fmt.Sprintf("%s%0*d", prefix, NumberWidth-len(prefix), seq)
	if len(n) != NumberWidth {
		return "", ErrNumberUnavailable
	}
	return n, nil
}

// Create: ek transaction me number, application, bids aur "created" event. NSE se pehle commit.
func (s *PGStore) Create(ctx context.Context, n NewApplication) (*Application, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // commit ke baad no-op

	// Series: row lock se ek-ek number; rollback par number wapas (beech me gap nahi).
	number, fromSeries := "", false
	if n.Series {
		err := tx.QueryRow(ctx, `update public.ipo_settings set series_next = series_next + 1
			where ipo_id = $1 and series_next <= series_end
			returning series_prefix || lpad((series_next - 1)::text, series_width, '0')`, n.IPOID).Scan(&number)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		fromSeries = err == nil // ErrNoRows = series khatam: prefix + sequence
	}
	if !fromSeries {
		var seq int64
		if err := tx.QueryRow(ctx, `select nextval('public.application_number_seq')`).Scan(&seq); err != nil {
			return nil, err
		}
		if number, err = applicationNumber(n.Prefix, seq); err != nil {
			return nil, err
		}
	}
	status, queuedFor := "pending", (*string)(nil)
	if n.Queued {
		d := nsecal.Key(n.QueuedFor)
		status, queuedFor = "queued", &d
	}
	_, err = tx.Exec(ctx, `insert into public.applications (id, user_id, ipo_id, symbol, application_number,
		ca_code, amount, idempotency_key, request_hash, investor_enc, enc_key_version, pan_last4, pan_hmac,
		upi_masked, dry_run, status, queued_for)
		values ($1, $2, $3, $4, $5, $6, $7::bigint / 100.0, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17::date)`,
		n.ID, n.UserID, n.IPOID, n.Symbol, number, n.CaCode, n.AmountPaise, n.IdemKey, n.RequestHash,
		n.InvestorEnc, KeyVersion, n.PANLast4, n.PANHMAC, n.UPIMasked, n.DryRun, status, queuedFor)
	if err != nil {
		return nil, classify(err)
	}
	for _, b := range n.Bids {
		var price any
		if !b.AtCutOff {
			price = b.PricePaise
		}
		if _, err := tx.Exec(ctx, `insert into public.application_bids (application_id, bid_no, quantity,
			at_cut_off, price, amount, remark) values ($1, $2, $3, $4, $5::bigint / 100.0, $6::bigint / 100.0, $7)`,
			n.ID, b.No, b.Quantity, b.AtCutOff, price, b.AmountPaise, newRemark(number, fromSeries, b.No)); err != nil {
			return nil, err
		}
	}
	kind := "application.created"
	if n.Queued {
		kind = "application.queued"
	}
	if err := addEvent(ctx, tx, n.ID, kind, 0, n.Event); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, classify(err)
	}
	return s.one(ctx, `a.id = $1`, n.ID)
}

func remark(no int) string { return fmt.Sprintf("b%d", no) }

// newRemark: series ka number ho to wahi har bid ke remark me (merchant banker isi se ginta hai),
// warna "b1".."b3".
func newRemark(number string, fromSeries bool, no int) string {
	if fromSeries {
		return number
	}
	return remark(no)
}

// bidRemark: DB me jo remark gaya wahi NSE ko; purani row / fake me khaali ho to "bN".
func bidRemark(app *Application, no int) string {
	for _, b := range app.Bids {
		if int(b.No) == no && b.Remark != "" {
			return b.Remark
		}
	}
	return remark(no)
}

func classify(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		switch pg.ConstraintName {
		case "applications_user_id_idempotency_key_key":
			return ErrDuplicateKey
		case "applications_one_active_per_user_ipo", "applications_one_active_per_pan_ipo":
			return ErrActiveExists
		}
	}
	return err
}

func (s *PGStore) SaveOutcome(ctx context.Context, id string, o Outcome, checkedAt time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck
	// DP / UPI ka haal: jawab me na aaye to purana rehne do (callback ne diya ho sakta hai).
	_, err = tx.Exec(ctx, `update public.applications set status = $2, nse_status = $3, nse_reason_code = $4,
		nse_reason = $5, dp_ver_status = coalesce($6, dp_ver_status), dp_ver_fail_code = $7, dp_ver_reason = $8,
		upi_payment_status = coalesce($9, upi_payment_status), upi_pay_reason = coalesce($10, upi_pay_reason),
		upi_amt_blocked = coalesce($11::bigint / 100.0, upi_amt_blocked), nse_timestamp = coalesce($12, nse_timestamp),
		nse_checked_at = $13, updated_at = now() where id = $1`,
		id, o.Status, o.NSEStatus, o.NSEReasonCode, o.NSEReason, o.DPVerStatus, o.DPVerFailCode, o.DPVerReason,
		o.UPIPaymentStatus, o.UPIPayReason, o.UPIAmtBlockedPaise, o.NSETimestamp, checkedAt)
	if err != nil {
		return classify(err)
	}
	for _, b := range o.Bids {
		if _, err := tx.Exec(ctx, `update public.application_bids set bid_reference_number = coalesce($3, bid_reference_number),
			status = $4, reason_code = $5, reason = $6, updated_at = now() where application_id = $1 and bid_no = $2`,
			id, b.No, b.RefNo, b.Status, b.ReasonCode, b.Reason); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// SavePayStatus: sirf UPI ka haal + nse_checked_at (cancelled application ka block chhootna).
func (s *PGStore) SavePayStatus(ctx context.Context, id string, status int32, blockedPaise *int64, checkedAt time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set upi_payment_status = $2,
		upi_amt_blocked = coalesce($3::bigint / 100.0, upi_amt_blocked), nse_checked_at = $4, updated_at = now()
		where id = $1`, id, status, blockedPaise, checkedAt)
	return err
}

func (s *PGStore) Touch(ctx context.Context, id string, checkedAt time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set nse_checked_at = $2 where id = $1`, id, checkedAt)
	return err
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func addEvent(ctx context.Context, q execer, appID, kind string, httpStatus int, payload map[string]any) error {
	b, err := json.Marshal(payload)
	if err != nil || len(b) > 16000 {
		b = []byte(`{"truncated":true}`)
	}
	var hs any
	if httpStatus > 0 {
		hs = httpStatus
	}
	var app any
	if appID != "" {
		app = appID
	}
	_, err = q.Exec(ctx, `insert into public.application_events (application_id, kind, http_status, payload)
		values ($1, $2, $3, $4::jsonb)`, app, kind, hs, string(b))
	return err
}

func (s *PGStore) AddEvent(ctx context.Context, appID, kind string, httpStatus int, payload map[string]any) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	return addEvent(ctx, s.Pool, appID, kind, httpStatus, payload)
}

func (s *PGStore) InvestorEnc(ctx context.Context, userID, id string) ([]byte, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var b []byte
	err := s.Pool.QueryRow(ctx, `select investor_enc from public.applications where user_id = $1 and id = $2`, userID, id).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

func (s *PGStore) SetCancelRequested(ctx context.Context, id string, at *time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set cancel_requested_at = $2, updated_at = now() where id = $1`, id, at)
	return err
}

func (s *PGStore) SaveAllotment(ctx context.Context, id string, qty, pricePaise *int64, at time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set
		allotted_quantity = coalesce($2, allotted_quantity),
		allotment_price = coalesce($3::bigint / 100.0, allotment_price),
		allotment_checked_at = $4, updated_at = now() where id = $1`, id, qty, pricePaise, at)
	return err
}

// --- callbacks (CallbackStore) ---

func (s *PGStore) FindByNumber(ctx context.Context, symbol, number string) (string, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var id string
	err := s.Pool.QueryRow(ctx, `select id::text from public.applications
		where application_number = $1 and symbol = $2 and not dry_run`, number, symbol).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *PGStore) UpdateDP(ctx context.Context, id, flag string, failCode, reason *string) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set dp_ver_status = $2, dp_ver_fail_code = $3,
		dp_ver_reason = $4, updated_at = now() where id = $1`, id, flag, failCode, reason)
	return err
}

func (s *PGStore) UpdatePay(ctx context.Context, id string, status *int32, blockedPaise *int64, reason *string) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set upi_payment_status = $2,
		upi_amt_blocked = coalesce($3::bigint / 100.0, upi_amt_blocked), upi_pay_reason = $4, updated_at = now()
		where id = $1`, id, status, blockedPaise, reason)
	return err
}

func (s *PGStore) PendingForReconcile(ctx context.Context, now time.Time, limit int) ([]PendingRef, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	// Niyam = reconcileDue (payment.go). Queue se aayi application ka samay sent_at, created_at nahi.
	// IPO band hone ke reconcileGraceDays din baad tak (IST tareekh); sabse purani jaanch pehle.
	rows, err := s.Pool.Query(ctx, `select a.id::text, a.user_id from public.applications a
		left join public.ipo_public p on p.id = a.ipo_id
		where not a.dry_run and ((a.status in ('pending', 'submitted')
		  and not (a.status = 'submitted' and a.upi_payment_status in (100, 110, 1, 11, 12, 13, 21, 22, 31))
		  and (p.close_date is null or p.close_date >= ($1::timestamptz at time zone 'Asia/Kolkata')::date - $3::int)
		  and (a.nse_checked_at is null or a.nse_checked_at <= $1::timestamptz - case
		        when coalesce(a.sent_at, a.created_at) >= $1::timestamptz - make_interval(secs => $4)
		        then make_interval(secs => $5) else make_interval(secs => $6) end))
		 or (a.status = 'cancelled' and a.cancel_requested_at >= $1::timestamptz - make_interval(secs => $7)
		  and (a.upi_payment_status is null or a.upi_payment_status not in (110, 1, 11, 12, 13, 21, 22, 31))
		  and (a.nse_checked_at is null or a.nse_checked_at <= $1::timestamptz - make_interval(secs => $8))))
		order by a.nse_checked_at nulls first, coalesce(a.sent_at, a.created_at), a.id limit $2`,
		now, limit, reconcileGraceDays, reconcileFresh.Seconds(), reconcileFreshEvery.Seconds(), reconcileSlowEvery.Seconds(),
		releaseWatchFor.Seconds(), releaseEvery.Seconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PendingRef, error) {
		var p PendingRef
		err := r.Scan(&p.ID, &p.UserID)
		return p, err
	})
}

// Holidays: ipo_app ko nse_holidays par SELECT (20261213000000).
func (s *PGStore) Holidays(ctx context.Context) (nsecal.Holidays, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var total int
	if err := s.Pool.QueryRow(ctx, `select count(*) from public.nse_holidays`).Scan(&total); err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `select to_char(holiday_date, 'YYYY-MM-DD') from public.nse_holidays
		where exists (select 1 from unnest(segments) sg where upper(btrim(sg)) = 'IPO')`)
	if err != nil {
		return nil, err
	}
	days, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	h := nsecal.Holidays{}
	for _, d := range days {
		h[d] = true
	}
	return h, nil
}

func (s *PGStore) CancelQueued(ctx context.Context, id string) (bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tag, err := s.Pool.Exec(ctx, `update public.applications set status = 'cancelled', updated_at = now()
		where id = $1 and status = 'queued'`, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, addEvent(ctx, s.Pool, id, "application.queue_cancelled", 0, map[string]any{})
}

// --- queue sender ---

func (s *PGStore) DueQueued(ctx context.Context, day time.Time, after QueueCursor, limit int) ([]QueuedRef, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	afterAt, afterID := after.CreatedAt, after.ID
	if after.ID == "" {
		afterAt, afterID = time.Unix(0, 0), "00000000-0000-0000-0000-000000000000"
	}
	rows, err := s.Pool.Query(ctx, `select id::text, user_id::text, created_at from public.applications
		where status = 'queued' and queued_for <= $1::date and (created_at, id) > ($2, $3::uuid)
		order by created_at, id limit $4`, nsecal.Key(day), afterAt, afterID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (QueuedRef, error) {
		var q QueuedRef
		err := r.Scan(&q.ID, &q.UserID, &q.CreatedAt)
		return q, err
	})
}

func (s *PGStore) CountDueQueued(ctx context.Context, day time.Time) (int, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	var n int
	err := s.Pool.QueryRow(ctx, `select count(*) from public.applications
		where status = 'queued' and queued_for <= $1::date`, nsecal.Key(day)).Scan(&n)
	return n, err
}

func (s *PGStore) ClaimQueued(ctx context.Context, id string, at time.Time) (bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tag, err := s.Pool.Exec(ctx, `update public.applications set status = 'submitting', sent_at = $2, updated_at = now()
		where id = $1 and status = 'queued'`, id, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PGStore) FailQueued(ctx context.Context, id, code string) (bool, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tag, err := s.Pool.Exec(ctx, `update public.applications set status = 'failed', fail_code = $2, updated_at = now()
		where id = $1 and status in ('queued', 'submitting')`, id, code)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, addEvent(ctx, s.Pool, id, "queue.failed", 0, map[string]any{"fail_code": code})
}

func (s *PGStore) Requeue(ctx context.Context, id string, day time.Time) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set queued_for = $2::date, updated_at = now()
		where id = $1 and status = 'queued'`, id, nsecal.Key(day))
	return err
}

func (s *PGStore) MarkPending(ctx context.Context, id string) error {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `update public.applications set status = 'pending', updated_at = now()
		where id = $1 and status = 'submitting'`, id)
	return err
}

func (s *PGStore) SweepSubmitting(ctx context.Context, before time.Time) (int, error) {
	ctx, cancel := s.ctx(ctx)
	defer cancel()
	tag, err := s.Pool.Exec(ctx, `update public.applications set status = 'pending', updated_at = now()
		where status = 'submitting' and sent_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
