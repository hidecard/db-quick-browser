package phase9

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
)

// Geo preview + vector similarity row fetching (Phase 9). Both are
// SELECT-only with capped scans; the caps are reported in the result.

func findColumn(detail model.TableDetail, name string) (model.ColumnInfo, error) {
	for _, c := range detail.Columns {
		if strings.EqualFold(c.Name, name) {
			return c, nil
		}
	}
	return model.ColumnInfo{}, model.NewError("unknown_column",
		"Column not found: "+name, "", false)
}

// GetGeoPreview reads up to limit non-NULL values from a geometry /
// WKT / GeoJSON column and parses them for offline SVG rendering.
// PostgreSQL geometry/geography columns go through ST_AsText; every
// other column is read as raw text.
func GetGeoPreview(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, column string, limit int) (model.GeoPreview, error) {
	col, err := findColumn(detail, column)
	if err != nil {
		return model.GeoPreview{}, err
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	expr := d.QuoteIdent(col.Name)
	method := "Raw column text parsed as WKT/GeoJSON in Go."
	typ := strings.ToLower(col.Type)
	if d.Name() == "postgres" && (strings.Contains(typ, "geometry") || strings.Contains(typ, "geography")) {
		expr = "ST_AsText(" + expr + ")"
		method = "PostGIS ST_AsText, parsed as WKT in Go."
	}
	selectCols := make([]string, 0, len(detail.KeyColumns)+1)
	for _, k := range detail.KeyColumns {
		selectCols = append(selectCols, d.QuoteIdent(k))
	}
	selectCols = append(selectCols, expr)
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE %s IS NOT NULL%s",
		strings.Join(selectCols, ", "), d.QuoteIdent(detail.Table.Name),
		d.QuoteIdent(col.Name), drivers.LimitSuffix(d, limit, false))
	rows, err := db.QueryContext(ctx, sqlText)
	if err != nil {
		return model.GeoPreview{}, err
	}
	defer rows.Close()
	preview := model.GeoPreview{
		Table: detail.Table.Name, Column: col.Name,
		Rows: []model.GeoRow{}, Method: method,
	}
	var geoms []model.GeoGeometry
	for rows.Next() {
		vals := make([]any, len(selectCols))
		ptrs := make([]any, len(selectCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return preview, err
		}
		preview.Scanned++
		raw, _ := cellText(vals[len(vals)-1])
		geom, perr := ParseGeometry(raw)
		if perr != nil {
			preview.Skipped++
			continue
		}
		geoms = append(geoms, geom)
		preview.Rows = append(preview.Rows, model.GeoRow{
			RowKey:   keyValuesFrom(detail.KeyColumns, vals[:len(detail.KeyColumns)]),
			Geometry: geom,
			Raw:      truncateRunes(raw, 200),
		})
	}
	if err := rows.Err(); err != nil {
		return preview, err
	}
	if bb, ok := GeometryBBox(geoms); ok {
		preview.BBox = &bb
	}
	return preview, nil
}

const maxVectorScan = 5000

// VectorSimilarity ranks rows by distance to the query vector,
// computed in Go over at most 5000 scanned rows (reported honestly).
// Works on any dialect where the column text parses as "[...]".
func VectorSimilarity(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, req model.VectorSimilarityRequest) (model.VectorSimilarityResult, error) {
	start := time.Now()
	col, err := findColumn(detail, req.Column)
	if err != nil {
		return model.VectorSimilarityResult{}, err
	}
	metric := strings.ToLower(strings.TrimSpace(req.Metric))
	if metric == "" {
		metric = "cosine"
	}
	if metric != "cosine" && metric != "l2" {
		return model.VectorSimilarityResult{}, model.NewError("validation",
			"Metric must be cosine or l2", "", false)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}

	var query []float64
	if strings.TrimSpace(req.QueryVector) != "" {
		query, err = ParseVector(req.QueryVector)
		if err != nil {
			return model.VectorSimilarityResult{}, model.NewError("validation",
				"Query vector does not parse: "+err.Error(), "", false)
		}
	} else if len(req.ReferenceKey) > 0 {
		query, err = referenceVector(ctx, db, d, detail, col, req.ReferenceKey)
		if err != nil {
			return model.VectorSimilarityResult{}, err
		}
	} else {
		return model.VectorSimilarityResult{}, model.NewError("validation",
			"Give a query vector or a reference row key", "", false)
	}

	selectCols := make([]string, 0, len(detail.KeyColumns)+1)
	for _, k := range detail.KeyColumns {
		selectCols = append(selectCols, d.QuoteIdent(k))
	}
	// Cast to text where the dialect needs it (pgvector's text form
	// is already "[...]"; ::text makes that explicit and safe).
	expr := d.QuoteIdent(col.Name)
	if d.Name() == "postgres" {
		expr += "::text"
	}
	selectCols = append(selectCols, expr)
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE %s IS NOT NULL%s",
		strings.Join(selectCols, ", "), d.QuoteIdent(detail.Table.Name),
		d.QuoteIdent(col.Name), drivers.LimitSuffix(d, maxVectorScan+1, false))
	rows, err := db.QueryContext(ctx, sqlText)
	if err != nil {
		return model.VectorSimilarityResult{}, err
	}
	defer rows.Close()

	res := model.VectorSimilarityResult{
		Table: detail.Table.Name, Column: col.Name, Metric: metric,
		Dimensions: len(query), Matches: []model.VectorMatch{},
		Method: fmt.Sprintf("Distances computed in Go over at most %d rows; "+
			"values that do not parse as %d-dimension vectors are skipped.",
			maxVectorScan, len(query)),
	}
	for rows.Next() {
		vals := make([]any, len(selectCols))
		ptrs := make([]any, len(selectCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return res, err
		}
		if res.RowsScanned >= maxVectorScan {
			res.Truncated = true
			break
		}
		res.RowsScanned++
		raw, _ := cellText(vals[len(vals)-1])
		vec, perr := ParseVector(raw)
		if perr != nil || len(vec) != len(query) {
			res.Skipped++
			continue
		}
		dist, derr := VectorDistance(metric, query, vec)
		if derr != nil {
			res.Skipped++
			continue
		}
		res.Matches = append(res.Matches, model.VectorMatch{
			RowKey:   keyValuesFrom(detail.KeyColumns, vals[:len(detail.KeyColumns)]),
			Distance: dist,
			Preview:  truncateRunes(raw, 120),
		})
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	sort.SliceStable(res.Matches, func(i, j int) bool {
		return res.Matches[i].Distance < res.Matches[j].Distance
	})
	if len(res.Matches) > limit {
		res.Matches = res.Matches[:limit]
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// referenceVector loads the vector of the row identified by key.
// Key columns are whitelisted against the table detail and values
// are type-converted before binding.
func referenceVector(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, col model.ColumnInfo, key []model.KeyValue) ([]float64, error) {
	var preds []string
	var args []any
	for _, kv := range key {
		keyCol, err := findColumn(detail, kv.Column)
		if err != nil {
			return nil, err
		}
		converted, err := mutate.ConvertValue(d, keyCol, kv.Value)
		if err != nil {
			return nil, model.NewError("validation",
				"Reference key value for "+kv.Column+" is invalid: "+err.Error(), "", false)
		}
		preds = append(preds, d.QuoteIdent(keyCol.Name)+" = "+d.Placeholder(len(args)+1))
		args = append(args, converted)
	}
	expr := d.QuoteIdent(col.Name)
	if d.Name() == "postgres" {
		expr += "::text"
	}
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE %s%s",
		expr, d.QuoteIdent(detail.Table.Name), strings.Join(preds, " AND "),
		drivers.LimitSuffix(d, 1, false))
	var v any
	if err := db.QueryRowContext(ctx, sqlText, args...).Scan(&v); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.NewError("not_found", "Reference row not found", "", false)
		}
		return nil, err
	}
	raw, isNull := cellText(v)
	if isNull {
		return nil, model.NewError("validation", "Reference row vector is NULL", "", false)
	}
	vec, err := ParseVector(raw)
	if err != nil {
		return nil, model.NewError("validation",
			"Reference row value does not parse as a vector: "+err.Error(), "", false)
	}
	return vec, nil
}
