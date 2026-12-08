// Command eipo-probe: NSE eIPO se login karke ipomaster (aur --symbol ho to subscription) ka saar
// dikhata hai. Sirf padhta hai. backend-go/ folder se chalao (.env wahi padhi jaati hai).
//
//	go run ./cmd/eipo-probe
//	go run ./cmd/eipo-probe --symbol TESTIPO --save
//	go run ./cmd/eipo-probe --reset-failures
//
// Login se pehle: server aur login id dikhata hai, "yes" maangta hai (--yes se skip), aur pichhle
// 24 ghante me 2 failed login hon (.eipo_login_failures) to login karta hi nahi.
//
// --symbol par catwise aur demand (GET) ka jawab (HTTP status, Content-Type, body ki lambai, status,
// reason, pehli 2 rows, JSON na ho to chhupaya hua shuruaati hissa; request headers ya token kabhi
// nahi) hamesha eipo_samples/ me save hota hai. NSE ka status "error" ho to bhi
// exit 0 (jaanch ka nateeja); network error 1, 401/403 2.
//
// Exit: 0 ok, 1 eIPO error, 2 config/auth error (ya login nahi kiya).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

// deps: bahar ki duniya. Tests nakli server, stdin aur samay dete hain.
type deps struct {
	stdin        io.Reader
	interactive  bool
	stdout       io.Writer
	stderr       io.Writer
	now          func() time.Time
	failuresPath string
	samplesDir   string
	loadEIPO     func() (*config.EIPOSettings, error)
	clientOpts   []eipo.Option
}

func main() {
	os.Exit(run(os.Args[1:], deps{
		stdin: os.Stdin, interactive: nseguard.IsTerminal(os.Stdin), stdout: os.Stdout, stderr: os.Stderr,
		now: time.Now, failuresPath: nseguard.FailuresFile, samplesDir: "eipo_samples", loadEIPO: config.LoadEIPO,
	}))
}

func run(args []string, d deps) int {
	fs := flag.NewFlagSet("eipo-probe", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	symbol := fs.String("symbol", "", "is symbol ka catwise aur demand bhi dikhao (jawab "+d.samplesDir+"/ me save)")
	save := fs.Bool("save", false, "raw JSON "+d.samplesDir+"/ me likho")
	yes := fs.Bool("yes", false, "login se pehle ka sawaal mat poochho")
	reset := fs.Bool("reset-failures", false, "failed-login counter ("+nseguard.FailuresFile+") khaali karo aur ruko")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *reset {
		if err := nseguard.ClearFailures(d.failuresPath); err != nil {
			fmt.Fprintln(d.stderr, "counter khaali nahi hua:", err)
			return 1
		}
		fmt.Fprintln(d.stdout, "failed-login counter khaali kar diya. Login nahi kiya.")
		return 0
	}

	settings, err := d.loadEIPO()
	if err != nil {
		fmt.Fprintln(d.stderr, "config:", err)
		return 2
	}
	if settings == nil {
		fmt.Fprintln(d.stderr, "eIPO configured nahi: NSE_MEMBER, NSE_LOGIN_ID, NSE_PASSWORD aur EIPO_ENV set karo")
		return 2
	}

	// --- login se pehle ki hifazat ---
	n, ok := nseguard.AllowLogin(d.failuresPath, d.now(), d.stderr)
	if !ok {
		return 2
	}
	nseguard.PrintTarget(d.stdout, settings, n)
	if !nseguard.Confirm(d.stdin, d.interactive, *yes, d.stdout, d.stderr) {
		return 2
	}

	observer := nseguard.Observer(d.failuresPath, d.now, d.stderr)
	log := slog.New(slog.NewTextHandler(d.stderr, nil))
	log.Info("start", "version", buildinfo.Version, "commit", buildinfo.Commit)
	opts := append([]eipo.Option{eipo.WithLogger(log), observer}, d.clientOpts...)
	client, err := eipo.New(settings, opts...)
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 2
	}
	defer client.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := client.Login(ctx); err != nil {
		return fail(d.stderr, err)
	}
	fmt.Fprintln(d.stdout, "login: ok")

	master, err := client.IPOMaster(ctx)
	if err != nil {
		return fail(d.stderr, err)
	}
	printMaster(d.stdout, master)
	stamp := d.now().In(eipo.IST).Format("20060102T150405")
	if *save {
		raws := make([]json.RawMessage, len(master))
		for i, m := range master {
			raws[i] = m.Raw
		}
		if err := saveJSON(d.stdout, d.samplesDir, "ipomaster_"+stamp+".json", raws); err != nil {
			fmt.Fprintln(d.stderr, "save:", err)
			return 1
		}
	}

	if *symbol == "" {
		return 0
	}
	name := safeName(*symbol)
	for _, kind := range []string{"catwise", "demand"} {
		sample, err := client.SampleQuery(ctx, kind, *symbol)
		if sample != nil {
			printSample(d.stdout, sample)
			file := kind + "_" + name + "_" + stamp + ".json"
			if serr := saveJSON(d.stdout, d.samplesDir, file, sample); serr != nil {
				fmt.Fprintln(d.stderr, "save:", serr)
				return 1
			}
		}
		if err != nil {
			return fail(d.stderr, err)
		}
	}
	return 0
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, err) // eipo ki errors me secret nahi hota
	if errors.Is(err, eipo.ErrAuth) {
		return 2
	}
	return 1
}

func printMaster(w io.Writer, master []eipo.IPOMaster) {
	counts := map[string]int{}
	for _, m := range master {
		sub := string(m.SubType)
		if sub == "" {
			sub = "-"
		}
		counts[string(m.IssueType)+"/"+sub]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(w, "ipomaster: %d rows\n", len(master))
	for _, k := range keys {
		fmt.Fprintf(w, "  %-28s %d\n", k, counts[k])
	}

	fmt.Fprintln(w, "equity IPOs:")
	for _, m := range master {
		f, ok := eipo.ParseIPOMaster(m)
		if !ok {
			continue
		}
		closeDate := "-"
		if f.CloseDate != nil {
			closeDate = eipo.FormatDate(*f.CloseDate)
		}
		fmt.Fprintf(w, "  %-14s %-9s %s -> %s  price %s-%s  lot %s  issueSize %s  isin %s\n",
			f.Symbol, f.Board, eipo.FormatDate(f.OpenDate), closeDate, num(f.PriceMin), num(f.PriceMax),
			intOrDash(f.LotSize), orDash(m.IssueSize.Raw()), strOrDash(f.ISIN))
	}
}

func printSample(w io.Writer, s *eipo.QuerySample) {
	fmt.Fprintf(w, "%s %s (%s): HTTP %d, content-type %s, %d bytes, json %v, status %s, reason %s, rows %d, keys %s\n",
		s.Kind, s.Symbol, s.Method, s.HTTPStatus, orDash(s.ContentType), s.BodyBytes, s.JSON, orDash(s.Status),
		orDash(s.Reason), s.Rows, orDash(strings.Join(s.BodyKeys, ",")))
	if s.BodyPreview != "" {
		fmt.Fprintf(w, "  body: %s\n", s.BodyPreview)
	}
	for _, r := range s.FirstRows {
		fmt.Fprintf(w, "  %s\n", r)
	}
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func safeName(s string) string { return unsafeChars.ReplaceAllString(s, "_") }

func saveJSON(stdout io.Writer, dir, name string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "saved:", path)
	return nil
}

func num(p *float64) string {
	if p == nil {
		return "-"
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", *p), "0"), ".")
}

func intOrDash(p *int64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}

func strOrDash(p *string) string {
	if p == nil {
		return "-"
	}
	return *p
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
