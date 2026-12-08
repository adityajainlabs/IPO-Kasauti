package ipsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// Anumaanit tareekhein (SEBI T+3): allotment = close ke baad 1 working day, listing = 3.
// Working day = Saturday/Sunday nahi, aur NSE holidaymaster me "IPO" segment wali chhutti nahi.

const (
	AllotmentWorkingDays = 1
	ListingWorkingDays   = 3
	// HolidayPast / HolidayAhead: holidaymaster ki range (aaj se).
	HolidayPast  = 30
	HolidayAhead = 365
	// EstimateWindowDays: itne din pehle tak band hue IPOs ki est tareekhein har sync me dobara.
	EstimateWindowDays = 20
)

// Holidays: IPO segment ki chhuttiyan, "2006-01-02" (IST) se.
type Holidays map[string]bool

// IsWorkingDay: Sat/Sun nahi aur chhutti nahi.
func (h Holidays) IsWorkingDay(d time.Time) bool {
	d = TodayIST(d)
	if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	return !h[DateString(d)]
}

// AddWorkingDays: close ke BAAD n-va working day (close khud nahi ginta, chahe working ho ya nahi).
func (h Holidays) AddWorkingDays(close time.Time, n int) time.Time {
	d := TodayIST(close)
	for n > 0 {
		d = d.AddDate(0, 0, 1)
		if h.IsWorkingDay(d) {
			n--
		}
	}
	return d
}

// Estimates: close date se (allotment, listing).
func (h Holidays) Estimates(close time.Time) (allot, listing time.Time) {
	return h.AddWorkingDays(close, AllotmentWorkingDays), h.AddWorkingDays(close, ListingWorkingDays)
}

// --- DB ---

// holidaysState: table hai? aaj (IST) fetch ho chuka?
func holidaysState(ctx context.Context, tx pgx.Tx, today time.Time) (exists, fetchedToday bool, err error) {
	if err := tx.QueryRow(ctx, `select to_regclass('public.nse_holidays') is not null`).Scan(&exists); err != nil {
		return false, false, dbError("nse_holidays", err)
	}
	if !exists {
		return false, false, nil
	}
	var last *time.Time
	if err := tx.QueryRow(ctx, `select max(fetched_at) from public.nse_holidays`).Scan(&last); err != nil {
		return true, false, dbError("nse_holidays", err)
	}
	return true, last != nil && DateString(*last) == DateString(today), nil
}

// saveHolidays: range [from, to] ko NSE ke jawab jaisa banao. Kharab date wali rows gini jaati
// hain, save nahi. fetched_at = now, taaki aaj dobara na laayein (khaali jawab par bhi).
func saveHolidays(ctx context.Context, tx pgx.Tx, hs []eipo.Holiday, from, to, now time.Time) (saved, bad int, err error) {
	dates := []string{}
	for _, h := range hs {
		d, ok := eipo.ParseDate(string(h.Date))
		if !ok {
			bad++
			continue
		}
		segs := []string{}
		for _, s := range h.Segments {
			segs = append(segs, string(s))
		}
		desc := string(h.Desc)
		if len(desc) > 250 {
			desc = desc[:250]
		}
		if _, err := tx.Exec(ctx, `insert into public.nse_holidays (holiday_date, description, segments, fetched_at)
			values ($1::date, $2, $3::text[], $4::timestamptz)
			on conflict (holiday_date) do update set description = excluded.description,
				segments = excluded.segments, fetched_at = excluded.fetched_at`,
			DateString(d), desc, segs, now); err != nil {
			return saved, bad, dbError("nse_holidays", err)
		}
		dates = append(dates, DateString(d))
		saved++
	}
	if _, err := tx.Exec(ctx, `delete from public.nse_holidays
		where holiday_date between $1::date and $2::date and not (holiday_date::text = any($3::text[]))`,
		DateString(from), DateString(to), dates); err != nil {
		return saved, bad, dbError("nse_holidays", err)
	}
	// Khaali jawab par bhi "aaj le liya" yaad rahe.
	if saved == 0 {
		if _, err := tx.Exec(ctx, `update public.nse_holidays set fetched_at = $1::timestamptz
			where holiday_date = (select max(holiday_date) from public.nse_holidays)`, now); err != nil {
			return saved, bad, dbError("nse_holidays", err)
		}
	}
	return saved, bad, nil
}

// loadHolidays: sirf IPO segment wali. Table khaali = nil (anumaan nahi lagayenge).
func loadHolidays(ctx context.Context, tx pgx.Tx) (Holidays, int, error) {
	var total int
	if err := tx.QueryRow(ctx, `select count(*) from public.nse_holidays`).Scan(&total); err != nil {
		return nil, 0, dbError("nse_holidays", err)
	}
	if total == 0 {
		return nil, 0, nil
	}
	rows, err := tx.Query(ctx, `select holiday_date from public.nse_holidays
		where exists (select 1 from unnest(segments) s where upper(btrim(s)) = 'IPO')`)
	if err != nil {
		return nil, 0, dbError("nse_holidays", err)
	}
	ds, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, 0, dbError("nse_holidays", err)
	}
	h := Holidays{}
	for _, d := range ds {
		h[d.Format("2006-01-02")] = true
	}
	return h, total, nil
}

// refreshEstimates: haal me band hue (ya aage band hone wale) IPOs ki est tareekhein; sirf badle hue.
func refreshEstimates(ctx context.Context, tx pgx.Tx, h Holidays, today time.Time) (int, error) {
	rows, err := tx.Query(ctx, `select id::text, close_date, est_allotment_date, est_listing_date
		from public.ipos where close_date is not null and close_date >= $1::date`,
		DateString(today.AddDate(0, 0, -EstimateWindowDays)))
	if err != nil {
		return 0, dbError("estimates", err)
	}
	type row struct {
		id           string
		close        time.Time
		allot, listD *time.Time
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.close, &r.allot, &r.listD); err != nil {
			rows.Close()
			return 0, dbError("estimates", err)
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, dbError("estimates", err)
	}
	changed := 0
	for _, r := range list {
		// pgx date = UTC aadhi raat: tareekh wahi rakho, IST me.
		c := time.Date(r.close.Year(), r.close.Month(), r.close.Day(), 0, 0, 0, 0, eipo.IST)
		a, l := h.Estimates(c)
		if sameDay(r.allot, a) && sameDay(r.listD, l) {
			continue
		}
		if _, err := tx.Exec(ctx, `update public.ipos set est_allotment_date = $2::date, est_listing_date = $3::date,
			field_sources = field_sources || '{"est_allotment_date": "derived", "est_listing_date": "derived"}'::jsonb,
			updated_at = now() where id = $1::uuid`, r.id, DateString(a), DateString(l)); err != nil {
			return changed, dbError("estimates", err)
		}
		changed++
	}
	return changed, nil
}

func sameDay(p *time.Time, d time.Time) bool {
	return p != nil && p.Format("2006-01-02") == DateString(d)
}

// HolidaysFrom: NSE list se sirf IPO segment wali (kharab tareekh chhod kar).
func HolidaysFrom(hs []eipo.Holiday) Holidays {
	out := Holidays{}
	for _, h := range hs {
		if d, ok := eipo.ParseDate(string(h.Date)); ok && h.AppliesToIPO() {
			out[DateString(d)] = true
		}
	}
	return out
}
