// Command allotment: NSE eIPO allotment/{from}/{to} se hamari submitted applications ke nateeje.
// backend-go/ folder se chalao (.env wahi padhi jaati hai).
//
//	go run ./cmd/allotment --dry-run   # NSE poochho, kya save hota dikhao; kuch save nahi
//	go run ./cmd/allotment --yes       # asli run (bina terminal ke --yes zaroori)
//	go run ./cmd/allotment --reset-failures
//
// NSE: ek session se 15 min me EK window call. Ek run = zyada se zyada ek call; pichhla call
// 15 min se kam pehle (eipo_job_state) ho to bina NSE ke exit. Window: pichhle run ke "to" se ab
// tak (pehli baar: sabse purani bina-nateeje submitted application se). DB pehle; NSE baad me.
// Login se pehle sync jaisi hifazat (target, "yes", 24 ghante me 2 failed login par ruk jaana).
//
// CHETAVANI: production me allotment ipo-api ke andar chalta hai (JOBS_ENABLED, docs/deploy.md
// §4.1). ipo-api chalu ho to ise mat chalao: iska naya NSE login API ka session tod deta hai.
//
// Exit: 0 ok (ya kuch karne ko nahi), 1 DB/NSE error, 2 config/auth error (ya login nahi kiya).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apply"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipsync"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

const (
	connectTimeout = 15 * time.Second
	runTimeout     = 2 * time.Minute
)

type deps struct {
	stdin        io.Reader
	interactive  bool
	stdout       io.Writer
	stderr       io.Writer
	now          func() time.Time
	failuresPath string
	loadEIPO     func() (*config.EIPOSettings, error)
	loadDB       func() (*config.Secret, error)
	// openStore: DB connection + JobStore. close hamesha bulao.
	openStore  func(ctx context.Context, databaseURL string) (apply.JobStore, func(), error)
	clientOpts []eipo.Option
}

func main() {
	os.Exit(run(os.Args[1:], deps{
		stdin: os.Stdin, interactive: nseguard.IsTerminal(os.Stdin), stdout: os.Stdout, stderr: os.Stderr,
		now: time.Now, failuresPath: nseguard.FailuresFile,
		loadEIPO: config.LoadEIPO, loadDB: config.LoadAppDB, openStore: pgStore,
	}))
}

func pgStore(ctx context.Context, databaseURL string) (apply.JobStore, func(), error) {
	cfg, err := ipsync.ConnConfig(databaseURL, connectTimeout)
	if err != nil {
		return nil, nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	return apply.JobDB{Conn: conn}, func() { _ = conn.Close(context.Background()) }, nil
}

func run(args []string, d deps) int {
	fs := flag.NewFlagSet("allotment", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	dryRun := fs.Bool("dry-run", false, "NSE poochho par nateeje save mat karo (15 min phir bhi gine jaate hain)")
	yes := fs.Bool("yes", false, "login se pehle ka sawaal mat poochho")
	reset := fs.Bool("reset-failures", false, "failed-login counter ("+nseguard.FailuresFile+") khaali karo aur ruko")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(d.stderr, "anjaane arguments:", fs.Args())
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

	dbURL, err := d.loadDB()
	if err != nil {
		fmt.Fprintln(d.stderr, "config:", err)
		return 2
	}
	eipoCfg, err := d.loadEIPO()
	if err != nil {
		fmt.Fprintln(d.stderr, "config:", err)
		return 2
	}
	if eipoCfg == nil {
		fmt.Fprintln(d.stderr, "eIPO configured nahi: NSE_MEMBER, NSE_LOGIN_ID, NSE_PASSWORD aur EIPO_ENV set karo")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	// DB pehle: window tay karo. Kuch karna na ho to NSE ko chhuate hi nahi.
	cctx, ccancel := context.WithTimeout(ctx, connectTimeout)
	st, closeDB, err := d.openStore(cctx, dbURL.Reveal())
	ccancel()
	if err != nil {
		why := db.DescribeError(err)
		if errors.Is(err, ipsync.ErrBadURL) {
			why = err.Error()
		}
		fmt.Fprintf(d.stderr, "database: connect nahi hua (%s)\n", why)
		return 1
	}
	defer closeDB()
	now := d.now()
	plan, err := apply.PlanJob(ctx, st, now)
	if err != nil {
		fmt.Fprintf(d.stderr, "database: %s\n", db.DescribeError(err))
		return 1
	}
	if plan.Skip != "" {
		fmt.Fprintln(d.stdout, "NSE call nahi:", plan.Skip)
		return 0
	}

	// --- login se pehle ki hifazat ---
	n, ok := nseguard.AllowLogin(d.failuresPath, now, d.stderr)
	if !ok {
		return 2
	}
	nseguard.PrintTarget(d.stdout, eipoCfg, n)
	fmt.Fprintf(d.stdout, "  window      %s se %s (IST)\n", plan.From.In(eipo.IST).Format(eipo.DateTimeLayout),
		plan.To.In(eipo.IST).Format(eipo.DateTimeLayout))
	mode := "ASLI RUN (nateeje database me)"
	if *dryRun {
		mode = "dry-run (nateeje save nahi honge; 15 min phir bhi gine jaayenge)"
	}
	fmt.Fprintf(d.stdout, "  mode        %s\n", mode)
	if !nseguard.Confirm(d.stdin, d.interactive, *yes, d.stdout, d.stderr) {
		return 2
	}

	log := slog.New(slog.NewTextHandler(d.stderr, nil))
	log.Info("start", "version", buildinfo.Version, "commit", buildinfo.Commit)
	client, err := eipo.New(eipoCfg, append([]eipo.Option{eipo.WithLogger(log),
		nseguard.Observer(d.failuresPath, d.now, d.stderr)}, d.clientOpts...)...)
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 2
	}
	defer client.Close()

	sum, err := apply.RunJob(ctx, st, client, plan, now, *dryRun)
	switch {
	case errors.Is(err, apply.ErrClaimed):
		fmt.Fprintln(d.stdout, err)
		return 0
	case err != nil:
		fmt.Fprintln(d.stderr, "allotment fail:", errText(err))
		if errors.Is(err, eipo.ErrAuth) {
			return 2
		}
		return 1
	}
	fmt.Fprintln(d.stdout, sum.Line())
	if sum.Truncated {
		return 1
	}
	return 0
}

// errText: eipo errors apne aap saaf hain; DB errors sirf DescribeError.
func errText(err error) string {
	var e *eipo.Error
	if errors.As(err, &e) {
		return err.Error()
	}
	return db.DescribeError(err)
}
