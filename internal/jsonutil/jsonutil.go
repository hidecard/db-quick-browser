// Package jsonutil validates one JSON text for the JSON tool:
// syntax check with the byte-offset position of the first error, plus
// the 2-space-indented and minified forms. Input is capped at 1 MB so
// a pasted blob cannot flood the Wails bridge on the way back.
package jsonutil

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"dbquickbrowser/internal/model"
)

// MaxSize is the input cap in bytes (1 MB).
const MaxSize = 1 << 20

// Validate checks text as a single JSON value. Formatted/Minified are
// produced with json.Indent/json.Compact on the original bytes, so
// key order and number literals are preserved exactly.
func Validate(text string) model.ValidateJSONResult {
	result := model.ValidateJSONResult{Size: len(text)}
	if len(text) > MaxSize {
		result.Error = fmt.Sprintf(
			"JSON is %d bytes — over the 1 MB (%d bytes) limit",
			len(text), MaxSize)
		return result
	}
	if strings.TrimSpace(text) == "" {
		result.Error = "JSON is empty"
		return result
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		result.Error = err.Error()
		var syntaxErr *json.SyntaxError
		switch {
		case errors.As(err, &syntaxErr):
			// Offset is the 1-based byte offset of the error.
			result.Position = int(syntaxErr.Offset)
		case errors.Is(err, io.ErrUnexpectedEOF):
			// Truncated input: the error is at the end.
			result.Position = len(text)
		}
		return result
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, []byte(text), "", "  "); err != nil {
		// Unreachable after a successful Unmarshal; report rather
		// than claim validity without the formatted form.
		result.Error = err.Error()
		return result
	}
	var minified bytes.Buffer
	if err := json.Compact(&minified, []byte(text)); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Valid = true
	result.Formatted = formatted.String()
	result.Minified = minified.String()
	return result
}
