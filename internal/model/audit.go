package model

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// Audit hash chain (Community/MIT core, schema v17).
//
// The canonical form hashed for each entry is:
//
//	"dbes-audit-v1\n" followed by length-prefixed fields
//	("<byte-length>:<value>\n") in this order: prevHash, id,
//	profileId, profileName, table, kind, affected, sqlPreview,
//	actor, createdAt.
//
// Length-prefixing makes field boundaries unambiguous (no separator
// injection from free-text fields such as sqlPreview). The entry ID
// is included, so storage inserts the row first and fills EntryHash
// inside the same transaction. This function is the single source of
// truth shared by the writer (internal/storage) and verifiers
// (pro/auditexport); changing the format requires a new version
// prefix, never a silent edit.
const auditHashPrefix = "dbes-audit-v1\n"

// AuditEntryHash returns the hex SHA-256 chain hash for e. It reads
// e.PrevHash and every content field, but not e.EntryHash itself.
func AuditEntryHash(e AuditEntry) string {
	var b strings.Builder
	b.WriteString(auditHashPrefix)
	field := func(v string) {
		b.WriteString(strconv.Itoa(len(v)))
		b.WriteByte(':')
		b.WriteString(v)
		b.WriteByte('\n')
	}
	field(e.PrevHash)
	field(strconv.FormatInt(e.ID, 10))
	field(strconv.FormatInt(e.ProfileID, 10))
	field(e.ProfileName)
	field(e.Table)
	field(e.Kind)
	field(strconv.FormatInt(e.Affected, 10))
	field(e.SQLPreview)
	field(e.Actor)
	field(e.CreatedAt)
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
