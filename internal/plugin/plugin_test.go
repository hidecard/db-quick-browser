package plugin

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

const xmlManifest = `{
  "id": "xml-exporter", "name": "XML Exporter", "version": "1.0.0",
  "type": "exporter", "author": "Tests",
  "exporter": {"format": "xml", "extension": "xml",
    "header": "<rows table=\"{{table}}\">\n",
    "row": "  <row n=\"{{rowNumber}}\">{{#each}}<field name=\"{{name}}\">{{value}}</field>{{/each}}</row>\n",
    "footer": "</rows> total={{rowNumber}}\n"}
}`

const fakerManifest = `{
  "id": "thai-faker", "name": "Thai Faker", "version": "0.2.1",
  "type": "faker", "author": "Tests",
  "faker": {"locale": "th-TH", "localeName": "Thai (Thailand)",
    "givenNames": ["Somchai", "Malee"], "familyNames": ["Jaidee"],
    "cities": ["Bangkok", "Phuket"], "words": ["river"],
    "phonePattern": "08#-###-####",
    "addressPattern": "{number} {word} Road, {city}"}
}`

const themeManifest = `{
  "id": "teal-theme", "name": "Teal", "version": "1.0.0",
  "type": "theme", "author": "Tests",
  "theme": {"dark": true, "tokens": {"bg": "#06202a", "shadow": "rgba(0, 0, 0, 0.5)"}}
}`

func TestParseManifestValid(t *testing.T) {
	for _, raw := range []string{xmlManifest, fakerManifest, themeManifest} {
		m, err := ParseManifest([]byte(raw))
		if err != nil {
			t.Fatalf("ParseManifest: %v", err)
		}
		if m.ID == "" || m.Info(true).ID != m.ID {
			t.Fatalf("bad manifest %+v", m)
		}
	}
}

func TestParseManifestRejects(t *testing.T) {
	cases := map[string]string{
		"not json":       `{`,
		"trailing data":  xmlManifest + ` {}`,
		"unknown field":  strings.Replace(xmlManifest, `"author": "Tests"`, `"author": "Tests", "script": "evil()"`, 1),
		"bad id":         strings.Replace(xmlManifest, `"xml-exporter"`, `"../evil"`, 1),
		"missing author": strings.Replace(xmlManifest, `"author": "Tests",`, ``, 1),
		"missing name":   strings.Replace(xmlManifest, `"name": "XML Exporter",`, ``, 1),
		"bad version":    strings.Replace(xmlManifest, `"1.0.0"`, `"latest"`, 1),
		"unknown type":   strings.Replace(xmlManifest, `"exporter"`, `"script"`, 1),
		"type mismatch":  strings.Replace(xmlManifest, `"type": "exporter"`, `"type": "theme"`, 1),
		"bad format":     strings.Replace(xmlManifest, `"format": "xml"`, `"format": "exe"`, 1),
		"bad extension":  strings.Replace(xmlManifest, `"extension": "xml"`, `"extension": "../xml"`, 1),
		"empty row":      `{"id":"x-exporter","name":"X","version":"1.0.0","type":"exporter","author":"T","exporter":{"format":"xml","extension":"xml","row":"  "}}`,
		"unknown placeholder": strings.Replace(xmlManifest,
			`{{rowNumber}}`, `{{exec}}`, 1),
		"value outside each": strings.Replace(xmlManifest,
			`{{#each}}<field name=\"{{name}}\">{{value}}</field>{{/each}}`, `{{value}}`, 1),
		"unclosed each": strings.Replace(xmlManifest, `{{/each}}`, ``, 1),
		"stray close each": strings.Replace(xmlManifest,
			`"</rows> total={{rowNumber}}\n"`, `"</rows>{{/each}}"`, 1),
		"nested each": strings.Replace(xmlManifest,
			`{{#each}}<field`, `{{#each}}{{#each}}<field`, 1),
		"bad faker locale": strings.Replace(fakerManifest, `"th-TH"`, `"th_TH;rm"`, 1),
		"faker no cities":  strings.Replace(fakerManifest, `"cities": ["Bangkok", "Phuket"],`, `"cities": [],`, 1),
		"faker regex pattern": strings.Replace(fakerManifest,
			`"08#-###-####"`, `"(a+)+$"`, 1), // literal text, but {…} check below covers tokens
		"faker unknown token": strings.Replace(fakerManifest,
			`"08#-###-####"`, `"{shell}"`, 1),
		"theme unknown token": strings.Replace(themeManifest,
			`"bg": "#06202a"`, `"background-image": "url(x)"`, 1),
		"theme url value": strings.Replace(themeManifest,
			`"#06202a"`, `"url(https://evil.example/x)"`, 1),
		"theme expression": strings.Replace(themeManifest,
			`"#06202a"`, `"#fff; } body { display:none"`, 1),
		"theme rgb out of range": strings.Replace(themeManifest,
			`"rgba(0, 0, 0, 0.5)"`, `"rgba(999, 0, 0, 0.5)"`, 1),
		"two specs": strings.Replace(themeManifest, `"theme":`,
			`"exporter": {"format":"xml","extension":"xml","row":"x"}, "theme":`, 1),
	}
	for name, raw := range cases {
		if name == "faker regex pattern" {
			// "(a+)+$" contains no DSL tokens: it is inert literal
			// text (never compiled as regex), so it is accepted and
			// generated verbatim. That is the point of the DSL.
			if _, err := ParseManifest([]byte(raw)); err != nil {
				t.Errorf("%s: literal pattern should be accepted: %v", name, err)
			}
			continue
		}
		if _, err := ParseManifest([]byte(raw)); err == nil {
			t.Errorf("%s: expected rejection, got success", name)
		}
	}
	// Oversize manifest.
	big := `{"id":"big-one","name":"` + strings.Repeat("x", MaxManifestBytes) + `"}`
	if _, err := ParseManifest([]byte(big)); err == nil {
		t.Error("oversize manifest accepted")
	}
}

