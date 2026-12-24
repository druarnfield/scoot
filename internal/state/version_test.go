package state_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Whatever a run waits for of scoot's records, it waits for a time it was
// given. A migration that has altered a table is the hard case: a statement
// on it waits as SQL Server compiles it, which a lock timeout set in the
// same batch does not cover.
func TestNoStatementOnARecordAMigrationHasAlteredWaitsForItsEnd(t *testing.T) {
	t.Parallel()
	srv := testdb.NewDatabase(t)
	if err := migrate(t, srv); err != nil {
		t.Fatal(err)
	}
	background := context.Background()
	migration, err := srv.Begin(background)
	if err != nil {
		t.Fatal(err)
	}
	defer migration.Rollback()
	for _, table := range []string{"schema_version", "runs", "pipeline_runs", "targets"} {
		if _, err := migration.Exec(background, "ALTER TABLE _scoot."+table+" ADD from_later int NULL"); err != nil {
			t.Fatal(err)
		}
	}

	const wait = time.Second
	records := state.WithLockWait(srv.Server(), wait)
	for name, call := range map[string]func(context.Context) error{
		"CheckVersion": func(ctx context.Context) error { return state.CheckVersion(ctx, srv.Server(), wait) },
		"HoldVersion": func(ctx context.Context) error {
			tx, err := srv.Server().Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			return state.HoldVersion(ctx, tx, wait)
		},
		"RecordedOutcome": func(ctx context.Context) error {
			_, err := state.RecordedOutcome(ctx, srv.Server(), "no-run", "none", wait)
			return err
		},
		"a read": func(ctx context.Context) error {
			_, err := state.Targets(ctx, records, "it's a project")
			return err
		},
		"a write": func(ctx context.Context) error {
			return state.Interrupt(ctx, records, "no-run", "none", state.Stages{})
		},
	} {
		// Well over any wait, and the statement is then cancelled.
		ctx, cancel := context.WithTimeout(background, 30*time.Second)
		err := call(ctx)
		if ctx.Err() != nil {
			t.Errorf("%s waited for the migration to end", name)
		}
		cancel()
		if !mssql.LockTimedOut(err) {
			t.Errorf("%s: %v, want a lock timeout", name, err)
			continue
		}
		if name == "RecordedOutcome" {
			continue
		}
		// Outside the version checks the least it waits is 5 seconds, which
		// is not what the environment says.
		says := []string{"migrating the state schema", "after the 1 second scoot waits (the environment's lock_wait_seconds)"}
		if name == "a read" || name == "a write" {
			says[1] = "after the 5 seconds scoot waits at the least (the environment's lock_wait_seconds is 1)"
		}
		for _, want := range says {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s does not say %q: %v", name, want, err)
			}
		}
	}
}
