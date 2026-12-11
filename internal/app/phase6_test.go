package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dbquickbrowser/internal/aiassist"
	"dbquickbrowser/internal/model"
)

func TestAppExplainQuery(t *testing.T) {
	a := testApp(t)
	info := connectSQLiteWithDDL(t, a, "explain", false,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, name TEXT)`,
		`CREATE INDEX idx_users_email ON users(email)`,
	)
	defer a.Disconnect(info.ID)

	result, err := a.ExplainQuery(info.ID,
		"SELECT * FROM users WHERE name = 'Aye'", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dialect != "sqlite" || result.Root == nil ||
		len(result.Warnings) == 0 {
		t.Fatalf("result = %+v", result)
	}
	// Analyze of a mutation is rejected through the bound method too.
	if _, err := a.ExplainQuery(info.ID,
		"DELETE FROM users", true); err == nil ||
		!strings.Contains(err.Error(), "EXPLAIN ANALYZE only runs SELECT") {
		t.Fatalf("analyze delete err = %v", err)
	}
	if _, err := a.ExplainQuery("nope", "SELECT 1", false); err == nil {
		t.Fatal("explain with missing session accepted")
	}

	// Plain explain of a SELECT works on a read-only session.
	ro := connectSQLiteWithDDL(t, a, "explain-ro", true,
		`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`)
	defer a.Disconnect(ro.ID)
	if _, err := a.ExplainQuery(ro.ID, "SELECT * FROM t", false); err != nil {
		t.Fatalf("read-only plain explain: %v", err)
	}
}

func TestAppFakeRowsPreviewGenerateReadOnly(t *testing.T) {
	a := testApp(t)
	info := connectSQLiteWithDDL(t, a, "fake", false,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO authors (name) VALUES ('Aye'), ('Bo')`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY,
			author_id INTEGER REFERENCES authors(id), title TEXT, price DECIMAL(10,2))`,
	)
	defer a.Disconnect(info.ID)

	req := model.FakeRequest{
		SessionID: info.ID, Table: "books", Count: 25, Seed: 5,
	}
	preview, err := a.PreviewFakeRows(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Rows) != 10 || preview.Table != "books" {
		t.Fatalf("preview = %+v", preview)
	}
	result, err := a.GenerateFakeRows(req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Inserted != 25 {
		t.Fatalf("result = %+v", result)
	}
	page, err := a.FetchPage(info.ID, model.PageRequest{
		Table: "books", Page: 1, PageSize: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 25 {
		t.Fatalf("books rows = %d", len(page.Rows))
	}
	// Audit entry written.
	audit, err := a.ListAudit(5)
	if err != nil || len(audit) == 0 ||
		!strings.Contains(audit[0].SQLPreview, "Fake data into books") {
		t.Fatalf("audit = %+v err=%v", audit, err)
	}
	// Cancel with nothing running is harmless.
	if err := a.CancelFakeGeneration(); err != nil {
		t.Fatal(err)
	}

	// Read-only: preview allowed, generate rejected before inserting.
	ro := connectSQLiteWithDDL(t, a, "fake-ro", true,
		`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`)
	defer a.Disconnect(ro.ID)
	roReq := model.FakeRequest{SessionID: ro.ID, Table: "t", Count: 5, Seed: 1}
	if _, err := a.PreviewFakeRows(roReq); err != nil {
		t.Fatalf("read-only preview: %v", err)
	}
	if _, err := a.GenerateFakeRows(roReq); err == nil ||
		!strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only generate err = %v", err)
	}
}

func TestAppAISettingsSaveLoadKeyNotReturned(t *testing.T) {
	a := testApp(t)
	// The fixed secret ref may exist in a real keyring from earlier
	// runs; start clean and clean up after.
	_ = a.secrets.Delete(aiassist.SecretRef)
	t.Cleanup(func() { _ = a.secrets.Delete(aiassist.SecretRef) })

	settings, err := a.GetAISettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.BaseURL != aiassist.DefaultBaseURL || settings.HasKey {
		t.Fatalf("defaults = %+v", settings)
	}

	saved, err := a.SaveAISettings(model.SaveAISettingsRequest{
		BaseURL: "http://localhost:11434/v1/",
		Model:   "llama3.1",
		APIKey:  "sk-super-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.BaseURL != "http://localhost:11434/v1" ||
		saved.Model != "llama3.1" || !saved.HasKey {
		t.Fatalf("saved = %+v", saved)
	}
	// The key is nowhere in the returned settings JSON.
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "sk-super-secret") {
		t.Fatalf("key in settings JSON: %s", raw)
	}
	if a.aiAPIKey() != "sk-super-secret" {
		t.Fatal("key not stored in secrets store")
	}

	// Blank key keeps the existing one.
	saved, err = a.SaveAISettings(model.SaveAISettingsRequest{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.HasKey || a.aiAPIKey() != "sk-super-secret" {
		t.Fatalf("blank key did not keep existing: %+v", saved)
	}

	// Invalid URL rejected.
	if _, err := a.SaveAISettings(model.SaveAISettingsRequest{
		BaseURL: "ftp://example.com", Model: "m",
	}); err == nil {
		t.Fatal("ftp base URL accepted")
	}
}

func TestAppAskAISendsSchemaNotRowData(t *testing.T) {
	a := testApp(t)
	_ = a.secrets.Delete(aiassist.SecretRef)
	t.Cleanup(func() { _ = a.secrets.Delete(aiassist.SecretRef) })

	const secretRowValue = "row-secret-value-12345"
	info := connectSQLiteWithDDL(t, a, "ai", false,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, note TEXT)`,
		`INSERT INTO users (email, note) VALUES ('a@example.com', '`+secretRowValue+`')`,
	)
	defer a.Disconnect(info.ID)

	var gotBody []byte
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotBody, _ = io.ReadAll(r.Body)
			io.WriteString(w, `{"choices":[{"message":{"content":"`+"```sql"+`\nSELECT email FROM users;\n`+"```"+`\nLists emails."}}]}`)
		}))
	defer server.Close()

	if _, err := a.SaveAISettings(model.SaveAISettingsRequest{
		BaseURL: server.URL + "/v1", Model: "test-model",
		APIKey: "sk-ask-test",
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := a.AskAI(model.AIRequest{
		SessionID: info.ID, Question: "list emails",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.SQL != "SELECT email FROM users;" ||
		resp.Explanation != "Lists emails." || resp.Model != "test-model" {
		t.Fatalf("resp = %+v", resp)
	}
	body := string(gotBody)
	if !strings.Contains(body, "table users") ||
		!strings.Contains(body, "email") ||
		!strings.Contains(body, "list emails") {
		t.Fatalf("request missing schema/question:\n%s", body)
	}
	if strings.Contains(body, secretRowValue) ||
		strings.Contains(body, "a@example.com") {
		t.Fatalf("row data leaked to provider:\n%s", body)
	}
	if gotAuth != "Bearer sk-ask-test" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if _, err := a.AskAI(model.AIRequest{
		SessionID: "nope", Question: "x",
	}); err == nil {
		t.Fatal("AskAI with missing session accepted")
	}
}

func TestAppValidateJSON(t *testing.T) {
	a := testApp(t)
	result := a.ValidateJSON(`{"a":1}`)
	if !result.Valid || result.Minified != `{"a":1}` {
		t.Fatalf("result = %+v", result)
	}
	result = a.ValidateJSON(`{"a":}`)
	if result.Valid || result.Position == 0 || result.Error == "" {
		t.Fatalf("invalid result = %+v", result)
	}
}
