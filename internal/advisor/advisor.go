// Package advisor turns EXPLAIN full/sequential scans and schema
// metadata into index suggestions. Benefits are qualitative and tied
// to planner row estimates — it never invents a speedup percentage.
package advisor

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

var (
	aliasRe     = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+["'` + "`" + `\[]?([A-Za-z_][\w$]*)["'` + "`" + `\]]?(?:\s+(?:AS\s+)?([A-Za-z_][\w$]*))?`)
	qualifiedRe = regexp.MustCompile(`["'` + "`" + `]?([A-Za-z_][\w$]*)["'` + "`" + `]?\s*\.\s*["'` + "`" + `]?([A-Za-z_][\w$]*)["'` + "`" + `]?`)
	bareCmpRe   = regexp.MustCompile(`(?i)(?:^|[\s(,])(?:WHERE|AND|OR|ON)\s+["'` + "`" + `]?([A-Za-z_][\w$]*)["'` + "`" + `]?\s*(=|<>|!=|>=|<=|>|<|LIKE|ILIKE|IN\b|BETWEEN\b|IS\b)`)
	orderRe     = regexp.MustCompile(`(?is)\bORDER\s+BY\s+(.+?)(?:\bLIMIT\b|\bOFFSET\b|$)`)
	groupRe     = regexp.MustCompile(`(?is)\bGROUP\s+BY\s+(.+?)(?:\bHAVING\b|\bORDER\b|\bLIMIT\b|$)`)
	identRe     = regexp.MustCompile(`[A-Za-z_][\w$]*`)
)

var sqlWords = map[string]bool{
	"where": true, "join": true, "left": true, "right": true, "inner": true,
	"outer": true, "full": true, "cross": true, "on": true, "group": true,
	"order": true, "limit": true, "offset": true, "having": true, "union": true,
	"select": true, "and": true, "or": true, "asc": true, "desc": true,
	"nulls": true, "first": true, "last": true,
}

func aliasMap(sqlText string) map[string]string {
	aliases := map[string]string{}
	for _, m := range aliasRe.FindAllStringSubmatch(sqlText, -1) {
		table := m[1]
		aliases[strings.ToLower(table)] = table
		if m[2] != "" && !sqlWords[strings.ToLower(m[2])] {
			aliases[strings.ToLower(m[2])] = table
		}
	}
	return aliases
}

func stripStrings(sqlText string) string {
	return regexp.MustCompile(`'(?:[^']|'')*'`).ReplaceAllString(sqlText, "''")
}

// candidateColumns extracts, per table, filter/join columns first and
// ordering/grouping columns after — the order an index would want.
func candidateColumns(sqlText string) map[string][]string {
	text := stripStrings(sqlText)
	aliases := aliasMap(text)
	out := map[string][]string{}
	add := func(table, column string) {
		if table == "" || column == "" || sqlWords[strings.ToLower(column)] {
			return
		}
		for _, existing := range out[table] {
			if strings.EqualFold(existing, column) {
				return
			}
		}
		out[table] = append(out[table], column)
	}
	// Qualified references in comparisons / join conditions.
	for _, m := range qualifiedRe.FindAllStringSubmatch(text, -1) {
		if table, ok := aliases[strings.ToLower(m[1])]; ok {
			// Skip select-list-only references crudely: require the
			// reference to appear after WHERE/JOIN ON/GROUP/ORDER.
			add(table, m[2])
		}
	}
	// Bare comparisons: attribute to every known table; validation
	// against real columns later keeps only plausible owners. When
	// there is exactly one table this is precise.
	bare := []string{}
	for _, m := range bareCmpRe.FindAllStringSubmatch(text, -1) {
		bare = append(bare, m[1])
	}
	tables := []string{}
	seenTable := map[string]bool{}
	for _, table := range aliases {
		if !seenTable[table] {
			seenTable[table] = true
			tables = append(tables, table)
		}
	}
	for _, col := range bare {
		for _, table := range tables {
			add(table, col)
		}
	}
	// ORDER BY / GROUP BY columns last.
	for _, re := range []*regexp.Regexp{groupRe, orderRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			for _, q := range qualifiedRe.FindAllStringSubmatch(m[1], -1) {
				if table, ok := aliases[strings.ToLower(q[1])]; ok {
					add(table, q[2])
				}
			}
			for _, ident := range identRe.FindAllString(m[1], -1) {
				if sqlWords[strings.ToLower(ident)] {
					continue
				}
				for _, table := range tables {
					add(table, ident)
				}
			}
		}
	}
	return out
}

