// Commercial / source-available — see ../LICENSE. Not MIT.
package auditexport

import "regexp"

// Redaction for exported SQL previews. Secret patterns are ALWAYS
// redacted in every export format, licence option or not: an audit
// preview should never have contained a raw secret (previews mask
// params), but exports leave the machine, so they are scrubbed again
// as defence in depth. SQL string-literal redaction is optional
// (Options.RedactLiterals) because literals are often the evidence.

var (
	// Authorization: Bearer <token> / bearer <token>
	bearerRe = regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._\-+/=]{8,}`)
	// scheme://user:password@host
	urlCredRe = regexp.MustCompile(`(://[^/\s:@]+):[^/\s@]+@`)
	// password = 'x' | "api_key": "x" | token=x | secret: x ...
	// The value may be single/double quoted or a bare token; a bare
	// "?" placeholder is left alone by the caller-visible result
	// (it becomes *** only when it directly follows a secret key,
	// which is harmless).
	secretAssignRe = regexp.MustCompile(
		`(?i)(["']?\b(?:password|passwd|pwd|passphrase|token|secret|api[_-]?key|access[_-]?key|private[_-]?key|auth[_-]?token|client[_-]?secret)\b["']?\s*[:=]\s*)('(?:[^']|'')*'|"(?:[^"]|"")*"|[^\s,;\)\]]+)`)
	// SQL string literal with '' escaping.
	sqlLiteralRe = regexp.MustCompile(`'(?:[^']|'')*'`)
)

// RedactSecrets scrubs credential-shaped values from s. Always
// applied to exported sqlPreview values.
func RedactSecrets(s string) string {
	s = bearerRe.ReplaceAllString(s, "$1 ***")
	s = urlCredRe.ReplaceAllString(s, "$1:***@")
	s = secretAssignRe.ReplaceAllString(s, "${1}***")
	return s
}

// RedactSQLLiterals replaces SQL single-quoted string literals with
// ? placeholders. Double-quoted text is left alone (identifiers in
// standard SQL); dollar-quoted PostgreSQL strings are not handled.
func RedactSQLLiterals(s string) string {
	return sqlLiteralRe.ReplaceAllString(s, "?")
}

// redactPreview applies the export redaction policy to one preview.
func redactPreview(s string, literals bool) string {
	s = RedactSecrets(s)
	if literals {
		s = RedactSQLLiterals(s)
	}
	return s
}
