package db

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"
)

// sqlstateHints: connect ke waqt aane wale aam SQLSTATE.
var sqlstateHints = map[string]string{
	"28P01": "password galat",
	"28000": "user/role ya auth tareeka galat",
	"3D000": "database nahi mila",
	"53300": "bahut zyada connections",
	"57P03": "server abhi taiyaar nahi",
	"08P01": "protocol galti",
	"42501": "permission nahi",
	"XX000": "server/pooler error (Supabase pooler par aksar user ya project ref galat)",
}

// windowsConnRefused: WSAECONNREFUSED.
const windowsConnRefused = syscall.Errno(10061)

// unavailableClasses: SQLSTATE classes jo "DB abhi nahi mil raha" hain, query ki galti nahi:
// 08 connection, 53 resources (too many connections), 57 operator intervention (statement
// timeout, shutdown), 58 system error.
var unavailableClasses = map[string]bool{"08": true, "53": true, "57": true, "58": true}

// IsUnavailable: kya err ka matlab hai ki database abhi pahunch se bahar hai (timeout, connection
// fail, server down/busy)? Tab API 503 deta hai. SQL ki galti ya permission jaise errors par false.
func IsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return len(pg.Code) == 5 && unavailableClasses[pg.Code[:2]]
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || pgconn.Timeout(err) {
		return true
	}
	var connect *pgconn.ConnectError
	if errors.As(err, &connect) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne)
}

// DescribeError: DB / connect error ka secret-free bayaan, logs aur CLI ke liye. Host, user,
// password, URL ya Postgres ka message (usme user ka naam hota hai) kabhi nahi; sirf SQLSTATE,
// timeout, DNS, refused, TLS jaisi kism.
func DescribeError(err error) string {
	if err == nil {
		return ""
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if hint := sqlstateHints[pg.Code]; hint != "" {
			return fmt.Sprintf("SQLSTATE %s (%s)", pg.Code, hint)
		}
		return "SQLSTATE " + pg.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancel hua"
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		switch {
		case dns.IsNotFound:
			return "DNS: host nahi mila (host galat ya placeholder?)"
		case dns.IsTimeout:
			return "DNS: timeout"
		}
		return "DNS lookup fail"
	}
	var errno syscall.Errno
	if errors.Is(err, syscall.ECONNREFUSED) || (errors.As(err, &errno) && errno == windowsConnRefused) {
		return "connection refused (port band ya galat)"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "network timeout"
	}
	var (
		verify  *tls.CertificateVerificationError
		header  tls.RecordHeaderError
		alert   tls.AlertError
		unknown x509.UnknownAuthorityError
		host    x509.HostnameError
	)
	if errors.As(err, &verify) || errors.As(err, &header) || errors.As(err, &alert) ||
		errors.As(err, &unknown) || errors.As(err, &host) {
		return "TLS error"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "server ne connection band kar diya"
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return "network error (" + op.Op + ")"
	}
	return fmt.Sprintf("%T", err)
}
