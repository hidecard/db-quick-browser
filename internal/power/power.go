// Package power holds Phase 8 power-user logic: data diff, migration
// generation, anonymize masking, schedule math, history analytics and
// ERD SVG rendering. Pure functions where possible so they unit-test
// without a database; app/phase8.go wires them to sessions/storage.
package power

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
)

// ---------- Data diff ----------

// rowKey builds the map key for a row's key columns in one
// allocation (the old parts-slice + Join + per-cell concat made
// ~4 allocations per row, three times per diffed row).
func rowKey(row []model.Cell, keyIdx []int) string {
	if len(keyIdx) == 1 {
		c := row[keyIdx[0]]
		return c.Kind + "\x00" + c.Value
	}
	size := 0
	for _, idx := range keyIdx {
		size += len(row[idx].Kind) + len(row[idx].Value) + 2
	}
	var b strings.Builder
	b.Grow(size)
	for i, idx := range keyIdx {
		if i > 0 {
			b.WriteByte('\x01')
		}
		b.WriteString(row[idx].Kind)
		b.WriteByte('\x00')
		b.WriteString(row[idx].Value)
	}
	return b.String()
}

func keyValues(row []model.Cell, cols []string, keyIdx []int) []model.KeyValue {
	out := make([]model.KeyValue, len(keyIdx))
	for i, idx := range keyIdx {
		out[i] = model.KeyValue{Column: cols[idx], Value: model.CellValue{IsNull: row[idx].Kind == "null", Value: row[idx].Value}}
	}
	return out
}

// DiffRows compares source vs target rows (same column order). Added =
// in source only, Removed = in target only, Changed = same key,
// different values. Row payloads are capped at maxRows diff rows;
// counts are always exact for the scanned input.
func DiffRows(cols, keyCols []string, source, target [][]model.Cell, maxRows int) model.DataDiffResult {
	keyIdx := []int{}
	for _, k := range keyCols {
		for i, c := range cols {
			if strings.EqualFold(c, k) {
				keyIdx = append(keyIdx, i)
			}
		}
	}
	res := model.DataDiffResult{Columns: cols, KeyColumns: keyCols, Rows: []model.DiffRow{},
		SourceScanned: len(source), TargetScanned: len(target)}
	tgt := make(map[string][]model.Cell, len(target))
	for _, r := range target {
		tgt[rowKey(r, keyIdx)] = r
	}
	seen := make(map[string]bool, len(source))
	add := func(dr model.DiffRow) {
		if len(res.Rows) < maxRows {
			res.Rows = append(res.Rows, dr)
		}
	}
	for _, r := range source {
		k := rowKey(r, keyIdx)
		seen[k] = true
		tr, ok := tgt[k]
		if !ok {
			res.Added++
			add(model.DiffRow{Kind: "added", Key: keyValues(r, cols, keyIdx), Row: r})
			continue
		}
		var changes []model.DiffColumnChange
		for i, c := range cols {
			if r[i].Kind != tr[i].Kind || r[i].Value != tr[i].Value {
				changes = append(changes, model.DiffColumnChange{Column: c, Old: tr[i], New: r[i]})
			}
		}
		if len(changes) == 0 {
			res.Unchanged++
		} else {
			res.Changed++
			add(model.DiffRow{Kind: "changed", Key: keyValues(r, cols, keyIdx), Changes: changes, Row: r})
		}
	}
	for _, r := range target {
		if !seen[rowKey(r, keyIdx)] {
			res.Removed++
			add(model.DiffRow{Kind: "removed", Key: keyValues(r, cols, keyIdx), Row: r})
		}
	}
	return res
}

