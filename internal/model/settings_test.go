package model

import "testing"

func TestNormalizeMonitoringSettings(t *testing.T) {
	// Missing fields (old stored settings) get defaults.
	s := NormalizeSettings(Settings{})
	if s.LongQueryThresholdSec != 30 || s.SizeSnapshotHours != 24 {
		t.Fatalf("defaults = %d/%d", s.LongQueryThresholdSec, s.SizeSnapshotHours)
	}
	// Explicit off (-1) survives; out-of-range values clamp.
	s = NormalizeSettings(Settings{LongQueryThresholdSec: 999999, SizeSnapshotHours: -1})
	if s.LongQueryThresholdSec != 86400 || s.SizeSnapshotHours != -1 {
		t.Fatalf("clamped = %d/%d", s.LongQueryThresholdSec, s.SizeSnapshotHours)
	}
	s = NormalizeSettings(Settings{LongQueryThresholdSec: 5, SizeSnapshotHours: 9999})
	if s.LongQueryThresholdSec != 5 || s.SizeSnapshotHours != 720 {
		t.Fatalf("kept/clamped = %d/%d", s.LongQueryThresholdSec, s.SizeSnapshotHours)
	}
}
