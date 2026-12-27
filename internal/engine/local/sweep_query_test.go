package local_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// filedQuery is a merge by id of a query file of a source, past the watermark
// column.
func filedQuery(f *testdb.Fixture, source, file, target, watermark string) string {
	return "source: " + source + "\nquery_file: " + file + "\ntarget: " + f.Table(target) + "\nstrategy: merge\nkey: [id]\nwatermark: " + watermark + "\n"
}

// aQueryIsSwept checks, for the pipelines dst and dst_filed that have loaded
// ten rows a day apart with an overlap of a day, that a sweep finds and loads
// the row and the change that add made days below the overlap, which an
// ordinary run leaves out, and that a second sweep finds nothing.
func aQueryIsSwept(t *testing.T, f *testdb.Fixture, add func(), run func(sweep bool) (engine.RunResult, *events)) {
	t.Helper()
	targets := []string{"dst", "dst_filed"}
	each := func(when string, sweep bool, held, compared, changed string) {
		t.Helper()
		result, sink := run(sweep)
		for _, target := range targets {
			p := partOf(t, result, target)
			if p.Error != nil {
				t.Fatalf("%s, %s: %s: %s", target, when, p.Error.Code, p.Error.Message)
			}
			if got := idsIn(f, target); got != held {
				t.Errorf("%s, %s: the target holds %s, want %s", target, when, got, held)
			}
			if got := found(p); got != compared {
				t.Errorf("%s, %s: the sweep found: %s, want %s", target, when, got, compared)
			}
			if got := summary(p); changed != "" && got != changed {
				t.Errorf("%s, %s: the change summary is %s, want %s", target, when, got, changed)
			}
			if got := watermarkOf(t, f, target); got != "2026-01-10 11:00:00.000000" {
				t.Errorf("%s, %s: the watermark is %s", target, when, got)
			}
			for _, line := range saidOfSweep(sink, target) {
				if strings.Contains(line, "has no effect") {
					t.Errorf("%s, %s: the log says %q", target, when, line)
				}
			}
		}
	}
	const loaded = "10a 20a 30a 40a 50a 60a 70a 80a 90a 100a"
	each("the first run", false, loaded, "none", "")
	add()
	each("an ordinary run", false, loaded, "none", "")
	// A range for row 3 and one for row 11, and the ordinary read's rows 9
	// and 10.
	each("the sweep", true, "10a 20a 30b 40a 50a 60a 70a 80a 90a 100a 110a", "11 compared, 1 missing, 1 different, 2 ranges", "4 4 3 null")
	each("a second sweep", true, "10a 20a 30b 40a 50a 60a 70a 80a 90a 100a 110a", "11 compared, 0 missing, 0 different, 0 ranges", "2 2 2 null")
}

// A sweep compares a merge of a query, and of a query file, as it does one of
// a table: the key read is a SELECT of the key and the watermark column with
// the query as its source, so a key the query computes and a watermark column
// it renames and computes are read by the names the query gives them (#321,
// section 3).
func TestASweepLoadsARowAndAChangeFromASQLServerQueryAndAQueryFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	var rows []string
	for day := 1; day <= 10; day++ {
		rows = append(rows, fmt.Sprintf("(%d, N'a', '2026-01-%02dT10:00:00')", day, day))
	}
	changedRows(f, strings.Join(rows, ", "))
	src := f.Table("src")
	query := "SELECT s.id * 10 AS id, s.note, DATEADD(hour, 1, s.changed_at) AS [Changed On]\nFROM " + src + " AS s -- an hour on"
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile(),
		"pipelines/dst.yaml":       watermarkedQuery(f, "src", query, "dst", "changed on") + "overlap: 1 day\n",
		"pipelines/dst_filed.yaml": filedQuery(f, "src", "orders.sql", "dst_filed", "changed on") + "overlap: 1 day\n",
		"queries/orders.sql":       query,
	})
	aQueryIsSwept(t, f,
		func() {
			f.Exec("INSERT INTO " + src + " VALUES (11, N'a', '2026-01-05T12:00:00'); UPDATE " + src + " SET note = N'b', changed_at = '2026-01-03T18:00:00' WHERE id = 3")
		},
		func(sweep bool) (engine.RunResult, *events) {
			result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result, sink
		})
}

