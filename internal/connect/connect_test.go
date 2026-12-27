package connect

import (
	"testing"

	"dbquickbrowser/internal/model"
)

func TestValidateSSHDisabled(t *testing.T) {
	if err := ValidateSSH(model.Profile{Driver: "sqlite"}, "", ""); err != nil {
		t.Fatalf("disabled SSH should pass: %v", err)
	}
}

func TestValidateSSHRejectsLocalAndNoSQL(t *testing.T) {
	for _, driver := range []string{"", "sqlite", "SQLite", "redis", "mongodb"} {
		err := ValidateSSH(model.Profile{Driver: driver, SSHEnabled: true}, "", "")
		if err == nil {
			t.Fatalf("driver %q: expected error", driver)
		}
	}
}
