// Package recovery classifies connection-loss errors and decides
// whether an operation may be retried automatically.
//
// Safety rule (the whole point of this package): only READ operations
// may auto-retry after a dropped connection. A write whose connection
// died mid-flight has an UNKNOWN outcome — it may or may not have
// committed — so it is never silently retried; the caller surfaces the
// error and tells the user to verify before re-applying.
package recovery

import (
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

// Kind classifies an error for recovery purposes.
type Kind int

const (
	KindOther Kind = iota
	// KindConnectionLost: the transport/session died (server restart,
	// network drop, SSH tunnel collapse, idle timeout kill).
	KindConnectionLost
	// KindCancelled: user/timeout cancellation — not a drop, no banner.
	KindCancelled
)

// lostPatterns are substrings (lower-cased) that drivers use when the
// connection dies. Kept broad but specific: auth/SQL errors must NOT
// match, or we'd offer reconnect for a typo.
var lostPatterns = []string{
	"connection reset", "connection refused", "broken pipe",
	"connection closed", "closed network connection",
	"server closed the connection", "terminating connection",
	"connection terminated", "connection was closed",
	"unexpected eof", "eof", "i/o timeout", "dial tcp",
	"no such host", "network is unreachable", "connection timed out",
	"server has gone away", "lost connection", "mysql server has gone away",
	"bad connection", "driver: bad connection",
	"the connection is closed", "connection is closed",
	"transport endpoint is not connected", "ssh: handshake failed",
	"connection attempt failed", "could not connect to server",
	"server closed", "reset by peer", "forcibly closed",
	"database system is starting up", "the database system is in recovery mode",
	"admin shutdown", "crash shutdown", "cannot connect now",
	"session not connected", "session_not_found",
}

// Classify reports whether err looks like a dropped connection.
func Classify(err error) Kind {
	if err == nil {
		return KindOther
	}
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return KindConnectionLost
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return KindConnectionLost
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "context canceled") ||
		strings.Contains(msg, "context cancelled") ||
		strings.Contains(msg, "query was canceled") ||
		strings.Contains(msg, "canceling statement due to user request") {
		return KindCancelled
	}
	// "eof" alone is too broad inside other words; the list entry is
	// matched as a whole token below, the rest as substrings.
	for _, p := range lostPatterns {
		if p == "eof" {
			if msg == "eof" || strings.HasSuffix(msg, ": eof") ||
				strings.HasSuffix(msg, " eof") {
				return KindConnectionLost
			}
			continue
		}
		if strings.Contains(msg, p) {
			return KindConnectionLost
		}
	}
	return KindOther
}

// IsConnectionLost is Classify(err) == KindConnectionLost.
func IsConnectionLost(err error) bool { return Classify(err) == KindConnectionLost }

// Op is the retry-relevant class of an operation.
type Op int

const (
	OpRead  Op = iota // SELECT / introspection / ping: safe to retry
	OpWrite           // INSERT/UPDATE/DELETE/DDL/apply/import/restore…
)

// ShouldRetry: auto-retry only reads after a connection loss, and only
// within the attempt budget. Writes NEVER auto-retry (unknown outcome).
func ShouldRetry(op Op, err error, attempt int) bool {
	if op != OpRead {
		return false
	}
	if attempt >= MaxAutoRetries {
		return false
	}
	return IsConnectionLost(err)
}

// MaxAutoRetries bounds automatic reconnect attempts before the banner
// switches to manual Reconnect only.
const MaxAutoRetries = 4

// Backoff returns the delay before retry attempt n (0-based):
// 1s, 2s, 4s, 8s, capped at 15s. Deterministic (no jitter) so the UI
// countdown text is honest; single-user desktop app, no thundering herd.
func Backoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	d := time.Second << attempt
	if d > 15*time.Second {
		d = 15 * time.Second
	}
	return d
}

// WriteOutcomeUnknownMessage is the user-facing text for a write that
// died with the connection. Shared by backend errors and docs.
const WriteOutcomeUnknownMessage = "Connection lost during the write — the result is unknown. " +
	"It was NOT retried automatically. Reconnect and verify the data before applying again."