// From an Oracle query and query file too, which name the key and the
// watermark column in their own case.
func TestASweepLoadsARowAndAChangeFromAnOracleQueryAndAQueryFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, CHANGED_AT TIMESTAMP(3) NOT NULL")
	at := func(day int, time string) string {
		return fmt.Sprintf("TO_TIMESTAMP('2026-01-%02d %s', 'YYYY-MM-DD HH24:MI:SS')", day, time)
	}
	for day := 1; day <= 10; day++ {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', %s)", table, day, at(day, "10:00:00")))
	}
	query := "SELECT CAST(s.ID * 10 AS NUMBER(9)) AS \"Id\", s.NOTE, s.CHANGED_AT + INTERVAL '1' HOUR AS \"Changed On\"\nFROM " + table + " s -- an hour on"
	dir := writeProject(t, map[string]string{
		"scoot_project.yaml": f.ProjectFile(), "sources/ora.yaml": o.SourceFile(),
		"pipelines/dst.yaml":       watermarkedQuery(f, "ora", query, "dst", "changed on") + "overlap: 1 day\n",
		"pipelines/dst_filed.yaml": filedQuery(f, "ora", "orders.sql", "dst_filed", "changed on") + "overlap: 1 day\n",
		"queries/orders.sql":       query,
	})
	vars := f.Env()
	for name, value := range o.Env() {
		vars[name] = value
	}
	aQueryIsSwept(t, f,
		func() {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (11, 'a', %s)", table, at(5, "12:00:00")))
			o.Exec(fmt.Sprintf("UPDATE %s SET NOTE = 'b', CHANGED_AT = %s WHERE ID = 3", table, at(3, "18:00:00")))
		},
		func(sweep bool) (engine.RunResult, *events) {
			result, sink, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result, sink
		})
}

