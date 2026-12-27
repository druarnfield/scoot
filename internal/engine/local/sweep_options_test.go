package local_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// How a sweep meets the other options of a run, a protected pipeline and a
// damaged record (#321, sections 2 and 7).

// lateRow is a source of rows 1 and 3 that each pipeline has loaded, and then
// row 2, which came too late: below the watermark, so that only a sweep
// finds it.
func lateRow(t *testing.T, f *testdb.Fixture, pipelines map[string]string) (dir string) {
	t.Helper()
	changedRows(f, "(1, N'a', '2026-01-01'), (3, N'a', '2026-01-03')")
	dir = projectOf(t, f, pipelines)
	first, _, err := runIn(t, f, dir)
	if err != nil || first.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("the first run: %v, %s", err, reasons(first))
	}
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (2, N'a', '2026-01-02')")
	return dir
}

// oneMissing is what a sweep finds of the late row.
const oneMissing = "3 compared, 1 missing, 0 different, 1 ranges"

// A sweep beside a full refresh, a reread or a reread from a value is refused
// as a whole by plan and by run, before anything is connected to, and nothing
// is recorded.
func TestASweepThatIsRefusedRunsAndRecordsNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := lateRow(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	runs := func() int64 {
		return mssql.Int(one(t, f, "SELECT COUNT(*) FROM _scoot.runs WHERE project = N'"+f.Project+"'"))
	}
	before := runs()
	// An environment that cannot be reached: a refusal does not ask it.
	unreachable := f.Env()
	unreachable[testdb.EnvMSSQLPort] = "1"
	for name, c := range map[string]struct {
		req  engine.RunRequest
		says string
	}{
		"a full refresh":        {engine.RunRequest{FullRefresh: true}, "--sweep and --full-refresh do not go together"},
		"a reread":              {engine.RunRequest{Reread: true}, "--sweep and --reread do not go together"},
		"a reread from a value": {engine.RunRequest{RereadFrom: "2026-01-02"}, "--sweep and --reread-from do not go together"},
	} {
		c.req.ProjectDir, c.req.Sweep = dir, true
		_, planErr := planOf(t, f, engine.PlanRequest(c.req))
		result, _, runErr := runWith(t, env(f.Env()), c.req, nil)
		_, _, awayErr := runWith(t, env(unreachable), c.req, nil)
		for by, err := range map[string]error{"plan": planErr, "run": runErr, "run with the environment away": awayErr} {
			says(t, engineError(t, err, engine.CodeSweepRefused).Message, c.says, "give one of them")
			if err.Error() != planErr.Error() {
				t.Errorf("beside %s: %s says %v, and plan %v", name, by, err, planErr)
			}
		}
		if result.RunID != "" || runs() != before || idsIn(f, "dst") != "1a 3a" {
			t.Errorf("beside %s: %+v, %d runs recorded and the target holds %s; want none more than %d, and 1a 3a", name, result, runs(), idsIn(f, "dst"), before)
		}
	}
}

// A sweep under a used run key skips what had succeeded under it, and sweeps
// what had not. Under a key of its own it sweeps both.
func TestASweepUnderAUsedRunKeySweepsOnlyWhatHadNotSucceeded(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := lateRow(t, f, map[string]string{"a": watermarkPipeline(f, "src", "a", "changed_at"), "b": watermarkPipeline(f, "src", "b", "changed_at")})
	// That night's run: b fails, since the table it then reads is not there.
	writePipeline(t, dir, "b", watermarkPipeline(f, "away", "b", "changed_at"))
	night, _, err := keyed(t, f, dir, "monday")
	if err != nil || outcomes(night) != "a:succeeded b:source_metadata_failed" {
		t.Fatalf("that night's run: %v, %s", err, reasons(night))
	}
	writePipeline(t, dir, "b", watermarkPipeline(f, "src", "b", "changed_at"))
	asked := func(req *engine.RunRequest) { req.Sweep = true }

	for _, want := range []struct{ outcomes, foundInB, b string }{
		{"a:skipped b:succeeded", oneMissing, "1a 2a 3a"},
		{"a:skipped b:skipped", "none", "1a 2a 3a"},
	} {
		result, sink, err := keyed(t, f, dir, "monday", asked)
		if err != nil || outcomes(result) != want.outcomes {
			t.Fatalf("under the used key: %v, %s; want %s", err, reasons(result), want.outcomes)
		}
		if got := found(partOf(t, result, "a")); got != "none" || len(saidOfSweep(sink, "a")) != 0 || idsIn(f, "a") != "1a 3a" {
			t.Errorf("a was skipped: its sweep found %s, the log says %q and its target holds %s", got, saidOfSweep(sink, "a"), idsIn(f, "a"))
		}
		if got := found(partOf(t, result, "b")); got != want.foundInB || idsIn(f, "b") != want.b {
			t.Errorf("the sweep of b found %s and its target holds %s; want %s and %s", got, idsIn(f, "b"), want.foundInB, want.b)
		}
	}
	own, _, err := keyed(t, f, dir, "monday's sweep", asked)
	if err != nil || outcomes(own) != "a:succeeded b:succeeded" || found(partOf(t, own, "a")) != oneMissing || idsIn(f, "a") != "1a 2a 3a" {
		t.Errorf("under a key of its own: %v, %s; a found %s and holds %s", err, reasons(own), found(partOf(t, own, "a")), idsIn(f, "a"))
	}
}