// DiffQueryResults diffs two query results (possibly from
// different connections/dialects) by key column(s), reusing
// DiffRows over the common columns (source order, case-insensitive
// match). Added = in source only, Removed = in target only,
// Changed = same key with different values (old=target,
// new=source). Key columns must exist on both sides, be non-NULL
// and unique per side — duplicates are an error, never silently
// collapsed. Row payloads cap at maxRows; counts are exact for
// the scanned input.
func DiffQueryResults(sourceCols, targetCols, keyCols []string,
	source, target [][]model.Cell, maxRows int) (model.QueryDiffResult, error) {
	if len(keyCols) == 0 {
		return model.QueryDiffResult{}, model.NewError("invalid_diff",
			"Choose at least one key column to diff by", "", false)
	}
	seenKey := map[string]bool{}
	for _, k := range keyCols {
		lower := strings.ToLower(strings.TrimSpace(k))
		if lower == "" {
			return model.QueryDiffResult{}, model.NewError("invalid_diff",
				"Key column names must not be empty", "", false)
		}
		if seenKey[lower] {
			return model.QueryDiffResult{}, model.NewError("invalid_diff",
				"Key column "+k+" is listed twice", "", false)
		}
		seenKey[lower] = true
	}
	indexOf := func(cols []string, name string) int {
		for i, c := range cols {
			if strings.EqualFold(c, name) {
				return i
			}
		}
		return -1
	}
	for _, k := range keyCols {
		if indexOf(sourceCols, k) < 0 {
			return model.QueryDiffResult{}, model.NewError("invalid_diff",
				"Key column "+k+" is not in the source query result", "", false)
		}
		if indexOf(targetCols, k) < 0 {
			return model.QueryDiffResult{}, model.NewError("invalid_diff",
				"Key column "+k+" is not in the target query result", "", false)
		}
	}
	// Common columns in source order (first occurrence wins when a
	// result repeats a column name).
	var cols []string
	seenCol := map[string]bool{}
	for _, c := range sourceCols {
		lower := strings.ToLower(c)
		if seenCol[lower] || indexOf(targetCols, c) < 0 {
			continue
		}
		seenCol[lower] = true
		cols = append(cols, c)
	}
	project := func(sideCols []string, rows [][]model.Cell) [][]model.Cell {
		idx := make([]int, len(cols))
		for i, c := range cols {
			idx[i] = indexOf(sideCols, c)
		}
		out := make([][]model.Cell, len(rows))
		for r, row := range rows {
			nr := make([]model.Cell, len(cols))
			for i, j := range idx {
				if j >= 0 && j < len(row) {
					nr[i] = row[j]
				} else {
					nr[i] = model.Cell{Kind: "null"}
				}
			}
			out[r] = nr
		}
		return out
	}
	srcRows := project(sourceCols, source)
	tgtRows := project(targetCols, target)
	keyIdx := make([]int, len(keyCols))
	for i, k := range keyCols {
		keyIdx[i] = indexOf(cols, k)
	}
	for _, side := range []struct {
		name string
		rows [][]model.Cell
	}{{"source", srcRows}, {"target", tgtRows}} {
		seen := map[string]bool{}
		for _, row := range side.rows {
			for _, idx := range keyIdx {
				if row[idx].Kind == "null" {
					return model.QueryDiffResult{}, model.NewError("invalid_diff",
						"Key column "+cols[idx]+" has NULL values in the "+side.name+
							" result — NULL keys cannot identify rows; filter them out or pick another key",
						"", false)
				}
			}
			k := rowKey(row, keyIdx)
			if seen[k] {
				return model.QueryDiffResult{}, model.NewError("invalid_diff",
					"Key columns ("+strings.Join(keyCols, ", ")+") are not unique in the "+
						side.name+" result — add key columns or aggregate so each key appears once",
					"", false)
			}
			seen[k] = true
		}
	}
	if maxRows <= 0 {
		maxRows = 5000
	}
	res := DiffRows(cols, keyCols, srcRows, tgtRows, maxRows)
	return model.QueryDiffResult{
		Columns: cols, KeyColumns: keyCols,
		SourceColumns: sourceCols, TargetColumns: targetCols,
		Added: res.Added, Removed: res.Removed, Changed: res.Changed,
		Unchanged:     res.Unchanged,
		SourceScanned: res.SourceScanned, TargetScanned: res.TargetScanned,
		Rows: res.Rows,
	}, nil
}

