package csvimport

import (
	"io"

	"dbquickbrowser/internal/model"
)

// FileRows is a whole data file read through the same sources the
// importer uses (CSV/JSON/Parquet/XLSX), for pipeline sources.
// Nulls[i][j] distinguishes a real NULL (JSON/Parquet) from "".
type FileRows struct {
	Headers   []string
	Rows      [][]string
	Nulls     [][]bool
	Truncated bool
}

// ReadRows reads up to limit data rows (limit <= 0 means the safety
// cap). Header handling matches Preview: JSON keys / Parquet schema
// are headers; CSV uses the header guess.
func ReadRows(path, format string, limit int) (FileRows, error) {
	const capRows = 500000
	if limit <= 0 || limit > capRows {
		limit = capRows
	}
	preview, err := PreviewWithOptions(path, format, "")
	if err != nil {
		return FileRows{}, err
	}
	src, _, err := openSource(path, preview.Format, "", preview.Headers)
	if err != nil {
		return FileRows{}, err
	}
	defer src.close()
	out := FileRows{Headers: preview.Headers, Rows: [][]string{}, Nulls: [][]bool{}}
	first := true
	for {
		cells, err := src.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return FileRows{}, importParseError(preview.Format, err)
		}
		if first && preview.HasHeader && preview.Format != "json" && preview.Format != "parquet" {
			first = false
			continue // header row
		}
		first = false
		if len(out.Rows) >= limit {
			out.Truncated = true
			break
		}
		row := make([]string, len(preview.Headers))
		nulls := make([]bool, len(preview.Headers))
		for i := range row {
			if i < len(cells) {
				row[i] = cells[i].text
				nulls[i] = cells[i].isNull
			} else {
				nulls[i] = true
			}
		}
		out.Rows = append(out.Rows, row)
		out.Nulls = append(out.Nulls, nulls)
	}
	if len(out.Headers) == 0 {
		return FileRows{}, model.NewError("invalid_import", "The file has no columns", path, false)
	}
	return out, nil
}
