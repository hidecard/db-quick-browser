// Package explain runs EXPLAIN for one statement and normalises the
// three dialects' plan formats into one tree (model.ExplainNode):
//
//   - SQLite: EXPLAIN QUERY PLAN id/parent/detail rows -> tree.
//     SQLite has no EXPLAIN ANALYZE, so analyze=true degrades to the
//     plain plan with a warning (the statement is not executed).
//   - MySQL/MariaDB: EXPLAIN FORMAT=JSON query_block tree, falling
//     back to tabular EXPLAIN when the JSON form fails or does not
//     parse. analyze=true tries EXPLAIN ANALYZE (MySQL 8.0.18+ tree
//     text, which executes the statement) and falls back to the
//     estimated JSON plan with a warning on servers without it
//     (MariaDB, older MySQL).
//   - PostgreSQL: EXPLAIN (FORMAT JSON [, ANALYZE]) Plan tree.
//
// Safety: exactly one statement; analyze=true only ever runs a single
// SELECT (mutations are rejected before anything reaches the
// database, on read-only and writable sessions alike). A plain
// EXPLAIN does not execute the statement on PostgreSQL/MySQL, so
// explaining a mutation without ANALYZE is allowed but warned about;
// a plain EXPLAIN of a SELECT is allowed on read-only sessions.
package explain

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
)

// Explain explains sqlText on db. readOnly is the session's read-only
// flag (analyze of a non-SELECT is rejected regardless; the flag is
// kept explicit so the rule is visible at the call site). The caller
// supplies the timeout through ctx.
func Explain(ctx context.Context, db *sql.DB, d drivers.Dialect,
	sqlText string, analyze, readOnly bool) (model.ExplainResult, error) {
	spans := query.SplitStatements(d.Name(), sqlText)
	if len(spans) != 1 {
		return model.ExplainResult{}, model.NewError("invalid_explain",
			"Explain needs exactly one statement", "", false)
	}
	stmt := spans[0].SQL
	if firstKeyword(stmt) == "EXPLAIN" {
		return model.ExplainResult{}, model.NewError("invalid_explain",
			"Remove the EXPLAIN prefix — the statement is explained for you",
			"", false)
	}
	kind := d.Classify(stmt)
	warnings := []string{}
	if analyze && kind != drivers.KindSelect {
		// EXPLAIN ANALYZE executes the statement: never for a
		// mutation (or anything that is not a plain SELECT), and
		// doubly never on a read-only session.
		return model.ExplainResult{}, model.NewError("explain_analyze_rejected",
			"EXPLAIN ANALYZE only runs SELECT statements — it would execute this "+
				string(kind)+" statement",
			"Run a plain EXPLAIN (without ANALYZE) to see its plan without executing it",
			false)
	}
	_ = readOnly // plain EXPLAIN never executes; see package doc.
	if !analyze && kind.IsMutation() {
		warnings = append(warnings,
			"Plain EXPLAIN does not execute the statement — this plan is an estimate only")
	}

	start := time.Now()
	result := model.ExplainResult{
		Dialect:  d.Name(),
		SQL:      stmt,
		Warnings: warnings,
	}
	var err error
	switch d.Name() {
	case "sqlite":
		err = explainSQLite(ctx, db, stmt, analyze, &result)
	case "mysql":
		err = explainMySQL(ctx, db, stmt, analyze, &result)
	case "postgres":
		err = explainPostgres(ctx, db, stmt, analyze, &result)
	case "oracle":
		err = explainOracle(ctx, db, stmt, analyze, readOnly, &result)
	default:
		err = model.NewError("unsupported_driver",
			"Explain is not supported for driver "+d.Name(), "", false)
	}
	if err != nil {
		return model.ExplainResult{}, err
	}
	result.DurationMs = time.Since(start).Milliseconds()
	if result.Root == nil {
		result.Root = &model.ExplainNode{Label: "Query Plan"}
	}
	assignIDs(result.Root, "0")
	collectWarnings(result.Root, &result.Warnings)
	if result.Warnings == nil {
		result.Warnings = []string{}
	}
	return result, nil
}

