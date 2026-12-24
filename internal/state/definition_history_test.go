package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A target's entries are read and written while another target's control
// transaction holds an entry it has not committed: neither waits for it.
func TestAnEntryNeverWaitsForAnotherTargets(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	begin := func() *mssql.Tx {
		t.Helper()
		tx, err := srv.Server().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tx.Rollback)
		if err := tx.SetLockTimeout(ctx, time.Second); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	const run = "01890000-0000-7000-8000-000000000001"
	entry := definition.HistoryEntry{Columns: []definition.HistoryColumn{{Name: "id", Type: "int", SourceType: "int"}}}
	add := func(tx *mssql.Tx, project, target string) {
		t.Helper()
		if err := state.AddDefinition(ctx, tx, project, target, run, entry); err != nil {
			t.Fatalf("an entry of %s in %s: %v", target, project, err)
		}
	}
	first, second := begin(), begin()
	add(first, "p", "dw.dbo.a")
	add(second, "p", "DW.dbo.B")
	add(second, "q", "dw.dbo.a")
	add(first, "p", "dw.dbo.a")
	if entries, err := state.ReadDefinitionHistory(ctx, second, "p", "dw.dbo.b", 0); err != nil || len(entries) != 1 {
		t.Errorf("the entries of b: %+v, %v; want one", entries, err)
	}
	for _, tx := range []*mssql.Tx{first, second} {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for only, want := range map[int][]int64{0: {2, 1}, 1: {2}} {
		entries, err := state.ReadDefinitionHistory(ctx, srv.Server(), "p", "dw.dbo.A", only)
		if err != nil || len(entries) != len(want) {
			t.Fatalf("%d entries of a: %+v, %v; want %v", only, entries, err, want)
		}
		for i, e := range entries {
			if e.Entry != want[i] || e.RunID != run || e.Unreadable != nil || time.Since(e.RecordedAt).Abs() > time.Hour {
				t.Errorf("entry %d of a is %+v, want number %d of run %s", i, e, want[i], run)
			}
		}
	}
}
