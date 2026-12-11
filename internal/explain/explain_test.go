package explain

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := drivers.SQLite{}.Open(model.Profile{
		Driver: "sqlite", Path: filepath.Join(t.TempDir(), "explain.db"),
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, name TEXT)`,
		`CREATE INDEX idx_users_email ON users(email)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id), total REAL)`,
		`INSERT INTO users (email, name) VALUES ('a@example.com', 'Aye'), ('b@example.com', 'Bo')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	return db
}

func findNode(node *model.ExplainNode, match func(*model.ExplainNode) bool) *model.ExplainNode {
	if node == nil {
		return nil
	}
	if match(node) {
		return node
	}
	for _, child := range node.Children {
		if found := findNode(child, match); found != nil {
			return found
		}
	}
	return nil
}

func TestExplainSQLiteTreeAndWarnings(t *testing.T) {
	db := openSQLite(t)
	result, err := Explain(context.Background(), db, drivers.SQLite{},
		"SELECT * FROM users WHERE name = 'Aye'", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dialect != "sqlite" || result.Analyze {
		t.Fatalf("result = %+v", result)
	}
	scan := findNode(result.Root, func(n *model.ExplainNode) bool {
		return n.Table == "users"
	})
	if scan == nil || scan.NodeType != "SCAN" || !scan.Warning {
		t.Fatalf("scan node = %+v (root %+v)", scan, result.Root)
	}
	if len(result.Warnings) == 0 ||
		!strings.Contains(result.Warnings[0], "Full table scan on users") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	if !strings.Contains(result.Raw, "SCAN users") {
		t.Fatalf("raw = %q", result.Raw)
	}
	if result.Root.ID != "0" || result.Root.Children == nil {
		t.Fatalf("root id/children = %+v", result.Root)
	}

	// Indexed lookup: SEARCH, no warning.
	result, err = Explain(context.Background(), db, drivers.SQLite{},
		"SELECT * FROM users WHERE email = 'a@example.com'", false, true)
	if err != nil {
		t.Fatal(err)
	}
	search := findNode(result.Root, func(n *model.ExplainNode) bool {
		return n.NodeType == "SEARCH"
	})
	if search == nil || search.Table != "users" || search.Warning {
		t.Fatalf("search node = %+v", search)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("indexed warnings = %v", result.Warnings)
	}

	// Join produces a multi-node tree.
	result, err = Explain(context.Background(), db, drivers.SQLite{},
		"SELECT * FROM users JOIN orders ON orders.user_id = users.id ORDER BY users.id",
		false, false)
	if err != nil {
		t.Fatal(err)
	}
	if findNode(result.Root, func(n *model.ExplainNode) bool {
		return n.Table == "orders"
	}) == nil {
		t.Fatalf("join tree missing orders: %+v", result.Root)
	}
}

func TestExplainSQLiteAnalyzeDegradesWithWarning(t *testing.T) {
	db := openSQLite(t)
	result, err := Explain(context.Background(), db, drivers.SQLite{},
		"SELECT * FROM users", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Analyze {
		t.Fatal("sqlite analyze reported as executed")
	}
	joined := strings.Join(result.Warnings, "\n")
	if !strings.Contains(joined, "no EXPLAIN ANALYZE") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
}

func TestExplainAnalyzeRejectsMutations(t *testing.T) {
	db := openSQLite(t)
	for _, stmt := range []string{
		"UPDATE users SET name = 'X'",
		"DELETE FROM users",
		"INSERT INTO users (name) VALUES ('X')",
		"DROP TABLE users",
		"WITH x AS (SELECT 1) DELETE FROM users",
		"SELECT * INTO backup FROM users",
	} {
		for _, readOnly := range []bool{false, true} {
			_, err := Explain(context.Background(), db, drivers.SQLite{},
				stmt, true, readOnly)
			if err == nil || !strings.Contains(err.Error(), "EXPLAIN ANALYZE only runs SELECT") {
				t.Errorf("analyze %q readOnly=%v err = %v", stmt, readOnly, err)
			}
		}
	}
	// Nothing was executed.
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("users count = %d err=%v", count, err)
	}
}

func TestExplainPlainMutationAllowedWithWarning(t *testing.T) {
	db := openSQLite(t)
	result, err := Explain(context.Background(), db, drivers.SQLite{},
		"DELETE FROM users WHERE id = 1", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Warnings, "\n"),
		"does not execute") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("plain explain executed the delete: count=%d err=%v", count, err)
	}
}

func TestExplainRejectsMultiStatementAndPrefix(t *testing.T) {
	db := openSQLite(t)
	for _, stmt := range []string{
		"SELECT 1; SELECT 2",
		"",
		"EXPLAIN SELECT * FROM users",
		"-- comment\nEXPLAIN QUERY PLAN SELECT * FROM users",
	} {
		if _, err := Explain(context.Background(), db, drivers.SQLite{},
			stmt, false, false); err == nil {
			t.Errorf("Explain(%q) accepted", stmt)
		}
	}
}

