// Command sync: NSE eIPO (ipomaster + aaj khule IPOs ka catwise) se Supabase me IPO data.
// backend-go/ folder se chalao (.env wahi padhi jaati hai).
//
//	go run ./cmd/sync --dry-run      # NSE padho, DB me kya badlega dikhao, kuch save nahi (ROLLBACK)
//	go run ./cmd/sync --yes          # asli run (bina terminal ke --yes zaroori)
//	go run ./cmd/sync --reset-failures
//
// Login se pehle probe jaisi hifazat: target dikhana, "yes", aur 24 ghante me 2 failed login par
// ruk jaana (.eipo_login_failures).
//
// CHETAVANI: production me sync ipo-api ke andar chalta hai (JOBS_ENABLED, docs/deploy.md §4.1).
// ipo-api chalu ho to ise mat chalao: iska naya NSE login API ka session tod deta hai.
//
// Exit: 0 ok, 1 sync/DB error (doosra sync chal raha ho to bhi), 2 config/auth error (ya login
// nahi kiya).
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

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/buildinfo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/db"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/eipo"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipsync"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/nseguard"
)

const connectTimeout = 15 * time.Second

// dbConn: *pgx.Conn ka itna hissa. Tests apna de sakte hain.
type dbConn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Close(ctx context.Context) error
}

type deps struct {
	stdin        io.Reader
	interactive  bool
	stdout       io.Writer
	stderr       io.Writer
	now          func() time.Time
	failuresPath string
	loadEIPO     func() (*config.EIPOSettings, error)
	loadSync     func() (*config.SyncSettings, error)
	connect      func(ctx context.Context, databaseURL string) (dbConn, error)
	clientOpts   []eipo.Option
}

func main() {
	os.Exit(run(os.Args[1:], deps{
		stdin: os.Stdin, interactive: nseguard.IsTerminal(os.Stdin), stdout: os.Stdout, stderr: os.Stderr,
		now: time.Now, failuresPath: nseguard.FailuresFile,
		loadEIPO: config.LoadEIPO, loadSync: config.LoadSync, connect: pgConnect,
	}))
}

func pgConnect(ctx context.Context, databaseURL string) (dbConn, error) {
	cfg, err := ipsync.ConnConfig(databaseURL, connectTimeout)
	if err != nil {
		return nil, err
	}
	return pgx.ConnectConfig(ctx, cfg)
}

func run(args []string, d deps) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	dryRun := fs.Bool("dry-run", false, "NSE padho, DB me kya badlega dikhao; kuch save nahi (ROLLBACK)")
	skipSub := fs.Bool("skip-subscription", false, "catwise (subscription) mat lao")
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

	syncCfg, err := d.loadSync()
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

	// --- login se pehle ki hifazat ---
	n, ok := nseguard.AllowLogin(d.failuresPath, d.now(), d.stderr)
	if !ok {
		return 2
	}
	nseguard.PrintTarget(d.stdout, eipoCfg, n)
	mode := "ASLI RUN (database me likhega)"
	if *dryRun {
		mode = "dry-run (database me kuch save nahi hoga)"
	}
	fmt.Fprintf(d.stdout, "  mode        %s\n", mode)
	if !nseguard.Confirm(d.stdin, d.interactive, *yes, d.stdout, d.stderr) {
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewTextHandler(d.stderr, nil))
	log.Info("start", "version", buildinfo.Version, "commit", buildinfo.Commit)

	client, err := eipo.New(eipoCfg, append([]eipo.Option{eipo.WithLogger(log),
		nseguard.Observer(d.failuresPath, d.now, d.stderr)}, d.clientOpts...)...)
	if err != nil {
		fmt.Fprintln(d.stderr, err)
		return 2
	}
	defer client.Close()

	// DB pehle: lock na mile ya DB na mile to NSE ko chhuate hi nahi.
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	conn, err := d.connect(cctx, syncCfg.DatabaseURL.Reveal())
	cancel()
	if err != nil {
		why := db.DescribeError(err)
		if errors.Is(err, ipsync.ErrBadURL) {
			why = err.Error()
		}
		fmt.Fprintf(d.stderr, "database: connect nahi hua (%s)\n", why)
		return 1
	}
	defer conn.Close(context.Background())

	tx, err := conn.Begin(ctx)
	if err != nil {
		fmt.Fprintf(d.stderr, "database: transaction shuru nahi hui (%s)\n", db.DescribeError(err))
		return 1
	}
	defer tx.Rollback(context.Background()) // commit ke baad no-op

	sum, err := ipsync.Run(ctx, tx, client, ipsync.Options{
		Now: d.now(), DryRun: *dryRun, SkipSubscription: *skipSub, Log: log,
	})
	if err != nil {
		_ = tx.Rollback(context.Background())
		fmt.Fprintln(d.stderr, "sync fail:", err) // eipo/ipsync errors me secret nahi
		if errors.Is(err, eipo.ErrAuth) {
			return 2
		}
		return 1
	}

	if *dryRun {
		if err := tx.Rollback(context.Background()); err != nil {
			fmt.Fprintf(d.stderr, "database: rollback (%s)\n", db.DescribeError(err))
			return 1
		}
		printSummary(d.stdout, sum, "kya badlega:")
		return 0
	}
	if err := tx.Commit(ctx); err != nil {
		fmt.Fprintf(d.stderr, "database: commit nahi hua (%s), kuch save nahi hua\n", db.DescribeError(err))
		return 1
	}
	printSummary(d.stdout, sum, "kya badla:")
	return 0
}

func printSummary(w io.Writer, s ipsync.Summary, title string) {
	if lines := s.Report(); len(lines) > 0 {
		fmt.Fprintln(w, title)
		for _, l := range lines {
			fmt.Fprintln(w, l)
		}
	}
	fmt.Fprintln(w, s.Line())
}
