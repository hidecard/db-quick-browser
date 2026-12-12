package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/updatecheck"
)

func TestAppDesignerRestoreAdvisor(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	preview, err := a.PreviewDDL(sessionID, model.DDLRequest{
		Action: "create_table", Table: "notes",
		Columns: []model.DesignerColumn{
			{Name: "id", Type: "INTEGER", PrimaryKey: true, AutoIncrement: true},
			{Name: "user_id", Type: "INTEGER", Nullable: false, RefTable: "users", RefColumn: "id"},
			{Name: "body", Type: "TEXT", Nullable: true},
		},
	})
	if err != nil || len(preview.Statements) != 1 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := a.ApplyDDL(sessionID, model.DDLRequest{
		Action: "create_table", Table: "notes",
		Columns: []model.DesignerColumn{
			{Name: "id", Type: "INTEGER", PrimaryKey: true, AutoIncrement: true},
			{Name: "user_id", Type: "INTEGER", Nullable: false, RefTable: "users", RefColumn: "id"},
			{Name: "body", Type: "TEXT", Nullable: true},
		},
	}); err != nil {
		t.Fatal(err)
	}
	analysis, err := a.AnalyzeIndexes(sessionID, "notes")
	if err != nil || len(analysis.Suggestions) != 1 {
		t.Fatalf("analysis=%+v err=%v", analysis, err)
	}
	advice, err := a.ExplainWithAdvice(sessionID,
		"SELECT * FROM users WHERE name = 'May'", false)
	if err != nil {
		t.Fatal(err)
	}
	if advice.Explain.Root == nil {
		t.Fatal("explain root missing")
	}
	audit, err := a.ListAudit(10)
	if err != nil || len(audit) == 0 || audit[0].Kind != "ddl" {
		t.Fatalf("audit=%+v err=%v", audit, err)
	}

	dump := filepath.Join(t.TempDir(), "restore.sql")
	if err := os.WriteFile(dump, []byte(
		"DROP TABLE IF EXISTS notes;\nCREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT);\nINSERT INTO notes VALUES (1,'restored');\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	rpreview, err := a.PreviewRestore(sessionID, dump)
	if err != nil || rpreview.DestructiveCount != 1 || rpreview.TargetProfile != "fixture" {
		t.Fatalf("restore preview=%+v err=%v", rpreview, err)
	}
	result, err := a.RestoreDatabase(sessionID, model.RestoreRequest{
		FilePath: dump, ConfirmText: "fixture",
	})
	if err != nil || result.Error != "" || result.Executed != 3 {
		t.Fatalf("restore result=%+v err=%v", result, err)
	}
	page, err := a.FetchPage(sessionID, model.PageRequest{Table: "notes", Page: 1, PageSize: 10})
	if err != nil || len(page.Rows) != 1 || page.Rows[0][1].Value != "restored" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

func TestAppUpdateCheckThrottleAndManual(t *testing.T) {
	a := testApp(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","name":"future","html_url":"https://example.com/r"}`))
	}))
	defer server.Close()
	original := updateClient
	updateClient = &updatecheck.Client{URL: server.URL, Current: "0.4.2"}
	defer func() { updateClient = original }()

	info, err := a.CheckForUpdates(false)
	if err != nil || !info.UpdateAvailable || calls != 1 {
		t.Fatalf("first auto info=%+v calls=%d err=%v", info, calls, err)
	}
	info, err = a.CheckForUpdates(false)
	if err != nil || info.Checked || calls != 1 {
		t.Fatalf("throttled auto info=%+v calls=%d err=%v", info, calls, err)
	}
	info, err = a.CheckForUpdates(true)
	if err != nil || !info.Checked || calls != 2 {
		t.Fatalf("manual info=%+v calls=%d err=%v", info, calls, err)
	}
	// Disabled auto-check never calls the API.
	settings := a.settings()
	settings.CheckForUpdates = false
	if err := a.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	// Clear throttle to prove the toggle is what blocks it.
	_ = a.store.SetSetting(lastUpdateCheckKey, "")
	info, err = a.CheckForUpdates(false)
	if err != nil || info.Checked || calls != 2 || !strings.Contains(info.Message, "off") {
		t.Fatalf("disabled auto info=%+v calls=%d err=%v", info, calls, err)
	}
	if a.GetAppVersion() == "" {
		t.Fatal("empty app version")
	}
}
