package ipsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
)

// NSE: sync ko eIPO se itna hi chahiye. *eipo.Client ise poora karta hai.
type NSE interface {
	Login(ctx context.Context) error
	IPOMaster(ctx context.Context) ([]eipo.IPOMaster, error)
	Catwise(ctx context.Context, symbol string) ([]eipo.Catwise, error)
	Holidays(ctx context.Context, from, to time.Time) ([]eipo.Holiday, error)
}

// Options: ek run.
type Options struct {
	Now              time.Time // ek run ka ek waqt (captured_at, last_seen_at, aaj)
	DryRun           bool      // snapshots nahi likhte; commit/rollback bulane wala tay karta hai
	SkipSubscription bool
	Log              *slog.Logger
}

// Change: ek IPO par kya hua.
type Change struct {
	Symbol   string
	OpenDate string
	Kind     string   // naya | badla
	Columns  []string // badla ho to kaunse columns
	Detail   string   // eIPO se aayi values (status, price, lot, shares)
}

// Summary: ek run ka saar.
type Summary struct {
	MasterRows, Skipped, SkipTest, Duplicates int
	Created, Updated, Unchanged               int
	StatusChanges                             []string
	CatwiseSymbols, CatwiseFailed             int
	Snapshots, SnapshotDuplicates             int
	Changes                                   []Change
	// Holidays: HolidaysFetched = aaj NSE se laaye (saved rows); HolidaysFailed = call fail.
	// EstimatesChanged = jin IPOs ki est_* tareekh badli; EstimatesSkipped = chhuttiyan nahi, anumaan nahi.
	HolidaysFetched, HolidaysBad, EstimatesChanged int
	HolidaysFailed, EstimatesSkipped               bool
	// UnmappedRegistrars: registrar codes jinka poora naam registrars me nahi.
	UnmappedRegistrars          []string
	DryRun, SubscriptionSkipped bool
}

// Line: ek line ka saar.
func (s Summary) Line() string {
	prefix := "sync"
	if s.DryRun {
		prefix = "sync (dry-run, kuch save nahi hua)"
	}
	sub := fmt.Sprintf("catwise %d/%d, snapshots %d", s.CatwiseSymbols-s.CatwiseFailed, s.CatwiseSymbols, s.Snapshots)
	if s.SubscriptionSkipped {
		sub = "subscription skip"
	}
	hol := "holidays purane"
	switch {
	case s.HolidaysFailed:
		hol = "holidays FAIL (purane)"
	case s.HolidaysFetched > 0:
		hol = fmt.Sprintf("holidays %d", s.HolidaysFetched)
	}
	est := fmt.Sprintf("anumaan badle %d", s.EstimatesChanged)
	if s.EstimatesSkipped {
		est = "anumaan nahi (chhuttiyan nahi)"
	}
	return fmt.Sprintf("%s: naye %d, badle %d, bina badlaav %d, skip %d, skip_test %d (ipomaster %d, duplicate %d), status badla %d, %s, %s, %s",
		prefix, s.Created, s.Updated, s.Unchanged, s.Skipped, s.SkipTest, s.MasterRows, s.Duplicates, len(s.StatusChanges), sub, hol, est)
}

