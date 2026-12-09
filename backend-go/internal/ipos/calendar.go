package ipos

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
)

// GET /api/v1/calendar: din-wise IPO events (open, close, expected_allotment, expected_listing).

const (
	// CalendarDefaultDays: sirf from (ya kuch nahi) diya ho to to = from + itne din.
	CalendarDefaultDays = 30
	// CalendarMaxDays: from se to tak (dono shaamil) zyada se zyada itne din.
	CalendarMaxDays = 62
	CacheCalendar   = "public, max-age=60"
)

// Event names, din ke andar isi kram me.
var CalendarEvents = []string{"open", "close", "expected_allotment", "expected_listing"}

// Now: aaj (IST) ke liye; tests badal sakte hain.
var Now = time.Now

// CalendarIPO: repository se ek IPO ki tareekhein (ipo_public).
type CalendarIPO struct {
	ID, Symbol, CompanyName, Board string
	OpenDate                       Date
	CloseDate                      *Date
	ExpectedAllotmentDate          *Date
	ExpectedListingDate            *Date
	LogoURL                        *string
}

// CalendarEvent: ek din ka ek event.
type CalendarEvent struct {
	Event       string  `json:"event" enum:"open,close,expected_allotment,expected_listing" doc:"expected_* are estimates unless the real date is known (see the IPO detail)"`
	IPOID       string  `json:"ipo_id" format:"uuid"`
	Symbol      string  `json:"symbol"`
	CompanyName string  `json:"company_name"`
	Board       string  `json:"board" enum:"mainboard,sme"`
	LogoURL     *string `json:"logo_url" nullable:"true" doc:"Company logo; null = show initials"`
	Initials    string  `json:"initials" doc:"1-2 capital letters from company_name"`
}

// CalendarDay: sirf wahi din jinme koi event ho.
type CalendarDay struct {
	Date   Date            `json:"date"`
	Events []CalendarEvent `json:"events" nullable:"false"`
}

// Calendar is the data of GET /api/v1/calendar.
type Calendar struct {
	From Date          `json:"from"`
	To   Date          `json:"to"`
	Days []CalendarDay `json:"days" nullable:"false"`
}

type calendarInput struct {
	From string `query:"from" pattern:"^[0-9]{4}-[0-9]{2}-[0-9]{2}$" patternDescription:"YYYY-MM-DD" doc:"First day (IST), YYYY-MM-DD. Default: today, or to - 30 days."`
	To   string `query:"to" pattern:"^[0-9]{4}-[0-9]{2}-[0-9]{2}$" patternDescription:"YYYY-MM-DD" doc:"Last day, inclusive. Default: from + 30 days. At most 62 days in all."`
}

type calendarOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[Calendar]
}

func calendarError(field, msg string) error {
	return apierr.New(http.StatusUnprocessableEntity, "validation_error", "The request is invalid.",
		[]map[string]any{{"loc": []string{"query", field}, "message": msg, "type": "value_error"}})
}

// CalendarRange: query se [from, to] (dono shaamil). Galat = 422 (value echo nahi).
func CalendarRange(fromRaw, toRaw string, now time.Time) (Date, Date, error) {
	parse := func(s, field string) (*Date, error) {
		if s == "" {
			return nil, nil
		}
		t, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return nil, calendarError(field, "not a valid date (YYYY-MM-DD)")
		}
		d := DateOf(t)
		return &d, nil
	}
	from, err := parse(fromRaw, "from")
	if err != nil {
		return Date{}, Date{}, err
	}
	to, err := parse(toRaw, "to")
	if err != nil {
		return Date{}, Date{}, err
	}
	switch {
	case from == nil && to == nil:
		f := DateOf(now.In(IST))
		from = &f
		fallthrough
	case to == nil:
		t := DateOf(from.t.AddDate(0, 0, CalendarDefaultDays))
		to = &t
	case from == nil:
		f := DateOf(to.t.AddDate(0, 0, -CalendarDefaultDays))
		from = &f
	}
	if to.t.Before(from.t) {
		return Date{}, Date{}, calendarError("to", "to must not be before from")
	}
	if to.days()-from.days()+1 > CalendarMaxDays {
		return Date{}, Date{}, calendarError("to", "at most 62 days from from to to")
	}
	return *from, *to, nil
}

// BuildCalendar: IPOs se range ke andar ke events, din-wise, kram me.
func BuildCalendar(from, to Date, ipos []CalendarIPO) Calendar {
	byDay := map[string][]CalendarEvent{}
	add := func(d *Date, event string, p CalendarIPO) {
		if d == nil || d.t.Before(from.t) || d.t.After(to.t) {
			return
		}
		byDay[d.String()] = append(byDay[d.String()], CalendarEvent{Event: event, IPOID: p.ID, Symbol: p.Symbol,
			CompanyName: p.CompanyName, Board: p.Board, LogoURL: p.LogoURL, Initials: Initials(p.CompanyName)})
	}
	for _, p := range ipos {
		open := p.OpenDate
		add(&open, "open", p)
		add(p.CloseDate, "close", p)
		add(p.ExpectedAllotmentDate, "expected_allotment", p)
		add(p.ExpectedListingDate, "expected_listing", p)
	}
	cal := Calendar{From: from, To: to, Days: []CalendarDay{}}
	keys := make([]string, 0, len(byDay))
	for k := range byDay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rank := map[string]int{}
	for i, e := range CalendarEvents {
		rank[e] = i
	}
	for _, k := range keys {
		evs := byDay[k]
		sort.SliceStable(evs, func(i, j int) bool {
			if rank[evs[i].Event] != rank[evs[j].Event] {
				return rank[evs[i].Event] < rank[evs[j].Event]
			}
			if evs[i].Symbol != evs[j].Symbol {
				return evs[i].Symbol < evs[j].Symbol
			}
			return evs[i].IPOID < evs[j].IPOID
		})
		t, _ := time.Parse(time.DateOnly, k)
		cal.Days = append(cal.Days, CalendarDay{Date: DateOf(t), Events: evs})
	}
	return cal
}

func registerCalendar(v1 huma.API, repo func() Repository) {
	huma.Register(v1, huma.Operation{
		OperationID: "get-calendar",
		Method:      http.MethodGet,
		Path:        "/calendar",
		Summary:     "IPO calendar by day",
		Description: "Days between from and to (inclusive, IST, at most 62) that have an event: open, close, " +
			"expected_allotment, expected_listing. expected_* are estimates (close + 1 / 3 working days) " +
			"unless the real date is known.",
		Tags:   []string{"ipos"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, func(ctx context.Context, in *calendarInput) (*calendarOutput, error) {
		from, to, err := CalendarRange(in.From, in.To, Now())
		if err != nil {
			return nil, err
		}
		r := repo()
		if r == nil {
			return nil, apierr.DatabaseNotConfigured()
		}
		ipos, err := r.Calendar(ctx, from, to)
		if err != nil {
			return nil, mapErr(err)
		}
		return &calendarOutput{CacheControl: CacheCalendar, Body: apierr.Envelope[Calendar]{Data: BuildCalendar(from, to, ipos)}}, nil
	})
}