// firstKeyword returns the upper-cased first word, skipping leading
// comments and parentheses (mirrors drivers.Classify's preamble).
func firstKeyword(sqlText string) string {
	s := strings.TrimSpace(sqlText)
	for {
		switch {
		case strings.HasPrefix(s, "--"):
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = strings.TrimSpace(s[i+1:])
				continue
			}
			return ""
		case strings.HasPrefix(s, "/*"):
			if i := strings.Index(s, "*/"); i >= 0 {
				s = strings.TrimSpace(s[i+2:])
				continue
			}
			return ""
		case strings.HasPrefix(s, "("):
			s = strings.TrimSpace(s[1:])
			continue
		}
		break
	}
	word := s
	if i := strings.IndexAny(s, " \t\r\n(;"); i >= 0 {
		word = s[:i]
	}
	return strings.ToUpper(word)
}

// assignIDs gives every node a stable path ID ("0", "0.1", ...) and
// guarantees non-nil Children for the frontend.
func assignIDs(node *model.ExplainNode, id string) {
	node.ID = id
	if node.Children == nil {
		node.Children = []*model.ExplainNode{}
	}
	for i, child := range node.Children {
		assignIDs(child, id+"."+strconv.Itoa(i))
	}
}

// collectWarnings appends one warning per flagged node (full scans).
func collectWarnings(node *model.ExplainNode, warnings *[]string) {
	if node.Warning {
		what := node.Label
		if node.Table != "" {
			what = fmt.Sprintf("Full table scan on %s", node.Table)
		}
		*warnings = append(*warnings, what+" — consider adding an index")
	}
	for _, child := range node.Children {
		collectWarnings(child, warnings)
	}
}

// --- SQLite ---

func explainSQLite(ctx context.Context, db *sql.DB, stmt string,
	analyze bool, result *model.ExplainResult) error {
	if analyze {
		result.Warnings = append(result.Warnings,
			"SQLite has no EXPLAIN ANALYZE — showing the estimated plan; the query was not executed")
	}
	rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+stmt)
	if err != nil {
		return err
	}
	defer rows.Close()
	var planRows []sqlitePlanRow
	var raw strings.Builder
	raw.WriteString("id | parent | detail\n")
	for rows.Next() {
		var row sqlitePlanRow
		var notUsed any
		if err := rows.Scan(&row.id, &row.parent, &notUsed, &row.detail); err != nil {
			return err
		}
		planRows = append(planRows, row)
		fmt.Fprintf(&raw, "%d | %d | %s\n", row.id, row.parent, row.detail)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	result.Root = buildSQLiteTree(planRows)
	result.Raw = strings.TrimRight(raw.String(), "\n")
	result.Analyze = false
	return nil
}

type sqlitePlanRow struct {
	id     int64
	parent int64
	detail string
}

