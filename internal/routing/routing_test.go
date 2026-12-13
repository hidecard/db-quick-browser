package routing

import (
	"testing"

	"dbquickbrowser/internal/drivers"
)

func TestDecide(t *testing.T) {
	cases := []struct {
		op         Op
		kind       drivers.StmtKind
		hasReplica bool
		want       Target
	}{
		{OpGrid, "", true, Replica},
		{OpGrid, "", false, Primary},
		{OpGlobalSearch, "", true, Replica},
		{OpExport, "", true, Replica},
		{OpQuery, drivers.KindSelect, true, Replica},
		{OpQuery, drivers.KindInsert, true, Primary},
		{OpQuery, drivers.KindUpdate, true, Primary},
		{OpQuery, drivers.KindDelete, true, Primary},
		{OpQuery, drivers.KindDDL, true, Primary},
		{OpQuery, drivers.KindOther, true, Primary},
		{OpExplain, drivers.KindSelect, true, Replica},
		{OpExplain, drivers.KindDelete, true, Primary},
		{OpWrite, "", true, Primary},
		{OpDDL, "", true, Primary},
		{OpImport, "", true, Primary},
		{OpRestore, "", true, Primary},
		{OpBackup, "", true, Primary},
		{OpOther, "", true, Primary},
		{Op("bogus"), drivers.KindSelect, true, Primary},
	}
	for _, tc := range cases {
		got := Decide(tc.op, tc.kind, tc.hasReplica)
		if got.Target != tc.want {
			t.Errorf("Decide(%s,%s,%v) = %s, want %s",
				tc.op, tc.kind, tc.hasReplica, got.Target, tc.want)
		}
		if got.Reason == "" {
			t.Errorf("Decide(%s) empty reason", tc.op)
		}
	}
}
