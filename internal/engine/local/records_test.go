package local_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/state"
	"github.com/druarnfield/scoot/internal/testdb"
)

// savedKey is the run key the saved records hold: customers, payments and
// stock_levels succeeded under it, refunds did not.
const savedKey = "nightly-2026-12-02"

// savedRun is a run of the saved records as it was before today's engine saw
// it, read from the tables themselves.
type savedRun struct {
	id, outcome string
	key         *string
	selectors   []string
	excludes    []string
	started     time.Time
	pipelines   []savedPipelineRun
}

type savedPipelineRun struct {
	run, pipeline, target, outcome string
	started                        time.Time
	finished                       *time.Time
	extracted, inserted            any
	errorCode, errorMessage        string
}

// saved reads every run of the saved records, oldest first. It names only
// columns no migration may take away.
func saved(t *testing.T, r *testdb.SavedRecords) []savedRun {
	t.Helper()
	ctx := context.Background()
	rows, err := r.Query(ctx, "SELECT run_id, outcome, run_key, selectors, excludes, started_at FROM _scoot.runs ORDER BY started_at")
	if err != nil {
		t.Fatal(err)
	}
	list := func(v any) []string {
		out := []string{}
		if err := json.Unmarshal([]byte(mssql.String(v)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	var runs []savedRun
	for _, row := range rows {
		run := savedRun{id: mssql.String(row[0]), outcome: mssql.String(row[1]), selectors: list(row[3]), excludes: list(row[4]), started: mssql.Time(row[5])}
		if !mssql.Null(row[2]) {
			key := mssql.String(row[2])
			run.key = &key
		}
		of, err := r.Query(ctx, `SELECT pipeline, target, outcome, started_at, finished_at, rows_extracted, rows_inserted, error_code, error_message
FROM _scoot.pipeline_runs WHERE run_id = N'`+run.id+`' ORDER BY pipeline`)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range of {
			p := savedPipelineRun{
				run: run.id, pipeline: mssql.String(row[0]), target: mssql.String(row[1]), outcome: mssql.String(row[2]),
				started: mssql.Time(row[3]), extracted: row[5], inserted: row[6],
			}
			if !mssql.Null(row[4]) {
				at := mssql.Time(row[4])
				p.finished = &at
			}
			if !mssql.Null(row[7]) {
				p.errorCode, p.errorMessage = mssql.String(row[7]), mssql.String(row[8])
			}
			run.pipelines = append(run.pipelines, p)
		}
		runs = append(runs, run)
	}
	return runs
}

// checkShown checks a status's entry against the saved pipeline run: what was
// left running shows as interrupted, and the rest as it was recorded.
func checkShown(t *testing.T, got engine.PipelineStatus, want savedPipelineRun) {
	t.Helper()
	outcome := want.outcome
	if outcome == "running" {
		outcome = "interrupted"
	}
	if got.Pipeline != want.pipeline || got.Target != want.target || got.RunID == nil || *got.RunID != want.run ||
		got.Outcome == nil || string(*got.Outcome) != outcome {
		t.Errorf("status shows %+v, want the saved %s of %s in run %s", got, outcome, want.pipeline, want.run)
		return
	}
	if !parsed(t, got.StartedAt).Equal(want.started) {
		t.Errorf("%s in run %s: started at %s, want %s", want.pipeline, want.run, *got.StartedAt, want.started)
	}
	if want.finished != nil && (got.DurationMS == nil || *got.DurationMS != want.finished.Sub(want.started).Milliseconds()) {
		t.Errorf("%s in run %s: duration %v, want from %s to %s", want.pipeline, want.run, got.DurationMS, want.started, want.finished)
	}
	for name, pair := range map[string]struct {
		got  *int64
		want any
	}{"rows_extracted": {got.RowsExtracted, want.extracted}, "rows_inserted": {got.RowsInserted, want.inserted}} {
		if (pair.got == nil) != mssql.Null(pair.want) || (pair.got != nil && *pair.got != mssql.Int(pair.want)) {
			t.Errorf("%s in run %s: %s = %v, want %v", want.pipeline, want.run, name, pair.got, pair.want)
		}
	}
	// What engines before the second version of the state schema never
	// recorded is said to be so, and is no empty value. Total rows are named
	// only where the pipeline run succeeded, as they apply to no other.
	notRecorded := []string{"declaration_fingerprint", "source", "source_kind", "source_object"}
	if want.outcome == "succeeded" {
		notRecorded = append(notRecorded, "total_rows")
	}
	if got.DeclarationFingerprint != nil || got.Source != nil || got.SourceKind != nil || got.SourceObject != nil || got.TotalRows != nil ||
		!slices.Equal(got.NotRecorded, notRecorded) {
		t.Errorf("%s in run %s, %s: fingerprint of the declaration %s, source %s, total rows %s, not recorded %q; want none, and not recorded %q",
			want.pipeline, want.run, outcome, text(got.DeclarationFingerprint), text(got.Source), number(got.TotalRows), got.NotRecorded, notRecorded)
	}
	// No comparison was made, which is not the same: the list above does not
	// name the sweep.
	if got.Sweep != nil {
		t.Errorf("%s in run %s shows a sweep: %+v", want.pipeline, want.run, got.Sweep)
	}
	switch {
	case (got.Error != nil) != (want.errorCode != ""):
		t.Errorf("%s in run %s: error %+v, want %q", want.pipeline, want.run, got.Error, want.errorCode)
	case got.Error != nil && (string(got.Error.Code) != want.errorCode || got.Error.Message != want.errorMessage):
		t.Errorf("%s in run %s: error %+v, want %s: %s", want.pipeline, want.run, got.Error, want.errorCode, want.errorMessage)
	}
}

// upgrade is today's engine over the saved records of a release.
type upgrade struct {
	t   *testing.T
	ctx context.Context
	r   *testdb.SavedRecords
	eng engine.Engine
	// before is the saved runs, as they were when they were restored.
	before []savedRun
}

// run runs the saved project and checks each pipeline's outcome.
func (u *upgrade) run(want string, req engine.RunRequest) engine.RunResult {
	u.t.Helper()
	req.ProjectDir = u.r.ProjectDir
	result, err := u.eng.Run(u.ctx, req)
	if err != nil {
		u.t.Fatal(err)
	}
	if got := outcomes(result); got != want {
		for _, p := range result.Pipelines {
			if p.Error != nil {
				u.t.Logf("%s: %s", p.Pipeline, p.Error.Message)
			}
		}
		u.t.Fatalf("the run: %s, want %s", got, want)
	}
	return result
}

func (u *upgrade) status(runID string) engine.StatusResult {
	u.t.Helper()
	result, err := u.eng.Status(u.ctx, engine.StatusRequest{ProjectDir: u.r.ProjectDir, RunID: runID})
	if err != nil {
		u.t.Fatal(err)
	}
	return result
}

// savedRows is how holds writes a row of each target.
var savedRows = map[string]string{
	"customers":    "CONCAT(customer_id, ':', country, ':', region COLLATE DATABASE_DEFAULT)",
	"payments":     "CONCAT(payment_id, ':', amount)",
	"refunds":      "CONCAT(refund_id, ':', reason)",
	"shipments":    "CONCAT(shipment_id, ':', carrier)",
	"stock_levels": "CONCAT(CONVERT(char(10), stock_date, 23), ':', item, ':', on_hand)",
}

// holds checks every row of a target, in order: a row loaded twice shows
// twice.
func (u *upgrade) holds(target, want string) {
	u.t.Helper()
	found, err := u.r.Query(u.ctx, "SELECT "+savedRows[target]+" AS r FROM mart."+target+" ORDER BY 1")
	if err != nil {
		u.t.Fatal(err)
	}
	var list []string
	for _, row := range found {
		list = append(list, mssql.String(row[0]))
	}
	if got := strings.Join(list, " "); got != want {
		u.t.Errorf("mart.%s holds %q, want %q", target, got, want)
	}
}

// holdsWhatThisIsAbout fails when the saved records lack an outcome, or a run
// a killed process left.
func (u *upgrade) holdsWhatThisIsAbout() {
	u.t.Helper()
	var found []string
	for _, run := range u.before {
		for _, p := range run.pipelines {
			found = append(found, p.outcome)
		}
	}
	for _, outcome := range []string{"succeeded", "failed", "skipped", "interrupted", "running"} {
		if !slices.Contains(found, outcome) {
			u.t.Fatalf("the saved records hold no pipeline run that is %s: %v", outcome, found)
		}
	}
	if last := u.before[len(u.before)-1]; last.outcome != "running" {
		u.t.Fatalf("the last saved run is %s, want one left running", last.outcome)
	}
}

// showsTheLatest checks a pipeline's entry in plain status against its latest
// saved run and its latest saved success.
func (u *upgrade) showsTheLatest(status engine.StatusResult, pipeline string) {
	u.t.Helper()
	var latest savedPipelineRun
	var success *time.Time
	for _, run := range u.before {
		for _, p := range run.pipelines {
			if p.pipeline != pipeline {
				continue
			}
			latest = p
			if p.outcome == "succeeded" {
				success = p.finished
			}
		}
	}
	got := shown(u.t, status, pipeline)
	checkShown(u.t, got, latest)
	if success == nil || !parsed(u.t, got.LastSuccessAt).Equal(*success) {
		u.t.Errorf("%s last succeeded at %v, want %v", pipeline, got.LastSuccessAt, success)
	}
}

// showsTheRun checks status --run of a saved run against it.
func (u *upgrade) showsTheRun(want savedRun) {
	u.t.Helper()
	got := u.status(want.id)
	outcome := want.outcome
	if outcome == "running" {
		outcome = "interrupted"
	}
	h := got.Run
	if h == nil {
		u.t.Fatalf("status --run %s shows no run", want.id)
	}
	if h.RunID != want.id || string(h.Outcome) != outcome || !reflect.DeepEqual(h.RunKey, want.key) ||
		!slices.Equal(h.Select, want.selectors) || !slices.Equal(h.Exclude, want.excludes) || !parsed(u.t, &h.StartedAt).Equal(want.started) {
		u.t.Errorf("status --run shows %+v, want %+v with the outcome %s", h, want, outcome)
	}
	// No release saved so far could reread or sweep.
	if h.Reread {
		u.t.Errorf("status --run %s says that a reread was asked for", want.id)
	}
	if h.Sweep {
		u.t.Errorf("status --run %s says that a sweep was asked for", want.id)
	}
	if len(got.Pipelines) != len(want.pipelines) {
		u.t.Fatalf("status --run %s shows %d pipelines, want %d", want.id, len(got.Pipelines), len(want.pipelines))
	}
	for i, p := range want.pipelines {
		checkShown(u.t, got.Pipelines[i], p)
	}
}

// nextNight puts the third night's rows in the sources, which let go of the
// second's.
func (u *upgrade) nextNight() {
	u.t.Helper()
	for _, tsql := range []string{
		"DELETE FROM shop.customers WHERE customer_id = 2",
		"INSERT INTO shop.customers (customer_id, name, country, region) VALUES (4, N'Marama Reid', N'NZ', 'Otago')",
		"DELETE FROM shop.payments; INSERT INTO shop.payments VALUES (5, 50.75, '2026-12-03T08:15:00')",
		"DELETE FROM shop.refunds; INSERT INTO shop.refunds VALUES (4, N'late')",
		"DELETE FROM shop.shipments; INSERT INTO shop.shipments VALUES (5, N'west')",
		"DELETE FROM shop.stock_levels; INSERT INTO shop.stock_levels VALUES ('2026-12-02', N'lamp', 6), ('2026-12-03', N'lamp', 5), ('2026-12-03', N'desk', 1)",
	} {
		if _, err := u.r.Exec(u.ctx, tsql); err != nil {
			u.t.Fatalf("%s: %v", tsql, err)
		}
	}
}

// The compatibility contract (spec #265, section 2): over the records and
// targets a released engine left, with its project as it was, every strategy
// goes on where that engine stopped. Nothing asks for a full refresh, no row
// is loaded twice or missed, the run key still skips and status still shows
// the old runs.
//
// It reaches the engine through its interface alone and starts with a run, so
// that a state schema the engine migrates needs no change here. The records
// are made by TestSaveRecords (docs/maintainers/releasing.md, "Saving a
// release's records").
func TestARunGoesOnFromTheRecordsOfEveryRelease(t *testing.T) {
	t.Parallel()
	for _, release := range testdb.SavedReleases() {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			r := testdb.RestoreRecords(t, release)
			sink := &events{}
			u := &upgrade{t: t, ctx: ctx, r: r, eng: local.New(engine.Options{LookupEnv: env(r.Env()), Sink: sink, MinLevel: engine.LevelInfo}), before: saved(t, r)}
			u.holdsWhatThisIsAbout()
			from := stateVersion(t, r)

			// A pipeline that succeeded under the saved key is skipped under
			// it. This is the first run, the one that migrates.
			skipped := u.run("payments:skipped", engine.RunRequest{RunKey: savedKey, Select: []string{"payments"}})
			if skip := skipped.Pipelines[0].Skip; skip == nil || skip.Code != engine.SkipRunKey {
				t.Errorf("payments was skipped for %+v, want the run key", skip)
			}
			u.holds("payments", "1:10.50 2:20.00 3:30.25 4:40.00")
			// Its log says so. A release whose records are at this engine's
			// version leaves nothing to migrate.
			migrations := 0
			if from < state.Version {
				migrations = 1
				saysItMigrated(t, sink, skipped.RunID, from, state.Version)
			}

			// Status shows the saved runs: plain, each other pipeline's
			// latest; and with --run every one, the dead one interrupted.
			status := u.status("")
			for _, pipeline := range []string{"customers", "refunds", "shipments", "stock_levels"} {
				u.showsTheLatest(status, pipeline)
			}
			for _, run := range u.before {
				u.showsTheRun(run)
			}

			// The retry under the saved key: what succeeded is skipped, and
			// the failed and the killed pipeline load the rows they missed.
			retry := u.run("customers:skipped payments:skipped refunds:succeeded shipments:succeeded stock_levels:skipped", engine.RunRequest{RunKey: savedKey})
			u.holds("payments", "1:10.50 2:20.00 3:30.25 4:40.00")
			u.holds("refunds", "1:damaged 2:late 3:wrong item")
			u.holds("shipments", "1:north 2:south 3:north 4:east")

			// The next night, every strategy with new rows. The sources no
			// longer hold what the released engine loaded, so a target loaded
			// from nothing would lack it.
			u.nextNight()
			night := u.run("customers:succeeded payments:succeeded refunds:succeeded shipments:succeeded stock_levels:succeeded", engine.RunRequest{RunKey: "nightly-2026-12-03"})
			u.holds("customers", "1:NZ:Waikato 3:AU:Tasmania 4:NZ:Otago")
			u.holds("payments", "1:10.50 2:20.00 3:30.25 4:40.00 5:50.75")
			u.holds("refunds", "1:damaged 2:late 3:wrong item 4:late")
			u.holds("shipments", "1:north 2:south 3:north 4:east 5:west")
			// The days the source has let go of are still there, and
			// 2026-12-02 is replaced: the released engine loaded 5 lamps.
			u.holds("stock_levels", "2026-11-30:lamp:9 2026-12-01:desk:4 2026-12-01:lamp:7 2026-12-02:lamp:6 2026-12-03:desk:1 2026-12-03:lamp:5")

			// No run after the first says that it migrated.
			if said := aboutTheStateSchema(sink); len(said) != migrations {
				t.Errorf("the three runs spoke of the state schema %d times, want %d: %+v", len(said), migrations, said)
			}

			// Each target's definition history begins at its first success
			// under this engine.
			for _, pipeline := range []string{"refunds", "shipments"} {
				u.showsWhereTheRecordBegins(pipeline, retry.RunID)
			}
			for _, pipeline := range []string{"customers", "payments", "stock_levels"} {
				u.showsWhereTheRecordBegins(pipeline, night.RunID)
			}

			// Nor would the run after it ask for anything.
			plan, err := u.eng.Plan(ctx, engine.PlanRequest{ProjectDir: r.ProjectDir})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range plan.Pipelines {
				if p.Outcome != engine.PlanWouldRun || p.FirstRun || len(p.DefinitionChanges) != 0 {
					t.Errorf("plan of %s: %+v", p.Pipeline, p)
				}
			}
		})
	}
}

// A merge loads into an environment that a released engine has filled and this
// one migrated: its watermark goes into the table the migration made, beside
// the rows that were there, and the next run reads on from it. The saved
// targets are loaded by no merge, and show no load state.
func TestAMergeLoadsInAnEnvironmentOfEveryRelease(t *testing.T) {
	t.Parallel()
	for _, release := range testdb.SavedReleases() {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			r := testdb.RestoreRecords(t, release)
			u := &upgrade{t: t, ctx: ctx, r: r, eng: local.New(engine.Options{LookupEnv: env(r.Env())})}
			exec := func(tsql string) {
				t.Helper()
				if _, err := r.Exec(ctx, tsql); err != nil {
					t.Fatalf("%s: %v", tsql, err)
				}
			}
			exec("CREATE TABLE shop.returns (return_id int NOT NULL, note nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)")
			exec("INSERT INTO shop.returns VALUES (1, N'new', '2026-12-01'), (2, N'new', '2026-12-02')")
			writePipeline(t, r.ProjectDir, "returns", "source: shop\ntable: shop.returns\ntarget: mart.returns\nstrategy: merge\nkey: [return_id]\nwatermark: changed_at\n")
			loadState := func(pipeline string) *engine.LoadState {
				t.Helper()
				status, err := u.eng.Status(ctx, engine.StatusRequest{ProjectDir: r.ProjectDir, History: pipeline})
				if err != nil {
					t.Fatal(err)
				}
				return status.History.LoadState
			}

			// The first run migrates.
			first := u.run("payments:succeeded returns:succeeded", engine.RunRequest{Select: []string{"payments", "returns"}})
			exec("UPDATE shop.returns SET note = N'old' WHERE return_id = 1; UPDATE shop.returns SET note = N'paid', changed_at = '2026-12-03' WHERE return_id = 2")
			exec("INSERT INTO shop.returns VALUES (3, N'new', '2026-12-04')")
			second := u.run("returns:succeeded", engine.RunRequest{Select: []string{"returns"}})
			w := second.Pipelines[0].Watermark
			if w == nil || w.Reason != engine.ReadFromRecord || text(w.ReadsFrom) != "2026-12-02 00:00:00.000000" {
				t.Errorf("the second run read %+v, want on from the watermark of the first", w)
			}
			// Row 1 changed below the watermark, which no run then reads.
			held, err := r.Query(ctx, "SELECT STRING_AGG(CONCAT(return_id, ':', note), ' ') WITHIN GROUP (ORDER BY return_id) AS r FROM mart.returns")
			if err != nil {
				t.Fatal(err)
			}
			if got := mssql.String(held[0][0]); got != "1:new 2:paid 3:new" {
				t.Errorf("mart.returns holds %q, want 1:new 2:paid 3:new", got)
			}
			s := loadState("returns")
			if s == nil || !slices.Equal(s.Key, []string{"return_id"}) || s.Watermark == nil || text(s.Watermark.Value) != "2026-12-04 00:00:00.000000" || s.Watermark.RunID != second.RunID {
				t.Errorf("the load state of returns after the runs %s and %s: %+v", first.RunID, second.RunID, s)
			}
			for _, pipeline := range []string{"payments", "customers"} {
				if s := loadState(pipeline); s != nil {
					t.Errorf("the load state of %s: %+v, want none", pipeline, s)
				}
			}
		})
	}
}

