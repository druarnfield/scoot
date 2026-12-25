package local_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Every DROP TABLE takes one lock of its database exclusively: SQL Server's
// own ALL_AUDIT_SPECIFICATIONS_AND_ACTIONS. On a server of 16 CPUs or more
// that lock is in parts, one for each CPU, and a drop takes them in order
// from 0. The first TRUNCATE in a database since the database started takes
// one part of it shared, and its transaction keeps that to its end. So a
// control transaction that truncates and then drops can deadlock with any
// other drop in the database, whatever the two targets and projects are
// (#281).

// besideASwap runs two pipelines, each a project of its own that has run
// once, into a database nothing was ever truncated in, so that the drop of
// the second's load table meets the swap of the first, a full pipeline:
//
//   - both fill their load tables;
//   - the full pipeline truncates its target, and its SWITCH waits for a
//     reader of the load table;
//   - the other applies, and its drop waits for the swap's transaction;
//   - the reader goes, and the full pipeline is free to go on.
//
// The full pipeline's target is dbo.swapped and the other's dbo.beside;
// before, when given, runs between the other's two runs. It returns what
// each complained of.
func besideASwap(t *testing.T, strategy, before string) (srv *testdb.OwnDatabase, swap, beside []string) {
	t.Helper()
	ctx := context.Background()
	srv = testdb.NewDatabase(t)
	project := func(target, strategy string) (*testdb.Fixture, string) {
		f := testdb.New(t)
		source(f, "src")
		dir := projectIn(t, f, srv.Database(), map[string]string{
			"p": fmt.Sprintf("source: src\ntable: %s\ntarget: dbo.%s\nstrategy: %s\n", f.Table("src"), target, strategy),
		})
		first, _, err := runIn(t, f, dir)
		succeeded(t, first, err)
		return f, dir
	}
	full, fullDir := project("swapped", "full")
	other, otherDir := project("beside", strategy)
	if before != "" {
		execute(t, srv, before)
	}
	reader, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()

	var loaded, both sync.WaitGroup
	loaded.Add(2)
	truncated := make(chan struct{})
	afterLoad := func(do func()) func(engine.Event) {
		return func(ev engine.Event) {
			if ev.Event == engine.EventStageFinished && *ev.Stage == engine.StageLoad {
				loaded.Done()
				loaded.Wait()
				do()
			}
		}
	}
	both.Go(func() {
		swap = complaints(runWith(t, env(full.Env()), engine.RunRequest{ProjectDir: fullDir}, afterLoad(func() {
			if _, err := reader.Query(ctx, "SELECT TOP (0) id FROM dbo.scoot_load_swapped WITH (TABLOCK, HOLDLOCK)"); err != nil {
				t.Errorf("read the load table: %v", err)
			}
		})))
	})
	both.Go(func() {
		beside = complaints(runWith(t, env(other.Env()), engine.RunRequest{ProjectDir: otherDir}, afterLoad(func() { <-truncated })))
	})
	waits(t, srv, "ALTER TABLE %scoot[_]load[_]swapped% SWITCH %")
	close(truncated)
	waits(t, srv, "%DROP TABLE %scoot[_]load[_]beside%")
	reader.Rollback()
	both.Wait()
	return srv, swap, beside
}

// waits waits until a session of the database, running a statement like the
// pattern, waits for a lock. None that does is an error: the runs did not
// meet, and the test proves nothing.
func waits(t *testing.T, srv *testdb.OwnDatabase, pattern string) {
	t.Helper()
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if mssql.Int(value(t, srv, `SELECT COUNT(*) FROM sys.dm_exec_requests r CROSS APPLY sys.dm_exec_sql_text(r.sql_handle) q
WHERE r.database_id = DB_ID() AND r.wait_type LIKE 'LCK%' AND r.session_id <> @@SPID AND q.text LIKE '`+pattern+`'`)) > 0 {
			return
		}
	}
	t.Errorf("no session waits for a lock at %s", pattern)
}