const pgFixture = `[{
  "Plan": {
    "Node Type": "Nested Loop",
    "Join Type": "Inner",
    "Total Cost": 25.50,
    "Plan Rows": 10,
    "Actual Total Time": 0.123,
    "Actual Rows": 10,
    "Plans": [
      {
        "Node Type": "Seq Scan",
        "Relation Name": "users",
        "Alias": "u",
        "Total Cost": 15.00,
        "Plan Rows": 100,
        "Actual Total Time": 0.050,
        "Filter": "(name = 'Aye'::text)"
      },
      {
        "Node Type": "Index Scan",
        "Relation Name": "orders",
        "Index Name": "idx_orders_user",
        "Total Cost": 8.30,
        "Plan Rows": 1,
        "Actual Total Time": 0.005,
        "Index Cond": "(user_id = u.id)"
      }
    ]
  },
  "Planning Time": 0.1,
  "Execution Time": 0.2
}]`

func TestParsePostgresPlanFixture(t *testing.T) {
	root, err := parsePostgresPlan([]byte(pgFixture))
	if err != nil {
		t.Fatal(err)
	}
	if root.NodeType != "Nested Loop" || root.Cost != 25.50 ||
		root.Rows != 10 || root.ActualMs != 0.123 {
		t.Fatalf("root = %+v", root)
	}
	if len(root.Children) != 2 {
		t.Fatalf("children = %d", len(root.Children))
	}
	seq := root.Children[0]
	if seq.NodeType != "Seq Scan" || seq.Table != "users" || !seq.Warning ||
		seq.Label != "Seq Scan on users u" ||
		!strings.Contains(seq.Detail, "filter:") {
		t.Fatalf("seq scan = %+v", seq)
	}
	idx := root.Children[1]
	if idx.Warning || idx.Table != "orders" ||
		!strings.Contains(idx.Detail, "index: idx_orders_user") {
		t.Fatalf("index scan = %+v", idx)
	}
	if _, err := parsePostgresPlan([]byte(`not json`)); err == nil {
		t.Fatal("bad PG plan accepted")
	}
	if _, err := parsePostgresPlan([]byte(`[]`)); err == nil {
		t.Fatal("empty PG plan accepted")
	}
}

const mysqlFixture = `{
  "query_block": {
    "select_id": 1,
    "cost_info": {"query_cost": "12.34"},
    "ordering_operation": {
      "using_filesort": true,
      "nested_loop": [
        {"table": {
          "table_name": "users",
          "access_type": "ALL",
          "rows_examined_per_scan": 100,
          "filtered": "10.00",
          "cost_info": {"read_cost": "10.00", "eval_cost": "1.00", "prefix_cost": "11.00"},
          "attached_condition": "(users.name = 'Aye')"
        }},
        {"table": {
          "table_name": "orders",
          "access_type": "ref",
          "key": "idx_orders_user",
          "rows_examined_per_scan": 2,
          "cost_info": {"prefix_cost": "12.34"}
        }}
      ]
    }
  }
}`

func TestParseMySQLJSONPlanFixture(t *testing.T) {
	root, err := parseMySQLJSONPlan([]byte(mysqlFixture))
	if err != nil {
		t.Fatal(err)
	}
	if root.NodeType != "Query Block" || root.Cost != 12.34 {
		t.Fatalf("root = %+v", root)
	}
	ordering := findNode(root, func(n *model.ExplainNode) bool {
		return n.NodeType == "Ordering"
	})
	if ordering == nil || !strings.Contains(ordering.Detail, "filesort") {
		t.Fatalf("ordering = %+v", ordering)
	}
	users := findNode(root, func(n *model.ExplainNode) bool {
		return n.Table == "users"
	})
	if users == nil || users.NodeType != "Table Scan" || !users.Warning ||
		users.Rows != 100 || users.Cost != 11.00 {
		t.Fatalf("users node = %+v", users)
	}
	orders := findNode(root, func(n *model.ExplainNode) bool {
		return n.Table == "orders"
	})
	if orders == nil || orders.NodeType != "Index Lookup" || orders.Warning ||
		!strings.Contains(orders.Detail, "idx_orders_user") {
		t.Fatalf("orders node = %+v", orders)
	}
	if _, err := parseMySQLJSONPlan([]byte(`{"nope":1}`)); err == nil {
		t.Fatal("plan without query_block accepted")
	}
}

func TestParseMySQLAnalyzeTreeFixture(t *testing.T) {
	text := "-> Nested loop inner join  (cost=12.34 rows=10) (actual time=0.100..0.200 rows=10 loops=1)\n" +
		"    -> Table scan on users  (cost=10.00 rows=100) (actual time=0.050..0.080 rows=100 loops=1)\n" +
		"    -> Index lookup on orders using idx_orders_user (user_id=users.id)  (cost=0.50 rows=1) (actual time=0.010..0.010 rows=1 loops=100)"
	root := parseMySQLAnalyzeTree(text)
	if root.NodeType != "Join" || root.Cost != 12.34 || root.ActualMs != 0.200 {
		t.Fatalf("root = %+v", root)
	}
	if len(root.Children) != 2 {
		t.Fatalf("children = %d (%+v)", len(root.Children), root)
	}
	scan := root.Children[0]
	if scan.Table != "users" || !scan.Warning || scan.Rows != 100 ||
		scan.ActualMs != 0.080 {
		t.Fatalf("scan = %+v", scan)
	}
	lookup := root.Children[1]
	if lookup.Table != "orders" || lookup.Warning ||
		lookup.NodeType != "Index Lookup" {
		t.Fatalf("lookup = %+v", lookup)
	}
}