// SyncStatements builds INSERT/UPDATE/DELETE statements that make the
// target match the source, from a diff result. Values are literals via
// mutate.Literal (dialect-escaped); execution happens only through the
// preview-token apply path in app.
func SyncStatements(d drivers.Dialect, detail model.TableDetail, diff model.DataDiffResult) ([]string, int, int, int, error) {
	colByName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		colByName[strings.ToLower(c.Name)] = c
	}
	lit := func(colName string, cell model.Cell) (string, error) {
		col, ok := colByName[strings.ToLower(colName)]
		if !ok {
			col = model.ColumnInfo{Name: colName, Type: "TEXT"}
		}
		return mutate.Literal(d, col, model.CellValue{IsNull: cell.Kind == "null", Value: cell.Value})
	}
	where := func(key []model.KeyValue) (string, error) {
		parts := []string{}
		for _, kv := range key {
			if kv.Value.IsNull {
				parts = append(parts, d.QuoteIdent(kv.Column)+" IS NULL")
				continue
			}
			l, err := lit(kv.Column, model.Cell{Kind: "text", Value: kv.Value.Value})
			if err != nil {
				return "", err
			}
			parts = append(parts, d.QuoteIdent(kv.Column)+" = "+l)
		}
		return strings.Join(parts, " AND "), nil
	}
	var stmts []string
	var ins, upd, del int
	for _, dr := range diff.Rows {
		switch dr.Kind {
		case "added":
			cols := make([]string, len(diff.Columns))
			vals := make([]string, len(diff.Columns))
			for i, c := range diff.Columns {
				cols[i] = d.QuoteIdent(c)
				v, err := lit(c, dr.Row[i])
				if err != nil {
					return nil, 0, 0, 0, err
				}
				vals[i] = v
			}
			stmts = append(stmts, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);",
				d.QuoteIdent(detail.Table.Name), strings.Join(cols, ", "), strings.Join(vals, ", ")))
			ins++
		case "changed":
			sets := []string{}
			for _, ch := range dr.Changes {
				v, err := lit(ch.Column, ch.New)
				if err != nil {
					return nil, 0, 0, 0, err
				}
				sets = append(sets, d.QuoteIdent(ch.Column)+" = "+v)
			}
			w, err := where(dr.Key)
			if err != nil {
				return nil, 0, 0, 0, err
			}
			stmts = append(stmts, fmt.Sprintf("UPDATE %s SET %s WHERE %s;",
				d.QuoteIdent(detail.Table.Name), strings.Join(sets, ", "), w))
			upd++
		case "removed":
			w, err := where(dr.Key)
			if err != nil {
				return nil, 0, 0, 0, err
			}
			stmts = append(stmts, fmt.Sprintf("DELETE FROM %s WHERE %s;", d.QuoteIdent(detail.Table.Name), w))
			del++
		}
	}
	return stmts, ins, upd, del, nil
}

// ---------- Migration generator ----------

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "schema_sync"
	}
	return out
}

// downSQL derives a best-effort reverse of the up migration from the
// diff: added tables -> drop, added columns -> drop column, added
// indexes -> drop index. Anything else is a TODO comment.
func downSQL(diff model.SchemaDiff, d drivers.Dialect) string {
	var b strings.Builder
	b.WriteString("-- Reverse (down) migration — best effort, review before use.\n")
	for _, td := range diff.TablesChanged {
		for _, ix := range td.IndexesAdded {
			if d.Name() == "mysql" {
				fmt.Fprintf(&b, "DROP INDEX %s ON %s;\n", d.QuoteIdent(ix.Name), d.QuoteIdent(td.Name))
			} else {
				fmt.Fprintf(&b, "DROP INDEX IF EXISTS %s;\n", d.QuoteIdent(ix.Name))
			}
		}
		for _, col := range td.ColumnsAdded {
			fmt.Fprintf(&b, "ALTER TABLE %s DROP COLUMN %s;\n", d.QuoteIdent(td.Name), d.QuoteIdent(col.Name))
		}
		for _, ch := range td.ColumnsChanged {
			fmt.Fprintf(&b, "-- TODO: %s.%s type/nullability change is not auto-reversed.\n", td.Name, ch.Name)
		}
	}
	for i := len(diff.TablesAdded) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "DROP TABLE IF EXISTS %s;\n", d.QuoteIdent(diff.TablesAdded[i]))
	}
	if len(diff.TablesRemoved) > 0 {
		b.WriteString("-- TODO: tables removed in up were comments only; recreate manually if needed.\n")
	}
	return b.String()
}