// Run: tx ke andar poora sync. Pehle advisory lock (na mile to ErrLocked, NSE ko chhua bhi nahi),
// phir ek login, ipomaster ek baar, aaj khule IPOs ka catwise, phir saari writes. Commit ya
// rollback bulane wala kare (dry-run = rollback).
func Run(ctx context.Context, tx pgx.Tx, nse NSE, opt Options) (Summary, error) {
	log := opt.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	sum := Summary{DryRun: opt.DryRun, SubscriptionSkipped: opt.SkipSubscription}
	today := TodayIST(opt.Now)

	if err := lock(ctx, tx); err != nil {
		return sum, err
	}

	// --- NSE ---
	if err := nse.Login(ctx); err != nil {
		return sum, err
	}
	master, err := nse.IPOMaster(ctx)
	if err != nil {
		return sum, err
	}
	sum.MasterRows = len(master)
	rows, skipped, skipTest, dups := Prepare(master, today)
	sum.Skipped, sum.SkipTest, sum.Duplicates = skipped, skipTest, dups

	subs := map[SourceKey][]Snapshot{}
	if !opt.SkipSubscription {
		for _, r := range rows {
			if !r.OpenForBidding(today) {
				continue
			}
			sum.CatwiseSymbols++
			cats, err := nse.Catwise(ctx, r.Fields.Symbol)
			if err != nil {
				if ctx.Err() != nil {
					return sum, ctx.Err()
				}
				sum.CatwiseFailed++
				log.WarnContext(ctx, "catwise fail, baaki chalte rahenge", "symbol", r.Fields.Symbol, "error", err.Error())
				continue
			}
			subs[r.Key()] = Snapshots(cats)
		}
	}

	// Holidays: din me ek baar (nse_holidays.fetched_at, IST). Fail = warning, purani chhuttiyan.
	holTable, fetchedToday, err := holidaysState(ctx, tx, today)
	if err != nil {
		return sum, err
	}
	var holidays []eipo.Holiday
	holFrom, holTo := today.AddDate(0, 0, -HolidayPast), today.AddDate(0, 0, HolidayAhead)
	gotHolidays := false
	switch {
	case !holTable:
		log.WarnContext(ctx, "nse_holidays table nahi: migration 20261210000100 lagao (anumaanit tareekhein nahi)")
	case !fetchedToday:
		holidays, err = nse.Holidays(ctx, holFrom, holTo)
		if err != nil {
			if ctx.Err() != nil {
				return sum, ctx.Err()
			}
			sum.HolidaysFailed = true
			log.WarnContext(ctx, "holidaymaster fail, purani chhuttiyan se kaam chalega", "error", err.Error())
		} else {
			gotHolidays = true
		}
	}

	// --- DB ---
	ids, err := existingIDs(ctx, tx)
	if err != nil {
		return sum, err
	}
	for _, r := range rows {
		k := r.Key()
		id, ok := ids[k]
		if !ok {
			id = IPOID("nse", k.Symbol, r.Fields.OpenDate)
			ids[k] = id
		}
		kind, cols, err := upsertIPO(ctx, tx, id, r)
		if err != nil {
			return sum, err
		}
		switch kind {
		case "naya":
			sum.Created++
		case "badla":
			sum.Updated++
		default:
			sum.Unchanged++
		}
		if kind != "" {
			sum.Changes = append(sum.Changes, Change{Symbol: k.Symbol, OpenDate: k.OpenDate, Kind: kind, Columns: cols, Detail: r.Detail()})
		}
		if err := upsertSource(ctx, tx, id, r, opt.Now); err != nil {
			return sum, err
		}
	}

	if gotHolidays {
		if sum.HolidaysFetched, sum.HolidaysBad, err = saveHolidays(ctx, tx, holidays, holFrom, holTo, opt.Now); err != nil {
			return sum, err
		}
		if sum.HolidaysFetched == 0 {
			log.WarnContext(ctx, "holidaymaster ne ek bhi sahi chhutti nahi di: purani rows rakhi, agle sync me dobara")
		}
		if sum.HolidaysBad > 0 {

			log.WarnContext(ctx, "holidaymaster me kharab tareekh wali rows chhodi", "rows", sum.HolidaysBad)
		}
	}
	if holTable {
		h, total, err := loadHolidays(ctx, tx)
		if err != nil {
			return sum, err
		}
		if total == 0 {
			sum.EstimatesSkipped = true
			log.WarnContext(ctx, "nse_holidays khaali: anumaanit allotment/listing tareekhein nahi bharin")
		} else if sum.EstimatesChanged, err = refreshEstimates(ctx, tx, h, today); err != nil {
			return sum, err
		}
	}

	if sum.StatusChanges, err = refreshStatus(ctx, tx, today); err != nil {
		return sum, err
	}

	codes, ok, err := unmappedRegistrars(ctx, tx)
	if err != nil {
		return sum, err
	}
	if !ok {
		log.WarnContext(ctx, "registrars table nahi: migration 20261210000000 lagao (registrar_name = code)")
	}
	for _, c := range codes {
		log.WarnContext(ctx, "registrar mapping nahi: registrars me row jodo", "code", c)
	}
	sum.UnmappedRegistrars = codes

	if !opt.DryRun {
		keys := make([]SourceKey, 0, len(subs))
		for k := range subs {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].Symbol < keys[j].Symbol })
		for _, k := range keys {
			for _, s := range subs[k] {
				ok, err := insertSnapshot(ctx, tx, ids[k], opt.Now, s)
				if err != nil {
					return sum, err
				}
				if ok {
					sum.Snapshots++
				} else {
					sum.SnapshotDuplicates++
					log.WarnContext(ctx, "NSE ne catwise row dobara di", "symbol", k.Symbol,
						"category", s.Category, "sub_category", s.SubCategory)
				}
			}
		}
	} else {
		for _, s := range subs {
			sum.Snapshots += len(s)
		}
	}
	return sum, nil
}