// buildSQLiteTree links id/parent rows into a tree. Rows whose parent
// is missing (parent 0, or a parent the planner did not emit) become
// roots; several roots get a synthetic "Query Plan" parent.
func buildSQLiteTree(rows []sqlitePlanRow) *model.ExplainNode {
	nodes := map[int64]*model.ExplainNode{}
	for _, row := range rows {
		nodes[row.id] = sqliteNode(row.detail)
	}
	var roots []*model.ExplainNode
	for _, row := range rows {
		node := nodes[row.id]
		if parent, ok := nodes[row.parent]; ok && row.parent != row.id {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	switch len(roots) {
	case 0:
		return &model.ExplainNode{Label: "Query Plan", NodeType: "Query Plan"}
	case 1:
		return roots[0]
	default:
		return &model.ExplainNode{
			Label: "Query Plan", NodeType: "Query Plan", Children: roots,
		}
	}
}

// sqliteNode parses one detail line, e.g.
// "SCAN users", "SEARCH users USING INDEX idx_email (email=?)",
// "SCAN users USING COVERING INDEX idx_name",
// "USE TEMP B-TREE FOR ORDER BY", "COMPOUND QUERY".
func sqliteNode(detail string) *model.ExplainNode {
	node := &model.ExplainNode{Label: detail, Detail: detail}
	fields := strings.Fields(detail)
	if len(fields) == 0 {
		node.NodeType = "Plan"
		return node
	}
	verb := strings.ToUpper(fields[0])
	switch verb {
	case "SCAN", "SEARCH":
		node.NodeType = verb
		if len(fields) > 1 {
			node.Table = fields[1]
		}
		upper := strings.ToUpper(detail)
		usesIndex := strings.Contains(upper, "USING INDEX") ||
			strings.Contains(upper, "USING COVERING INDEX") ||
			strings.Contains(upper, "USING INTEGER PRIMARY KEY")
		// A bare SCAN reads the whole table; SCAN ... USING
		// COVERING INDEX walks an index instead.
		if verb == "SCAN" && !usesIndex && node.Table != "" &&
			!strings.EqualFold(node.Table, "CONSTANT") &&
			!strings.EqualFold(node.Table, "SUBQUERY") {
			node.Warning = true
		}
	case "USE":
		node.NodeType = "Temp B-Tree"
	default:
		node.NodeType = verb
	}
	return node
}

// --- PostgreSQL ---

func explainPostgres(ctx context.Context, db *sql.DB, stmt string,
	analyze bool, result *model.ExplainResult) error {
	options := "FORMAT JSON"
	if analyze {
		options += ", ANALYZE"
	}
	var raw []byte
	err := db.QueryRowContext(ctx,
		"EXPLAIN ("+options+") "+stmt).Scan(&raw)
	if err != nil {
		return err
	}
	root, err := parsePostgresPlan(raw)
	if err != nil {
		return err
	}
	result.Root = root
	result.Raw = prettyJSON(raw)
	result.Analyze = analyze
	return nil
}

// pgPlanNode mirrors the fields of a PostgreSQL JSON plan node we use.
type pgPlanNode struct {
	NodeType        string       `json:"Node Type"`
	RelationName    string       `json:"Relation Name"`
	Alias           string       `json:"Alias"`
	IndexName       string       `json:"Index Name"`
	JoinType        string       `json:"Join Type"`
	TotalCost       float64      `json:"Total Cost"`
	PlanRows        float64      `json:"Plan Rows"`
	ActualTotalTime *float64     `json:"Actual Total Time"`
	ActualRows      *float64     `json:"Actual Rows"`
	Filter          string       `json:"Filter"`
	IndexCond       string       `json:"Index Cond"`
	HashCond        string       `json:"Hash Cond"`
	MergeCond       string       `json:"Merge Cond"`
	SortKey         []string     `json:"Sort Key"`
	GroupKey        []string     `json:"Group Key"`
	Plans           []pgPlanNode `json:"Plans"`
}

func parsePostgresPlan(raw []byte) (*model.ExplainNode, error) {
	var plans []struct {
		Plan pgPlanNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plans); err != nil {
		return nil, fmt.Errorf("explain: parsing PostgreSQL plan: %w", err)
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("explain: PostgreSQL returned an empty plan")
	}
	return convertPGNode(plans[0].Plan), nil
}

func convertPGNode(pg pgPlanNode) *model.ExplainNode {
	node := &model.ExplainNode{
		NodeType: pg.NodeType,
		Table:    pg.RelationName,
		Cost:     pg.TotalCost,
		Rows:     pg.PlanRows,
	}
	node.Label = pg.NodeType
	if pg.RelationName != "" {
		node.Label += " on " + pg.RelationName
		if pg.Alias != "" && pg.Alias != pg.RelationName {
			node.Label += " " + pg.Alias
		}
	}
	if pg.ActualTotalTime != nil {
		node.ActualMs = *pg.ActualTotalTime
	}
	var details []string
	if pg.JoinType != "" {
		details = append(details, "join: "+pg.JoinType)
	}
	if pg.IndexName != "" {
		details = append(details, "index: "+pg.IndexName)
	}
	for _, cond := range []struct{ name, value string }{
		{"index cond", pg.IndexCond}, {"filter", pg.Filter},
		{"hash cond", pg.HashCond}, {"merge cond", pg.MergeCond},
	} {
		if cond.value != "" {
			details = append(details, cond.name+": "+cond.value)
		}
	}
	if len(pg.SortKey) > 0 {
		details = append(details, "sort: "+strings.Join(pg.SortKey, ", "))
	}
	if len(pg.GroupKey) > 0 {
		details = append(details, "group: "+strings.Join(pg.GroupKey, ", "))
	}
	if pg.ActualRows != nil {
		details = append(details,
			"actual rows: "+strconv.FormatFloat(*pg.ActualRows, 'f', -1, 64))
	}
	node.Detail = strings.Join(details, "; ")
	if strings.EqualFold(pg.NodeType, "Seq Scan") {
		node.Warning = true
	}
	for _, child := range pg.Plans {
		node.Children = append(node.Children, convertPGNode(child))
	}
	return node
}

// --- MySQL / MariaDB ---

func explainMySQL(ctx context.Context, db *sql.DB, stmt string,
	analyze bool, result *model.ExplainResult) error {
	if analyze {
		root, raw, err := mysqlExplainAnalyze(ctx, db, stmt)
		if err == nil {
			result.Root, result.Raw, result.Analyze = root, raw, true
			return nil
		}
		if !isMySQLSyntaxError(err) {
			return err
		}
		// MariaDB / MySQL < 8.0.18: no EXPLAIN ANALYZE. Fall back
		// to the estimated plan and say so.
		result.Warnings = append(result.Warnings,
			"This server does not support EXPLAIN ANALYZE — showing the estimated plan; the query was not executed")
	}
	// EXPLAIN FORMAT=JSON: one row, one JSON column.
	var raw []byte
	err := db.QueryRowContext(ctx, "EXPLAIN FORMAT=JSON "+stmt).Scan(&raw)
	if err == nil {
		if root, perr := parseMySQLJSONPlan(raw); perr == nil {
			result.Root = root
			result.Raw = prettyJSON(raw)
			result.Analyze = false
			return nil
		}
	}
	// Fallback: tabular EXPLAIN (also the only form some statement
	// kinds accept).
	root, tabular, terr := mysqlExplainTabular(ctx, db, stmt)
	if terr != nil {
		if err != nil {
			return err
		}
		return terr
	}
	result.Root = root
	result.Raw = tabular
	result.Analyze = false
	return nil
}

// isMySQLSyntaxError reports whether err looks like "syntax not
// supported" (error 1064) rather than a failure of the statement
// itself, so the ANALYZE fallback never masks a real query error.
func isMySQLSyntaxError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "1064") ||
		strings.Contains(msg, "syntax error") ||
		strings.Contains(msg, "you have an error in your sql syntax")
}

