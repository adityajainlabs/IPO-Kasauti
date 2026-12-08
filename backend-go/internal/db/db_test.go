package db

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
)

// Nothing listens on port 1: connections are refused quickly. Fake credentials.
const unreachableDBURL = "postgresql://api_reader:not-a-real-password@127.0.0.1:1/postgres"

func settings(t *testing.T, env map[string]string) *config.Settings {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	env["APP_ENV"] = "test"
	s, err := config.FromLookup(func(n string) (string, bool) { v, ok := env[n]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPoolRequiresConfiguration(t *testing.T) {
	_, err := Open(settings(t, nil), nil)
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code() != "database_not_configured" {
		t.Fatalf("err = %v", err)
	}
}

func TestPoolConfiguration(t *testing.T) {
	cfg, err := PoolConfig(settings(t, map[string]string{
		"DATABASE_URL":               "postgresql+psycopg://api_reader:pw@db.local:6543/postgres",
		"DB_POOL_SIZE":               "3",
		"DB_MAX_OVERFLOW":            "2",
		"DB_POOL_TIMEOUT_SECONDS":    "4",
		"DB_CONNECT_TIMEOUT_SECONDS": "6",
	}))
	if err != nil {
		t.Fatal(err)
	}
	cc := cfg.ConnConfig
	switch {
	case cfg.MaxConns != 5 || cfg.MinConns != 0:
		t.Fatalf("conns max=%d min=%d", cfg.MaxConns, cfg.MinConns)
	case cfg.MaxConnLifetime != 30*time.Minute:
		t.Fatalf("lifetime %v", cfg.MaxConnLifetime)
	case cc.ConnectTimeout != 6*time.Second:
		t.Fatalf("connect timeout %v", cc.ConnectTimeout)
	case cc.RuntimeParams["application_name"] != ApplicationName:
		t.Fatalf("application_name %q", cc.RuntimeParams["application_name"])
	case cc.DefaultQueryExecMode != pgx.QueryExecModeExec || cc.StatementCacheCapacity != 0:
		t.Fatalf("prepared statements must be off: mode=%v cache=%d", cc.DefaultQueryExecMode, cc.StatementCacheCapacity)
	case cc.Host != "db.local" || cc.Port != 6543 || cc.User != "api_reader" || cc.Password != "pw":
		t.Fatalf("parsed %s:%d user=%s", cc.Host, cc.Port, cc.User)
	}
}

func TestOpenDoesNotConnect(t *testing.T) {
	// Port 1 is closed: if Open connected eagerly, this would fail.
	d, err := Open(settings(t, map[string]string{"DATABASE_URL": unreachableDBURL}), nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}

func TestCheckReturnsCleanErrorWhenUnreachable(t *testing.T) {
	var logs bytes.Buffer
	d, err := Open(settings(t, map[string]string{
		"DATABASE_URL": unreachableDBURL, "DB_CONNECT_TIMEOUT_SECONDS": "2",
	}), logging.New(&logs, "INFO", "text"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	err = d.Check(context.Background())
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code() != "database_unavailable" {
		t.Fatalf("err = %v", err)
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("the driver error must not be wrapped")
	}
	for _, text := range []string{err.Error(), logs.String()} {
		for _, leak := range []string{"not-a-real-password", "api_reader", "127.0.0.1"} {
			if strings.Contains(text, leak) {
				t.Fatalf("%q leaks %q", text, leak)
			}
		}
	}
	if !strings.Contains(logs.String(), "database check failed") {
		t.Fatalf("expected a warning, got %q", logs.String())
	}
}

func TestNilDB(t *testing.T) {
	var d *DB
	if _, err := d.Pool(); err == nil {
		t.Fatal("expected database_not_configured")
	}
	if err := d.Check(context.Background()); err == nil {
		t.Fatal("expected database_not_configured")
	}
	d.Close()
}

// Real PostgreSQL. Skipped unless TEST_DATABASE_URL is set; use a local or disposable
// database, never production.
func TestIntegrationRoundTripWithoutPreparedStatements(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	d, err := Open(settings(t, map[string]string{"DATABASE_URL": url}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	pool, _ := d.Pool()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	// Repeat past psycopg's old prepare threshold (5) to exercise the pooler-safe setting.
	for range 8 {
		var one int
		if err := conn.QueryRow(ctx, "SELECT $1::int", 1).Scan(&one); err != nil || one != 1 {
			t.Fatalf("one=%d err=%v", one, err)
		}
	}
	var app string
	if err := conn.QueryRow(ctx, "SHOW application_name").Scan(&app); err != nil {
		t.Fatal(err)
	}
	// Through Supabase's pooler this reads "Supavisor"; against direct PostgreSQL it is ours.
	if app != ApplicationName && app != "Supavisor" {
		t.Fatalf("application_name = %q", app)
	}
}
