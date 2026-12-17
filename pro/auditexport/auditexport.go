// Package auditexport is the Audit Export & Compliance Professional
// module for Database Engineering Studio.
//
// COMMERCIAL / SOURCE-AVAILABLE — NOT MIT. Use is permitted only with
// a valid Professional licence entitling the "audit-export" feature
// (evaluation excepted). See ../LICENSE. The audit log and its hash
// chain are Community/MIT core (internal/storage, internal/model);
// this module adds chain verification, compliance export bundles,
// redaction and scheduling policy logic on top.
package auditexport

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"dbquickbrowser/internal/edition"
	"dbquickbrowser/internal/model"
)

// FeatureID is the licence feature this module provides.
const FeatureID = "audit-export"

// ModuleID is the edition registry ID of this module.
const ModuleID = "audit-export-module"

// Module implements edition.Module for Audit Export & Compliance.
type Module struct{}

// ID returns the module ID.
func (Module) ID() string { return ModuleID }

// Features returns the Professional features this module provides.
func (Module) Features() []edition.Feature {
	return []edition.Feature{
		{
			ID:          FeatureID,
			Name:        "Audit Export & Compliance",
			Description: "Hash-chained compliance export (HTML/CSV/JSON + signed manifest) with chain verification and scheduled evidence exports",
			Edition:     edition.Professional,
			Since:       "post-v1.0.0",
		},
	}
}

var registerOnce sync.Once

// Register registers the module into edition.Default exactly once;
// repeat calls (app + CLI in one process, tests) are no-ops instead
// of panics. Registration alone entitles nothing: edition.CanUse
// still requires a verified licence. If another module already
// provides the feature, that registration stands.
func Register() {
	registerOnce.Do(func() {
		_ = edition.Default.Register(Module{})
	})
}

// RegisterInto registers the module into a specific registry (tests).
func RegisterInto(r *edition.Registry) error {
	return r.Register(Module{})
}

// Filter narrows an export/preview. It is the model DTO, aliased so
// app/CLI/pro share one shape. Empty fields match everything.
type Filter = model.AuditExportFilter

// ChainResult is the chain verification outcome (model DTO).
type ChainResult = model.AuditChainVerification

// parseBound parses a filter From/To value: RFC3339, or a YYYY-MM-DD
// date (UTC). A date-only upper bound is returned as the exclusive
// start of the next day so the whole named day is included.
func parseBound(v string, upper bool) (time.Time, bool, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, false, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true, nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		if upper {
			t = t.AddDate(0, 0, 1)
		}
		return t, true, nil
	}
	return time.Time{}, false, fmt.Errorf(
		"audit filter: %q is not an RFC3339 timestamp or YYYY-MM-DD date", v)
}

// ValidateFilter checks the filter's date bounds parse and are ordered.
func ValidateFilter(f Filter) error {
	from, hasFrom, err := parseBound(f.From, false)
	if err != nil {
		return err
	}
	to, hasTo, err := parseBound(f.To, true)
	if err != nil {
		return err
	}
	// RFC3339 To is inclusive (from == to is a valid instant); a
	// date-only To was widened to the exclusive next midnight, so
	// from == that bound is an empty range.
	if hasFrom && hasTo && (from.After(to) ||
		(from.Equal(to) && !strings.Contains(f.To, "T"))) {
		return fmt.Errorf("audit filter: from (%s) is after to (%s)", f.From, f.To)
	}
	return nil
}

