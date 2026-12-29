package state_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A target's load state is read and replaced while another target's control
// transaction holds what it has not committed: neither waits for the other.
// Replacing it removes every kind there is, and a record that cannot be read
// says why.
func TestATargetsLoadStateIsItsOwnAndIsReplacedAsAWhole(t *testing.T) {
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
	watermark := func(value string) *source.Watermark {
		return &source.Watermark{Column: "id", Family: source.FamilyNumber, SourceType: "int", Value: &value, Source: "src", Reads: "dbo.orders"}
	}
	replace := func(r mssql.Executor, project, target string, w *source.Watermark) {
		t.Helper()
		if err := state.ReplaceLoadState(ctx, r, project, target, "orders", run, w, nil); err != nil {
			t.Fatalf("the load state of %s in %s: %v", target, project, err)
		}
	}
	reads := func(r mssql.Executor, project, target string, want *source.Watermark) {
		t.Helper()
		got, damage, err := state.ReadLoadState(ctx, r, project, target)
		if err != nil || damage != "" || !reflect.DeepEqual(got, want) {
			t.Errorf("the watermark of %s in %s: %+v, %q, %v; want %+v", target, project, got, damage, err, want)
		}
	}
	first, second := begin(), begin()
	replace(first, "p", "dw.dbo.a", watermark("1"))
	replace(second, "p", "DW.dbo.B", watermark("2"))
	replace(second, "q", "dw.dbo.a", watermark("3"))
	replace(first, "p", "dw.dbo.a", watermark("4"))
	reads(second, "p", "dw.dbo.b", watermark("2"))
	reads(second, "p", "dw.dbo.c", nil)
	for _, tx := range []*mssql.Tx{first, second} {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	server := srv.Server()
	reads(server, "p", "dw.dbo.A", watermark("4"))
	reads(server, "q", "dw.dbo.a", watermark("3"))

	exec := func(tsql string) {
		t.Helper()
		if _, err := srv.Exec(ctx, tsql); err != nil {
			t.Fatal(err)
		}
	}
	damaged := func(project string, says ...string) {
		t.Helper()
		w, damage, err := state.ReadLoadState(ctx, server, project, "dw.dbo.a")
		if w != nil || err != nil {
			t.Errorf("damaged load state: %+v, %v; want no watermark", w, err)
		}
		for _, text := range says {
			if !strings.Contains(damage, text) {
				t.Errorf("the damage does not say %q: %q", text, damage)
			}
		}
	}
	exec("UPDATE _scoot.load_state SET format = 9 WHERE project = N'q'")
	damaged("q", "watermark", "format 9")
	// A kind this engine does not know is damage, a good watermark beside it
	// or not.
	exec("INSERT INTO _scoot.load_state SELECT project, target, N'another', format, document, pipeline, run_id, written_at FROM _scoot.load_state WHERE target = N'dw.dbo.a'")
	damaged("p", `"another"`)
	damaged("q", `"another"`, "format 9")
	replace(server, "p", "dw.dbo.a", nil)
	rows, err := srv.Query(ctx, "SELECT CONCAT(project, N' ', target, N' ', kind, N' ', pipeline, N' ', run_id) FROM _scoot.load_state ORDER BY project, kind")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, mssql.String(row[0]))
	}
	if want := []string{"p dw.dbo.b watermark orders " + run, "q dw.dbo.a another orders " + run, "q dw.dbo.a watermark orders " + run}; !reflect.DeepEqual(got, want) {
		t.Errorf("the load state left is %q, want %q", got, want)
	}
}
