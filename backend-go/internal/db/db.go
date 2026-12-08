// Package db owns the PostgreSQL connection pool (pgx v5).
//
// The schema lives in ../supabase/migrations; this service never creates or migrates tables.
package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
)

// ApplicationName is reported to PostgreSQL as application_name.
const ApplicationName = "ipo-kasauti-api"

// DB wraps the pool. A nil *DB means the database is not configured.
type DB struct {
	pool           *pgxpool.Pool
	acquireTimeout time.Duration
	log            *slog.Logger
}

// PoolConfig turns settings into a pgxpool config. It does not connect.
func PoolConfig(s *config.Settings) (*pgxpool.Config, error) {
	if s.DatabaseURL == nil {
		return nil, apierr.DatabaseNotConfigured()
	}
	cfg, err := pgxpool.ParseConfig(s.DatabaseURL.Reveal())
	if err != nil {
		// pgx's parse errors quote the connection string: never pass them on.
		return nil, errors.New("DATABASE_URL could not be parsed")
	}
	// SQLAlchemy's pool_size + max_overflow became one hard cap; no idle connections are kept open.
	cfg.MaxConns = int32(s.DBPoolSize + s.DBMaxOverflow)
	cfg.MinConns = 0
	cfg.MaxConnLifetime = 30 * time.Minute // was pool_recycle=1800
	cfg.MaxConnIdleTime = 5 * time.Minute
	// pgxpool pings a connection idle for over 1s before handing it out (was pool_pre_ping=True).
	cfg.ConnConfig.ConnectTimeout = s.DBConnectTimeout
	cfg.ConnConfig.RuntimeParams["application_name"] = ApplicationName
	// Supabase's transaction-mode pooler cannot keep prepared statements across transactions:
	// use the extended protocol with unnamed statements and no statement cache.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnConfig.StatementCacheCapacity = 0
	cfg.ConnConfig.DescriptionCacheCapacity = 0
	return cfg, nil
}

// Open builds the pool. It does not connect: the first connection is made on first use.
func Open(s *config.Settings, log *slog.Logger) (*DB, error) {
	cfg, err := PoolConfig(s)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, errors.New("database pool could not be created")
	}
	return &DB{pool: pool, acquireTimeout: s.DBPoolTimeout + s.DBConnectTimeout, log: log}, nil
}

// Pool returns the pool for repositories. It fails with database_not_configured on a nil DB.
func (d *DB) Pool() (*pgxpool.Pool, error) {
	if d == nil {
		return nil, apierr.DatabaseNotConfigured()
	}
	return d.pool, nil
}

// Close releases every connection. Safe on a nil DB.
func (d *DB) Close() {
	if d != nil {
		d.pool.Close()
	}
}

// Check runs SELECT 1. On failure it returns database_unavailable and logs only DescribeError
// (SQLSTATE, timeout, DNS ...) and the error type, because driver messages can contain host and
// user names.
func (d *DB) Check(ctx context.Context) error {
	if d == nil {
		return apierr.DatabaseNotConfigured()
	}
	ctx, cancel := context.WithTimeout(ctx, d.acquireTimeout)
	defer cancel()
	var one int
	if err := d.pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
		if d.log != nil {
			d.log.WarnContext(ctx, "database check failed", "error", DescribeError(err), "error_type", fmt.Sprintf("%T", err))
		}
		return apierr.DatabaseUnavailable()
	}
	return nil
}