// ApplyFilter returns the entries matching f, preserving order.
// ProfileName/Actor/Kind match exactly, case-insensitively. Entries
// whose CreatedAt does not parse are excluded when a date bound is
// set (they cannot be proven inside the range).
func ApplyFilter(entries []model.AuditEntry, f Filter) ([]model.AuditEntry, error) {
	if err := ValidateFilter(f); err != nil {
		return nil, err
	}
	from, hasFrom, _ := parseBound(f.From, false)
	to, hasTo, _ := parseBound(f.To, true)
	// RFC3339 upper bounds are inclusive; date-only bounds were
	// already widened to the exclusive next midnight by parseBound.
	toInclusive := hasTo && strings.Contains(f.To, "T")
	match := func(want, got string) bool {
		return strings.TrimSpace(want) == "" || strings.EqualFold(strings.TrimSpace(want), got)
	}
	out := []model.AuditEntry{}
	for _, e := range entries {
		if !match(f.ProfileName, e.ProfileName) || !match(f.Actor, e.Actor) || !match(f.Kind, e.Kind) {
			continue
		}
		if hasFrom || hasTo {
			t, err := time.Parse(time.RFC3339, e.CreatedAt)
			if err != nil {
				continue
			}
			if hasFrom && t.Before(from) {
				continue
			}
			if hasTo && (t.After(to) || (!toInclusive && !t.Before(to))) {
				continue
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// VerifyChain verifies the hash chain over entries (expected
// ascending by ID, as storage.ListAllAuditAscending returns; a copy
// is sorted defensively).
//
// Honesty rules:
//   - Entries with an empty EntryHash before the first hashed entry
//     are "pre-chain" (written before schema v17). They cannot be
//     verified and are counted, never silently treated as verified.
//   - The chain starts at the first hashed entry, whose PrevHash
//     must be empty. Every later entry must link to its predecessor
//     (PrevHash == previous EntryHash) and recompute to its stored
//     EntryHash; a gap, deletion, reorder or field edit breaks this.
//   - An unhashed entry after the chain has started is a break.
//   - Valid is true only when at least one chained entry verifies
//     end-to-end (or the log is empty). An all-pre-chain log is
//     Valid=false with BrokenEntryID 0: nothing is proven tampered,
//     but nothing is proven intact either.
func VerifyChain(entries []model.AuditEntry) ChainResult {
	sorted := make([]model.AuditEntry, len(entries))
	copy(sorted, entries)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	res := ChainResult{Total: len(sorted)}
	if len(sorted) == 0 {
		res.Valid = true
		res.Message = "Audit log is empty; nothing to verify."
		return res
	}
	// Count first, so counts describe the whole log even when the
	// chain turns out to be broken part-way through.
	seenHash := false
	for _, e := range sorted {
		switch {
		case e.EntryHash != "":
			res.Chained++
			seenHash = true
		case !seenHash:
			res.PreChain++
		}
	}
	started := false
	var prev model.AuditEntry
	for i, e := range sorted {
		if i > 0 && e.ID == sorted[i-1].ID {
			res.BrokenEntryID = e.ID
			res.Message = fmt.Sprintf("Duplicate audit entry id %d; the log has been altered or corrupted.", e.ID)
			return res
		}
		if e.EntryHash == "" {
			if started {
				res.BrokenEntryID = e.ID
				res.Message = fmt.Sprintf(
					"Entry %d has no hash but follows chained entries; it was inserted or its hash was stripped.", e.ID)
				return res
			}
			continue
		}
		if !started {
			started = true
			if e.PrevHash != "" {
				res.BrokenEntryID = e.ID
				res.Message = fmt.Sprintf(
					"First chained entry %d points at a missing predecessor; earlier chained entries were deleted.", e.ID)
				return res
			}
		} else if e.PrevHash != prev.EntryHash {
			res.BrokenEntryID = e.ID
			res.Message = fmt.Sprintf(
				"Entry %d does not link to entry %d; entries were deleted, reordered or altered.", e.ID, prev.ID)
			return res
		}
		if model.AuditEntryHash(e) != e.EntryHash {
			res.BrokenEntryID = e.ID
			res.Message = fmt.Sprintf(
				"Entry %d hash does not recompute; its contents were altered after it was recorded.", e.ID)
			return res
		}
		prev = e
	}
	if res.Chained == 0 {
		res.Message = fmt.Sprintf(
			"All %d entries predate hash chaining (pre-v17) and cannot be verified. New entries are chained from now on.",
			res.PreChain)
		return res
	}
	res.Valid = true
	if res.PreChain > 0 {
		res.Message = fmt.Sprintf(
			"Hash chain intact for %d chained entries. %d pre-chain entries (before hash chaining was introduced) cannot be verified.",
			res.Chained, res.PreChain)
	} else {
		res.Message = fmt.Sprintf("Hash chain intact: all %d entries verified.", res.Chained)
	}
	return res
}
