package model

// Studio Phase 2/3 DTOs (docs/STUDIO_SPEC.md §4.2-§4.4): connection
// favourites/pool status, explorer routines/object properties, bound
// query parameters and per-tab transaction state.

// PoolStatus is the live database/sql pool snapshot for one session.
// Supported is false only when there is no SQL pool to report (the UI
// shows an honest n/a instead of invented numbers).
type PoolStatus struct {
	Supported      bool   `json:"supported"`
	Driver         string `json:"driver"`
	Open           int    `json:"open"`
	InUse          int    `json:"inUse"`
	Idle           int    `json:"idle"`
	WaitCount      int64  `json:"waitCount"`
	WaitDurationMs int64  `json:"waitDurationMs"`
	MaxOpen        int    `json:"maxOpen"`
	Note           string `json:"note"`
}

// RoutineInfo is one function/procedure/trigger from catalog
// introspection. Kind is function|procedure|trigger|aggregate|window|
// package. Table is set for triggers where the catalog exposes it.
type RoutineInfo struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Schema     string `json:"schema"`
	Table      string `json:"table,omitempty"`
	ReturnType string `json:"returnType,omitempty"`
	Language   string `json:"language,omitempty"`
}

// RoutinesResult wraps routine introspection with an honest capability
// note: SQLite has triggers only, for example, and that is stated
// rather than showing empty function/procedure groups as if checked.
type RoutinesResult struct {
	Supported bool          `json:"supported"`
	Driver    string        `json:"driver"`
	Note      string        `json:"note"`
	Routines  []RoutineInfo `json:"routines"`
}

// ObjectProperties is the inspector payload for one table/view: the
// full TableDetail plus size where the driver catalog exposes it.
// SizeBytes is -1 when the driver cannot report it (honest n/a).
type ObjectProperties struct {
	Detail    TableDetail `json:"detail"`
	SizeBytes int64       `json:"sizeBytes"`
	SizeNote  string      `json:"sizeNote"`
}

// ParamValue is one prompted query parameter value. Named parameters
// are written :name in SQL; positional ones are bare ?. Values are
// always sent to the driver as bound arguments — never interpolated
// into the SQL text. Type is text|number|bool|date and only guides
// typed conversion; IsNull binds SQL NULL.
type ParamValue struct {
	Name     string `json:"name"`     // "name" for :name, "?1" for positional
	Position int    `json:"position"` // 1-based for positional, 0 for named
	Type     string `json:"type"`
	Value    string `json:"value"`
	IsNull   bool   `json:"isNull"`
}

// TxState is the visible transaction state of one SQL Studio tab.
// Note carries the driver DDL-transaction honesty matrix line
// (implicit-commit drivers never promise atomic DDL rollback).
type TxState struct {
	Active      bool   `json:"active"`
	SessionID   string `json:"sessionId"`
	TabID       string `json:"tabId"`
	ProfileID   int64  `json:"profileId"`
	ProfileName string `json:"profileName"`
	Driver      string `json:"driver"`
	ReadOnly    bool   `json:"readOnly"`
	StartedAt   string `json:"startedAt,omitempty"`
	Statements  int    `json:"statements"`
	Note        string `json:"note"`
}
