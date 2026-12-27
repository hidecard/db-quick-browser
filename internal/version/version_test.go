package version

import (
	"regexp"
	"testing"
)

func TestCurrentIsSemver(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Current) {
		t.Fatalf("Current %q is not x.y.z semver", Current)
	}
}