// mysqlExplainAnalyze runs EXPLAIN ANALYZE (MySQL 8.0.18+): one row
// of tree text with actual times.
func mysqlExplainAnalyze(ctx context.Context, db *sql.DB, stmt string) (*model.ExplainNode, string, error) {
	var text string
	err := db.QueryRowContext(ctx, "EXPLAIN ANALYZE "+stmt).Scan(&text)
	if err != nil {
		return nil, "", err
	}
	return parseMySQLAnalyzeTree(text), text, nil
}

var (
	mysqlCostRe   = regexp.MustCompile(`\(cost=([0-9.]+) rows=([0-9.]+)\)`)
	mysqlActualRe = regexp.MustCompile(`\(actual time=([0-9.]+)\.\.([0-9.]+) rows=([0-9.]+) loops=([0-9.]+)\)`)
)

// parseMySQLAnalyzeTree parses indented "-> ..." tree lines:
//
//	-> Nested loop inner join  (cost=.. rows=..) (actual time=.. rows=.. loops=..)
//	    -> Table scan on users  (cost=.. rows=..) (actual time=..)
//	    -> Index lookup on orders using idx (user_id=users.id)  (...)
func parseMySQLAnalyzeTree(text string) *model.ExplainNode {
	root := &model.ExplainNode{Label: "Query Plan", NodeType: "Query Plan"}
	// Stack of (indent, node); root sits at indent -1.
	type frame struct {
		indent int
		node   *model.ExplainNode
	}
	stack := []frame{{-1, root}}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		label := strings.TrimSpace(strings.TrimPrefix(trimmed, "->"))
		node := &model.ExplainNode{Label: label, NodeType: mysqlAnalyzeNodeType(label)}
		if m := mysqlCostRe.FindStringSubmatch(label); m != nil {
			node.Cost, _ = strconv.ParseFloat(m[1], 64)
			node.Rows, _ = strconv.ParseFloat(m[2], 64)
			node.Label = strings.TrimSpace(label[:strings.Index(label, "(cost=")])
		}
		if m := mysqlActualRe.FindStringSubmatch(label); m != nil {
			node.ActualMs, _ = strconv.ParseFloat(m[2], 64)
		}
		if table, ok := mysqlAnalyzeTable(node.Label); ok {
			node.Table = table
		}
		lower := strings.ToLower(node.Label)
		if strings.HasPrefix(lower, "table scan on") {
			node.Warning = true
		}
		node.Detail = label
		for len(stack) > 1 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1].node
		parent.Children = append(parent.Children, node)
		stack = append(stack, frame{indent, node})
	}
	if len(root.Children) == 1 {
		return root.Children[0]
	}
	return root
}