// noLoadTables checks that neither run left its load table.
func noLoadTables(t *testing.T, srv *testdb.OwnDatabase) {
	t.Helper()
	if n := mssql.Int(value(t, srv, "SELECT COUNT(*) FROM sys.tables WHERE name LIKE 'scoot[_]load[_]%'")); n != 0 {
		t.Errorf("%d load tables are left", n)
	}
}

// complaints is every error of a run and every warning it gave.
func complaints(result engine.RunResult, sink *events, err error) []string {
	var out []string
	if err != nil {
		out = append(out, err.Error())
	}
	for _, p := range result.Pipelines {
		if p.Error != nil {
			out = append(out, fmt.Sprintf("%s: %s", p.Error.Code, p.Error.Message))
		}
	}
	for _, ev := range sink.list {
		if ev.Level == engine.LevelWarn {
			out = append(out, "warning: "+ev.Message)
		}
	}
	return out
}

func TestRunsThatApplyAtTheSameMomentBothSucceed(t *testing.T) {
	t.Parallel()
	for _, strategy := range []string{"full", "append"} {
		t.Run(strategy, func(t *testing.T) {
			t.Parallel()
			srv, swap, beside := besideASwap(t, strategy, "")
			if len(swap)+len(beside) > 0 {
				t.Errorf("the full pipeline said %q and the one beside it %q, want neither to complain", swap, beside)
			}
			noLoadTables(t, srv)
		})
	}
}

func TestAFailedRunDropsItsLoadTableBesideAnApply(t *testing.T) {
	t.Parallel()
	// The target refuses the row of the second run, once it is loaded.
	srv, swap, beside := besideASwap(t, "append", "ALTER TABLE dbo.beside WITH NOCHECK ADD CONSTRAINT ck_none CHECK (id < 0)")
	if len(swap) > 0 {
		t.Errorf("the run beside the failed one said %q", swap)
	}
	if len(beside) != 1 || !strings.Contains(beside[0], "ck_none") {
		t.Errorf("the failed run said %q, want the refused row alone", beside)
	}
	noLoadTables(t, srv)
}

// The target's lock covers the load table's name, and a run lets go of it
// when its control transaction ends. A run that then waits for the lock has
// it before the first one drops its load table: what is there by that name
// is the next run's to drop or to fill.
func TestARunLeavesTheLoadTableToTheRunThatHasTheTargetsLock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	srv := testdb.NewDatabase(t)
	f := testdb.New(t)
	source(f, "src")
	dir := projectIn(t, f, srv.Database(), map[string]string{
		"p": "source: src\ntable: " + f.Table("src") + "\ntarget: dbo.dst\nstrategy: append\n",
	})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	execute(t, srv, "ALTER TABLE dbo.dst WITH NOCHECK ADD CONSTRAINT ck_none CHECK (id < 0)")

	next, err := srv.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Rollback()
	locked := make(chan error, 1)
	said := complaints(runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, func(ev engine.Event) {
		if ev.Event != engine.EventStageFinished || *ev.Stage != engine.StageLoad {
			return
		}
		go func() {
			granted, err := next.Lock(ctx, state.TargetLock(definition.Table{Database: srv.Database(), Schema: "dbo", Name: "dst"}.Key()), time.Minute)
			if err == nil && !granted {
				err = errors.New("the next run was not given the target's lock")
			}
			locked <- err
		}()
		waits(t, srv, "%")
	}))
	if err := <-locked; err != nil {
		t.Fatal(err)
	}
	if mssql.Null(value(t, srv, "SELECT OBJECT_ID(N'dbo.scoot_load_dst')")) {
		t.Error("the failed run dropped the load table under the next run's lock")
	}
	if len(said) != 2 || !strings.Contains(said[0], "ck_none") || !strings.Contains(said[1], "scoot_load_dst") {
		t.Errorf("the failed run said %q, want the refused row and that its load table is left", said)
	}
	next.Rollback()

	// The next run of the pipeline drops what was left.
	execute(t, srv, "ALTER TABLE dbo.dst DROP CONSTRAINT ck_none")
	again, _, err := runIn(t, f, dir)
	succeeded(t, again, err)
	noLoadTables(t, srv)
}