func TestExporterStreamEscaping(t *testing.T) {
	m, err := ParseManifest([]byte(xmlManifest))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	cols := []model.ColumnInfo{{Name: "id", Type: "INTEGER"}, {Name: "note", Type: "TEXT"}}
	stream, err := NewExporterStream(&buf, m, drivers.SQLite{}, "users", cols)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.WriteRow([]any{int64(1), `<b>&"x"</b>`}); err != nil {
		t.Fatal(err)
	}
	if err := stream.WriteRow([]any{int64(2), nil}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`<rows table="users">`,
		`<field name="note">&lt;b&gt;&amp;&quot;x&quot;&lt;/b&gt;</field>`,
		`<field name="note"></field>`, // NULL is empty text
		`</rows> total=2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<b>") {
		t.Errorf("unescaped markup leaked:\n%s", out)
	}
}

func TestExporterStreamFormats(t *testing.T) {
	cols := []model.ColumnInfo{{Name: "name", Type: "TEXT"}, {Name: "qty", Type: "INTEGER"}}
	row := []any{"a|b\nc'd", int64(3)}
	cases := []struct {
		format, header, rowTpl, footer, sep, want string
	}{
		{"markdown", "| {{#each sep=\" | \"}}{{name}}{{/each}} |\n",
			"| {{#each sep=\" | \"}}{{value}}{{/each}} |\n", "", "",
			"| a\\|b<br>c'd | 3 |"},
		{"json", "[\n", "  { {{#each sep=\", \"}}\"{{name}}\": {{valueJson}}{{/each}} }",
			"\n]\n", ",\n", `"name": "a|b\nc'd", "qty": 3`},
		{"sql", "", "INSERT INTO {{tableSql}} ({{#each sep=\", \"}}{{nameSql}}{{/each}}) VALUES ({{#each sep=\", \"}}{{valueSql}}{{/each}});\n",
			"", "", `INSERT INTO "items" ("name", "qty") VALUES ('a|b`},
		{"html", "<table>\n", "<tr>{{#each}}<td>{{value}}</td>{{/each}}</tr>\n",
			"</table>\n", "", "<td>a|b\nc&apos;d</td>"},
	}
	for _, tc := range cases {
		m := Manifest{
			ID: "fmt-test", Name: "Fmt", Version: "1.0.0",
			Type: TypeExporter, Author: "Tests",
			Exporter: &ExporterSpec{
				Format: tc.format, Extension: "txt",
				Header: tc.header, Row: tc.rowTpl, Footer: tc.footer,
				RowSeparator: tc.sep,
			},
		}
		var buf bytes.Buffer
		stream, err := NewExporterStream(&buf, m, drivers.SQLite{}, "items", cols)
		if err != nil {
			t.Fatalf("%s: %v", tc.format, err)
		}
		if err := stream.WriteRow(row); err != nil {
			t.Fatal(err)
		}
		if err := stream.WriteRow([]any{"x", nil}); err != nil {
			t.Fatal(err)
		}
		if err := stream.Close(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), tc.want) {
			t.Errorf("%s output missing %q:\n%s", tc.format, tc.want, buf.String())
		}
		if tc.format == "sql" && !strings.Contains(buf.String(), "c''d', 3)") {
			t.Errorf("sql literal not escaped:\n%s", buf.String())
		}
		if tc.format == "json" && !strings.Contains(buf.String(), `"qty": null`) {
			t.Errorf("json NULL not null:\n%s", buf.String())
		}
	}
}