// Every type a watermark can be of is swept through a query as through a
// table, every other one from a query file: the range is written around the
// query in the column's own type.
func TestASweepOfAQueryFindsARowTheTargetLacksOnEverySQLServerType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := sqlServerSweptTypes
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile()}
	for i, c := range types {
		table, name := f.Table(fmt.Sprintf("src_%02d", i)), fmt.Sprintf("dst_%02d", i)
		f.Exec("CREATE TABLE " + table + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, N'a', %s), (2, N'a', %s)", table, c.below, c.greatest))
		query := "SELECT s.id, s.note, s.mark AS [Mark of]\nFROM " + table + " AS s -- newest last"
		files["pipelines/"+name+".yaml"] = watermarkedQuery(f, "src", query, name, "mark of")
		if i%2 == 1 {
			files["pipelines/"+name+".yaml"] = filedQuery(f, "src", name+".sql", name, "mark of")
			files["queries/"+name+".sql"] = query
		}
	}
	dir := writeProject(t, files)
	loseGreatest := func(i int) { f.Exec(fmt.Sprintf("DELETE FROM %s WHERE id = 2", f.Table(fmt.Sprintf("src_%02d", i)))) }
	aRowTheTargetLacksOfEachType(t, f, types, loseGreatest, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

func TestASweepOfAQueryFindsARowTheTargetLacksOnEveryOracleType(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	types := oracleSweptTypes()
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/ora.yaml": o.SourceFile()}
	tables := make([]string, len(types))
	for i, c := range types {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, 'a', %s)", table, c.below))
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (2, 'a', %s)", table, c.greatest))
		tables[i] = table
		name := fmt.Sprintf("dst_%02d", i)
		query := "SELECT s.ID, s.NOTE, s.MARK AS \"Mark of\"\nFROM " + table + " s -- newest last"
		files["pipelines/"+name+".yaml"] = watermarkedQuery(f, "ora", query, name, "mark of")
		if i%2 == 1 {
			files["pipelines/"+name+".yaml"] = filedQuery(f, "ora", name+".sql", name, "mark of")
			files["queries/"+name+".sql"] = query
		}
	}
	dir := writeProject(t, files)
	vars := f.Env()
	for name, value := range o.Env() {
		vars[name] = value
	}
	loseGreatest := func(i int) { o.Exec("DELETE FROM " + tables[i] + " WHERE id = 2") }
	aRowTheTargetLacksOfEachType(t, f, types, loseGreatest, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

// A query that SQL Server does not take as the source of a SELECT is refused
// before a sweep as before any run, by plan and by run, in the same words: on
// a first run, and when a query that has loaded is edited into one.
func TestASQLServerQueryThatCannotBeWrappedIsRefusedBeforeASweepAsBeforeAnyRun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02')")
	from := f.Table("src")
	project := func(target, query string) string {
		return projectOf(t, f, map[string]string{target: watermarkedQuery(f, "src", query, target, "changed_at")})
	}
	first, _, err := runIn(t, f, project("loaded", "SELECT id, note, changed_at FROM "+from))
	succeeded(t, first, err)
	for query, says := range map[string]string{
		"WITH recent AS (SELECT * FROM " + from + ")\nSELECT id, note, changed_at FROM recent": "write the WITH as a subquery",
		"SELECT id, note, changed_at FROM " + from + "\nORDER BY changed_at":                   "take the ORDER BY out",
	} {
		for _, target := range []string{"fresh", "loaded"} {
			dir := project(target, query)
			var said []string
			for _, swept := range []bool{false, true} {
				plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Sweep: swept})
				if err != nil {
					t.Fatal(err)
				}
				p := blockedBy(t, plan, target, engine.BlockInvalidWatermark)
				if p.Block == nil {
					t.FailNow()
				}
				if p.Sweep != nil {
					t.Errorf("%s, %s: the plan says of the sweep of a blocked pipeline: %+v", target, says, p.Sweep)
				}
				result, sink, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: swept}, nil)
				if err != nil {
					t.Fatal(err)
				}
				said = append(said, p.Block.Message, failedWith(t, result, engine.BlockInvalidWatermark))
				if lines := saidOfSweep(sink, target); len(lines) != 0 {
					t.Errorf("%s, %s: the log says of the sweep %q", target, says, lines)
				}
			}
			for _, message := range said {
				if message != said[0] || !strings.Contains(message, says) || !strings.Contains(message, "the watermark of "+target+" cannot be used with the query") {
					t.Errorf("%s: plan and run, without --sweep and with it, say %q; want each the same, with %q", target, said, says)
					break
				}
			}
		}
		if exists(t, f, "fresh") {
			t.Error("the target of a refused query was created")
		}
		if got := idsIn(f, "loaded"); got != "1a 2a" {
			t.Errorf("the target of a query that was refused holds %s, want 1a 2a", got)
		}
	}
}

