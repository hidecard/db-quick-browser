package workspace

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestDetectParametersSkipsStringsCommentsCasts(t *testing.T) {
	sqlText := `SELECT * FROM orders WHERE city = :city AND total > :min_total
		AND note = ':not_a_param' AND created::date = :day -- :commented
		/* :blocked */ AND at > '12:30' AND id = :city`
	params := DetectParameters(sqlText, []model.QueryParameter{
		{Name: "min_total", Type: "number", DefaultValue: "100"},
	})
	if len(params) != 3 {
		t.Fatalf("params = %+v", params)
	}
	if params[0].Name != "city" || params[1].Name != "min_total" || params[2].Name != "day" {
		t.Fatalf("order = %+v", params)
	}
	if params[1].Type != "number" || params[1].DefaultValue != "100" {
		t.Fatalf("declared metadata lost: %+v", params[1])
	}
}

func TestRenderEscapesAndValidates(t *testing.T) {
	req := model.RenderPresetRequest{
		SQL: "SELECT * FROM users WHERE name = :name AND age > :age AND active = :active",
		Parameters: []model.QueryParameter{
			{Name: "name", Type: "text"},
			{Name: "age", Type: "number"},
			{Name: "active", Type: "bool", DefaultValue: "true"},
		},
		Values: map[string]string{"name": "O'Brien; DROP TABLE users; --", "age": "21"},
	}
	out, err := Render(req)
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT * FROM users WHERE name = 'O''Brien; DROP TABLE users; --' AND age > 21 AND active = TRUE"
	if out.SQL != want {
		t.Fatalf("rendered = %s\nwant     = %s", out.SQL, want)
	}
	// Missing value, bad number, bad bool all error — never splice raw.
	for _, bad := range []model.RenderPresetRequest{
		{SQL: "SELECT :x", Values: map[string]string{}},
		{SQL: "SELECT :x", Parameters: []model.QueryParameter{{Name: "x", Type: "number"}},
			Values: map[string]string{"x": "1 OR 1=1"}},
		{SQL: "SELECT :x", Parameters: []model.QueryParameter{{Name: "x", Type: "bool"}},
			Values: map[string]string{"x": "maybe"}},
		{SQL: "SELECT :x", Parameters: []model.QueryParameter{{Name: "x", Type: "number"}},
			Values: map[string]string{"x": "NaN"}},
	} {
		if _, err := Render(bad); err == nil {
			t.Fatalf("bad render accepted: %+v", bad)
		}
	}
}

func TestNormalizeTags(t *testing.T) {
	got := NormalizeTags([]string{" Sales ", "#daily", "sales", "", "Ops"})
	if strings.Join(got, ",") != "daily,ops,sales" {
		t.Fatalf("tags = %v", got)
	}
}

func plan(root *model.ExplainNode) model.ExplainResult {
	return model.ExplainResult{Dialect: "postgres", Root: root, Warnings: []string{}}
}

func TestComparePlans(t *testing.T) {
	a := plan(&model.ExplainNode{Label: "Seq Scan on orders", Cost: 100, Rows: 5000, Warning: true})
	b := plan(&model.ExplainNode{Label: "Index Scan on orders", Cost: 8, Rows: 50,
		Children: []*model.ExplainNode{{Label: "Index Cond", Cost: 1, Rows: 50}}})
	cmp := ComparePlans(a, b)
	if cmp.LinesA[0].Status != "only-a" || cmp.LinesB[0].Status != "only-b" {
		t.Fatalf("statuses A=%+v B=%+v", cmp.LinesA, cmp.LinesB)
	}
	if cmp.TotalCostA != 100 || cmp.TotalCostB != 8 {
		t.Fatalf("costs = %v/%v", cmp.TotalCostA, cmp.TotalCostB)
	}
	if !strings.Contains(cmp.Summary, "-92.0%") {
		t.Fatalf("summary = %q", cmp.Summary)
	}
	// Same node, different cost -> changed; identical -> same.
	c := plan(&model.ExplainNode{Label: "Seq Scan on orders", Cost: 120, Rows: 5000})
	if got := ComparePlans(a, c).LinesA[0].Status; got != "changed" {
		t.Fatalf("changed status = %q", got)
	}
	if got := ComparePlans(a, a).Summary; !strings.Contains(got, "identical") {
		t.Fatalf("identical summary = %q", got)
	}
}

func TestTimeline(t *testing.T) {
	entries := []model.HistoryEntry{
		{ID: 3, DurationMs: 300, Success: true, CreatedAt: "2026-12-13T03:00:00Z"},
		{ID: 1, DurationMs: 100, Success: true, CreatedAt: "2026-12-13T01:00:00Z"},
		{ID: 2, DurationMs: 200, Success: false, CreatedAt: "2026-12-13T02:00:00Z"},
	}
	tl := Timeline(entries)
	if tl.Entries[0].ID != 1 || tl.Entries[2].ID != 3 {
		t.Fatalf("order = %+v", tl.Entries)
	}
	if tl.TotalRuns != 3 || tl.Errors != 1 || tl.AvgMs != 200 || tl.MaxMs != 300 || tl.P95Ms != 300 {
		t.Fatalf("timeline = %+v", tl)
	}
	if empty := Timeline(nil); empty.TotalRuns != 0 || empty.Entries == nil {
		t.Fatalf("empty = %+v", empty)
	}
}
