package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func installSample(t *testing.T, a *App, id string) model.PluginInfo {
	t.Helper()
	src := filepath.Join("..", "..", "examples", "plugins", id)
	info, err := a.InstallPlugin(src)
	if err != nil {
		t.Fatalf("InstallPlugin(%s): %v", id, err)
	}
	return info
}

func TestPluginExportAndFakeLocaleFlow(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	// No plugins yet: list is empty, plugin format/locale refuse.
	list, err := a.ListPlugins()
	if err != nil || len(list.Plugins) != 0 || list.Dir == "" {
		t.Fatalf("empty list = %+v err=%v", list, err)
	}
	out := filepath.Join(t.TempDir(), "users.xml")
	_, err = a.ExportData(sessionID, model.ExportRequest{
		Format: "plugin:xml-exporter", Scope: "filtered",
		Table: "users", Page: model.PageRequest{Table: "users"},
		FilePath: out,
	})
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("export without plugin: %v", err)
	}
	if _, err := a.PreviewFakeRows(model.FakeRequest{
		SessionID: sessionID, Table: "users", Count: 5, Seed: 1,
		Locale: "th-TH",
	}); err == nil || !strings.Contains(err.Error(), "th-TH") {
		t.Fatalf("fake locale without plugin: %v", err)
	}

	// Install the three sample types.
	installSample(t, a, "xml-exporter")
	installSample(t, a, "thai-faker")
	theme := installSample(t, a, "midnight-teal-theme")
	if theme.Tokens["bg"] == "" || !theme.Dark {
		t.Fatalf("theme info = %+v", theme)
	}
	list, err = a.ListPlugins()
	if err != nil || len(list.Plugins) != 3 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	// Plugins live next to app.db.
	if filepath.Base(list.Dir) != "plugins" {
		t.Fatalf("plugins dir = %q", list.Dir)
	}

	// Exporter plugin appears as a format and produces escaped XML.
	res, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "plugin:xml-exporter", Scope: "filtered",
		Table: "users", Page: model.PageRequest{Table: "users"},
		FilePath: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rows != 4 {
		t.Fatalf("export rows = %d", res.Rows)
	}
	data, err := os.ReadFile(out) // #nosec G304 -- test temp file
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<rows table="users">`) ||
		!strings.Contains(string(data), `<field name="name">Arkar</field>`) {
		t.Fatalf("xml export:\n%s", data)
	}

	// Faker locale plugs into preview.
	preview, err := a.PreviewFakeRows(model.FakeRequest{
		SessionID: sessionID, Table: "users", Count: 5, Seed: 1,
		Locale: "th-TH",
	})
	if err != nil {
		t.Fatal(err)
	}
	nameIdx := -1
	for i, c := range preview.Columns {
		if c == "name" {
			nameIdx = i
		}
	}
	thaiNames := []string{"Somchai", "Somsri", "Anan", "Niran", "Kanya",
		"Preecha", "Malee", "Wichai", "Suda", "Chai", "Nattaya", "Krit",
		"Araya", "Thanom", "Pim", "Suriya", "Ladda", "Ekkarat",
		"Siriporn", "Worachet"}
	found := false
	for _, n := range thaiNames {
		if strings.HasPrefix(preview.Rows[0][nameIdx], n+" ") {
			found = true
		}
	}
	if !found {
		t.Fatalf("thai preview name = %q", preview.Rows[0][nameIdx])
	}

	// Theme choice persists through settings normalization.
	settings := model.DefaultSettings()
	settings.Theme = "plugin:midnight-teal-theme"
	if err := a.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := a.GetSettings()
	if err != nil || loaded.Theme != "plugin:midnight-teal-theme" {
		t.Fatalf("theme settings = %+v err=%v", loaded, err)
	}

	// Disabling removes the plugin from export + fake data.
	if err := a.SetPluginEnabled("xml-exporter", false); err != nil {
		t.Fatal(err)
	}
	if err := a.SetPluginEnabled("thai-faker", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "plugin:xml-exporter", Scope: "filtered",
		Table: "users", Page: model.PageRequest{Table: "users"},
		FilePath: out,
	}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("export with disabled plugin: %v", err)
	}
	if _, err := a.PreviewFakeRows(model.FakeRequest{
		SessionID: sessionID, Table: "users", Count: 5, Seed: 1,
		Locale: "th-TH",
	}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("fake locale with disabled plugin: %v", err)
	}

	// Remove works and the plugin is gone from the list.
	if err := a.RemovePlugin("midnight-teal-theme"); err != nil {
		t.Fatal(err)
	}
	list, _ = a.ListPlugins()
	if len(list.Plugins) != 2 {
		t.Fatalf("list after remove = %+v", list)
	}
}
