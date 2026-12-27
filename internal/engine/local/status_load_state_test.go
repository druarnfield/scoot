package local_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	scootsource "github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// mustRun runs the project and requires the outcomes named.
func mustRun(t *testing.T, f *testdb.Fixture, dir, want string) engine.RunResult {
	t.Helper()
	run, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir}, nil)
	if err != nil || outcomes(run) != want {
		t.Fatalf("the run: %s, %v; want %s", outcomes(run), err, want)
	}
	return run
}

// showsLoadState checks the load state in the history of a pipeline, as JSON,
// but for the moment it was written, which is checked to be of this hour.
func showsLoadState(t *testing.T, f *testdb.Fixture, dir, pipeline, want string) {
	t.Helper()
	s := historyOf(t, f, dir, pipeline, 0).LoadState
	if s != nil && s.Watermark != nil {
		at, err := time.Parse(time.RFC3339, s.Watermark.WrittenAt)
		if err != nil || time.Since(at).Abs() > time.Hour {
			t.Errorf("%s: written at %q, %v", pipeline, s.Watermark.WrittenAt, err)
		}
		s.Watermark.WrittenAt = "T"
	}
	if got := asJSON(t, s); got != want {
		t.Errorf("%s: load state %s, want %s", pipeline, got, want)
	}
}

// loadStateSource makes the source table of a test of load state.
func loadStateSource(f *testdb.Fixture) {
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, changed int NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, 7), (2, 9)")
}

func TestStatusHistoryShowsWhatIsRecordedOfHowATargetWasLoaded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	loadStateSource(f)
	f.Exec("CREATE TABLE " + f.Table("none") + " (id int NOT NULL, changed int NULL)")
	f.Exec("INSERT INTO " + f.Table("none") + " VALUES (1, NULL)")
	dir := projectOf(t, f, map[string]string{
		"marked":  watermarkPipeline(f, "src", "a", "changed"),
		"plain":   mergePipeline(f, "src", "b", "id"),
		"unvalue": watermarkPipeline(f, "none", "c", "changed"),
		"whole":   fullPipeline(f, "src", "d"),
	})
	for _, p := range []string{"marked", "plain", "unvalue", "whole"} {
		showsLoadState(t, f, dir, p, "null")
	}
	run := mustRun(t, f, dir, "marked:succeeded plain:succeeded unvalue:succeeded whole:succeeded")

	of := func(value string) string {
		return `{"key":["id"],"watermark":{"column":"changed","value":` + value + `,"run_id":"` + run.RunID + `","written_at":"T"},"damaged":null,"being_written":false}`
	}
	showsLoadState(t, f, dir, "marked", of(`"9"`))
	showsLoadState(t, f, dir, "plain", `{"key":["id"],"watermark":null,"damaged":null,"being_written":false}`)
	showsLoadState(t, f, dir, "unvalue", of("null"))
	showsLoadState(t, f, dir, "whole", "null")

	// The run it names may have been pruned.
	f.Exec("DELETE FROM _scoot.pipeline_runs WHERE run_id = N'" + run.RunID + "'")
	f.Exec("DELETE FROM _scoot.runs WHERE run_id = N'" + run.RunID + "'")
	showsLoadState(t, f, dir, "marked", of(`"9"`))
}

