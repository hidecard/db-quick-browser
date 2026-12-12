package recovery

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"
)

func TestClassifyConnectionLost(t *testing.T) {
	lost := []error{
		driver.ErrBadConn, io.EOF, io.ErrUnexpectedEOF,
		errors.New("read tcp 10.0.0.1:5432: connection reset by peer"),
		errors.New("pq: server closed the connection unexpectedly"),
		errors.New("Error 2006 (HY000): MySQL server has gone away"),
		errors.New("Error 2013: Lost connection to MySQL server during query"),
		errors.New("write tcp: broken pipe"),
		errors.New("dial tcp 127.0.0.1:3306: connect: connection refused"),
		errors.New("FATAL: terminating connection due to administrator command"),
		errors.New("FATAL: the database system is in recovery mode"),
		errors.New("ssh: handshake failed: EOF"),
		fmt.Errorf("ping: %w", driver.ErrBadConn),
	}
	for _, err := range lost {
		if Classify(err) != KindConnectionLost {
			t.Errorf("Classify(%q) = %v, want lost", err, Classify(err))
		}
	}
	other := []error{
		nil,
		errors.New("syntax error at or near \"SELCT\""),
		errors.New("duplicate key value violates unique constraint"),
		errors.New("password authentication failed for user \"x\""),
		errors.New("relation \"nope\" does not exist"),
		errors.New("permission denied for table users"),
	}
	for _, err := range other {
		if Classify(err) != KindOther {
			t.Errorf("Classify(%v) = %v, want other", err, Classify(err))
		}
	}
	if Classify(errors.New("context canceled")) != KindCancelled {
		t.Error("user cancel must not classify as connection lost")
	}
}

func TestShouldRetryReadsOnly(t *testing.T) {
	lost := errors.New("connection reset by peer")
	if !ShouldRetry(OpRead, lost, 0) {
		t.Error("read + lost + attempt 0 should retry")
	}
	if ShouldRetry(OpWrite, lost, 0) {
		t.Error("WRITE must never auto-retry (unknown outcome)")
	}
	if ShouldRetry(OpRead, lost, MaxAutoRetries) {
		t.Error("retry budget exhausted")
	}
	if ShouldRetry(OpRead, errors.New("syntax error"), 0) {
		t.Error("non-connection errors must not retry")
	}
}

func TestBackoff(t *testing.T) {
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second, 15 * time.Second}
	for i, w := range want {
		if got := Backoff(i); got != w {
			t.Errorf("Backoff(%d) = %v, want %v", i, got, w)
		}
	}
	if Backoff(-3) != time.Second {
		t.Error("negative attempt clamps to first delay")
	}
}
