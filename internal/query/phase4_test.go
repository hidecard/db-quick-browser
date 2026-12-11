package query

import (
	"context"
	"strings"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	cases := []struct {
		name    string
		dialect string
		sql     string
		want    []string
	}{
		{"basic", "sqlite", "SELECT 1; SELECT 2;",
			[]string{"SELECT 1", "SELECT 2"}},
		{"no trailing semi", "sqlite", "SELECT 1",
			[]string{"SELECT 1"}},
		{"empty and comments only", "sqlite", " ; -- hello\n /* x; */ ; ",
			nil},
		{"semicolon in string", "sqlite",
			"SELECT 'a;b'; SELECT 'it''s;ok'",
			[]string{"SELECT 'a;b'", "SELECT 'it''s;ok'"}},
		{"semicolon in quoted idents", "sqlite",
			`SELECT "a;b", [c;d], ` + "`e;f`" + ` FROM t; SELECT 2`,
			[]string{`SELECT "a;b", [c;d], ` + "`e;f`" + ` FROM t`, "SELECT 2"}},
		{"line and block comments", "sqlite",
			"SELECT 1 -- trailing; comment\n; /* ; */ SELECT 2",
			[]string{"SELECT 1 -- trailing; comment", "/* ; */ SELECT 2"}},
		{"pg dollar quoting", "postgres",
			"CREATE FUNCTION f() RETURNS void AS $body$ BEGIN RAISE NOTICE 'a;b'; END $body$ LANGUAGE plpgsql; SELECT $tag$x;y$tag$",
			[]string{
				"CREATE FUNCTION f() RETURNS void AS $body$ BEGIN RAISE NOTICE 'a;b'; END $body$ LANGUAGE plpgsql",
				"SELECT $tag$x;y$tag$",
			}},
		{"pg empty dollar tag and placeholder", "postgres",
			"SELECT $$a;b$$, $1; SELECT 2",
			[]string{"SELECT $$a;b$$, $1", "SELECT 2"}},
		{"pg nested block comment", "postgres",
			"SELECT /* outer /* inner ; */ still ; comment */ 1; SELECT 2",
			[]string{"SELECT /* outer /* inner ; */ still ; comment */ 1", "SELECT 2"}},
		{"pg E string backslash", "postgres",
			`SELECT E'a\';b'; SELECT 2`,
			[]string{`SELECT E'a\';b'`, "SELECT 2"}},
		{"mysql backslash escapes", "mysql",
			`SELECT 'a\';b', "c\";d"; SELECT 2`,
			[]string{`SELECT 'a\';b', "c\";d"`, "SELECT 2"}},
		{"mysql hash comment and minus", "mysql",
			"SELECT 1--1; # comment;\nSELECT 2",
			[]string{"SELECT 1--1", "# comment;\nSELECT 2"}},
		{"mysql doubled backslash then quote", "mysql",
			`SELECT 'a\\'; SELECT 2`,
			[]string{`SELECT 'a\\'`, "SELECT 2"}},
		{"sqlite backslash is not escape", "sqlite",
			`SELECT 'a\'; SELECT 2`,
			[]string{`SELECT 'a\'`, "SELECT 2"}},
		{"unterminated string runs to end", "sqlite",
			"SELECT 'abc; SELECT 2",
			[]string{"SELECT 'abc; SELECT 2"}},
		{"generic dollar quoting", "",
			"SELECT $$a;b$$; SELECT 2",
			[]string{"SELECT $$a;b$$", "SELECT 2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans := SplitStatements(tc.dialect, tc.sql)
			if len(spans) != len(tc.want) {
				t.Fatalf("got %d spans %+v, want %d %q", len(spans), spans, len(tc.want), tc.want)
			}
			runes := []rune(tc.sql)
			for i, span := range spans {
				if span.SQL != tc.want[i] {
					t.Errorf("span %d SQL = %q, want %q", i, span.SQL, tc.want[i])
				}
				// Offsets must slice the original text back to SQL.
				if got := string(runes[span.Start:span.End]); got != span.SQL {
					t.Errorf("span %d offsets [%d:%d] = %q, want %q",
						i, span.Start, span.End, got, span.SQL)
				}
			}
		})
	}
}

func TestSplitStatementsRuneOffsets(t *testing.T) {
	// Myanmar text before the semicolon: offsets are runes, not bytes.
	sqlText := "SELECT 'မင်္ဂလာပါ'; SELECT 2"
	spans := SplitStatements("sqlite", sqlText)
	if len(spans) != 2 {
		t.Fatalf("spans = %+v", spans)
	}
	if spans[1].Start != len([]rune("SELECT 'မင်္ဂလာပါ'; ")) {
		t.Fatalf("second span start = %d", spans[1].Start)
	}
	if !strings.HasPrefix(spans[0].SQL, "SELECT '") {
		t.Fatalf("first span = %q", spans[0].SQL)
	}
}

func TestColumnStatsSQLite(t *testing.T) {
	db, d, detail := fixture(t)
	defer db.Close()
	ctx := context.Background()

	stats, err := ColumnStats(ctx, db, d, detail, "name")
	if err != nil {
		t.Fatal(err)
	}
	// names: Arkar, Thiri, '', Zaw, May
	if stats.TotalRows != 5 || stats.NullCount != 0 || stats.DistinctCount != 5 {
		t.Fatalf("name stats = %+v", stats)
	}
	if stats.Min != "" || stats.Max != "Zaw" || stats.MaxLength != 5 {
		t.Fatalf("name min/max/len = %q %q %d", stats.Min, stats.Max, stats.MaxLength)
	}
	if stats.NullPercent != 0 || stats.FullScanHint || stats.Cached {
		t.Fatalf("name flags = %+v", stats)
	}

	stats, err = ColumnStats(ctx, db, d, detail, "phone")
	if err != nil {
		t.Fatal(err)
	}
	// phones: 09-777, NULL, '', 09-250, 09-420 -> 1 null (20%), 4 distinct.
	if stats.NullCount != 1 || stats.DistinctCount != 4 || stats.NullPercent != 20 {
		t.Fatalf("phone stats = %+v", stats)
	}

	// Numeric min/max are numeric, not lexicographic.
	stats, err = ColumnStats(ctx, db, d, detail, "balance")
	if err != nil {
		t.Fatal(err)
	}
	if stats.Min != "0" && stats.Min != "0.0" {
		t.Fatalf("balance min = %q", stats.Min)
	}
	if !strings.HasPrefix(stats.Max, "1500.5") {
		t.Fatalf("balance max = %q", stats.Max)
	}

	if _, err := ColumnStats(ctx, db, d, detail, "nope; DROP TABLE users"); err == nil {
		t.Fatal("unknown column accepted")
	}
}
