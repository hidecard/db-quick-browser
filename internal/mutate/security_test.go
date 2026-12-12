package mutate

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Preview/audit masking covers the wider sensitive-column set, and
// the raw value never appears in the preview statements or params.
func TestPreviewMasksSensitiveColumns(t *testing.T) {
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "accounts", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "bigint", NotNull: true, PK: true, PKPosition: 1},
			{Name: "api_token", Type: "varchar(255)"},
			{Name: "session_id", Type: "varchar(255)"},
			{Name: "card_number", Type: "varchar(32)"},
			{Name: "author", Type: "varchar(100)"},
		},
	}
	key := []model.KeyValue{{Column: "id", Value: model.CellValue{Value: "1"}}}
	cs := model.ChangeSet{
		Table: "accounts",
		Updates: []model.CellChange{
			{Column: "api_token", Key: key, Value: model.CellValue{Value: "tok-live-999"}},
			{Column: "session_id", Key: key, Value: model.CellValue{Value: "sess-999"}},
			{Column: "card_number", Key: key, Value: model.CellValue{Value: "4111111111111111"}},
			{Column: "author", Key: key, Value: model.CellValue{Value: "Arkar"}},
		},
	}
	preview, err := Preview(drivers.SQLite{}, detail, cs)
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, stmt := range preview.Statements {
		joined += stmt.SQL + strings.Join(stmt.Params, " ")
	}
	for _, secret := range []string{"tok-live-999", "sess-999", "4111111111111111"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("preview leaked %q: %s", secret, joined)
		}
	}
	if !strings.Contains(joined, "Arkar") {
		t.Fatalf("non-sensitive value should stay visible: %s", joined)
	}
}
