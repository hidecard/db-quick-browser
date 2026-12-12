package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// Secret redaction: registered secrets (profile password, SSH
// passphrase) must never reach stderr, even when an underlying
// driver error echoes them back.
func TestFailScrubsSecrets(t *testing.T) {
	var stderr bytes.Buffer
	e := &env{stderr: &stderr, scrub: []string{"p@ssw0rd!", "key-passphrase-123"}}
	code := e.fail(errors.New("dial failed: password p@ssw0rd! passphrase key-passphrase-123 rejected"))
	if code == exitOK {
		t.Fatal("fail returned exitOK")
	}
	out := stderr.String()
	for _, secret := range e.scrub {
		if strings.Contains(out, secret) {
			t.Fatalf("stderr leaked secret %q: %s", secret, out)
		}
	}
	if !strings.Contains(out, "***") {
		t.Fatalf("expected redaction marker in %q", out)
	}
	if got := e.scrubText("nothing secret here"); got != "nothing secret here" {
		t.Fatalf("scrubText altered clean text: %q", got)
	}
}