// savedState is every row of every table of the state schema, each as its
// columns' names and values.
func savedState(t *testing.T, r *testdb.SavedRecords) []string {
	t.Helper()
	ctx := context.Background()
	tables, err := r.Query(ctx, "SELECT name FROM sys.tables WHERE schema_id = SCHEMA_ID(N'_scoot') ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, table := range tables {
		name := mssql.String(table[0])
		rows, err := r.Query(ctx, "SELECT (SELECT s.* FOR JSON PATH, INCLUDE_NULL_VALUES, WITHOUT_ARRAY_WRAPPER) AS r FROM _scoot."+name+" AS s")
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			all = append(all, name+" "+mssql.String(row[0]))
		}
	}
	slices.Sort(all)
	return all
}

func stateVersion(t *testing.T, r *testdb.SavedRecords) int64 {
	t.Helper()
	return mssql.Int(value(t, r.OwnDatabase, "SELECT version FROM _scoot.schema_version"))
}

// A migration happens whole or not at all. Here every table is changed and
// the new version is what cannot be written, so all of it must come back.
func TestAMigrationThatFailsPartWayLeavesTheRecordsAsTheyWere(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := testdb.RestoreRecords(t, "0.1.0")
	if _, err := r.Exec(ctx, "ALTER TABLE _scoot.schema_version ADD CONSTRAINT stays_at_one CHECK (version = 1)"); err != nil {
		t.Fatal(err)
	}
	before := savedState(t, r)

	eng := local.New(engine.Options{LookupEnv: env(r.Env())})
	req := engine.RunRequest{ProjectDir: r.ProjectDir, Select: []string{"customers"}}
	_, err := eng.Run(ctx, req)
	if engErr := engineError(t, err, engine.CodeStateUnwritable); !strings.Contains(engErr.Message, "stays_at_one") {
		t.Fatalf("the run stopped before the last step of the migration: %s", engErr.Message)
	}
	if after := savedState(t, r); !slices.Equal(after, before) {
		t.Errorf("the failed migration changed the records:\n got %s\nwant %s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}

	// With the cause gone the next run migrates them.
	if _, err := r.Exec(ctx, "ALTER TABLE _scoot.schema_version DROP CONSTRAINT stays_at_one"); err != nil {
		t.Fatal(err)
	}
	result, err := eng.Run(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomes(result); got != "customers:succeeded" {
		t.Errorf("the run that migrates: %s", got)
	}
	if got := stateVersion(t, r); got != 5 {
		t.Errorf("the state schema is at version %d, want 5", got)
	}
}

func TestPlanAndStatusRefuseTheRecordsOfAnOlderRelease(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := testdb.RestoreRecords(t, "0.1.0")
	before := savedState(t, r)
	eng := local.New(engine.Options{LookupEnv: env(r.Env())})
	_, planErr := eng.Plan(ctx, engine.PlanRequest{ProjectDir: r.ProjectDir})
	_, statusErr := eng.Status(ctx, engine.StatusRequest{ProjectDir: r.ProjectDir})
	for command, err := range map[string]error{"plan": planErr, "status": statusErr} {
		engErr := engineError(t, err, engine.CodeStateSchemaOlder)
		for _, says := range []string{"version 1", "version 5", "the next run will migrate it"} {
			if !strings.Contains(engErr.Message, says) {
				t.Errorf("%s does not say %q: %s", command, says, engErr.Message)
			}
		}
	}
	if after := savedState(t, r); !slices.Equal(after, before) {
		t.Error("plan or status wrote to the state schema")
	}
}