func TestExporterUnknownColumnFailsBeforeWrite(t *testing.T) {
	m := Manifest{
		ID: "col-test", Name: "Col", Version: "1.0.0",
		Type: TypeExporter, Author: "Tests",
		Exporter: &ExporterSpec{Format: "xml", Extension: "xml",
			Row: "<r>{{col:missing}}</r>"},
	}
	var buf bytes.Buffer
	_, err := NewExporterStream(&buf, m, drivers.SQLite{}, "t",
		[]model.ColumnInfo{{Name: "id"}})
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected unknown-column error, got %v", err)
	}
	if buf.Len() != 0 {
		t.Fatal("wrote output before validation failed")
	}
}

func writePlugin(t *testing.T, dir, id, manifest string) {
	t.Helper()
	pluginDir := filepath.Join(dir, id)
	if err := os.MkdirAll(pluginDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"),
		[]byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestManagerInstallListEnableDisableRemove(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(filepath.Join(dir, "plugins"))

	// Install from a folder.
	src := filepath.Join(dir, "src-xml")
	if err := os.MkdirAll(src, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "manifest.json"),
		[]byte(xmlManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	// Extra files in the source are never copied.
	if err := os.WriteFile(filepath.Join(src, "evil.sh"),
		[]byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := mgr.Install(src)
	if err != nil {
		t.Fatal(err)
	}
	if info.ID != "xml-exporter" || !info.Enabled {
		t.Fatalf("install info %+v", info)
	}
	if _, err := os.Stat(filepath.Join(mgr.Dir, "xml-exporter", "evil.sh")); !os.IsNotExist(err) {
		t.Fatal("non-manifest file was copied on install")
	}
	// Re-install is refused, not a silent replace.
	if _, err := mgr.Install(src); err == nil {
		t.Fatal("second install over existing id accepted")
	}
	// Invalid source writes nothing.
	bad := filepath.Join(dir, "bad")
	_ = os.MkdirAll(bad, 0o750)
	_ = os.WriteFile(filepath.Join(bad, "manifest.json"), []byte(`{"id":"x"}`), 0o600)
	if _, err := mgr.Install(bad); err == nil {
		t.Fatal("invalid manifest installed")
	}

	// Enable/disable persists across manager instances (state.json).
	if err := mgr.SetEnabled("xml-exporter", false); err != nil {
		t.Fatal(err)
	}
	fresh := NewManager(mgr.Dir)
	if got := fresh.Enabled(TypeExporter); len(got) != 0 {
		t.Fatalf("disabled plugin still enabled: %+v", got)
	}
	if _, err := fresh.GetEnabled("xml-exporter"); err == nil ||
		!strings.Contains(err.Error(), "disabled") {
		t.Fatalf("GetEnabled disabled: %v", err)
	}
	list := fresh.List()
	if len(list.Plugins) != 1 || list.Plugins[0].Enabled {
		t.Fatalf("list after disable: %+v", list)
	}
	if err := fresh.SetEnabled("xml-exporter", true); err != nil {
		t.Fatal(err)
	}
	if got := NewManager(mgr.Dir).Enabled(TypeExporter); len(got) != 1 {
		t.Fatalf("re-enabled plugin missing: %+v", got)
	}

	// Invalid on-disk manifest is listed with its error, not used.
	writePlugin(t, mgr.Dir, "broken-one", `{"id":"broken-one"}`)
	list = mgr.List()
	found := false
	for _, p := range list.Plugins {
		if p.ID == "broken-one" && p.Error != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("broken plugin not listed with error: %+v", list)
	}
	if got := mgr.Enabled(""); len(got) != 1 {
		t.Fatalf("broken plugin leaked into Enabled: %+v", got)
	}

	// Remove, including traversal-shaped ids.
	if err := mgr.Remove("../xml-exporter"); err == nil {
		t.Fatal("traversal remove accepted")
	}
	if err := mgr.Remove("xml-exporter"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(mgr.Dir, "xml-exporter")); !os.IsNotExist(err) {
		t.Fatal("plugin folder still exists after remove")
	}
}

func makeZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerZipInstallAndTraversalRejection(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(filepath.Join(dir, "plugins"))

	good := filepath.Join(dir, "thai.zip")
	makeZip(t, good, map[string]string{
		"thai-faker/manifest.json": fakerManifest,
		"thai-faker/README.md":     "hi",
	})
	info, err := mgr.Install(good)
	if err != nil {
		t.Fatal(err)
	}
	if info.Locale != "th-TH" {
		t.Fatalf("zip install info %+v", info)
	}

	// Zip-slip entries are rejected before anything is written,
	// even when a valid manifest rides along.
	for name, entries := range map[string]map[string]string{
		"dotdot":  {"../evil.txt": "x", "manifest.json": themeManifest},
		"nested":  {"a/../../evil.txt": "x", "manifest.json": themeManifest},
		"abs":     {"/tmp/evil.txt": "x", "manifest.json": themeManifest},
		"windows": {`..\evil.txt`: "x", "manifest.json": themeManifest},
		"drive":   {"C:/evil.txt": "x", "manifest.json": themeManifest},
	} {
		zipPath := filepath.Join(dir, name+".zip")
		makeZip(t, zipPath, entries)
		if _, err := mgr.Install(zipPath); err == nil {
			t.Errorf("%s: traversal zip installed", name)
		}
		if _, err := os.Stat(filepath.Join(mgr.Dir, "teal-theme")); !os.IsNotExist(err) {
			t.Errorf("%s: plugin written despite traversal entry", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "evil.txt")); !os.IsNotExist(err) {
			t.Errorf("%s: evil.txt escaped the plugins dir", name)
		}
	}

	// Zip with no manifest, and a non-zip file.
	empty := filepath.Join(dir, "empty.zip")
	makeZip(t, empty, map[string]string{"readme.txt": "hi"})
	if _, err := mgr.Install(empty); err == nil {
		t.Error("manifest-less zip installed")
	}
	notZip := filepath.Join(dir, "plugin.txt")
	_ = os.WriteFile(notZip, []byte(themeManifest), 0o600)
	if _, err := mgr.Install(notZip); err == nil {
		t.Error("plain file install accepted")
	}
}

func TestSamplePluginsAreValid(t *testing.T) {
	samples, err := filepath.Glob(filepath.Join("..", "..", "examples", "plugins", "*", "manifest.json"))
	if err != nil || len(samples) == 0 {
		t.Fatalf("no sample plugins found: %v %v", samples, err)
	}
	types := map[string]bool{}
	for _, sample := range samples {
		data, err := os.ReadFile(sample) // #nosec G304 -- repo sample path from glob
		if err != nil {
			t.Fatal(err)
		}
		m, err := ParseManifest(data)
		if err != nil {
			t.Errorf("sample %s invalid: %v", sample, err)
			continue
		}
		types[m.Type] = true
		if filepath.Base(filepath.Dir(sample)) != m.ID {
			t.Errorf("sample %s folder does not match id %s", sample, m.ID)
		}
	}
	for _, want := range []string{TypeExporter, TypeFaker, TypeTheme} {
		if !types[want] {
			t.Errorf("no sample plugin of type %s", want)
		}
	}
}
