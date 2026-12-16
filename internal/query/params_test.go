package query

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func TestDetectStatementParameters(t *testing.T) {
	sql := "SELECT * FROM users WHERE city = :city AND age > ? AND note = ':not_param' -- :also_not\n" +
		"AND id IN (:id, :id) AND created::date = :day AND x = ?"
	params := DetectStatementParameters(sql)
	var names []string
	for _, p := range params {
		names = append(names, p.Name)
	}
	want := []string{"city", "?1", "id", "day", "?2"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("params = %v, want %v", names, want)
	}
}

func TestBindParametersNamedPositionalAndTypes(t *testing.T) {
	d, err := drivers.For(model.Profile{Driver: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	bound, args, err := BindParameters(d,
		"SELECT * FROM t WHERE a = :name AND b > ? AND c = :name AND d = :n AND e = :flag AND f = :missing_ok",
		[]model.ParamValue{
			{Name: "name", Type: "text", Value: "x'; DROP TABLE t; --"},
			{Position: 1, Type: "number", Value: "42"},
			{Name: "n", Type: "number", Value: "3.5"},
			{Name: "flag", Type: "bool", Value: "yes"},
			{Name: "missing_ok", Type: "text", IsNull: true},
		})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bound, "DROP TABLE") || strings.Contains(bound, ":name") {
		t.Fatalf("value interpolated into SQL: %s", bound)
	}
	wantSQL := "SELECT * FROM t WHERE a = $1 AND b > $2 AND c = $3 AND d = $4 AND e = $5 AND f = $6"
	if bound != wantSQL {
		t.Fatalf("bound = %s, want %s", bound, wantSQL)
	}
	if len(args) != 6 || args[0] != "x'; DROP TABLE t; --" || args[1] != int64(42) ||
		args[2] != "x'; DROP TABLE t; --" || args[3] != 3.5 || args[4] != true || args[5] != nil {
		t.Fatalf("args = %#v", args)
	}
}

func TestBindParametersMissingAndInvalid(t *testing.T) {
	d, _ := drivers.For(model.Profile{Driver: "sqlite"})
	if _, _, err := BindParameters(d, "SELECT :x", nil); err == nil {
		t.Fatal("missing parameter value must error")
	}
	if _, _, err := BindParameters(d, "SELECT :x",
		[]model.ParamValue{{Name: "x", Type: "number", Value: "abc"}}); err == nil {
		t.Fatal("non-numeric number parameter must error")
	}
	// No placeholders: SQL passes through untouched.
	bound, args, err := BindParameters(d, "SELECT 'a?b', ':x'", nil)
	if err != nil || bound != "SELECT 'a?b', ':x'" || args != nil {
		t.Fatalf("passthrough = %q %#v %v", bound, args, err)
	}
}
