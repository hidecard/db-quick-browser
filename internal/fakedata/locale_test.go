package fakedata

import (
	"context"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func thaiLocale() *LocaleData {
	return &LocaleData{
		Locale: "th-TH", Name: "Thai (Thailand)",
		GivenNames:     []string{"Somchai", "Malee"},
		FamilyNames:    []string{"Jaidee", "Srisai"},
		Cities:         []string{"Bangkok", "Phuket"},
		Words:          []string{"river", "lotus"},
		PhonePattern:   "08#-###-####",
		AddressPattern: "{number} {word} Road, {city}",
	}
}

func TestValidatePattern(t *testing.T) {
	for _, ok := range []string{"", "08#-###-####", "{given} {family}",
		"{number} {word} Road, {city}", "user-@@@-###", "(a+)+$"} {
		if err := ValidatePattern(ok); err != nil {
			t.Errorf("ValidatePattern(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"{shell}", "{given", "given}", "{}",
		strings.Repeat("#", 201), "bad\x01pattern"} {
		if err := ValidatePattern(bad); err == nil {
			t.Errorf("ValidatePattern(%q) accepted", bad)
		}
	}
}

func TestPreviewWithLocale(t *testing.T) {
	db, svc := openFakeDB(t)
	detail := describe(t, svc, "users")
	req := model.FakeRequest{Table: "users", Count: 10, Seed: 7, Locale: "th-TH"}
	preview, err := PreviewWithLocale(context.Background(), db,
		drivers.SQLite{}, detail, req, thaiLocale())
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, name := range preview.Columns {
		col[name] = i
	}
	for _, row := range preview.Rows {
		name := row[col["name"]]
		if !strings.HasPrefix(name, "Somchai ") && !strings.HasPrefix(name, "Malee ") {
			t.Errorf("locale name = %q", name)
		}
		if city := row[col["city"]]; city != "Bangkok" && city != "Phuket" {
			t.Errorf("locale city = %q", city)
		}
		phone := row[col["phone"]]
		if !strings.HasPrefix(phone, "08") || len(phone) != 12 ||
			strings.Count(phone, "-") != 2 {
			t.Errorf("locale phone = %q", phone)
		}
		if email := row[col["email"]]; !strings.HasSuffix(email, "@example.com") ||
			strings.Contains(email, " ") {
			t.Errorf("locale email = %q", email)
		}
	}
	// Same seed + locale is deterministic; built-in differs.
	again, err := PreviewWithLocale(context.Background(), db,
		drivers.SQLite{}, detail, req, thaiLocale())
	if err != nil {
		t.Fatal(err)
	}
	if preview.Rows[0][col["name"]] != again.Rows[0][col["name"]] ||
		preview.Rows[0][col["phone"]] != again.Rows[0][col["phone"]] {
		t.Fatal("locale preview not deterministic for a seed")
	}
}

func TestLocaleUniquePhoneAndAddress(t *testing.T) {
	db, svc := openFakeDB(t)
	if _, err := db.Exec(`CREATE TABLE contacts (
		id INTEGER PRIMARY KEY, phone TEXT UNIQUE, address TEXT)`); err != nil {
		t.Fatal(err)
	}
	detail := describe(t, svc, "contacts")
	preview, err := PreviewWithLocale(context.Background(), db,
		drivers.SQLite{}, detail,
		model.FakeRequest{Table: "contacts", Count: 10, Seed: 3},
		thaiLocale())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, row := range preview.Rows {
		phone, address := row[1], row[2]
		if seen[phone] {
			t.Fatalf("unique phone repeated: %q", phone)
		}
		seen[phone] = true
		if !strings.Contains(address, " Road, ") ||
			(!strings.HasSuffix(address, "Bangkok") &&
				!strings.HasSuffix(address, "Phuket")) {
			t.Errorf("locale address = %q", address)
		}
	}
}