// A sweep finds the rows a widened query brings in below the watermark and
// loads them. The warning of a changed query says that the sweep looks for
// them, where an ordinary run says they are not loaded, and that only a reread
// loads a change to another column; the watermark's record then says what was
// read, so the next run does not warn. A query narrowed again shows the rows
// it leaves out as rows the source no longer has, and a change to what the
// query computes in another column is not loaded (#321, sections 5 to 7).
func TestASweepLoadsTheRowsAWidenedQueryBringsInBelowTheWatermark(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	changedRows(f, "(1, N'a', '2026-01-01'), (2, N'a', '2026-01-02'), (3, N'x', '2026-01-01'), (4, N'x', '2026-01-03')")
	project := func(query string) string {
		return writeProject(t, map[string]string{
			"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile(),
			"pipelines/dst.yaml": filedQuery(f, "src", "orders.sql", "dst", "changed_at"), "queries/orders.sql": query,
		})
	}
	narrow := "SELECT id, note, changed_at\nFROM " + f.Table("src") + "\nWHERE note = N'a'\n"
	wide := strings.Replace(narrow, "WHERE note = N'a'\n", "", 1)
	const looks, notLoaded = "the sweep looks for the rows the change brings in below it", "is not loaded until it changes"
	// swept sweeps the project, and returns the pipeline's part with the one
	// warning of a changed query, which the plan gives in the same words.
	swept := func(dir string) (engine.PipelineResult, string, *events) {
		t.Helper()
		plan, err := planOf(t, f, engine.PlanRequest{ProjectDir: dir, Sweep: true})
		if err != nil {
			t.Fatal(err)
		}
		warnings := planned(t, plan, "dst").Warnings
		if len(warnings) != 1 || warnings[0].Code != engine.WarnSourceChanged {
			t.Fatalf("the plan of the sweep warns %+v, want of the changed query alone", warnings)
		}
		result, sink, err := sweep(t, f, dir)
		p := succeeded(t, result, err)
		if !slices.Contains(warned(sink), warnings[0].Message) {
			t.Errorf("the run warns %q, and the plan %q", warned(sink), warnings[0].Message)
		}
		says(t, warnings[0].Message, "the query file queries/orders.sql is not the text", looks, "only a reread loads", "--reread")
		if strings.Contains(warnings[0].Message, notLoaded) {
			t.Errorf("under a sweep the warning says that the rows are not loaded: %s", warnings[0].Message)
		}
		return p, warnings[0].Message, sink
	}
	quiet := func(when, dir, held string) {
		t.Helper()
		plan, err := planIn(t, f, dir)
		if err != nil {
			t.Fatal(err)
		}
		result, sink, err := runIn(t, f, dir)
		succeeded(t, result, err)
		if got := append(warned(sink), messagesOf(planned(t, plan, "dst").Warnings)...); len(got) != 0 {
			t.Errorf("%s: an ordinary run and its plan warn %q, want nothing", when, got)
		}
		if got := idsIn(f, "dst"); got != held {
			t.Errorf("%s: the target holds %s, want %s", when, got, held)
		}
	}
	quiet("the first run", project(narrow), "1a 2a")

	// Without a sweep the plan says what an ordinary run would: row 3 stays out.
	plan, err := planIn(t, f, project(wide))
	if err != nil {
		t.Fatal(err)
	}
	if w := planned(t, plan, "dst").Warnings; len(w) != 1 || !strings.Contains(w[0].Message, notLoaded) || strings.Contains(w[0].Message, looks) {
		t.Errorf("the plan of an ordinary run of the widened query warns %+v", w)
	}
	p, _, _ := swept(project(wide))
	// Row 4 is past the watermark, and no sweep is needed for it; row 3 is
	// below, and is found.
	if got := found(p); got != "4 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep of the widened query found: %s", got)
	}
	if got := idsIn(f, "dst"); got != "1a 2a 3x 4x" {
		t.Errorf("after the sweep the target holds %s, want 1a 2a 3x 4x", got)
	}
	quiet("the run after the sweep", project(wide), "1a 2a 3x 4x")

	// What the query computes in another column: every row differs now, and
	// none in its key or its watermark column.
	loud := strings.Replace(wide, "SELECT id, note,", "SELECT id, UPPER(note) AS note,", 1)
	p, _, _ = swept(project(loud))
	if got := found(p); got != "4 compared, 0 missing, 0 different, 0 ranges" {
		t.Errorf("the sweep of a query that computes another note found: %s", got)
	}
	// The row at the watermark is read again as on any run, and no other.
	if got := idsIn(f, "dst"); got != "1a 2a 3x 4X" {
		t.Errorf("after it the target holds %s, want 1a 2a 3x 4X: a sweep does not load a change to another column", got)
	}

	// Narrowed again: rows 3 and 4 are rows the source no longer has, and stay.
	p, _, sink := swept(project(narrow))
	if got, lost := found(p), notAtSource(t, p); got != "2 compared, 0 missing, 0 different, 0 ranges" || lost != 2 {
		t.Errorf("the sweep of the narrowed query found: %s, and %d rows the source no longer has; want 2", got, lost)
	}
	if got := warnedOfNotAtSource(sink); len(got) != 1 {
		t.Errorf("the warnings of rows the source no longer has: %q, want one", got)
	}
	quiet("the run after the query was narrowed", project(narrow), "1a 2a 3x 4X")
}

// messagesOf are the messages of warnings.
func messagesOf(warnings []engine.Warning) []string {
	var out []string
	for _, w := range warnings {
		out = append(out, w.Message)
	}
	return out
}

