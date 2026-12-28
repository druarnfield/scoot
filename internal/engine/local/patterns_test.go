package local_test

// A file pattern picks the data files a pipeline reads (file sources spec
// #394, section 5; issue #400), at the engine interface.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// salesColumns are the columns the data files hold.
const salesColumns = "columns:\n  order_no: nvarchar(20)\n  units: int\n"

// newSales is a share whose pipeline, sales, reads what the pattern picks,
// with more lines of its file.
func newSales(t *testing.T, f *testdb.Fixture, pattern, more string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"sales": "source: share\nfiles: '" + pattern + "'\nformat: csv\ntarget: " + f.Table("sales") + "\nstrategy: full\n" + salesColumns + more,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// lines are the rows of a query of one column.
func (s share) lines(query string) []string {
	var out []string
	for _, r := range s.f.Query(query) {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

func (s share) plan(t *testing.T) engine.PipelinePlan {
	t.Helper()
	result, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Plan(context.Background(), engine.PlanRequest{ProjectDir: s.dir})
	if err != nil {
		t.Fatal(err)
	}
	return planned(t, result, "sales")
}

// counts is what the run recorded of its data files.
func (s share) counts(runID string) string {
	return strings.Join(s.lines(`SELECT CONCAT_WS(N' | ', outcome, ISNULL(error_code, N'-'), file_pattern, files_listed, files_matched, ISNULL(CONVERT(nvarchar(10), files_read), N'NULL'), ISNULL(CONVERT(nvarchar(10), rows_extracted), N'NULL'))
FROM _scoot.pipeline_runs WHERE run_id = N'`+runID+`'`), "\n")
}

func TestARunReadsEveryMatchingFileInNameOrderWithItsNameParts(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "drop/**/{region}/sales-{month}.csv", "except: ['**/sales-old*.csv']\nclustered_index: [month]\n")
	s.put(t, "drop/2026/north/sales-10.csv", "order_no,units\nA-1,1\nA-2,2\n")
	s.put(t, "drop/2026/north/sales-09.csv", "units,order_no\n3,A-3\n")
	s.put(t, "drop/it's/sales-Ü 1.csv", "order_no,units\nB-1,4\n")
	s.put(t, "drop/2026/north/sales-old1.csv", "order_no,units\nX,0\n")
	s.put(t, "drop/2026/.old/sales-11.csv", "order_no,units\nX,0\n")
	s.put(t, "drop/2026/north/Sales-12.csv", "order_no,units\nX,0\n")
	s.put(t, "other/north/sales-10.csv", "order_no,units\nX,0\n")

	entry := s.plan(t)
	files, _ := json.Marshal(entry.Files)
	if want := `{"listed":6,"matched":3,"hidden":1,"settling":0,"loaded":0,"fetched":{"files":0,"bytes":0,"compared":0,"hashed":0},"file_set":[` +
		`{"name":"drop/2026/north/sales-09.csv","reason":"new","name_parts":{"month":"09","region":"north"}},` +
		`{"name":"drop/2026/north/sales-10.csv","reason":"new","name_parts":{"month":"10","region":"north"}},` +
		`{"name":"drop/it's/sales-Ü 1.csv","reason":"new","name_parts":{"month":"Ü 1","region":"it's"}}]}`; string(files) != want {
		t.Errorf("the plan's files are\n  %s\nwant\n  %s", files, want)
	}

	result, evs := s.run(t)
	if p := loaded(t, result); p.RowsInserted == nil || *p.RowsInserted != 4 {
		t.Errorf("inserted %v rows, want 4", p.RowsInserted)
	}
	sameLines(t, "the target holds", s.lines(`SELECT CONCAT_WS(N' | ', order_no, units, region, month) FROM `+f.Table("sales")+` ORDER BY order_no`), []string{
		"A-1 | 1 | north | 10", "A-2 | 2 | north | 10", "A-3 | 3 | north | 09", "B-1 | 4 | it's | Ü 1",
	})
	// The name parts stand after the data's columns, in pattern order.
	sameLines(t, "the target's columns are", s.lines(`SELECT CONCAT(c.name, N' ', t.name, N' ', c.max_length, N' ', c.is_nullable) FROM sys.columns AS c
JOIN sys.types AS t ON t.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID(N'`+f.Table("sales")+`') ORDER BY c.column_id`), []string{
		"order_no nvarchar 40 1", "units int 4 1", "region nvarchar 900 1", "month nvarchar 900 1",
	})
	// Each file is logged on its own, in the order of their names.
	var read []string
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			read = append(read, *ev.File+" "+numberOf(ev.Rows))
		}
	}
	sameLines(t, "the files read were", read, []string{"drop/2026/north/sales-09.csv 1", "drop/2026/north/sales-10.csv 2", "drop/it's/sales-Ü 1.csv 1"})
	if got, want := s.counts(result.RunID), "succeeded | - | drop/**/{region}/sales-{month}.csv | 6 | 3 | 3 | 4"; got != want {
		t.Errorf("the run's record holds\n  %s\nwant\n  %s", got, want)
	}
}

// remove takes a data file, or the root itself, away.
func remove(t *testing.T, root, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
}

