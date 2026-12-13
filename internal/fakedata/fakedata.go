// Package fakedata generates realistic fake rows for one table:
// generator inference from column name/type (Myanmar names/cities,
// emails, phones, money, dates, ...), seeded determinism (same seed
// + plans + count => same rows), a 10-row preview, and insertion in
// one transaction with progress and cancellation.
//
// Safety rules: the table/columns come from schema introspection
// (identifier whitelist) and are quoted per dialect; every value is a
// bound parameter. Primary-key/auto-increment columns are skipped by
// inference. Foreign-key columns sample existing parent-key values
// (never invent keys that would violate the constraint); an empty
// parent table is a clear error, not a constraint failure mid-insert.
// Enum columns use the plan's values, the MySQL enum type's values,
// or distinct existing values. Read-only sessions are rejected
// before anything is inserted.
package fakedata

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
)

// MaxCount caps one generation job.
const MaxCount = 100000

const (
	previewRows   = 10
	fkSampleCap   = 1000
	enumSampleCap = 100
	maxParams     = 30000 // stay under PG 65535 / SQLite 32766 limits
	maxChunkRows  = 500
)

// ProgressFunc receives cumulative inserted rows and the total.
type ProgressFunc func(done, total int)

// resolvedColumn is one column with its final plan and any sampled
// values (FK parent keys / enum choices from the database).
type resolvedColumn struct {
	col     model.ColumnInfo
	plan    model.FakeColumnPlan
	unique  bool
	fk      *model.FKInfo
	samples []any // FK parent values (raw bind values)
}

// Preview resolves plans (inference + FK/enum sampling) and returns
// up to 10 generated rows without inserting anything. It works on
// read-only sessions. Count may be 0 (preview before choosing a
// count); the preview is the first rows Generate would insert for
// the same seed and plans.
func Preview(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.FakeRequest) (model.FakePreview, error) {
	return PreviewWithLocale(ctx, db, d, detail, req, nil)
}

// PreviewWithLocale is Preview with a faker-plugin locale (nil =
// built-in Myanmar).
func PreviewWithLocale(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.FakeRequest, locale *LocaleData) (model.FakePreview, error) {
	if err := validateCount(req.Count, true); err != nil {
		return model.FakePreview{}, err
	}
	cols, err := resolvePlans(ctx, db, d, detail, req)
	if err != nil {
		return model.FakePreview{}, err
	}
	n := previewRows
	if req.Count > 0 && req.Count < n {
		n = req.Count
	}
	rows, err := generateRows(d, cols, req.Seed, n, req.Count, locale)
	if err != nil {
		return model.FakePreview{}, err
	}
	preview := model.FakePreview{
		Table:   detail.Table.Name,
		Columns: make([]string, len(cols)),
		Plans:   make([]model.FakeColumnPlan, len(cols)),
		Rows:    make([][]string, len(rows)),
	}
	for i, rc := range cols {
		preview.Columns[i] = rc.col.Name
		preview.Plans[i] = rc.plan
	}
	for i, row := range rows {
		preview.Rows[i] = make([]string, len(row))
		for j, cell := range row {
			preview.Rows[i][j] = cell.display
		}
	}
	return preview, nil
}

// Generate inserts req.Count fake rows in one transaction, in
// multi-row VALUES chunks, reporting progress after each chunk.
// Cancelling ctx rolls everything back. Read-only sessions are
// rejected before any SQL runs.
func Generate(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.FakeRequest, readOnly bool,
	progress ProgressFunc) (model.FakeResult, error) {
	return GenerateWithLocale(ctx, db, d, detail, req, readOnly, progress, nil)
}