// An Oracle query whose result has a LOB, a row id, a JSON column and a
// timestamp with a local time zone, which scoot reads through expressions of
// its own, is swept: with those columns beside the key, with a row id as the
// key, and with the local time zone timestamp in the key. The row the sweep
// loads has the values a read of every row gives it.
func TestASweepOfAnOracleQueryThatIsWrappedAnyway(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := o.CreateTable("SRC", `ID NUMBER(9) NOT NULL, CHANGED DATE NOT NULL, BODY CLOB, NBODY NCLOB, SCAN BLOB, RID ROWID NOT NULL, URID UROWID, JS JSON,
		TL TIMESTAMP(6) WITH LOCAL TIME ZONE NOT NULL`)
	o.Exec("INSERT INTO " + table + ` VALUES (1, DATE '2026-12-01', 'a clob', N'Zoë', HEXTORAW('00FF10'), 'AAAAAAAAAAAAAAAAAB', 'AAAAAAAAAAAAAAAAAC', '{"a":1}',
		TIMESTAMP '2024-03-05 12:34:56.123456 +05:00')`)
	// An empty LOB is not a NULL.
	o.Exec("INSERT INTO " + table + ` VALUES (2, DATE '2026-12-10', EMPTY_CLOB(), EMPTY_CLOB(), EMPTY_BLOB(), 'AAAAAAAAAAAAAAAAAD', NULL, NULL,
		TIMESTAMP '1900-03-05 00:00:00.000001 -08:00')`)
	o.Exec("INSERT INTO " + table + ` VALUES (3, DATE '2026-12-20', NULL, NULL, NULL, 'AAAAAAAAAAAAAAAAAE', NULL, NULL, TIMESTAMP '2025-01-01 00:00:00 +00:00')`)

	query := "SELECT ID, CHANGED, BODY, NBODY, SCAN, RID, URID, JS, TL FROM " + table + "\nORDER BY CHANGED DESC, ID -- newest first"
	keyed := func(target, key string) string {
		return strings.Replace(watermarkedQuery(f, "ora", query, target, "changed"), "key: [id]", "key: ["+key+"]", 1)
	}
	swept := []string{"by_id", "by_row_id", "by_local_time"}
	dir, vars := oracleProject(t, f, o, map[string]string{
		"by_id": keyed("by_id", "id"), "by_row_id": keyed("by_row_id", "rid"), "by_local_time": keyed("by_local_time", "id, tl"),
		"whole": strings.Replace(keyed("whole", "id"), "watermark: changed\n", "", 1),
	})
	rows := func(target string) string {
		t.Helper()
		var out []string
		for _, r := range f.Query(`SELECT CONCAT_WS(N'|', ID, CONVERT(nvarchar(30), CHANGED, 126), N'[' + BODY + N']', N'[' + NBODY + N']', CONVERT(nvarchar(100), SCAN, 1),
			RID, URID, JS, CONVERT(nvarchar(40), TL, 127)) AS r FROM ` + f.Table(target) + " ORDER BY ID") {
			out = append(out, mssql.String(r[0]))
		}
		return strings.Join(out, "\n")
	}
	run := func(when string, sweep bool, compared string) {
		t.Helper()
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		everySucceeded(t, result, err)
		for _, target := range swept {
			if got := found(partOf(t, result, target)); got != compared {
				t.Errorf("%s, %s: the sweep found: %s, want %s", target, when, got, compared)
			}
		}
	}
	run("the first run", false, "none")
	want := rows("whole")
	for _, says := range []string{"[a clob]", "[]", "0x00FF10", "AAAAAAAAAAAAAAAAAB", `{"a":1}`, "2024-03-05T07:34:56.123456"} {
		if !strings.Contains(want, says) {
			t.Fatalf("the rows read without a watermark lack %s:\n%s", says, want)
		}
	}
	for _, target := range swept {
		f.Exec("DELETE FROM " + f.Table(target) + " WHERE ID = 1")
	}
	run("an ordinary run", false, "none")
	for _, target := range swept {
		if got := rowsIn(t, f, target); got != 2 {
			t.Errorf("%s: an ordinary run left the target with %d rows, want 2", target, got)
		}
	}
	run("the sweep", true, "3 compared, 1 missing, 0 different, 1 ranges")
	for _, target := range swept {
		if got := rows(target); got != want {
			t.Errorf("%s: after the sweep the rows are\n%s\nand a read of every row gives\n%s", target, got, want)
		}
	}
	run("a second sweep", true, "3 compared, 0 missing, 0 different, 0 ranges")
}