// GenerateMigration renders a schema diff in the requested format.
// upSQL is the compare package's preview SQL. Never executed by app.
func GenerateMigration(diff model.SchemaDiff, upSQL string, d drivers.Dialect, format, name string, now time.Time) model.MigrationResult {
	name = slug(name)
	down := downSQL(diff, d)
	stamp := now.Format("20060102150405")
	notes := []string{"Generated from schema compare (source A -> target B). Review before running; destructive changes stay comments in up."}
	switch format {
	case "laravel":
		php := func(sql string) string {
			var lines []string
			for _, ln := range strings.Split(sql, "\n") {
				ln = strings.TrimSpace(ln)
				if ln == "" {
					continue
				}
				if strings.HasPrefix(ln, "--") {
					lines = append(lines, "        // "+strings.TrimSpace(strings.TrimPrefix(ln, "--")))
				} else {
					lines = append(lines, "        DB::statement('"+strings.ReplaceAll(ln, "'", "\\'")+"');")
				}
			}
			return strings.Join(lines, "\n")
		}
		content := fmt.Sprintf(`<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\DB;

return new class extends Migration
{
    public function up(): void
    {
%s
    }

    public function down(): void
    {
%s
    }
};
`, php(upSQL), php(down))
		return model.MigrationResult{Notes: notes, Files: []model.MigrationFile{
			{Filename: stamp + "_" + name + ".php", Content: content}}}
	case "goose":
		content := "-- +goose Up\n" + upSQL + "\n-- +goose Down\n" + down
		return model.MigrationResult{Notes: notes, Files: []model.MigrationFile{
			{Filename: stamp + "_" + name + ".sql", Content: content}}}
	case "golang-migrate":
		return model.MigrationResult{Notes: notes, Files: []model.MigrationFile{
			{Filename: stamp + "_" + name + ".up.sql", Content: upSQL},
			{Filename: stamp + "_" + name + ".down.sql", Content: down}}}
	default: // sql
		content := upSQL + "\n-- ===== Down (manual rollback reference) =====\n" + down
		return model.MigrationResult{Notes: notes, Files: []model.MigrationFile{
			{Filename: stamp + "_" + name + ".sql", Content: content}}}
	}
}

// ---------- Anonymize masking ----------

var mmFirst = []string{"Aung", "Thiri", "Kyaw", "May", "Nilar", "Zaw", "Hnin", "Min", "Su", "Phyo", "Thant", "Ei", "Ko", "Moe", "Wai", "Htet"}
var mmLast = []string{"Chan", "Nanda", "Thura", "Aye", "Win", "Hlaing", "Oo", "Tun", "San", "Khaing", "Myint", "Soe", "Lwin", "Htwe", "Naing", "Phyu"}
var mmCities = []string{"Yangon", "Mandalay", "Naypyidaw", "Bago", "Mawlamyine", "Taunggyi", "Pathein", "Monywa", "Sittwe", "Myitkyina"}