// GenerateWithLocale is Generate with a faker-plugin locale (nil =
// built-in Myanmar).
func GenerateWithLocale(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.FakeRequest, readOnly bool,
	progress ProgressFunc, locale *LocaleData) (model.FakeResult, error) {
	if readOnly {
		return model.FakeResult{}, model.NewError("read_only",
			"This connection is read-only — fake-data generation is disabled",
			"", false)
	}
	if err := validateCount(req.Count, false); err != nil {
		return model.FakeResult{}, err
	}
	cols, err := resolvePlans(ctx, db, d, detail, req)
	if err != nil {
		return model.FakeResult{}, err
	}
	rows, err := generateRows(d, cols, req.Seed, req.Count, req.Count, locale)
	if err != nil {
		return model.FakeResult{}, err
	}

	start := time.Now()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return model.FakeResult{}, err
	}
	defer tx.Rollback() // no-op after Commit

	insertCols := make([]resolvedColumn, 0, len(cols))
	for _, rc := range cols {
		if rc.plan.Generator != GenSkip {
			insertCols = append(insertCols, rc)
		}
	}
	done := 0
	for done < len(rows) {
		if err := ctx.Err(); err != nil {
			return model.FakeResult{}, err
		}
		chunk := chunkSize(len(insertCols), len(rows)-done)
		if err := insertChunk(ctx, tx, d, detail.Table.Name,
			cols, insertCols, rows[done:done+chunk]); err != nil {
			return model.FakeResult{}, err
		}
		done += chunk
		if progress != nil {
			progress(done, len(rows))
		}
	}
	if err := tx.Commit(); err != nil {
		return model.FakeResult{}, err
	}
	return model.FakeResult{
		Inserted:   done,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

func validateCount(count int, allowZero bool) error {
	if count < 0 || (count == 0 && !allowZero) {
		return model.NewError("invalid_fake_request",
			"Row count must be at least 1", "", false)
	}
	if count > MaxCount {
		return model.NewError("invalid_fake_request",
			fmt.Sprintf("Row count is capped at %d per generation", MaxCount),
			"", false)
	}
	return nil
}

// chunkSize bounds one INSERT by rows and by total bind parameters
// (PostgreSQL allows 65535, SQLite 32766; 30000 is safe for both and
// for MySQL packet limits at these value sizes).
func chunkSize(columns, remaining int) int {
	if columns == 0 {
		// All-skip rows insert one DEFAULT VALUES row at a time.
		return 1
	}
	n := maxParams / columns
	if n > maxChunkRows {
		n = maxChunkRows
	}
	if n < 1 {
		n = 1
	}
	if n > remaining {
		n = remaining
	}
	return n
}

// insertChunk executes one multi-row INSERT. cols is every column
// (for row indexing), insertCols the non-skip subset actually bound.
func insertChunk(ctx context.Context, tx *sql.Tx, d drivers.Dialect,
	table string, cols, insertCols []resolvedColumn, rows [][]cell) error {
	if len(insertCols) == 0 {
		// Every column skipped: let the database fill defaults.
		stmt := "INSERT INTO " + d.QuoteIdent(table) + " DEFAULT VALUES"
		if d.Name() == "mysql" {
			stmt = "INSERT INTO " + d.QuoteIdent(table) + " () VALUES ()"
		}
		_, err := tx.ExecContext(ctx, stmt)
		return err
	}
	indexByName := map[string]int{}
	for i, rc := range cols {
		indexByName[rc.col.Name] = i
	}
	var b strings.Builder
	b.WriteString("INSERT INTO ")
	b.WriteString(d.QuoteIdent(table))
	b.WriteString(" (")
	for i, rc := range insertCols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(d.QuoteIdent(rc.col.Name))
	}
	b.WriteString(") VALUES ")
	args := make([]any, 0, len(rows)*len(insertCols))
	param := 0
	for r, row := range rows {
		if r > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(")
		for i, rc := range insertCols {
			if i > 0 {
				b.WriteString(", ")
			}
			param++
			b.WriteString(d.Placeholder(param))
			args = append(args, row[indexByName[rc.col.Name]].bind)
		}
		b.WriteString(")")
	}
	_, err := tx.ExecContext(ctx, b.String(), args...)
	return err
}

// cell is one generated value: display string for preview, typed bind
// value for insertion.
type cell struct {
	display string
	bind    any
}

// generateRows produces count rows deterministically from the seed.
// Each column gets its own RNG stream derived from the seed and its
// position, so changing one column's generator does not reshuffle
// every other column.
// total is the full generation count for uniqueness capacity checks;
// 0 means previewing before a count was chosen (no capacity error,
// sampled values simply cycle in the preview).
func generateRows(d drivers.Dialect, cols []resolvedColumn,
	seed int64, count, total int, locale *LocaleData) ([][]cell, error) {
	gens := make([]*generator, len(cols))
	fkOrder := make([][]int, len(cols)) // shuffled sample indexes (unique FK)
	for i, rc := range cols {
		// #nosec G404 G115 -- seeded fake-data generation must be
		// deterministic; the seed bit pattern is the input, and no
		// security decision depends on this randomness.
		rng := rand.New(rand.NewPCG(
			uint64(seed)+uint64(i)*0x9E3779B97F4A7C15,  // #nosec G115
			uint64(seed)^0xA0761D6478BD642F+uint64(i))) // #nosec G115
		gens[i] = &generator{
			rng: rng, col: rc.col, plan: rc.plan, unique: rc.unique,
			locale: locale,
		}
		if rc.plan.Generator == GenFK && rc.unique && len(rc.samples) > 0 {
			if total > len(rc.samples) {
				return nil, model.NewError("invalid_fake_request",
					fmt.Sprintf("Column %s is unique and references %s, which has only %d distinct values — cannot generate %d rows",
						rc.col.Name, rc.fk.ToTable, len(rc.samples), total),
					"", false)
			}
			order := make([]int, len(rc.samples))
			for j := range order {
				order[j] = j
			}
			rng.Shuffle(len(order), func(a, b int) {
				order[a], order[b] = order[b], order[a]
			})
			fkOrder[i] = order
		}
		if rc.plan.Generator == GenEnum && rc.unique &&
			total > len(rc.plan.EnumValues) {
			return nil, model.NewError("invalid_fake_request",
				fmt.Sprintf("Column %s is unique with only %d enum values — cannot generate %d rows",
					rc.col.Name, len(rc.plan.EnumValues), total),
				"", false)
		}
	}

	rows := make([][]cell, count)
	for seq := 0; seq < count; seq++ {
		row := make([]cell, len(cols))
		for i, rc := range cols {
			switch rc.plan.Generator {
			case GenSkip:
				row[i] = cell{display: "", bind: nil}
			case GenFK:
				var sample any
				if fkOrder[i] != nil {
					sample = rc.samples[fkOrder[i][seq%len(fkOrder[i])]]
				} else {
					sample = rc.samples[gens[i].rng.IntN(len(rc.samples))]
				}
				row[i] = cell{display: sampleText(sample), bind: sample}
			default:
				display := gens[i].value(seq)
				if rc.plan.Generator == GenEnum && rc.unique &&
					len(rc.plan.EnumValues) > 0 {
					// Distinct values in order: no collisions.
					display = rc.plan.EnumValues[seq%len(rc.plan.EnumValues)]
				}
				bind, err := mutate.ConvertValue(d, rc.col,
					model.CellValue{Value: display})
				if err != nil {
					return nil, err
				}
				row[i] = cell{display: display, bind: bind}
			}
		}
		rows[seq] = row
	}
	return rows, nil
}

func sampleText(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(value)
	case string:
		return value
	case time.Time:
		return value.Format("2006-01-02 15:04:05")
	default:
		return fmt.Sprintf("%v", value)
	}
}

