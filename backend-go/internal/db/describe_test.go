package db

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const leakHost, leakUser, leakPass = "secret-host.example", "postgres.secretref", "pw-secret-9"

func TestDescribeErrorKinds(t *testing.T) {
	pgAuth := &pgconn.PgError{Code: "28P01", Message: `password authentication failed for user "` + leakUser + `"`}
	cases := []struct {
		err  error
		want string
	}{
		{pgAuth, "SQLSTATE 28P01 (password galat)"},
		{fmt.Errorf("connect %s: %w", leakHost, pgAuth), "SQLSTATE 28P01 (password galat)"},
		{&pgconn.PgError{Code: "XX000", Message: "Tenant or user not found"}, "SQLSTATE XX000 (server/pooler error (Supabase pooler par aksar user ya project ref galat))"},
		{&pgconn.PgError{Code: "99999"}, "SQLSTATE 99999"},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), "timeout"},
		{&net.DNSError{Name: leakHost, Err: "no such host", IsNotFound: true}, "DNS: host nahi mila (host galat ya placeholder?)"},
		{&net.DNSError{Name: leakHost, IsTimeout: true}, "DNS: timeout"},
		{&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, "connection refused (port band ya galat)"},
		{&net.OpError{Op: "dial", Err: windowsConnRefused}, "connection refused (port band ya galat)"},
		{fmt.Errorf("read: %w", io.ErrUnexpectedEOF), "server ne connection band kar diya"},
		{&net.OpError{Op: "read", Err: errors.New(leakHost)}, "network error (read)"},
		{errors.New(leakHost + " " + leakPass), "*errors.errorString"},
	}
	for _, c := range cases {
		got := DescribeError(c.err)
		if got != c.want {
			t.Fatalf("%v: %q, want %q", c.err, got, c.want)
		}
		for _, leak := range []string{leakHost, leakUser, leakPass} {
			if strings.Contains(got, leak) {
				t.Fatalf("%q me %q", got, leak)
			}
		}
	}
	if DescribeError(nil) != "" {
		t.Fatal("nil")
	}
}

// Asli pgx connect error (local band port, bahar koi network nahi).
func TestDescribeRealConnectError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := pgx.Connect(ctx, "postgresql://"+leakUser+":"+leakPass+"@127.0.0.1:1/postgres?sslmode=disable")
	if err == nil {
		t.Skip("port 1 par kuch sun raha hai")
	}
	got := DescribeError(err)
	if got != "connection refused (port band ya galat)" && got != "network timeout" && got != "timeout" {
		t.Fatalf("got %q (%T)", got, err)
	}
	if strings.Contains(got, leakUser) || strings.Contains(got, leakPass) || strings.Contains(got, "127.0.0.1") {
		t.Fatal(got)
	}
}

func TestIsUnavailable(t *testing.T) {
	yes := []error{
		&pgconn.PgError{Code: "57014"}, // statement timeout
		&pgconn.PgError{Code: "57P01"}, // admin shutdown
		&pgconn.PgError{Code: "53300"}, // too many connections
		fmt.Errorf("q: %w", &pgconn.PgError{Code: "08006"}),
		fmt.Errorf("q: %w", context.DeadlineExceeded),
		context.Canceled,
		&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED},
		io.ErrUnexpectedEOF,
	}
	for _, err := range yes {
		if !IsUnavailable(err) {
			t.Fatalf("%v should be unavailable", err)
		}
	}
	no := []error{
		nil,
		&pgconn.PgError{Code: "42501"}, // permission denied: config galti, 500
		&pgconn.PgError{Code: "42P01"}, // view nahi
		&pgconn.PgError{Code: "22P02"}, // bad input
		pgx.ErrNoRows,
		errors.New("plain"),
	}
	for _, err := range no {
		if IsUnavailable(err) {
			t.Fatalf("%v should not be unavailable", err)
		}
	}
}

// Asli connect error (band local port) bhi unavailable hai.
func TestIsUnavailableRealConnectError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := pgx.Connect(ctx, "postgresql://u:p@127.0.0.1:1/postgres?sslmode=disable")
	if err == nil {
		t.Skip("port 1 par kuch sun raha hai")
	}
	if !IsUnavailable(err) {
		t.Fatalf("%T should be unavailable", err)
	}
}
