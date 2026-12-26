package local_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// withLocal calls an operation of the engine and gives it a time that is well
// over any wait it was given: past that it is cancelled, and the test fails.
func withLocal(t *testing.T, f *testdb.Fixture, name string, call func(context.Context, engine.Engine) error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := call(ctx, local.New(engine.Options{LookupEnv: env(f.Env())}))
	if ctx.Err() != nil {
		t.Errorf("%s waited until it was cancelled", name)
	}
	return err
}

// The lock wait says how long at the least, and why.
const atTheLeast = "after the 5 seconds scoot waits at the least (the environment's lock_wait_seconds is 1)"

// A run or a plan that reads what a target is waits for a session that is
// changing any table of the database, as another run's swap does: no longer
// than it was told to, and it then says so (#283).
func TestReadingATargetWaitsNoLongerThanTheLockWaitForAnotherSwap(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)
	loadedOnce(t, f, dir, 1)
	execute(t, srv, "CREATE TABLE dbo.other (id int NOT NULL); CREATE TABLE dbo.other_load (id int NOT NULL); INSERT dbo.other_load VALUES (1)")
	swap, _ := session(t, srv)
	in(t, swap, "TRUNCATE TABLE dbo.other; ALTER TABLE dbo.other_load SWITCH TO dbo.other")

	says := []string{"changing its target", atTheLeast}
	t.Run("run", func(t *testing.T) {
		result, err := runWithin(t, 2*time.Minute, f, engine.RunRequest{ProjectDir: dir, Select: []string{"a"}}, func(engine.Event) {})
		if err != nil {
			t.Fatalf("a wait that ran out is not an engine error: %v", err)
		}
		if got := outcomes(result); got != "a:lock_timeout" {
			t.Fatalf("pipelines: %s, want a:lock_timeout", got)
		}
		for _, want := range append(says, "nothing was changed") {
			if !strings.Contains(result.Pipelines[0].Error.Message, want) {
				t.Errorf("the message does not say %q: %s", want, result.Pipelines[0].Error.Message)
			}
		}
	})
	t.Run("plan", func(t *testing.T) {
		err := withLocal(t, f, "plan", func(ctx context.Context, e engine.Engine) error {
			_, err := e.Plan(ctx, engine.PlanRequest{ProjectDir: dir, Select: []string{"a"}})
			return err
		})
		if err == nil {
			t.Fatal("plan read a target while another session was changing the database's tables")
		}
		for _, want := range says {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the error does not say %q: %v", want, err)
			}
		}
	})
}

// Plan, status and doctor read scoot's records, and a migration in progress
// has them. They wait for it as a run does, for a time they were given, and
// then say what they waited for (#283). status --history does not wait for the
// load state alone.
func TestPlanStatusAndDoctorWaitNoLongerThanTheLockWaitForAMigration(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	srv, dir := threePipelines(t, f)
	loadedOnce(t, f, dir, 1)
	runID := strings.TrimSpace(mssql.String(value(t, srv, "SELECT TOP (1) run_id FROM _scoot.runs")))
	status := func(req engine.StatusRequest) func(context.Context, engine.Engine) error {
		req.ProjectDir = dir
		return func(ctx context.Context, e engine.Engine) error {
			_, err := e.Status(ctx, req)
			return err
		}
	}
	calls := map[string]func(context.Context, engine.Engine) error{
		"plan": func(ctx context.Context, e engine.Engine) error {
			_, err := e.Plan(ctx, engine.PlanRequest{ProjectDir: dir})
			return err
		},
		"plan --run-key": func(ctx context.Context, e engine.Engine) error {
			_, err := e.Plan(ctx, engine.PlanRequest{ProjectDir: dir, RunKey: "a-key"})
			return err
		},
		"status":           status(engine.StatusRequest{}),
		"status --runs":    status(engine.StatusRequest{Runs: true}),
		"status --run":     status(engine.StatusRequest{RunID: runID}),
		"status --history": status(engine.StatusRequest{History: "a"}),
	}
	says := []string{"migrating the state schema", atTheLeast}
	// A migration takes the version first. One that has not, as an older
	// engine's, is met at the tables: both are held in turn.
	for held, tables := range map[string][]string{
		"the version": {"schema_version"},
		"the tables":  {"runs", "pipeline_runs", "targets", "definition_history", "load_state"},
	} {
		migration, _ := session(t, srv)
		for _, table := range tables {
			in(t, migration, "ALTER TABLE _scoot."+table+" ADD from_later int NULL")
		}
		t.Run(held, func(t *testing.T) {
			for name, call := range calls {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					err := withLocal(t, f, name, call)
					if err == nil {
						t.Fatal("it read what a migration in progress holds")
					}
					for _, want := range says {
						if !strings.Contains(err.Error(), want) {
							t.Errorf("the error does not say %q: %v", want, err)
						}
					}
				})
			}
			t.Run("doctor", func(t *testing.T) {
				t.Parallel()
				var result engine.DoctorResult
				if err := withLocal(t, f, "doctor", func(ctx context.Context, e engine.Engine) (err error) {
					result, err = e.Doctor(ctx, engine.DoctorRequest{ProjectDir: dir})
					return err
				}); err != nil {
					t.Fatal(err)
				}
				if held != "the version" {
					return // what it reads of the tables is advice, and is left out
				}
				got := check(t, result, engine.CheckStateSchema, "test")
				for _, want := range says {
					if got.OK || !strings.Contains(got.Message, want) {
						t.Errorf("state_schema: ok %t, and it does not say %q: %s", got.OK, want, got.Message)
					}
				}
			})
		})
		migration.Rollback()
	}
}