// resolvePlans merges explicit plans over inference, validates them
// against the introspected columns (whitelist), rewrites FK columns
// to GenFK with sampled parent values, and fills enum values from
// the type or from distinct existing values.
func resolvePlans(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.FakeRequest) ([]resolvedColumn, error) {
	if detail.Table.Type == "view" {
		return nil, model.NewError("invalid_fake_request",
			"Cannot generate rows for a view — pick a table", "", false)
	}
	if len(detail.Columns) == 0 {
		return nil, model.NewError("invalid_fake_request",
			"Table "+detail.Table.Name+" has no columns", "", false)
	}
	explicit := map[string]model.FakeColumnPlan{}
	known := map[string]bool{}
	for _, col := range detail.Columns {
		known[col.Name] = true
	}
	for _, plan := range req.Columns {
		if !known[plan.Column] {
			return nil, model.NewError("invalid_fake_request",
				"Unknown column in fake-data plan: "+plan.Column, "", false)
		}
		if _, dup := explicit[plan.Column]; dup {
			return nil, model.NewError("invalid_fake_request",
				"Duplicate fake-data plan for column: "+plan.Column, "", false)
		}
		explicit[plan.Column] = plan
	}
	fkByColumn := map[string]model.FKInfo{}
	for _, fk := range detail.ForeignKeys {
		if _, exists := fkByColumn[fk.FromColumn]; !exists {
			fkByColumn[fk.FromColumn] = fk
		}
	}
	uniqueColumns := singleColumnUniques(detail)

	cols := make([]resolvedColumn, 0, len(detail.Columns))
	for _, col := range detail.Columns {
		plan, hasExplicit := explicit[col.Name]
		if !hasExplicit || plan.Generator == "" {
			plan = model.FakeColumnPlan{
				Column:    col.Name,
				Generator: InferGenerator(col),
			}
			if plan.Generator == GenEnum {
				plan.EnumValues = parseMySQLEnum(
					strings.ToLower(strings.TrimSpace(col.Type)))
			}
		}
		plan.Generator = strings.ToLower(strings.TrimSpace(plan.Generator))
		if !knownGenerators[plan.Generator] {
			return nil, model.NewError("invalid_fake_request",
				fmt.Sprintf("Unknown generator %q for column %s",
					plan.Generator, col.Name), "", false)
		}
		rc := resolvedColumn{
			col: col, plan: plan, unique: uniqueColumns[col.Name],
		}
		if fk, isFK := fkByColumn[col.Name]; isFK {
			fkCopy := fk
			rc.fk = &fkCopy
			// FK columns always sample real parent keys (unless
			// explicitly skipped or given explicit enum values):
			// invented keys would violate the constraint.
			if plan.Generator != GenSkip &&
				!(plan.Generator == GenEnum && len(plan.EnumValues) > 0) {
				rc.plan.Generator = GenFK
				rc.plan.EnumValues = nil
			}
		}
		switch rc.plan.Generator {
		case GenFK:
			if rc.fk == nil {
				return nil, model.NewError("invalid_fake_request",
					"Column "+col.Name+" has no foreign key to sample from",
					"", false)
			}
			samples, err := sampleColumn(ctx, db, d,
				rc.fk.ToTable, rc.fk.ToColumn, fkSampleCap)
			if err != nil {
				return nil, err
			}
			if len(samples) == 0 {
				return nil, model.NewError("invalid_fake_request",
					fmt.Sprintf("Cannot generate %s: parent table %s is empty — add rows to %s first (or skip the column)",
						col.Name, rc.fk.ToTable, rc.fk.ToTable),
					"", false)
			}
			rc.samples = samples
		case GenEnum:
			if len(rc.plan.EnumValues) == 0 {
				if values := parseMySQLEnum(
					strings.ToLower(strings.TrimSpace(col.Type))); len(values) > 0 {
					rc.plan.EnumValues = values
				} else {
					samples, err := sampleColumn(ctx, db, d,
						detail.Table.Name, col.Name, enumSampleCap)
					if err != nil {
						return nil, err
					}
					if len(samples) == 0 {
						return nil, model.NewError("invalid_fake_request",
							"Enum column "+col.Name+" has no values to sample — provide enum values or insert a row first",
							"", false)
					}
					for _, sample := range samples {
						rc.plan.EnumValues = append(
							rc.plan.EnumValues, sampleText(sample))
					}
				}
			}
		}
		cols = append(cols, rc)
	}
	return cols, nil
}

