package storage

import (
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestSizeSnapshotsRoundTripAndPrune(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if at, err := store.LastSizeSnapshotAt(7); err != nil || !at.IsZero() {
		t.Fatalf("empty last snapshot = %v, %v", at, err)
	}
	point := model.PerfSizePoint{
		CapturedAt: "2026-12-12T00:00:00Z", DatabaseSizeBytes: 4096,
		Tables: []model.PerfTableSize{{Table: "users", Rows: 3, SizeBytes: 2048}},
	}
	if err := store.AddSizeSnapshot(7, "postgres", "shop", point); err != nil {
		t.Fatal(err)
	}
	points, err := store.ListSizeSnapshots(7, 90)
	if err != nil || len(points) != 1 || points[0].DatabaseSizeBytes != 4096 ||
		len(points[0].Tables) != 1 || points[0].Tables[0].Table != "users" {
		t.Fatalf("points = %+v err=%v", points, err)
	}
	if at, _ := store.LastSizeSnapshotAt(7); at.IsZero() {
		t.Fatal("last snapshot time is zero after insert")
	}
	// Other profiles are isolated.
	if other, _ := store.ListSizeSnapshots(8, 90); len(other) != 0 {
		t.Fatalf("profile isolation broken: %+v", other)
	}
	// Retention: newest 200 kept.
	for i := 0; i < sizeSnapshotKeep+5; i++ {
		point.DatabaseSizeBytes = int64(5000 + i)
		if err := store.AddSizeSnapshot(7, "postgres", "shop", point); err != nil {
			t.Fatal(err)
		}
	}
	points, err = store.ListSizeSnapshots(7, 0)
	if err != nil || len(points) != sizeSnapshotKeep {
		t.Fatalf("pruned points = %d err=%v", len(points), err)
	}
	if points[len(points)-1].DatabaseSizeBytes != int64(5000+sizeSnapshotKeep+4) {
		t.Fatalf("newest point = %+v", points[len(points)-1])
	}
}
