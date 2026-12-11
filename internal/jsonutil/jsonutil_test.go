package jsonutil

import (
	"strings"
	"testing"
)

func TestValidateValidObject(t *testing.T) {
	result := Validate(`{"b":1,"a":[true,null,"x"],"n":1.50}`)
	if !result.Valid || result.Error != "" || result.Position != 0 {
		t.Fatalf("result = %+v", result)
	}
	// Key order and number literal preserved.
	wantFormatted := "{\n  \"b\": 1,\n  \"a\": [\n    true,\n    null,\n    \"x\"\n  ],\n  \"n\": 1.50\n}"
	if result.Formatted != wantFormatted {
		t.Fatalf("formatted =\n%s\nwant:\n%s", result.Formatted, wantFormatted)
	}
	if result.Minified != `{"b":1,"a":[true,null,"x"],"n":1.50}` {
		t.Fatalf("minified = %s", result.Minified)
	}
	if result.Size != len(`{"b":1,"a":[true,null,"x"],"n":1.50}`) {
		t.Fatalf("size = %d", result.Size)
	}
}

func TestValidateScalarsAndWhitespace(t *testing.T) {
	for _, text := range []string{` 42 `, `"hello"`, `true`, `null`, `[1, 2]`} {
		result := Validate(text)
		if !result.Valid {
			t.Errorf("Validate(%q) invalid: %+v", text, result)
		}
	}
	if got := Validate(`[1, 2]`).Minified; got != `[1,2]` {
		t.Fatalf("minified = %s", got)
	}
}

func TestValidateSyntaxErrorPosition(t *testing.T) {
	// The stray second '}' is at byte offset 9 (1-based).
	result := Validate(`{"a": 1}}`)
	if result.Valid || result.Error == "" {
		t.Fatalf("result = %+v", result)
	}
	if result.Position != 9 {
		t.Fatalf("position = %d, want 9 (error %q)", result.Position, result.Error)
	}
	if result.Formatted != "" || result.Minified != "" {
		t.Fatalf("invalid JSON produced forms: %+v", result)
	}

	result = Validate(`{"a": }`)
	if result.Valid || result.Position != 7 {
		t.Fatalf("result = %+v, want position 7", result)
	}
}

func TestValidateTruncatedAndEmpty(t *testing.T) {
	result := Validate(`{"a": [1, 2`)
	if result.Valid || result.Position != len(`{"a": [1, 2`) {
		t.Fatalf("truncated = %+v", result)
	}
	for _, text := range []string{"", "   \n\t "} {
		result = Validate(text)
		if result.Valid || result.Error == "" || result.Position != 0 {
			t.Fatalf("empty %q = %+v", text, result)
		}
	}
}

func TestValidateTrailingData(t *testing.T) {
	result := Validate(`{} {}`)
	if result.Valid || result.Position == 0 {
		t.Fatalf("trailing data = %+v", result)
	}
}

func TestValidateSizeCap(t *testing.T) {
	big := `"` + strings.Repeat("a", MaxSize) + `"`
	result := Validate(big)
	if result.Valid || !strings.Contains(result.Error, "1 MB") {
		t.Fatalf("oversize = %+v", result)
	}
	if result.Size != len(big) || result.Formatted != "" {
		t.Fatalf("oversize size/forms = %+v", result)
	}
	// Exactly at the cap is allowed.
	atCap := `"` + strings.Repeat("a", MaxSize-2) + `"`
	if result := Validate(atCap); !result.Valid {
		t.Fatalf("at-cap JSON rejected: %+v", result)
	}
}