// A protected merge is swept: its late row is loaded, and a row the source has
// purged stays.
func TestAProtectedMergeIsSwept(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := lateRow(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + "protected: true\n"})
	f.Exec("DELETE FROM " + f.Table("src") + " WHERE id = 1")
	plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Sweep: true})
	if err != nil {
		t.Fatal(err)
	}
	if p := planned(t, plan, "dst"); p.Outcome != engine.PlanWouldRun || p.Sweep == nil || !p.Sweep.Compares {
		t.Errorf("the plan: %s, sweep %+v; want it to run and compare", p.Outcome, p.Sweep)
	}
	result, _, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "2 compared, 1 missing, 0 different, 1 ranges" || p.Sweep.NotAtSource != 1 {
		t.Errorf("the sweep found %s; %+v", got, p.Sweep)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3a" {
		t.Errorf("the target holds %s, want 1a 2a 3a", got)
	}
}

// Load state this engine cannot read stops a sweep as it stops an ordinary
// run: in plan and in run, on a protected pipeline too, with the target and
// the record as they were, no table left behind and --reread named.
func TestADamagedRecordStopsASweep(t *testing.T) {
	t.Parallel()
	for name, more := range map[string]string{"open": "", "protected": "protected: true\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			dir := lateRow(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at") + more})
			const document = `{"column":"changed_at","family":"datetime","source_type":"datetime2(3)","value":"2026-01-03 00:00:00.000000","source":"src","reads":"dbo.orders"}`
			for _, damage := range []struct{ kind, format, document, says string }{
				{"fingerprints", "1", "{}", `a record of the kind "fingerprints"`},
				{"watermark", "2", document, "format 2"},
				{"watermark", "1", "changed_at 2026-01-03", "not the JSON of format 1"},
			} {
				f.Exec(fmt.Sprintf("UPDATE _scoot.load_state SET kind = N'%s', format = %s, document = N'%s' WHERE project = N'%s'",
					damage.kind, damage.format, damage.document, f.Project))
				before := loadStateOf(f, "dst")
				if len(before) != 1 {
					t.Fatalf("the damaged load state is %q", before)
				}
				plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Sweep: true})
				if err != nil {
					t.Fatal(err)
				}
				entry := blockedBy(t, plan, "dst", engine.BlockLoadStateDamaged)
				result, _, err := sweep(t, f, dir)
				p := failedPipeline(t, result, err, engine.BlockLoadStateDamaged)
				says(t, p.Error.Message, damage.says, "is damaged", "run with --reread")
				if entry.Block == nil || entry.Block.Message != p.Error.Message || entry.Sweep != nil || p.Sweep != nil {
					t.Errorf("%s: the plan says %+v and of the sweep %+v; the run %q and %+v", damage.says, entry.Block, entry.Sweep, p.Error.Message, p.Sweep)
				}
				if got := idsIn(f, "dst"); got != "1a 3a" {
					t.Errorf("%s: the target holds %s, want it as it was", damage.says, got)
				}
				if got := loadStateOf(f, "dst"); !reflect.DeepEqual(got, before) {
					t.Errorf("%s: the load state is %q, want it as it was, %q", damage.says, got, before)
				}
				if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
					t.Errorf("%s: a table is left beside the target", damage.says)
				}
			}
			repaired, _, err := reread(t, f, dir)
			succeeded(t, repaired, err)
			if got := idsIn(f, "dst"); got != "1a 2a 3a" {
				t.Errorf("after the reread the target holds %s, want 1a 2a 3a", got)
			}
			after, _, err := sweep(t, f, dir)
			if got := found(succeeded(t, after, err)); got != "3 compared, 0 missing, 0 different, 0 ranges" {
				t.Errorf("a sweep after the reread found %s", got)
			}
		})
	}
}

// A sweep is asked of the selected pipelines and of no other.
func TestOnlyTheSelectedPipelinesAreSwept(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	pipelines := map[string]string{}
	for _, name := range []string{"a", "b", "c"} {
		pipelines[name] = watermarkPipeline(f, "src", name, "changed_at")
	}
	dir := lateRow(t, f, pipelines)
	holds := func(want string) {
		t.Helper()
		if got := idsIn(f, "a") + ", " + idsIn(f, "b") + ", " + idsIn(f, "c"); got != want {
			t.Errorf("the targets hold %s; want %s", got, want)
		}
	}
	result, _, err := sweep(t, f, dir, func(req *engine.RunRequest) { req.Select = []string{"b"} })
	if p := succeeded(t, result, err); p.Pipeline != "b" || found(p) != oneMissing {
		t.Errorf("with --select b: %s found %s", p.Pipeline, found(p))
	}
	holds("1a 3a, 1a 2a 3a, 1a 3a")
	result, _, err = sweep(t, f, dir, func(req *engine.RunRequest) { req.Exclude = []string{"b", "c"} })
	if p := succeeded(t, result, err); p.Pipeline != "a" || found(p) != oneMissing {
		t.Errorf("with --exclude b c: %s found %s", p.Pipeline, found(p))
	}
	holds("1a 2a 3a, 1a 2a 3a, 1a 3a")
}