// MaskValue deterministically maps a source value to a fake one: the
// same input + rule + seed always yields the same output, so foreign
// keys / repeated emails stay consistent across tables.
func MaskValue(rule, value string, seed int64) (string, bool) {
	// bool = isNull
	if rule == "keep" {
		return value, false
	}
	if rule == "null" {
		return "", true
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", seed, rule, value)))
	h := sum[:]
	pick := func(list []string, off int) string { return list[int(h[off])%len(list)] }
	num := func(off, digits int) string {
		n := 0
		for i := 0; i < 4; i++ {
			n = n*256 + int(h[(off+i)%len(h)])
		}
		s := fmt.Sprintf("%0*d", digits, n)
		return s[len(s)-digits:]
	}
	switch rule {
	case "name":
		return pick(mmFirst, 0) + " " + pick(mmLast, 1), false
	case "email":
		return strings.ToLower(pick(mmFirst, 0)) + "." + strings.ToLower(pick(mmLast, 1)) + num(2, 3) + "@example.com", false
	case "phone":
		return "09" + num(0, 9), false
	case "address":
		return num(0, 3) + " " + pick([]string{"Pyay Road", "Strand Road", "Bo Aung Kyaw Street", "Merchant Street", "Anawrahta Road", "Bogyoke Road"}, 3) + ", " + pick(mmCities, 4), false
	case "hash":
		return hex.EncodeToString(h[:16]), false
	case "fake-text":
		return "Sample " + pick(mmCities, 0) + " " + num(1, 4), false
	default:
		return value, false
	}
}

// SuggestRule guesses a mask rule from a column name.
func SuggestRule(column string) string {
	c := strings.ToLower(column)
	switch {
	case strings.Contains(c, "email"):
		return "email"
	case strings.Contains(c, "phone") || strings.Contains(c, "mobile"):
		return "phone"
	case strings.Contains(c, "address") || strings.Contains(c, "street") || strings.Contains(c, "city"):
		return "address"
	case strings.Contains(c, "name"):
		return "name"
	case strings.Contains(c, "password") || strings.Contains(c, "token") || strings.Contains(c, "secret"):
		return "hash"
	default:
		return "keep"
	}
}

// ---------- Schedules ----------

// NextRun computes the next fire time strictly after `from`.
func NextRun(s model.ExportSchedule, from time.Time) time.Time {
	hh, mm := 2, 0
	fmt.Sscanf(s.TimeOfDay, "%d:%d", &hh, &mm)
	if hh < 0 || hh > 23 {
		hh = 2
	}
	if mm < 0 || mm > 59 {
		mm = 0
	}
	loc := from.Location()
	switch s.Frequency {
	case "hourly":
		next := time.Date(from.Year(), from.Month(), from.Day(), from.Hour(), mm, 0, 0, loc)
		if !next.After(from) {
			next = next.Add(time.Hour)
		}
		return next
	case "weekly":
		next := time.Date(from.Year(), from.Month(), from.Day(), hh, mm, 0, 0, loc)
		for int(next.Weekday()) != ((s.Weekday%7)+7)%7 || !next.After(from) {
			next = next.AddDate(0, 0, 1)
		}
		return next
	default: // daily
		next := time.Date(from.Year(), from.Month(), from.Day(), hh, mm, 0, 0, loc)
		if !next.After(from) {
			next = next.AddDate(0, 0, 1)
		}
		return next
	}
}

// ScheduleFilename expands {table} {date} {time} {name} tokens.
func ScheduleFilename(template string, s model.ExportSchedule, now time.Time) string {
	if template == "" {
		template = "{table}_{date}_{time}"
	}
	r := strings.NewReplacer(
		"{table}", slug(s.Table), "{name}", slug(s.Name),
		"{date}", now.Format("2006-01-02"), "{time}", now.Format("150405"))
	return r.Replace(template) + "." + strings.ToLower(s.Format)
}

// ---------- History analytics ----------

func AnalyzeHistory(entries []model.HistoryEntry, profileNames map[int64]string) model.HistoryAnalytics {
	out := model.HistoryAnalytics{MostRun: []model.QueryStat{}, Slowest: []model.QueryStat{},
		PerDay: []model.DayStat{}, PerProfile: []model.ProfileStat{}}
	bySQL := map[string]*model.QueryStat{}
	byDay := map[string]int{}
	byProfile := map[int64]*model.ProfileStat{}
	for _, e := range entries {
		out.TotalRuns++
		if !e.Success {
			out.TotalErrors++
		}
		key := strings.Join(strings.Fields(e.SQL), " ")
		qs, ok := bySQL[key]
		if !ok {
			qs = &model.QueryStat{SQL: e.SQL, ProfileID: e.ProfileID}
			bySQL[key] = qs
		}
		qs.Runs++
		qs.AvgMs += e.DurationMs
		if e.DurationMs > qs.MaxMs {
			qs.MaxMs = e.DurationMs
		}
		if e.CreatedAt > qs.LastRunAt {
			qs.LastRunAt = e.CreatedAt
		}
		day := e.CreatedAt
		if len(day) > 10 {
			day = day[:10]
		}
		byDay[day]++
		ps, ok := byProfile[e.ProfileID]
		if !ok {
			ps = &model.ProfileStat{ProfileID: e.ProfileID}
			byProfile[e.ProfileID] = ps
		}
		ps.Runs++
		ps.AvgMs += e.DurationMs
		if !e.Success {
			ps.Errors++
		}
	}
	stats := make([]model.QueryStat, 0, len(bySQL))
	for _, qs := range bySQL {
		qs.AvgMs /= int64(qs.Runs)
		stats = append(stats, *qs)
	}
	byRuns := append([]model.QueryStat{}, stats...)
	sort.Slice(byRuns, func(i, j int) bool { return byRuns[i].Runs > byRuns[j].Runs })
	bySlow := append([]model.QueryStat{}, stats...)
	sort.Slice(bySlow, func(i, j int) bool { return bySlow[i].MaxMs > bySlow[j].MaxMs })
	if len(byRuns) > 10 {
		byRuns = byRuns[:10]
	}
	if len(bySlow) > 10 {
		bySlow = bySlow[:10]
	}
	out.MostRun, out.Slowest = byRuns, bySlow
	days := make([]string, 0, len(byDay))
	for d := range byDay {
		days = append(days, d)
	}
	sort.Strings(days)
	if len(days) > 30 {
		days = days[len(days)-30:]
	}
	for _, d := range days {
		out.PerDay = append(out.PerDay, model.DayStat{Day: d, Runs: byDay[d]})
	}
	for _, ps := range byProfile {
		ps.AvgMs /= int64(ps.Runs)
		out.PerProfile = append(out.PerProfile, *ps)
	}
	sort.Slice(out.PerProfile, func(i, j int) bool { return out.PerProfile[i].Runs > out.PerProfile[j].Runs })
	return out
}

// ---------- ERD SVG export ----------

// ERDSVG renders the ER diagram as a standalone SVG (grid layout,
// zoom-to-fit viewBox). dark picks the export background/palette.
func ERDSVG(data model.ERDData, dark bool) model.ERDExport {
	bg, card, border, text, muted, accent := "#ffffff", "#f8fafc", "#cbd5e1", "#0f172a", "#64748b", "#0f766e"
	if dark {
		bg, card, border, text, muted, accent = "#11161d", "#1a2230", "#2b3d5c", "#e2e8f0", "#94a3b8", "#2dd4bf"
	}
	const boxW, headH, rowH, gapX, gapY = 240, 30, 18, 60, 50
	cols := 3
	if len(data.Tables) > 12 {
		cols = 4
	}
	if len(data.Tables) <= 2 {
		cols = len(data.Tables)
	}
	if cols < 1 {
		cols = 1
	}
	type pos struct{ x, y, h int }
	positions := map[string]pos{}
	heights := make([]int, len(data.Tables))
	for i, t := range data.Tables {
		heights[i] = headH + len(t.Columns)*rowH + 8
	}
	rowY, maxX := 30, 0
	for i, t := range data.Tables {
		col := i % cols
		if col == 0 && i > 0 {
			maxH := 0
			for j := i - cols; j < i; j++ {
				if heights[j] > maxH {
					maxH = heights[j]
				}
			}
			rowY += maxH + gapY
		}
		x := 30 + col*(boxW+gapX)
		positions[t.Name] = pos{x, rowY, heights[i]}
		if x+boxW > maxX {
			maxX = x + boxW
		}
	}
	height := rowY + 30
	if len(data.Tables) > 0 {
		lastRowStart := (len(data.Tables) - 1) / cols * cols
		maxH := 0
		for j := lastRowStart; j < len(data.Tables); j++ {
			if heights[j] > maxH {
				maxH = heights[j]
			}
		}
		height = rowY + maxH + 30
	}
	width := maxX + 30
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="system-ui, sans-serif">`, width, height, width, height)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/>`, width, height, bg)
	// FK lines first (under cards).
	for _, t := range data.Tables {
		from := positions[t.Name]
		for _, fk := range t.ForeignKeys {
			to, ok := positions[fk.ToTable]
			if !ok {
				continue
			}
			x1, y1 := from.x+boxW, from.y+headH+10
			x2, y2 := to.x, to.y+headH+10
			if to.x < from.x {
				x1, x2 = from.x, to.x+boxW
			}
			fmt.Fprintf(&b, `<path d="M %d %d C %d %d, %d %d, %d %d" fill="none" stroke="%s" stroke-width="1.5" opacity="0.7"/>`,
				x1, y1, x1+40, y1, x2-40, y2, x2, y2, accent)
		}
	}
	for _, t := range data.Tables {
		p := positions[t.Name]
		fmt.Fprintf(&b, `<g><rect x="%d" y="%d" width="%d" height="%d" rx="8" fill="%s" stroke="%s"/>`,
			p.x, p.y, boxW, p.h, card, border)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="14" font-weight="700" fill="%s">%s</text>`,
			p.x+12, p.y+20, text, html.EscapeString(t.Name))
		for i, c := range t.Columns {
			y := p.y + headH + 14 + i*rowH
			label := c.Name
			if c.PK {
				label = "🔑 " + label
			}
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" fill="%s">%s</text>`,
				p.x+12, y, text, html.EscapeString(label))
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" text-anchor="end" fill="%s">%s</text>`,
				p.x+boxW-12, y, muted, html.EscapeString(c.Type))
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg>`)
	return model.ERDExport{SVG: b.String(), Width: width, Height: height, Filename: "erd-diagram.svg"}
}