func mysqlAnalyzeNodeType(label string) string {
	lower := strings.ToLower(label)
	switch {
	case strings.HasPrefix(lower, "table scan"):
		return "Table Scan"
	case strings.HasPrefix(lower, "index lookup"):
		return "Index Lookup"
	case strings.HasPrefix(lower, "index range scan"):
		return "Index Range Scan"
	case strings.HasPrefix(lower, "index scan"):
		return "Index Scan"
	case strings.HasPrefix(lower, "filter"):
		return "Filter"
	case strings.Contains(lower, "join"):
		return "Join"
	case strings.HasPrefix(lower, "sort"):
		return "Sort"
	case strings.HasPrefix(lower, "aggregate"), strings.HasPrefix(lower, "group"):
		return "Aggregate"
	case strings.HasPrefix(lower, "limit"):
		return "Limit"
	default:
		// First few words as a type, e.g. "Nested loop".
		fields := strings.Fields(label)
		if len(fields) > 3 {
			fields = fields[:3]
		}
		return strings.Join(fields, " ")
	}
}

// mysqlAnalyzeTable extracts the table from "... on <table> ..." labels.
func mysqlAnalyzeTable(label string) (string, bool) {
	lower := strings.ToLower(label)
	i := strings.Index(lower, " on ")
	if i < 0 {
		return "", false
	}
	rest := strings.Fields(label[i+4:])
	if len(rest) == 0 {
		return "", false
	}
	return strings.Trim(rest[0], "`"), true
}

// parseMySQLJSONPlan parses EXPLAIN FORMAT=JSON output:
// {"query_block": {...}} with nested table / ordering_operation /
// grouping_operation / nested_loop / union_result operations.
func parseMySQLJSONPlan(raw []byte) (*model.ExplainNode, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("explain: parsing MySQL plan: %w", err)
	}
	block, ok := doc["query_block"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("explain: MySQL plan has no query_block")
	}
	root := &model.ExplainNode{Label: "Query Block", NodeType: "Query Block"}
	if cost, ok := block["cost_info"].(map[string]any); ok {
		root.Cost = jsonNumber(cost["query_cost"])
	}
	root.Children = mysqlOperationChildren(block)
	return root, nil
}

// mysqlOperationChildren converts the operation keys of one JSON
// object (a query_block or an operation wrapper) into child nodes.
func mysqlOperationChildren(obj map[string]any) []*model.ExplainNode {
	var children []*model.ExplainNode
	// Deterministic key order: wrappers first, then tables/loops.
	for _, key := range []string{
		"ordering_operation", "grouping_operation", "duplicates_removal",
		"union_result", "materialized_from_subquery",
	} {
		if sub, ok := obj[key].(map[string]any); ok {
			children = append(children, mysqlOperationNode(key, sub))
		}
	}
	if loop, ok := obj["nested_loop"].([]any); ok {
		node := &model.ExplainNode{Label: "Nested Loop", NodeType: "Nested Loop"}
		for _, item := range loop {
			if itemObj, ok := item.(map[string]any); ok {
				node.Children = append(node.Children,
					mysqlOperationChildren(itemObj)...)
			}
		}
		children = append(children, node)
	}
	if table, ok := obj["table"].(map[string]any); ok {
		children = append(children, mysqlTableNode(table))
	}
	if subs, ok := obj["attached_subqueries"].([]any); ok {
		for _, sub := range subs {
			if subObj, ok := sub.(map[string]any); ok {
				if block, ok := subObj["query_block"].(map[string]any); ok {
					node := &model.ExplainNode{
						Label: "Attached Subquery", NodeType: "Subquery",
					}
					node.Children = mysqlOperationChildren(block)
					children = append(children, node)
				}
			}
		}
	}
	return children
}

