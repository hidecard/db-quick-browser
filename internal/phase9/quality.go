package phase9

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Data-quality checks (Phase 9). SELECT-only: one aggregate query for
// NULL/empty counts, one GROUP BY for duplicates, one LEFT JOIN per
// foreign key for orphans, and Go-side regex over a capped sample
// for email/phone-looking columns. The report's Method field states
// exactly this so the UI never overclaims.

const qualitySampleCap = 10000

var (
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phonePattern = regexp.MustCompile(`^\+?[0-9][0-9\s\-()]*$`)
)

func validPhone(s string) bool {
	if !phonePattern.MatchString(s) {
		return false
	}
	digits := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits >= 7 && digits <= 15
}

// patternKindFor guesses from the column name: email | phone | "".
func patternKindFor(column string) string {
	name := strings.ToLower(column)
	switch {
	case strings.Contains(name, "email") || strings.Contains(name, "e_mail") ||
		strings.Contains(name, "mail"):
		return "email"
	case strings.Contains(name, "phone") || strings.Contains(name, "mobile") ||
		strings.Contains(name, "tel") || strings.Contains(name, "contact_no"):
		return "phone"
	}
	return ""
}

// RunQualityChecks scans one table (detail must come from the schema
// service, which whitelists the table name).
func RunQualityChecks(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail) (model.QualityReport, error) {
	start := time.Now()
	report := model.QualityReport{
		Table:   detail.Table.Name,
		Columns: []model.QualityColumn{},
		Orphans: []model.QualityOrphan{},
		Method: "NULL/empty counts and duplicate groups are exact SQL aggregates; " +
			"orphans are exact LEFT JOIN counts per foreign key; email/phone " +
			"pattern failures are a Go regex over up to 10000 non-empty values " +
			"per matching column (sampledCount says how many were checked).",
	}
	table := d.QuoteIdent(detail.Table.Name)

	// One aggregate query: row count, per-column non-NULL count and
	// empty-string count (text columns only, -1 placeholder otherwise
	// is avoided by selecting a literal 0).
	selects := []string{"COUNT(*)"}
	for _, c := range detail.Columns {
		selects = append(selects, "COUNT("+d.QuoteIdent(c.Name)+")")
		if isTextColumn(c) {
			selects = append(selects,
				"COUNT(CASE WHEN "+d.QuoteIdent(c.Name)+" = '' THEN 1 END)")
		} else {
			selects = append(selects, "0")
		}
	}
	vals := make([]any, len(selects))
	ptrs := make([]any, len(selects))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	err := db.QueryRowContext(ctx,
		"SELECT "+strings.Join(selects, ", ")+" FROM "+table).Scan(ptrs...)
	if err != nil {
		return report, err
	}
	report.RowCount = toInt64(vals[0])
	for i, c := range detail.Columns {
		nonNull := toInt64(vals[1+i*2])
		empty := toInt64(vals[2+i*2])
		nulls := report.RowCount - nonNull
		qc := model.QualityColumn{
			Column: c.Name, Type: c.Type, NotNull: c.NotNull,
			NullCount: nulls, EmptyCount: empty, InvalidCount: -1,
			Flags: []string{},
		}
		if report.RowCount > 0 {
			qc.NullPct = float64(nulls) * 100 / float64(report.RowCount)
		}
		if report.RowCount > 0 && nulls == report.RowCount {
			qc.Flags = append(qc.Flags, "all-null")
		} else if qc.NullPct > 50 {
			qc.Flags = append(qc.Flags, "high-null")
		}
		if empty > 0 {
			qc.Flags = append(qc.Flags, "empty-strings")
		}
		report.Columns = append(report.Columns, qc)
	}

	// Duplicates over all non-key columns (all columns when keyless
	// or when the table is only key columns).
	keySet := map[string]bool{}
	for _, k := range detail.KeyColumns {
		keySet[strings.ToLower(k)] = true
	}
	var dupCols []string
	for _, c := range detail.Columns {
		if !keySet[strings.ToLower(c.Name)] {
			dupCols = append(dupCols, d.QuoteIdent(c.Name))
		}
	}
	if len(dupCols) == 0 {
		for _, c := range detail.Columns {
			dupCols = append(dupCols, d.QuoteIdent(c.Name))
		}
	}
	if len(dupCols) > 0 && report.RowCount > 0 {
		var groups, extra sql.NullInt64
		dupSQL := fmt.Sprintf(
			"SELECT COUNT(*), COALESCE(SUM(c - 1), 0) FROM "+
				"(SELECT COUNT(*) AS c FROM %s GROUP BY %s HAVING COUNT(*) > 1) dup",
			table, strings.Join(dupCols, ", "))
		if err := db.QueryRowContext(ctx, dupSQL).Scan(&groups, &extra); err != nil {
			return report, err
		}
		report.DuplicateGroups = groups.Int64
		report.DuplicateRows = extra.Int64
	}

	// Orphan FKs, grouped by FK id for composite keys.
	fkGroups := map[int][]model.FKInfo{}
	var fkOrder []int
	for _, fk := range detail.ForeignKeys {
		if _, ok := fkGroups[fk.ID]; !ok {
			fkOrder = append(fkOrder, fk.ID)
		}
		fkGroups[fk.ID] = append(fkGroups[fk.ID], fk)
	}
	for _, id := range fkOrder {
		parts := fkGroups[id]
		orphan, err := countOrphans(ctx, db, d, detail, parts)
		if err != nil {
			// Parent table may live outside the introspected schema;
			// report the check as skipped rather than failing all.
			report.Method += fmt.Sprintf(" Orphan check for %s skipped: %v.",
				parts[0].FromColumn, err)
			continue
		}
		report.Orphans = append(report.Orphans, orphan)
	}

	// Email/phone pattern sample.
	for i, c := range detail.Columns {
		kind := patternKindFor(c.Name)
		if kind == "" || !isTextColumn(c) {
			continue
		}
		invalid, sampled, err := patternCheck(ctx, db, d, detail, c, kind)
		if err != nil {
			return report, err
		}
		report.Columns[i].PatternKind = kind
		report.Columns[i].InvalidCount = invalid
		report.Columns[i].SampledCount = sampled
		if invalid > 0 {
			report.Columns[i].Flags = append(report.Columns[i].Flags, "invalid-"+kind)
		}
	}

	report.DurationMs = time.Since(start).Milliseconds()
	return report, nil
}