func TestStatusHistoryShowsADamagedRecordAsDamaged(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	loadStateSource(f)
	dir := projectOf(t, f, map[string]string{"marked": watermarkPipeline(f, "src", "a", "changed")})
	mustRun(t, f, dir, "marked:succeeded")
	where := " FROM _scoot.load_state WHERE project = N'" + f.Project + "'"
	for _, c := range []struct{ harm, why, undo string }{
		{
			"INSERT INTO _scoot.load_state SELECT project, target, N'another', format, document, pipeline, run_id, written_at" + where,
			`it has a record of the kind \"another\", which this engine does not know`,
			"DELETE" + where + " AND kind = N'another'",
		},
		{"UPDATE _scoot.load_state SET format = 9 WHERE project = N'" + f.Project + "'", "format 9", "UPDATE _scoot.load_state SET format = 1 WHERE project = N'" + f.Project + "'"},
		{"UPDATE _scoot.load_state SET document = N'not JSON' WHERE project = N'" + f.Project + "'", "its watermark cannot be read", ""},
	} {
		f.Exec(c.harm)
		h := historyOf(t, f, dir, "marked", 0)
		s := h.LoadState
		if s == nil || s.Damaged == nil || s.Watermark != nil || s.BeingWritten || len(s.Key) != 1 {
			t.Errorf("after %s: load state %s, want it damaged, with its key", c.harm, asJSON(t, s))
		} else if got := asJSON(t, *s.Damaged); !strings.Contains(got, c.why) {
			t.Errorf("after %s: damaged %s, want %s", c.harm, got, c.why)
		}
		// Everything else is shown.
		if len(h.PipelineRuns) != 1 || len(h.DefinitionHistory) != 1 {
			t.Errorf("after %s: %d pipeline runs and %d definitions", c.harm, len(h.PipelineRuns), len(h.DefinitionHistory))
		}
		if c.undo != "" {
			f.Exec(c.undo)
		}
	}
}

func TestStatusHistoryShowsTheLoadStateOfTheTargetItNames(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	loadStateSource(f)
	dir := projectOf(t, f, map[string]string{"old": watermarkPipeline(f, "src", "a", "changed")})
	run := mustRun(t, f, dir, "old:succeeded")
	want := `{"key":["id"],"watermark":{"column":"changed","value":"9","run_id":"` + run.RunID + `","written_at":"T"},"damaged":null,"being_written":false}`

	// Renamed, and not yet run: the target is the same. The old name has left
	// the project and is shown from its records.
	renamed := filepath.Join(dir, "pipelines", "new.yaml")
	if err := os.Rename(filepath.Join(dir, "pipelines", "old.yaml"), renamed); err != nil {
		t.Fatal(err)
	}
	showsLoadState(t, f, dir, "new", want)
	showsLoadState(t, f, dir, "old", want)

	// Given another target, and run into it.
	if err := os.WriteFile(renamed, []byte(mergePipeline(f, "src", "b", "id")), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, f, dir, "new:succeeded")
	showsLoadState(t, f, dir, "new", `{"key":["id"],"watermark":null,"damaged":null,"being_written":false}`)
}

// A run that is applying holds the record until it commits. status does not
// wait for it: it says the record is being written, or where reads take no
// locks shows what was there before.
func TestStatusHistoryDoesNotWaitForARunThatHoldsTheRecord(t *testing.T) {
	t.Parallel()
	eachSnapshotSetting(t, func(t *testing.T, setting string) {
		f := testdb.New(t)
		loadStateSource(f)
		srv, dir := ownDatabase(t, f, map[string]string{"marked": watermarkPipeline(f, "src", "a", "changed")})
		setSnapshot(t, srv, setting)
		mustRun(t, f, dir, "marked:succeeded")

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		tx, err := srv.Server().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		target := historyOf(t, f, dir, "marked", 0).Target
		value := "100"
		if err := state.ReplaceLoadState(ctx, tx, f.Project, target, "marked", "01890000-0000-7000-8000-000000000001",
			&scootsource.Watermark{Column: "changed", Family: scootsource.FamilyNumber, SourceType: "int", Value: &value}, nil); err != nil {
			t.Fatal(err)
		}
		if err := state.RecordTarget(ctx, tx, state.Target{Project: f.Project, Target: target, Pipeline: "marked", Strategy: "merge", Key: []string{"id"}}, "01890000-0000-7000-8000-000000000001"); err != nil {
			t.Fatal(err)
		}

		// The status of the fixture has a time limit of its own.
		started := time.Now()
		s := historyOf(t, f, dir, "marked", 0).LoadState
		if waited := time.Since(started); waited > 30*time.Second {
			t.Errorf("status took %s", waited)
		}
		if setting == "OFF" {
			if got, want := asJSON(t, s), `{"key":[],"watermark":null,"damaged":null,"being_written":true}`; got != want {
				t.Errorf("load state %s, want %s", got, want)
			}
		} else if s == nil || s.BeingWritten || s.Watermark == nil || *s.Watermark.Value != "9" {
			t.Errorf("load state %s, want the watermark 9, recorded before", asJSON(t, s))
		}
	})
}
