package phase9

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"dbquickbrowser/internal/model"
)

// SQL notebook (Phase 9): .dbqnb JSON files of sql/markdown/chart
// cells. Cell execution reuses the existing RunQuery binding from the
// frontend; this package only validates, persists and exports.

// NotebookExtension is the notebook file extension.
const NotebookExtension = ".dbqnb"

const maxNotebookCells = 500

// ValidateNotebook checks structure and normalises defaults
// (version, cell kinds, chart types). It returns a cleaned copy.
func ValidateNotebook(nb model.Notebook) (model.Notebook, error) {
	if nb.Version == 0 {
		nb.Version = 1
	}
	if nb.Version != 1 {
		return nb, fmt.Errorf("unsupported notebook version %d", nb.Version)
	}
	nb.Title = strings.TrimSpace(nb.Title)
	if nb.Title == "" {
		nb.Title = "Untitled notebook"
	}
	if len(nb.Cells) > maxNotebookCells {
		return nb, fmt.Errorf("notebook has too many cells (%d, max %d)", len(nb.Cells), maxNotebookCells)
	}
	if nb.Cells == nil {
		nb.Cells = []model.NotebookCell{}
	}
	seen := map[string]bool{}
	for i := range nb.Cells {
		cell := &nb.Cells[i]
		cell.ID = strings.TrimSpace(cell.ID)
		if cell.ID == "" {
			cell.ID = fmt.Sprintf("cell-%d", i+1)
		}
		if seen[cell.ID] {
			return nb, fmt.Errorf("duplicate cell id %q", cell.ID)
		}
		seen[cell.ID] = true
		cell.Kind = strings.ToLower(strings.TrimSpace(cell.Kind))
		switch cell.Kind {
		case "sql", "markdown":
			cell.ChartType = ""
		case "chart":
			cell.ChartType = strings.ToLower(strings.TrimSpace(cell.ChartType))
			switch cell.ChartType {
			case "":
				cell.ChartType = "bar"
			case "bar", "line", "pie":
			default:
				return nb, fmt.Errorf("cell %s: unknown chart type %q (use bar, line or pie)", cell.ID, cell.ChartType)
			}
		default:
			return nb, fmt.Errorf("cell %s: unknown kind %q (use sql, markdown or chart)", cell.ID, cell.Kind)
		}
	}
	return nb, nil
}

// SaveNotebookFile validates and writes the notebook as indented JSON.
// The path must end in .dbqnb (added when missing). Returns the path
// actually written.
func SaveNotebookFile(path string, nb model.Notebook) (string, error) {
	clean, err := ValidateNotebook(nb)
	if err != nil {
		return "", err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("notebook path is empty")
	}
	if !strings.EqualFold(filepath.Ext(path), NotebookExtension) {
		path += NotebookExtension
	}
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// LoadNotebookFile reads and validates a .dbqnb file.
func LoadNotebookFile(path string) (model.Notebook, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Notebook{}, err
	}
	var nb model.Notebook
	if err := json.Unmarshal(data, &nb); err != nil {
		return model.Notebook{}, fmt.Errorf("invalid notebook file: %w", err)
	}
	return ValidateNotebook(nb)
}

// ExportNotebookHTML renders a self-contained HTML document: markdown
// cells as escaped paragraphs/headings, sql/chart cells as source
// plus their result table (when a result is supplied). All user text
// is HTML-escaped; no scripts, no external assets.
func ExportNotebookHTML(nb model.Notebook, results []model.NotebookCellResult) (string, error) {
	clean, err := ValidateNotebook(nb)
	if err != nil {
		return "", err
	}
	byID := map[string]model.NotebookCellResult{}
	for _, r := range results {
		byID[r.CellID] = r
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>")
	b.WriteString(html.EscapeString(clean.Title))
	b.WriteString("</title>\n<style>body{font-family:system-ui,sans-serif;max-width:900px;margin:2rem auto;padding:0 1rem;line-height:1.5}pre{background:#f4f4f5;padding:1rem;overflow:auto;border-radius:6px}table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid #d4d4d8;padding:.35rem .6rem;text-align:left}.err{color:#b91c1c}.null{color:#71717a;font-style:italic}</style>\n</head>\n<body>\n<h1>")
	b.WriteString(html.EscapeString(clean.Title))
	b.WriteString("</h1>\n")
	for _, cell := range clean.Cells {
		switch cell.Kind {
		case "markdown":
			b.WriteString(renderMarkdownLite(cell.Source))
		case "sql", "chart":
			b.WriteString("<pre><code>")
			b.WriteString(html.EscapeString(cell.Source))
			b.WriteString("</code></pre>\n")
			if cell.Kind == "chart" {
				b.WriteString("<p><em>Chart: " + html.EscapeString(cell.ChartType) + "</em></p>\n")
			}
			if res, ok := byID[cell.ID]; ok {
				if res.Error != "" {
					b.WriteString("<p class=\"err\">" + html.EscapeString(res.Error) + "</p>\n")
				} else if len(res.Columns) > 0 {
					b.WriteString("<table>\n<thead><tr>")
					for _, col := range res.Columns {
						b.WriteString("<th>" + html.EscapeString(col) + "</th>")
					}
					b.WriteString("</tr></thead>\n<tbody>\n")
					for _, row := range res.Rows {
						b.WriteString("<tr>")
						for _, c := range row {
							if c.Kind == "null" {
								b.WriteString("<td class=\"null\">NULL</td>")
							} else {
								b.WriteString("<td>" + html.EscapeString(c.Value) + "</td>")
							}
						}
						b.WriteString("</tr>\n")
					}
					b.WriteString("</tbody></table>\n")
				}
			}
		}
	}
	b.WriteString("</body>\n</html>\n")
	return b.String(), nil
}

// renderMarkdownLite handles headings and paragraphs only — enough
// for notebook notes, with everything escaped.
func renderMarkdownLite(src string) string {
	var b strings.Builder
	for _, block := range strings.Split(strings.TrimSpace(src), "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		switch {
		case strings.HasPrefix(block, "### "):
			b.WriteString("<h3>" + html.EscapeString(strings.TrimSpace(block[4:])) + "</h3>\n")
		case strings.HasPrefix(block, "## "):
			b.WriteString("<h2>" + html.EscapeString(strings.TrimSpace(block[3:])) + "</h2>\n")
		case strings.HasPrefix(block, "# "):
			b.WriteString("<h1>" + html.EscapeString(strings.TrimSpace(block[2:])) + "</h1>\n")
		default:
			b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(block), "\n", "<br>") + "</p>\n")
		}
	}
	return b.String()
}
