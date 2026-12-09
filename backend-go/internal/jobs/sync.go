package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/config"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/ipsync"
)

const connectTimeout = 15 * time.Second

// DBConn: sync ka ek connection (cmd/sync jaisa). Tests apna de sakte hain.
type DBConn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Close(ctx context.Context) error
}

// Sync: cmd/sync --yes --skip-subscription jaisa ek run. Har run ek naya DB connection
// (SYNC_DATABASE_URL); NSE = API ka session.
type Sync struct {
	DatabaseURL *config.Secret
	NSE         ipsync.NSE
	Log         *slog.Logger
	Now         func() time.Time
	Connect     func(ctx context.Context, databaseURL string) (DBConn, error) // nil = pgx
}

func pgConnect(ctx context.Context, databaseURL string) (DBConn, error) {
	cfg, err := ipsync.ConnConfig(databaseURL, connectTimeout)
	if err != nil {
		return nil, err
	}
	return pgx.ConnectConfig(ctx, cfg)
}

// Run: DB pehle (lock/DB na mile to NSE ko chhuate hi nahi), phir ipsync.Run, phir commit.
func (s *Sync) Run(ctx context.Context) error {
	connect := s.Connect
	if connect == nil {
		connect = pgConnect
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	log := s.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	conn, err := connect(cctx, s.DatabaseURL.Reveal())
	cancel()
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background()) // commit ke baad no-op

	sum, err := ipsync.Run(ctx, tx, s.NSE, ipsync.Options{Now: now(), SkipSubscription: true, Log: log})
	if errors.Is(err, ipsync.ErrLocked) {
		log.InfoContext(ctx, "sync: doosra sync chal raha hai, is baar nahi")
		return nil
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.InfoContext(ctx, sum.Line())
	return nil
}