func countOrphans(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, parts []model.FKInfo) (model.QualityOrphan, error) {
	child := d.QuoteIdent(detail.Table.Name)
	parent := d.QuoteIdent(parts[0].ToTable)
	var joins, notNull []string
	for _, fk := range parts {
		joins = append(joins, fmt.Sprintf("c.%s = p.%s",
			d.QuoteIdent(fk.FromColumn), d.QuoteIdent(fk.ToColumn)))
		notNull = append(notNull, "c."+d.QuoteIdent(fk.FromColumn)+" IS NOT NULL")
	}
	orphanSQL := fmt.Sprintf(
		"SELECT COUNT(*) FROM %s c LEFT JOIN %s p ON %s WHERE %s AND p.%s IS NULL",
		child, parent, strings.Join(joins, " AND "),
		strings.Join(notNull, " AND "), d.QuoteIdent(parts[0].ToColumn))
	var orphans int64
	if err := db.QueryRowContext(ctx, orphanSQL).Scan(&orphans); err != nil {
		return model.QualityOrphan{}, err
	}
	var checked int64
	checkedSQL := fmt.Sprintf("SELECT COUNT(*) FROM %s c WHERE %s",
		child, strings.Join(notNull, " AND "))
	if err := db.QueryRowContext(ctx, checkedSQL).Scan(&checked); err != nil {
		return model.QualityOrphan{}, err
	}
	fromCols := make([]string, len(parts))
	toCols := make([]string, len(parts))
	for i, fk := range parts {
		fromCols[i] = fk.FromColumn
		toCols[i] = fk.ToColumn
	}
	return model.QualityOrphan{
		FromColumn: strings.Join(fromCols, ", "),
		ToTable:    parts[0].ToTable,
		ToColumn:   strings.Join(toCols, ", "),
		Orphans:    orphans,
		Checked:    checked,
	}, nil
}

func patternCheck(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, col model.ColumnInfo, kind string) (invalid, sampled int64, err error) {
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE %s IS NOT NULL AND %s <> ''%s",
		d.QuoteIdent(col.Name), d.QuoteIdent(detail.Table.Name),
		d.QuoteIdent(col.Name), d.QuoteIdent(col.Name),
		drivers.LimitSuffix(d, qualitySampleCap, false))
	rows, err := db.QueryContext(ctx, sqlText)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var v any
		if err := rows.Scan(&v); err != nil {
			return 0, 0, err
		}
		text, _ := cellText(v)
		sampled++
		ok := false
		if kind == "email" {
			ok = emailPattern.MatchString(strings.TrimSpace(text))
		} else {
			ok = validPhone(strings.TrimSpace(text))
		}
		if !ok {
			invalid++
		}
	}
	return invalid, sampled, rows.Err()
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case []byte:
		var n int64
		fmt.Sscanf(string(x), "%d", &n)
		return n
	case nil:
		return 0
	default:
		var n int64
		fmt.Sscanf(fmt.Sprintf("%v", x), "%d", &n)
		return n
	}
}

// QualityReportText renders a report as JSON or CSV for download.
func QualityReportText(report model.QualityReport, format string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json":
		data, err := json.MarshalIndent(report, "", "  ")
		return string(data), err
	case "csv":
		var b strings.Builder
		w := csv.NewWriter(&b)
		_ = w.Write([]string{"table", report.Table})
		_ = w.Write([]string{"rowCount", fmt.Sprint(report.RowCount)})
		_ = w.Write([]string{"duplicateGroups", fmt.Sprint(report.DuplicateGroups)})
		_ = w.Write([]string{"duplicateRows", fmt.Sprint(report.DuplicateRows)})
		_ = w.Write([]string{})
		_ = w.Write([]string{"column", "type", "notNull", "nullCount", "nullPct",
			"emptyCount", "patternKind", "invalidCount", "sampledCount", "flags"})
		for _, c := range report.Columns {
			_ = w.Write([]string{c.Column, c.Type, fmt.Sprint(c.NotNull),
				fmt.Sprint(c.NullCount), fmt.Sprintf("%.2f", c.NullPct),
				fmt.Sprint(c.EmptyCount), c.PatternKind, fmt.Sprint(c.InvalidCount),
				fmt.Sprint(c.SampledCount), strings.Join(c.Flags, ";")})
		}
		_ = w.Write([]string{})
		_ = w.Write([]string{"fkColumn", "referencesTable", "referencesColumn", "orphans", "checked"})
		for _, o := range report.Orphans {
			_ = w.Write([]string{o.FromColumn, o.ToTable, o.ToColumn,
				fmt.Sprint(o.Orphans), fmt.Sprint(o.Checked)})
		}
		w.Flush()
		return b.String(), w.Error()
	default:
		return "", fmt.Errorf("unknown report format %q (use json or csv)", format)
	}
}