// Report: "kya badla / badlega" ki lines.
func (s Summary) Report() []string {
	var out []string
	for _, c := range s.Changes {
		line := fmt.Sprintf("  %-6s %-14s %s", c.Kind, c.Symbol, c.OpenDate)
		if c.Detail != "" {
			line += "  " + c.Detail
		}
		if len(c.Columns) > 0 {
			line += "  badle: " + strings.Join(c.Columns, ", ")
		}
		out = append(out, line)
	}
	for _, st := range s.StatusChanges {
		out = append(out, "  status "+st)
	}
	if len(s.UnmappedRegistrars) > 0 {
		out = append(out, "  registrar mapping nahi (registrars me jodo): "+strings.Join(s.UnmappedRegistrars, ", "))
	}
	return out
}

// ErrNoHolidayTable: nse_holidays table hi nahi (migration 20261210000100 nahi lagi).
var ErrNoHolidayTable = errors.New("nse_holidays table nahi (migration 20261210000100 lagao)")

// RunHolidays: sirf chhuttiyan (admin ka manual run). Sync jaisa hi lock aur session; aaj pehle
// aa chuki hon to bhi dobara laata hai, phir anumaanit tareekhein nikaalta hai. NSE call fail =
// error (purani chhuttiyan jaisi thi waisi).
func RunHolidays(ctx context.Context, tx pgx.Tx, nse NSE, opt Options) (Summary, error) {
	var sum Summary
	today := TodayIST(opt.Now)
	if err := lock(ctx, tx); err != nil {
		return sum, err
	}
	holTable, _, err := holidaysState(ctx, tx, today)
	if err != nil {
		return sum, err
	}
	if !holTable {
		return sum, ErrNoHolidayTable
	}
	if err := nse.Login(ctx); err != nil {
		return sum, err
	}
	from, to := today.AddDate(0, 0, -HolidayPast), today.AddDate(0, 0, HolidayAhead)
	holidays, err := nse.Holidays(ctx, from, to)
	if err != nil {
		sum.HolidaysFailed = true
		return sum, err
	}
	if sum.HolidaysFetched, sum.HolidaysBad, err = saveHolidays(ctx, tx, holidays, from, to, opt.Now); err != nil {
		return sum, err
	}
	h, total, err := loadHolidays(ctx, tx)
	if err != nil {
		return sum, err
	}
	if total == 0 {
		sum.EstimatesSkipped = true
		return sum, nil
	}
	sum.EstimatesChanged, err = refreshEstimates(ctx, tx, h, today)
	return sum, err
}
