package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestSaveProfileSSHFieldsAndSecret(t *testing.T) {
	a := testApp(t)
	saved, err := a.SaveProfile(model.Profile{
		Name: "prod-pg", Driver: "postgres", Host: "db.internal", Port: 5432,
		Database: "shop", Username: "app", Password: "db-pass",
		SSHEnabled: true, SSHHost: "bastion.example.com", SSHUser: "smith",
		SSHPassword: "ssh-pass",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Defaults applied, transient password cleared, secret stored.
	if saved.SSHPort != 22 || saved.SSHHostKeyPolicy != "accept-new" {
		t.Fatalf("ssh defaults = port %d policy %q", saved.SSHPort, saved.SSHHostKeyPolicy)
	}
	if saved.SSHPassword != "" || !saved.SSHHasPassword || saved.SSHSecretRef == "" {
		t.Fatalf("saved ssh secret state = %+v", saved)
	}
	if !strings.HasSuffix(saved.SSHSecretRef, ":ssh") {
		t.Fatalf("ssh secret ref = %q", saved.SSHSecretRef)
	}
	if pw := a.storedSSHSecret(saved); pw != "ssh-pass" {
		t.Fatalf("storedSSHSecret = %q", pw)
	}
	if pw := a.sshPasswordFor(model.Profile{ID: saved.ID}); pw != "ssh-pass" {
		t.Fatalf("sshPasswordFor by ID = %q", pw)
	}

	// List never returns either password.
	profiles, err := a.ListProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profiles = %+v err=%v", profiles, err)
	}
	listed := profiles[0]
	if listed.Password != "" || listed.SSHPassword != "" ||
		!listed.HasPassword || !listed.SSHHasPassword ||
		listed.SSHHost != "bastion.example.com" || !listed.SSHEnabled {
		t.Fatalf("listed = %+v", listed)
	}

	// Update without resending passwords preserves both secrets.
	listed.Name = "prod-pg-renamed"
	updated, err := a.SaveProfile(listed)
	if err != nil {
		t.Fatal(err)
	}
	if pw := a.storedSSHSecret(updated); pw != "ssh-pass" {
		t.Fatalf("ssh secret lost on update: %q", pw)
	}
	if pw := a.storedSecret(updated); pw != "db-pass" {
		t.Fatalf("db secret lost on update: %q", pw)
	}

	// Delete removes both secrets.
	if err := a.DeleteProfile(saved.ID); err != nil {
		t.Fatal(err)
	}
	if pw := a.storedSSHSecret(saved); pw != "" {
		t.Fatalf("ssh secret survived delete: %q", pw)
	}
	if pw := a.storedSecret(saved); pw != "" {
		t.Fatalf("db secret survived delete: %q", pw)
	}
}

func TestSaveProfileSSHValidation(t *testing.T) {
	a := testApp(t)
	cases := []model.Profile{
		// SSH on SQLite makes no sense.
		{Name: "x", Driver: "sqlite", Path: "/tmp/x.db",
			SSHEnabled: true, SSHHost: "bastion", SSHUser: "smith", SSHPassword: "pw"},
		// Missing SSH host.
		{Name: "x", Driver: "postgres", Host: "db", SSHEnabled: true,
			SSHUser: "smith", SSHPassword: "pw"},
		// No key and no password.
		{Name: "x", Driver: "mysql", Host: "db", SSHEnabled: true,
			SSHHost: "bastion", SSHUser: "smith"},
		// Bad host-key policy.
		{Name: "x", Driver: "mysql", Host: "db", SSHEnabled: true,
			SSHHost: "bastion", SSHUser: "smith", SSHPassword: "pw",
			SSHHostKeyPolicy: "yolo"},
	}
	for i, profile := range cases {
		if _, err := a.SaveProfile(profile); err == nil {
			t.Errorf("case %d: invalid SSH profile saved", i)
		}
	}
	// TestConnection validates SSH before dialling anything.
	_, err := a.TestConnection(model.Profile{
		Driver: "postgres", Host: "db.internal", SSHEnabled: true,
		SSHUser: "smith", SSHPassword: "pw",
	})
	if err == nil || !strings.Contains(err.Error(), "SSH host is required") {
		t.Fatalf("TestConnection ssh validation err = %v", err)
	}
}

func connectSQLiteWithDDL(t *testing.T, a *App, name string, readOnly bool, ddl ...string) model.SessionInfo {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".db")
	saved, err := a.SaveProfile(model.Profile{
		Name: name, Driver: "sqlite", Path: path, ReadOnly: readOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Create schema through a writable session first when read-only.
	if readOnly {
		writable, err := a.SaveProfile(model.Profile{
			Name: name + "-rw", Driver: "sqlite", Path: path,
		})
		if err != nil {
			t.Fatal(err)
		}
		info, err := a.ConnectProfile(writable.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range ddl {
			if _, err := a.RunQuery(info.ID, stmt); err != nil {
				t.Fatalf("ddl %q: %v", stmt, err)
			}
		}
		if err := a.Disconnect(info.ID); err != nil {
			t.Fatal(err)
		}
	} else {
		info, err := a.ConnectProfile(saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range ddl {
			if _, err := a.RunQuery(info.ID, stmt); err != nil {
				t.Fatalf("ddl %q: %v", stmt, err)
			}
		}
		return info
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestAppCSVImportPreviewAndReadOnly(t *testing.T) {
	a := testApp(t)
	info := connectSQLiteWithDDL(t, a, "csvdb", false)
	defer a.Disconnect(info.ID)

	csvPath := filepath.Join(t.TempDir(), "people.csv")
	if err := os.WriteFile(csvPath,
		[]byte("id,name\n1,Aye\n2,Bo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := a.PreviewCSV(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.HasHeader || preview.TotalRows != 2 || preview.InferredTypes[0] != "int" {
		t.Fatalf("preview = %+v", preview)
	}
	result, err := a.ImportCSV(info.ID, model.CSVImportRequest{
		JobID: "test-import", FilePath: csvPath, Table: "people",
		CreateTable: true, HasHeader: true, ConflictMode: "abort",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 2 {
		t.Fatalf("result = %+v", result)
	}
	// Schema cache was invalidated: the new table lists immediately.
	tables, err := a.ListTables(info.ID)
	if err != nil || len(tables) != 1 || tables[0].Name != "people" {
		t.Fatalf("tables = %+v err=%v", tables, err)
	}
	// Audit entry written.
	audit, err := a.ListAudit(10)
	if err != nil || len(audit) == 0 || !strings.Contains(audit[0].SQLPreview, "Import (csv)") {
		t.Fatalf("audit = %+v err=%v", audit, err)
	}

	// Read-only session rejects import before touching anything.
	ro := connectSQLiteWithDDL(t, a, "rodb", true,
		`CREATE TABLE t (id INTEGER)`)
	defer a.Disconnect(ro.ID)
	_, err = a.ImportCSV(ro.ID, model.CSVImportRequest{
		FilePath: csvPath, Table: "t", HasHeader: true,
	})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only import err = %v", err)
	}
}

func TestAppERDAndCompare(t *testing.T) {
	a := testApp(t)
	source := connectSQLiteWithDDL(t, a, "source", false,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER REFERENCES authors(id))`,
	)
	defer a.Disconnect(source.ID)
	target := connectSQLiteWithDDL(t, a, "target", false,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY)`,
	)
	defer a.Disconnect(target.ID)

	erd, err := a.GetERD(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if erd.TotalTables != 2 || len(erd.Tables) != 2 {
		t.Fatalf("erd = %+v", erd)
	}

	diff, err := a.CompareSchemas(source.ID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.TablesAdded) != 1 || diff.TablesAdded[0] != "books" {
		t.Fatalf("added = %v", diff.TablesAdded)
	}
	if len(diff.TablesChanged) != 1 || len(diff.TablesChanged[0].ColumnsAdded) != 1 ||
		diff.TablesChanged[0].ColumnsAdded[0].Name != "name" {
		t.Fatalf("changed = %+v", diff.TablesChanged)
	}
	if !strings.Contains(diff.MigrationSQL, "PREVIEW") {
		t.Fatalf("migration missing preview header:\n%s", diff.MigrationSQL)
	}
	if _, err := a.CompareSchemas(source.ID, "nope"); err == nil {
		t.Fatal("compare with missing session accepted")
	}
	if _, err := a.GetERD("nope"); err == nil {
		t.Fatal("ERD with missing session accepted")
	}
}

func TestSaveProfileSSHKeyPassphraseSecret(t *testing.T) {
	a := testApp(t)
	const passphrase = "key-passphrase-9f27-distinctive"
	saved, err := a.SaveProfile(model.Profile{
		Name: "prod-pg-key", Driver: "postgres", Host: "db.internal", Port: 5432,
		Database: "shop", Username: "app",
		SSHEnabled: true, SSHHost: "bastion.example.com", SSHUser: "smith",
		SSHKeyPath: "/home/smith/.ssh/id_ed25519", SSHKeyPassphrase: passphrase,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.SSHKeyPassphrase != "" || !saved.SSHHasKeyPassphrase ||
		saved.SSHKeyPassphraseRef == "" {
		t.Fatalf("saved passphrase state = %+v", saved)
	}
	if !strings.HasSuffix(saved.SSHKeyPassphraseRef, ":ssh-key-passphrase") {
		t.Fatalf("passphrase ref = %q", saved.SSHKeyPassphraseRef)
	}
	if pw := a.storedSSHKeyPassphrase(saved); pw != passphrase {
		t.Fatalf("storedSSHKeyPassphrase mismatch")
	}
	if pw := a.sshKeyPassphraseFor(model.Profile{ID: saved.ID}); pw != passphrase {
		t.Fatalf("sshKeyPassphraseFor by ID mismatch")
	}

	// The passphrase must not be in app.db (or its WAL) in plaintext.
	for _, suffix := range []string{"", "-wal"} {
		raw, err := os.ReadFile(a.store.Path() + suffix)
		if err != nil {
			continue
		}
		if strings.Contains(string(raw), passphrase) {
			t.Fatalf("passphrase leaked into app.db%s", suffix)
		}
	}

	// List never returns it; update without resending preserves it.
	profiles, err := a.ListProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profiles = %+v err=%v", profiles, err)
	}
	listed := profiles[0]
	if listed.SSHKeyPassphrase != "" || !listed.SSHHasKeyPassphrase {
		t.Fatalf("listed = %+v", listed)
	}
	listed.Name = "prod-pg-key-renamed"
	updated, err := a.SaveProfile(listed)
	if err != nil {
		t.Fatal(err)
	}
	if pw := a.storedSSHKeyPassphrase(updated); pw != passphrase {
		t.Fatal("passphrase lost on update")
	}

	// Clear via SaveProfile flag deletes secret + reference.
	updated.SSHClearKeyPassphrase = true
	cleared, err := a.SaveProfile(updated)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.SSHHasKeyPassphrase || cleared.SSHKeyPassphraseRef != "" {
		t.Fatalf("cleared = %+v", cleared)
	}
	if pw := a.storedSSHKeyPassphrase(saved); pw != "" {
		t.Fatal("passphrase survived clear")
	}

	// Re-save, then clear via the explicit binding.
	cleared.SSHKeyPassphrase = passphrase
	resaved, err := a.SaveProfile(cleared)
	if err != nil {
		t.Fatal(err)
	}
	if !resaved.SSHHasKeyPassphrase {
		t.Fatalf("resaved = %+v", resaved)
	}
	viaBinding, err := a.ClearSSHKeyPassphrase(resaved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if viaBinding.SSHHasKeyPassphrase || a.storedSSHKeyPassphrase(resaved) != "" {
		t.Fatalf("binding clear failed: %+v", viaBinding)
	}
	// Clearing again is a no-op success.
	if _, err := a.ClearSSHKeyPassphrase(resaved.ID); err != nil {
		t.Fatal(err)
	}

	// InspectSSHKey binding reports a missing file without error.
	info, err := a.InspectSSHKey(filepath.Join(t.TempDir(), "missing-key"))
	if err != nil || info.Exists || info.Valid {
		t.Fatalf("InspectSSHKey = %+v err=%v", info, err)
	}
}
