package datastudio

import "testing"

func TestApplyTransformChains(t *testing.T) {
	cases := []struct {
		chain, in, want  string
		inNull, wantNull bool
	}{
		{"trim|upper", "  yangon ", "YANGON", false, false},
		{"collapse-space|title", "aung   khant  zaw", "Aung Khant Zaw", false, false},
		{"trim|null-if-empty", "   ", "", false, true},
		{"null-if:N/A", "N/A", "", false, true},
		{"null-if:N/A", "n/a", "n/a", false, false},
		{"default:unknown", "", "unknown", true, false},
		{"default:unknown", "x", "x", false, false},
		{"replace:MM=>Myanmar", "MM Yangon MM", "Myanmar Yangon Myanmar", false, false},
		{"trim|prefix:+95-", " 9123 ", "+95-9123", false, false},
		{"suffix:@example.com", "aung", "aung@example.com", false, false},
		{"date:date", "17/12/2026", "2026-12-17", false, false},
		{"date:datetime", "2026-12-17", "2026-12-17 00:00:00", false, false},
		{"date:2006/01/02", "17 Dec 2026", "2026/12/17", false, false},
		{"round:2", "1234.567", "1234.57", false, false},
		{"abs", "-42.5", "42.5", false, false},
		{"upper", "", "", true, true}, // NULL passes through
		{"", " untouched ", " untouched ", false, false},
	}
	for _, c := range cases {
		got, gotNull, err := ApplyTransform(c.chain, c.in, c.inNull)
		if err != nil {
			t.Errorf("%q on %q: %v", c.chain, c.in, err)
			continue
		}
		if got != c.want || gotNull != c.wantNull {
			t.Errorf("%q on %q (null=%v) = %q null=%v, want %q null=%v",
				c.chain, c.in, c.inNull, got, gotNull, c.want, c.wantNull)
		}
	}
}

func TestApplyTransformErrors(t *testing.T) {
	for _, chain := range []string{
		"bogus", "trim:x", "replace:noarrow", "round:two", "date", "trim||upper",
	} {
		if err := ValidateTransform(chain); err == nil {
			t.Errorf("ValidateTransform(%q) = nil, want error", chain)
		}
	}
	if _, _, err := ApplyTransform("date:date", "not a date", false); err == nil {
		t.Error("date transform on garbage should error")
	}
	if _, _, err := ApplyTransform("round:1", "abc", false); err == nil {
		t.Error("round transform on text should error")
	}
}

func TestDedupeRows(t *testing.T) {
	rows := [][]string{
		{"1", "a"}, {"2", "b"}, {"1", "a"}, {"1", "c"}, {"2", "b"},
	}
	kept, removed := DedupeRows(rows, nil)
	if removed != 2 || len(kept) != 3 {
		t.Fatalf("whole-row dedupe: kept %d removed %d, want 3/2", len(kept), removed)
	}
	kept, removed = DedupeRows(rows, []int{0})
	if removed != 3 || len(kept) != 2 || kept[1][1] != "b" {
		t.Fatalf("key dedupe: kept %v removed %d, want first-wins 2 rows/3", kept, removed)
	}
	// NULL vs "" vs "NULL" stay distinct in keys.
	if DedupeKey([]any{nil}) == DedupeKey([]any{""}) ||
		DedupeKey([]any{""}) == DedupeKey([]any{"NULL"}) ||
		DedupeKey([]any{"a;b"}) == DedupeKey([]any{"a", "b"}) {
		t.Error("DedupeKey must distinguish NULL, empty, literal NULL and field boundaries")
	}
}