func indexName(table string, columns []string) string {
	name := "idx_" + table + "_" + strings.Join(columns, "_")
	name = regexp.MustCompile(`[^A-Za-z0-9_]+`).ReplaceAllString(name, "_")
	if len(name) > 60 {
		name = name[:60]
	}
	return strings.Trim(name, "_")
}

func benefit(rows float64) string {
	switch {
	case rows >= 100000:
		return "High potential: the planner estimates scanning at least 100k rows; an index could avoid most of that scan for selective filters. Verify with EXPLAIN after creating it."
	case rows >= 10000:
		return "Moderate potential: the planner estimates scanning at least 10k rows. Benefit depends on filter selectivity; verify with EXPLAIN after creating it."
	case rows > 0:
		return "Uncertain: the estimated scan is small, so a sequential scan may already be the cheapest plan. Only add this index if the query runs often or the table will grow."
	default:
		return "Unknown: this dialect's plan has no row estimate. Check the table size and filter selectivity before adding the index."
	}
}

func hasIndexPrefix(detail *model.TableDetail, columns []string) (string, bool) {
	if detail == nil || len(columns) == 0 {
		return "", false
	}
	for _, ix := range detail.Indexes {
		if len(ix.Columns) == 0 {
			continue
		}
		match := true
		for i, col := range columns {
			if i >= len(ix.Columns) || !strings.EqualFold(ix.Columns[i], col) {
				match = false
				break
			}
		}
		if match {
			return ix.Name, true
		}
	}
	return "", false
}

func validColumns(detail *model.TableDetail, columns []string) []string {
	if detail == nil {
		return columns
	}
	byLower := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		byLower[strings.ToLower(c.Name)] = c
	}
	out := []string{}
	for _, col := range columns {
		if real, ok := byLower[strings.ToLower(col)]; ok && !real.PK {
			out = append(out, real.Name)
		}
	}
	return out
}