func mysqlOperationNode(key string, obj map[string]any) *model.ExplainNode {
	label := map[string]string{
		"ordering_operation":         "Ordering",
		"grouping_operation":         "Grouping",
		"duplicates_removal":         "Duplicates Removal",
		"union_result":               "Union Result",
		"materialized_from_subquery": "Materialized Subquery",
	}[key]
	if label == "" {
		label = key
	}
	node := &model.ExplainNode{Label: label, NodeType: label}
	var details []string
	if obj["using_temporary_table"] == true {
		details = append(details, "using temporary table")
	}
	if obj["using_filesort"] == true {
		details = append(details, "using filesort")
	}
	if cost, ok := obj["cost_info"].(map[string]any); ok {
		node.Cost = jsonNumber(cost["sort_cost"])
		if node.Cost == 0 {
			node.Cost = jsonNumber(cost["query_cost"])
		}
	}
	node.Detail = strings.Join(details, "; ")
	node.Children = mysqlOperationChildren(obj)
	return node
}

func mysqlTableNode(table map[string]any) *model.ExplainNode {
	name, _ := table["table_name"].(string)
	access, _ := table["access_type"].(string)
	node := &model.ExplainNode{Table: name}
	switch strings.ToUpper(access) {
	case "ALL":
		node.NodeType = "Table Scan"
		node.Warning = true
	case "INDEX":
		node.NodeType = "Index Scan"
	case "RANGE":
		node.NodeType = "Index Range Scan"
	case "REF", "EQ_REF", "CONST", "SYSTEM", "FULLTEXT", "REF_OR_NULL":
		node.NodeType = "Index Lookup"
	default:
		node.NodeType = "Table Access"
		if access != "" {
			node.NodeType += " (" + access + ")"
		}
	}
	node.Label = node.NodeType
	if name != "" {
		node.Label += " on " + name
	}
	node.Rows = jsonNumber(table["rows_examined_per_scan"])
	if node.Rows == 0 {
		node.Rows = jsonNumber(table["rows_produced_per_join"])
	}
	if cost, ok := table["cost_info"].(map[string]any); ok {
		node.Cost = jsonNumber(cost["prefix_cost"])
		if node.Cost == 0 {
			node.Cost = jsonNumber(cost["read_cost"]) +
				jsonNumber(cost["eval_cost"])
		}
	}
	var details []string
	if key, _ := table["key"].(string); key != "" {
		details = append(details, "key: "+key)
	}
	if cond, _ := table["attached_condition"].(string); cond != "" {
		details = append(details, "condition: "+cond)
	}
	if filtered := jsonNumber(table["filtered"]); filtered != 0 {
		details = append(details,
			"filtered: "+strconv.FormatFloat(filtered, 'f', -1, 64)+"%")
	}
	node.Detail = strings.Join(details, "; ")
	// A table node can itself carry a materialised subquery etc.
	node.Children = mysqlOperationChildren(table)
	return node
}

// mysqlExplainTabular is the fallback: plain EXPLAIN rows
// (id, select_type, table, partitions, type, possible_keys, key,
// key_len, ref, rows, filtered, Extra) as flat children of a root.
func mysqlExplainTabular(ctx context.Context, db *sql.DB, stmt string) (*model.ExplainNode, string, error) {
	rows, err := db.QueryContext(ctx, "EXPLAIN "+stmt)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, "", err
	}
	root := &model.ExplainNode{Label: "Query Plan", NodeType: "Query Plan"}
	var raw strings.Builder
	raw.WriteString(strings.Join(cols, " | ") + "\n")
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, "", err
		}
		cells := make([]string, len(cols))
		byName := map[string]string{}
		for i, col := range cols {
			cells[i] = cellText(values[i])
			byName[strings.ToLower(col)] = cells[i]
		}
		raw.WriteString(strings.Join(cells, " | ") + "\n")
		node := &model.ExplainNode{
			Table:  byName["table"],
			Detail: byName["extra"],
		}
		switch strings.ToUpper(byName["type"]) {
		case "ALL":
			node.NodeType = "Table Scan"
			node.Warning = true
		case "INDEX":
			node.NodeType = "Index Scan"
		case "RANGE":
			node.NodeType = "Index Range Scan"
		case "":
			node.NodeType = "Plan"
		default:
			node.NodeType = "Index Lookup"
		}
		node.Label = node.NodeType
		if node.Table != "" {
			node.Label += " on " + node.Table
		}
		if byName["select_type"] != "" {
			node.Label += " (" + byName["select_type"] + ")"
		}
		node.Rows, _ = strconv.ParseFloat(byName["rows"], 64)
		if key := byName["key"]; key != "" && key != "NULL" {
			if node.Detail != "" {
				node.Detail += "; "
			}
			node.Detail += "key: " + key
		}
		root.Children = append(root.Children, node)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(root.Children) == 1 {
		return root.Children[0], strings.TrimRight(raw.String(), "\n"), nil
	}
	return root, strings.TrimRight(raw.String(), "\n"), nil
}

