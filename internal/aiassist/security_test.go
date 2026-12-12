package aiassist

import (
	"errors"
	"strings"
	"testing"
)

// The provider API key must be scrubbed from every error path.
func TestScrubKeyRedactsAPIKey(t *testing.T) {
	err := scrubKey(errors.New("401 for key sk-live-abcdef"), "sk-live-abcdef")
	if strings.Contains(err.Error(), "sk-live-abcdef") {
		t.Fatalf("error leaked API key: %v", err)
	}
	if got := scrubKey(errors.New("plain error"), ""); got.Error() != "plain error" {
		t.Fatalf("empty key altered error: %v", got)
	}
}