// SuggestFromExplain returns one suggestion per full/sequential scan
// node. details maps table name -> metadata when available (used to
// validate columns and detect existing indexes); it may be nil.
func SuggestFromExplain(d drivers.Dialect, sqlText string,
	explain model.ExplainResult, details map[string]*model.TableDetail) []model.IndexSuggestion {
	candidates := candidateColumns(sqlText)
	suggestions := []model.IndexSuggestion{}
	seen := map[string]bool{}
	var walk func(node *model.ExplainNode)
	walk = func(node *model.ExplainNode) {
		if node == nil {
			return
		}
		if node.Warning && node.Table != "" && !seen[strings.ToLower(node.Table)] {
			seen[strings.ToLower(node.Table)] = true
			table := node.Table
			var detail *model.TableDetail
			if details != nil {
				detail = details[table]
				if detail == nil {
					for name, candidate := range details {
						if strings.EqualFold(name, table) {
							detail, table = candidate, name
							break
						}
					}
				}
			}
			columns := validColumns(detail, candidates[table])
			if len(columns) == 0 {
				// Fall back to columns named in the plan detail
				// (e.g. PG "filter: (city = 'Yangon'::text)").
				columns = append(columns, identRe.FindAllString(node.Detail, -1)...)
				columns = validColumns(detail, columns)
			}
			if len(columns) > 3 {
				columns = columns[:3]
			}
			if len(columns) > 0 {
				name := indexName(table, columns)
				quoted := make([]string, len(columns))
				for i, c := range columns {
					quoted[i] = d.QuoteIdent(c)
				}
				suggestion := model.IndexSuggestion{
					Table: table, Columns: columns, IndexName: name,
					Reason: fmt.Sprintf("The plan does a full/sequential scan on %s while filtering/joining/ordering by %s.",
						table, strings.Join(columns, ", ")),
					Benefit:     benefit(node.Rows),
					SQL:         "CREATE INDEX " + d.QuoteIdent(name) + " ON " + d.QuoteIdent(table) + " (" + strings.Join(quoted, ", ") + ");",
					ScanRows:    node.Rows,
					PlanWarning: true,
				}
				if existing, ok := hasIndexPrefix(detail, columns); ok {
					suggestion.Existing = true
					suggestion.IndexName = existing
					suggestion.Reason += " An existing index (" + existing + ") already covers these columns — the planner chose a scan anyway, often because the filter matches many rows or statistics are stale."
					suggestion.Benefit = "No new index needed. Consider refreshing statistics (ANALYZE) or making the filter more selective."
				}
				suggestions = append(suggestions, suggestion)
			}
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(explain.Root)
	return suggestions
}

// AnalyzeTable lists existing indexes with best-effort usage stats,
// duplicate/redundant detection, and FK-column suggestions.
func AnalyzeTable(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail) (model.IndexAnalysis, error) {
	analysis := model.IndexAnalysis{
		Table: detail.Table.Name, Indexes: []model.IndexUsage{},
		Suggestions: []model.IndexSuggestion{}, Notes: []string{},
	}
	scans, note := indexScans(ctx, db, d, detail.Table.Name)
	if note != "" {
		analysis.Notes = append(analysis.Notes, note)
	}
	pkCols := []string{}
	for _, c := range detail.Columns {
		if c.PK {
			pkCols = append(pkCols, c.Name)
		}
	}
	for i, ix := range detail.Indexes {
		usage := model.IndexUsage{Name: ix.Name, Unique: ix.Unique, Columns: ix.Columns}
		if scans != nil {
			if n, ok := scans[strings.ToLower(ix.Name)]; ok {
				usage.Scans, usage.HasScans = n, true
				isPK := ix.Unique && equalFoldList(ix.Columns, pkCols)
				if n == 0 && !ix.Unique && !isPK {
					usage.Unused = true
					usage.Note = "No recorded scans since statistics were last reset — candidate for removal after checking over a representative period."
				}
			}
		}
		// Duplicate / redundant-prefix detection.
		for j, other := range detail.Indexes {
			if i == j || len(other.Columns) == 0 || len(ix.Columns) == 0 {
				continue
			}
			if equalFoldList(ix.Columns, other.Columns) && ix.Unique == other.Unique && j < i {
				usage.Duplicate = true
				usage.Note = joinNote(usage.Note, "Exact duplicate of "+other.Name+".")
			} else if !ix.Unique && len(ix.Columns) < len(other.Columns) &&
				equalFoldList(ix.Columns, other.Columns[:len(ix.Columns)]) {
				usage.Duplicate = true
				usage.Note = joinNote(usage.Note,
					"Redundant prefix of "+other.Name+" ("+strings.Join(other.Columns, ", ")+") — the longer index can serve the same lookups.")
			}
		}
		analysis.Indexes = append(analysis.Indexes, usage)
	}
	// FK columns without an index prefix: joins/deletes on the parent
	// scan this table. (MySQL usually auto-creates these; the check
	// still applies when it did not.)
	fkSeen := map[string]bool{}
	for _, fk := range detail.ForeignKeys {
		if fkSeen[strings.ToLower(fk.FromColumn)] {
			continue
		}
		fkSeen[strings.ToLower(fk.FromColumn)] = true
		if _, ok := hasIndexPrefix(&detail, []string{fk.FromColumn}); ok {
			continue
		}
		columns := []string{fk.FromColumn}
		name := indexName(detail.Table.Name, columns)
		analysis.Suggestions = append(analysis.Suggestions, model.IndexSuggestion{
			Table: detail.Table.Name, Columns: columns, IndexName: name,
			Reason: fmt.Sprintf("Foreign key %s -> %s(%s) has no index. Joins and parent-row deletes must scan %s to find referencing rows.",
				fk.FromColumn, fk.ToTable, fk.ToColumn, detail.Table.Name),
			Benefit: "Usually worthwhile on tables that grow beyond a few thousand rows; verify with EXPLAIN on your join query.",
			SQL: "CREATE INDEX " + d.QuoteIdent(name) + " ON " +
				d.QuoteIdent(detail.Table.Name) + " (" + d.QuoteIdent(fk.FromColumn) + ");",
		})
	}
	sort.SliceStable(analysis.Indexes, func(i, j int) bool {
		return analysis.Indexes[i].Name < analysis.Indexes[j].Name
	})
	return analysis, nil
}

func joinNote(existing, add string) string {
	if existing == "" {
		return add
	}
	return existing + " " + add
}

func equalFoldList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

// indexScans returns lower-cased index name -> scan count, or nil with
// an honest note when the dialect/server cannot provide usage stats.
func indexScans(ctx context.Context, db *sql.DB, d drivers.Dialect, table string) (map[string]int64, string) {
	switch d.Name() {
	case "postgres":
		schema := "public"
		if pg, ok := d.(drivers.Postgres); ok && strings.TrimSpace(pg.Schema) != "" {
			schema = pg.Schema
		}
		rows, err := db.QueryContext(ctx,
			`SELECT indexrelname, idx_scan FROM pg_stat_user_indexes
			 WHERE schemaname = $1 AND relname = $2`, schema, table)
		if err != nil {
			return nil, "Index usage stats unavailable: " + err.Error()
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var name string
			var scans int64
			if err := rows.Scan(&name, &scans); err == nil {
				out[strings.ToLower(name)] = scans
			}
		}
		return out, "Scan counts come from pg_stat_user_indexes and reset with statistics resets / server restarts."
	case "mysql":
		rows, err := db.QueryContext(ctx,
			`SELECT index_name, count_star
			 FROM performance_schema.table_io_waits_summary_by_index_usage
			 WHERE object_schema = DATABASE() AND object_name = ? AND index_name IS NOT NULL`, table)
		if err != nil {
			return nil, "Index usage stats unavailable (performance_schema may be disabled): " + err.Error()
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var name string
			var scans int64
			if err := rows.Scan(&name, &scans); err == nil {
				out[strings.ToLower(name)] = scans
			}
		}
		if len(out) == 0 {
			return nil, "No index usage rows in performance_schema for this table yet."
		}
		return out, "Usage counts come from performance_schema and reset when the server restarts or the table is truncated."
	case "sqlserver":
		rows, err := db.QueryContext(ctx,
			`SELECT i.name, COALESCE(u.user_seeks + u.user_scans + u.user_lookups, 0)
			 FROM sys.indexes i
			 JOIN sys.tables t ON t.object_id = i.object_id
			 LEFT JOIN sys.dm_db_index_usage_stats u
			   ON u.object_id = i.object_id AND u.index_id = i.index_id
			  AND u.database_id = DB_ID()
			 WHERE t.name = @p1 AND i.name IS NOT NULL`, table)
		if err != nil {
			return nil, "Index usage stats unavailable (needs VIEW SERVER STATE): " + err.Error()
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var name string
			var scans int64
			if err := rows.Scan(&name, &scans); err == nil {
				out[strings.ToLower(name)] = scans
			}
		}
		if len(out) == 0 {
			return nil, "No index usage rows for this table yet (stats reset at server restart)."
		}
		return out, "Usage counts come from sys.dm_db_index_usage_stats and reset when the server restarts."
	case "oracle":
		return nil, "Oracle index-usage monitoring (ALTER INDEX ... MONITORING USAGE) is not read here, so unused-index detection is unavailable. Duplicate/redundant detection still applies."
	case "sqlite":
		return nil, "SQLite does not track per-index usage statistics, so unused-index detection is unavailable here. Duplicate/redundant detection still applies."
	default:
		return nil, "Index usage statistics are not available for driver " + d.Name() + ". Duplicate/redundant detection still applies."
	}
}