// singleColumnUniques returns columns covered by a single-column
// unique index (the PK included; it is normally skipped anyway).
func singleColumnUniques(detail model.TableDetail) map[string]bool {
	unique := map[string]bool{}
	for _, col := range detail.Columns {
		if col.PK {
			unique[col.Name] = true
		}
	}
	for _, ix := range detail.Indexes {
		if ix.Unique && len(ix.Columns) == 1 {
			unique[ix.Columns[0]] = true
		}
	}
	return unique
}

// sampleColumn reads up to cap distinct non-null values of one
// column, ordered so a seed reproduces the same sampling. Table and
// column names come from introspection metadata and are quoted.
func sampleColumn(ctx context.Context, db *sql.DB, d drivers.Dialect,
	table, column string, cap int) ([]any, error) {
	// LIMIT with a bound parameter is not portable (MySQL prepared
	// statements accept it, SQLite/PG too, but cap is our own int).
	stmt := "SELECT DISTINCT " + d.QuoteIdent(column) +
		" FROM " + d.QuoteIdent(table) +
		" WHERE " + d.QuoteIdent(column) + " IS NOT NULL" +
		" ORDER BY " + d.QuoteIdent(column) +
		drivers.LimitSuffix(d, cap, true)
	rows, err := db.QueryContext(ctx, stmt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []any
	for rows.Next() {
		var v any
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		samples = append(samples, v)
	}
	return samples, rows.Err()
}