func numberOf(n *int64) string {
	text, _ := json.Marshal(n)
	return string(text)
}

func TestEveryValueOfTheFileSetThatDoesNotFitIsReported(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "sales-*.csv", "")
	s.put(t, "sales-1.csv", "order_no,units\nA-1,1\nA-2,two\n")
	s.put(t, "sales-2.csv", "order_no,units\nB-1,1\n")
	s.put(t, "sales-3.csv", "order_no,units\nC-1,one\nC-2,2\nC-3,three\n")
	result, evs := s.run(t)
	message := fileRunFailed(t, result, engine.FailExtractFailed)
	// Each file's records are counted on their own.
	for _, want := range []string{
		"3 values of the 3 data files read do not fit the types their columns declare. units: 3 values do not fit int.",
		`sales-1.csv, record 2: "two" is not a number`,
		`sales-3.csv, record 1: "one" is not a number`, `sales-3.csv, record 3: "three" is not a number`,
	} {
		if !strings.Contains(message, want) {
			t.Errorf("the failure lacks\n  %s\nit is\n  %s", want, message)
		}
	}
	finished := 0
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			finished++
		}
	}
	if finished != 3 || exists(t, f, "sales") {
		t.Errorf("%d files were read to their end, want all 3, and the target must not be there", finished)
	}
}

func TestANameThatFitsInTwoWaysBlocksThePlanAndFailsTheRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "sales-{month}-{region}.csv", "")
	s.put(t, "sales-11-north.csv", "order_no,units\nA-1,1\n")
	s.put(t, "sales-2026-10-north.csv", "order_no,units\nA-2,1\n")
	entry := s.plan(t)
	if entry.Block == nil || entry.Block.Code != engine.BlockAmbiguousFileName {
		t.Fatalf("the plan's block is %+v, want ambiguous_file_name", entry.Block)
	}
	for _, want := range []string{"sales-2026-10-north.csv", `month "2026" and region "10-north"`, `month "2026-10" and region "north"`} {
		if !strings.Contains(entry.Block.Message, want) {
			t.Errorf("the block lacks %s: %s", want, entry.Block.Message)
		}
	}
	result := first(s.run(t))
	if message := fileRunFailed(t, result, engine.BlockAmbiguousFileName); message != entry.Block.Message {
		t.Errorf("the run failed with\n  %s\nand the plan is blocked with\n  %s", message, entry.Block.Message)
	}
	if got, want := s.counts(result.RunID), "failed | ambiguous_file_name | sales-{month}-{region}.csv | 2 | 2 | NULL | NULL"; got != want {
		t.Errorf("the run's record holds\n  %s\nwant\n  %s", got, want)
	}
	if exists(t, f, "sales") {
		t.Error("the target was created")
	}
}

func TestNoMatchingFileUnderNoFilesOKSucceedsAndChangesNothing(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "sales-*.csv", "no_files: ok\nallow_empty: true\n")
	s.put(t, "returns.csv", "order_no,units\nX,0\n")

	// Before a first file there is no target, and none is made or recorded.
	if entry := s.plan(t); entry.Outcome != engine.PlanWouldRun || entry.Action != nil || entry.FirstRun {
		t.Errorf("the plan's entry is %+v, want one that would run and changes nothing", entry)
	}
	result, evs := s.run(t)
	loaded(t, result)
	if exists(t, f, "sales") {
		t.Error("the target was created")
	}
	if got := s.lines(`SELECT target FROM _scoot.targets WHERE target LIKE N'%' + LOWER(N'` + f.Schema + `') + N'%'`); len(got) != 0 {
		t.Errorf("the target %v was recorded as managed, and is not there", got)
	}
	if got, want := s.counts(result.RunID), "succeeded | - | sales-*.csv | 0 | 0 | 0 | 0"; got != want {
		t.Errorf("the run's record holds\n  %s\nwant\n  %s", got, want)
	}
	said := false
	for _, ev := range evs.list {
		said = said || ev.Event == engine.EventPipelineFinished && strings.Contains(ev.Message, "no data file matches, which no_files allows")
	}
	if !said {
		t.Errorf("no closing line says that no data file matched: %v", evs.kinds())
	}

	// A file loads, and when it has gone its rows stay, allow_empty or not.
	s.put(t, "sales-1.csv", "order_no,units\nA-1,1\n")
	loaded(t, first(s.run(t)))
	remove(t, s.root, "sales-1.csv")
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds", s.lines(`SELECT order_no FROM `+f.Table("sales")), []string{"A-1"})
}

// A folder that holds no matching name is what no_files speaks of, but a root
// that is gone is a failure whatever it says.
func TestARootThatIsGoneFailsUnderNoFilesOK(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newSales(t, f, "2026/sales-*.csv", "no_files: ok\n")
	s.put(t, "2026/notes.txt", "no data file\n")
	loaded(t, first(s.run(t)))
	remove(t, s.root, ".")
	fileRunFailed(t, first(s.run(t)), engine.BlockSourceUnreachable)
	if entry := s.plan(t); entry.Block == nil || entry.Block.Code != engine.BlockSourceUnreachable {
		t.Errorf("the plan's block is %+v, want source_unreachable", entry.Block)
	}
}