// jsonNumber reads a JSON value that may be a number or a numeric
// string (MySQL emits costs as strings, rows as numbers).
func jsonNumber(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(n, 64)
		return f
	default:
		return 0
	}
}

func cellText(v any) string {
	switch value := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(value)
	case string:
		return value
	default:
		return fmt.Sprintf("%v", value)
	}
}

// prettyJSON indents raw JSON for the Raw field; non-JSON input is
// returned as-is.
func prettyJSON(raw []byte) string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw)
	}
	return buf.String()
}

// --- Oracle ---
//
// EXPLAIN PLAN FOR writes rows into PLAN_TABLE and
// DBMS_XPLAN.DISPLAY reads them back. That write is why a
// read-only Oracle session (SET TRANSACTION READ ONLY) cannot
// explain: Oracle refuses the PLAN_TABLE insert. We say so
// plainly instead of pretending. ANALYZE has no safe equivalent
// here, so it degrades to the estimated plan with a warning and
// the statement is not executed.
func explainOracle(ctx context.Context, db *sql.DB, stmt string,
	analyze, readOnly bool, result *model.ExplainResult) error {
	if analyze {
		result.Warnings = append(result.Warnings,
			"Oracle EXPLAIN ANALYZE is not offered — showing the estimated plan; the query was not executed")
	}
	if readOnly {
		result.Warnings = append(result.Warnings,
			"Oracle EXPLAIN PLAN writes to PLAN_TABLE, which a read-only transaction refuses — explain from a writable profile if this fails")
	}
	// A unique statement id keeps concurrent explains apart;
	// rows are deleted afterwards (best effort).
	stmtID := "DBQB" + strconv.FormatInt(time.Now().UnixNano()%1000000000, 10)
	if _, err := db.ExecContext(ctx,
		"EXPLAIN PLAN SET STATEMENT_ID = '"+stmtID+"' FOR "+stmt); err != nil {
		return err
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(),
			"DELETE FROM plan_table WHERE statement_id = '"+stmtID+"'")
		// Commit the cleanup so the writable session does not
		// hold an open transaction afterwards.
		_, _ = db.ExecContext(context.Background(), "COMMIT")
	}()
	rows, err := db.QueryContext(ctx,
		"SELECT plan_table_output FROM TABLE(DBMS_XPLAN.DISPLAY('PLAN_TABLE', '"+stmtID+"', 'BASIC'))")
	if err != nil {
		return err
	}
	defer rows.Close()
	root := &model.ExplainNode{Label: "Query Plan"}
	var raw strings.Builder
	for rows.Next() {
		var line sql.NullString
		if err := rows.Scan(&line); err != nil {
			return err
		}
		text := strings.TrimRight(line.String, " \t")
		raw.WriteString(text + "\n")
		trimmed := strings.TrimSpace(strings.Trim(text, "|-+ "))
		if trimmed == "" || strings.HasPrefix(trimmed, "Plan hash") ||
			strings.HasPrefix(trimmed, "Id") {
			continue
		}
		node := &model.ExplainNode{Label: trimmed}
		if strings.Contains(strings.ToUpper(trimmed), "TABLE ACCESS FULL") {
			node.Warning = true
		}
		root.Children = append(root.Children, node)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	result.Root = root
	result.Raw = strings.TrimRight(raw.String(), "\n")
	result.Analyze = false
	return nil
}
