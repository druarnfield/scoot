package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The cases that cross what was built side by side (#332): a sweep of a query
// under duplicate_keys: newest, one under newest that reads many ranges, one
// of a narrowed query, and one of a query whose watermark column changed type,
// each on both kinds of source.

// crossedSource is a source table of either kind that keeps every version of a
// row, with the project's files and variables that read it.
type crossedSource struct {
	t *testing.T
	f *testdb.Fixture
	// name is the source's name in the project, and table the table's name in
	// the source's own SQL.
	name, table string
	files, vars map[string]string
	exec        func(sql string)
	// at is a time of January 2026 in the source's own SQL.
	at func(day int, clock string) string
}

// onEachSource runs a test on a SQL Server source and on an Oracle one, whose
// table has the columns code, note and changed_at and no row.
func onEachSource(t *testing.T, test func(t *testing.T, s crossedSource)) {
	t.Helper()
	t.Run("SQL Server", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		s := crossedSource{t: t, f: f, name: "src", table: f.Table("src"), vars: f.Env(), exec: f.Exec,
			files: map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": f.SourceFile()},
			at:    func(day int, clock string) string { return fmt.Sprintf("'2026-01-%02dT%s'", day, clock) },
		}
		s.exec("CREATE TABLE " + s.table + " (code int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NOT NULL)")
		test(t, s)
	})
	t.Run("Oracle", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		o := testdb.NewOracle(t)
		s := crossedSource{t: t, f: f, name: "ora", vars: f.Env(), exec: o.Exec,
			files: map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/ora.yaml": o.SourceFile()},
			at: func(day int, clock string) string {
				return fmt.Sprintf("TO_TIMESTAMP('2026-01-%02d %s', 'YYYY-MM-DD HH24:MI:SS')", day, clock)
			},
		}
		for name, value := range o.Env() {
			s.vars[name] = value
		}
		s.table = o.CreateTable("SRC", "CODE NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, CHANGED_AT TIMESTAMP(3) NOT NULL")
		test(t, s)
	})
}

// add adds a version of a row to the source.
func (s crossedSource) add(code int, note, at string) {
	s.exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s', %s)", s.table, code, note, at))
}

// project writes a project whose one pipeline, dst, merges by code past
// changed_at what reads says, with more lines of its own.
func (s crossedSource) project(reads, more string) string {
	files := map[string]string{"pipelines/dst.yaml": "source: " + s.name + "\n" + reads + "\ntarget: " + s.f.Table("dst") +
		"\nstrategy: merge\nkey: [code]\nwatermark: changed_at\n" + more}
	for name, text := range s.files {
		files[name] = text
	}
	return writeProject(s.t, files)
}

// run runs the project, swept or not, and returns its pipeline's part.
func (s crossedSource) run(dir string, sweep bool) (engine.PipelineResult, *events) {
	s.t.Helper()
	result, sink, err := runWith(s.t, env(s.vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
	return succeeded(s.t, result, err), sink
}

// holds checks every row of the target, as its code and its note.
func (s crossedSource) holds(when, want string) {
	s.t.Helper()
	var out []string
	for _, r := range s.f.Query("SELECT CONCAT(code, N'=', note) AS r FROM " + s.f.Table("dst") + " ORDER BY code, note") {
		out = append(out, mssql.String(r[0]))
	}
	if got := strings.Join(out, " "); got != want {
		s.t.Errorf("%s the target holds %s, want %s", when, got, want)
	}
}

// A query is swept under duplicate_keys: newest as a table is: the newest row
// of each key that the query returns is compared, a late row is loaded, and
// the older version its range reads is not merged over a newer row. The
// watermark column is one the query computes.
func TestASweepOfAQueryUnderNewestComparesTheNewestRowOfEachKeyAndMergesNoOlderOne(t *testing.T) {
	t.Parallel()
	onEachSource(t, func(t *testing.T, s crossedSource) {
		s.add(1, "v1", s.at(3, "09:00:00"))
		s.add(1, "v2", s.at(6, "09:00:00"))
		s.add(3, "v1", s.at(10, "09:00:00"))
		// Left out by the query, and the newest of its key at the source.
		s.add(1, "draft", s.at(8, "09:00:00"))
		hourOn := map[string]string{"src": "DATEADD(hour, 1, s.changed_at)", "ora": "s.changed_at + INTERVAL '1' HOUR"}[s.name]
		dir := s.project("query: |\n  SELECT s.code, s.note, "+hourOn+" AS changed_at\n  FROM "+s.table+" s\n  WHERE s.note <> 'draft'", "duplicate_keys: newest\n")
		s.run(dir, false)
		s.holds("after the first run", "1=v2 3=v1")

		p, _ := s.run(dir, true)
		if got := found(p); got != "2 compared, 0 missing, 0 different, 0 ranges" {
			t.Errorf("with two versions of a key, the sweep found: %s", got)
		}

		// A late row at the time the older version of 1 has.
		s.add(2, "v1", s.at(3, "09:00:00"))
		p, _ = s.run(dir, false)
		if p.Sweep != nil {
			t.Errorf("an ordinary run compared: %s", found(p))
		}
		s.holds("after an ordinary run", "1=v2 3=v1")
		p, _ = s.run(dir, true)
		if got := found(p); got != "3 compared, 1 missing, 0 different, 1 ranges" {
			t.Errorf("with a late row, the sweep found: %s", got)
		}
		// The late row, the older version beside it and the row at the
		// watermark are read; the older version is left out.
		if got := summary(p); got != "3 2 1 null" {
			t.Errorf("the change summary is %s, want 3 2 1 null", got)
		}
		s.holds("after the sweep", "1=v2 2=v1 3=v1")
		p, _ = s.run(dir, true)
		if got := found(p); got != "3 compared, 0 missing, 0 different, 0 ranges" {
			t.Errorf("a second sweep found: %s", got)
		}
		s.holds("after a second sweep", "1=v2 2=v1 3=v1")
	})
}

// Under newest a sweep that reads many ranges brings back an older version in
// none of them: neither of a key whose newest row is past every range, nor of
// one whose newest row is in a later range or between two. The older versions
// of a key that was lost are left out as well.
func TestASweepUnderNewestBringsBackNoOlderVersionInAnyOfManyRanges(t *testing.T) {
	t.Parallel()
	onEachSource(t, func(t *testing.T, s crossedSource) {
		// Every day but the last has a version of key 1 and of key 2, and a
		// key of its own at the same time; between them, at noon, a row that no
		// range should read. Key 2 ends on day 5.
		const days = 9
		for day := 1; day <= days; day++ {
			s.add(1, fmt.Sprintf("v%d", day), s.at(day, "10:00:00"))
			if day <= 5 {
				s.add(2, fmt.Sprintf("v%d", day), s.at(day, "10:00:00"))
			}
			s.add(10+day, "own", s.at(day, "10:00:00"))
			s.add(20+day, "noon", s.at(day, "12:00:00"))
		}
		s.add(99, "last", s.at(days+1, "10:00:00"))
		dir := s.project("table: "+s.table, "duplicate_keys: newest\n")
		s.run(dir, false)
		var want []string
		want = append(want, "1=v9", "2=v5")
		for day := 1; day <= days; day++ {
			want = append(want, fmt.Sprintf("%d=own", 10+day))
		}
		for day := 1; day <= days; day++ {
			want = append(want, fmt.Sprintf("%d=noon", 20+day))
		}
		want = append(want, "99=last")
		all := strings.Join(want, " ")
		s.holds("after the first run", all)

		// The row of its own of each day is lost, and key 2 with its five
		// versions: a range for each day.
		s.f.Exec("DELETE FROM " + s.f.Table("dst") + " WHERE code = 2 OR note = N'own'")
		p, _ := s.run(dir, true)
		if got := found(p); got != "21 compared, 10 missing, 0 different, 9 ranges" {
			t.Errorf("the sweep found: %s", got)
		}
		// Nine versions of key 1, five of key 2, the nine rows and the last
		// are read. Ten were missing, and the last is read on every run.
		if got := summary(p); got != "24 11 1 null" {
			t.Errorf("the change summary is %s, want 24 11 1 null", got)
		}
		s.holds("after the sweep", all)
		p, _ = s.run(dir, true)
		if got := found(p); got != "21 compared, 0 missing, 0 different, 0 ranges" {
			t.Errorf("a second sweep found: %s", got)
		}
		s.holds("after a second sweep", all)
	})
}

// The rows a narrowed query leaves out are rows the source no longer has: a
// sweep counts them in its warning, its result and the run record, and they
// stay. A row that the narrowed query still returns and the target lost is
// loaded by the same sweep.
func TestASweepOfANarrowedQueryCountsTheRowsItLeavesOut(t *testing.T) {
	t.Parallel()
	onEachSource(t, func(t *testing.T, s crossedSource) {
		for code := 1; code <= 6; code++ {
			note := "keep"
			if code%2 == 0 {
				note = "drop"
			}
			s.add(code, note, s.at(code, "10:00:00"))
		}
		s.add(7, "keep", s.at(7, "10:00:00"))
		wide := "query: |\n  SELECT s.code, s.note, s.changed_at\n  FROM " + s.table + " s"
		s.run(s.project(wide, ""), false)
		s.f.Exec("DELETE FROM " + s.f.Table("dst") + " WHERE code = 3")

		narrow := s.project(wide+"\n  WHERE s.note = 'keep'", "")
		for i, want := range []string{"4 compared, 1 missing, 0 different, 1 ranges", "4 compared, 0 missing, 0 different, 0 ranges"} {
			p, sink := s.run(narrow, true)
			if got := found(p); got != want {
				t.Errorf("sweep %d of the narrowed query found: %s, want %s", i+1, got, want)
			}
			if got := notAtSource(t, p); got != 3 {
				t.Errorf("sweep %d counted %d rows the source no longer has, want 3", i+1, got)
			}
			says := " holds 3 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay"
			if got := warnedOfNotAtSource(sink); len(got) != 1 || !strings.HasSuffix(got[0], says) {
				t.Errorf("sweep %d warns %q, want one that ends %q", i+1, got, says)
			}
			s.holds(fmt.Sprintf("after sweep %d", i+1), "1=keep 2=drop 3=keep 4=drop 5=keep 6=drop 7=keep")
		}
	})
}

// A query whose watermark column changed type within its family since the
// watermark was recorded is swept as a table is: the rows at both ends of the
// range are read, by the values the query gives now.
func TestASweepOfAQueryReadsBothEndsOfARangeAfterASQLServerTypeChange(t *testing.T) {
	t.Parallel()
	aSweepAfterASQLServerTypeChange(t, pinnedQuery)
}

func TestASweepOfAQueryReadsBothEndsOfARangeAfterAnOracleTypeChange(t *testing.T) {
	t.Parallel()
	aSweepAfterAnOracleTypeChange(t, pinnedQuery)
}

// newestSweptType is a type of the watermark column with three values in
// order: those of the two versions of key 1, and the greatest.
type newestSweptType struct {
	name, typ               string
	first, second, greatest string
	columns                 string
}

// aSweepUnderNewestOfEachType checks, for a pipeline of each type whose source
// has two versions of key 1 below its greatest row, that a sweep finds nothing
// at first. Then late adds, at the same two values, two versions of key 2 and
// one of key 4 at the older: the sweep loads both keys, key 2 by its newer
// version, and does not merge the older version of key 1, which the range
// reads. A second sweep finds nothing. Pipeline name loads the target name.
func aSweepUnderNewestOfEachType(t *testing.T, f *testdb.Fixture, types []newestSweptType, late func(c newestSweptType), run func(sweep bool) engine.RunResult) {
	t.Helper()
	each := func(when string, sweep bool, want, changed, held string) {
		t.Helper()
		result := run(sweep)
		for _, c := range types {
			p := partOf(t, result, c.name)
			if p.Error != nil {
				t.Errorf("%s, %s: %s: %s", c.name, when, p.Error.Code, p.Error.Message)
				continue
			}
			if got := found(p); got != want {
				t.Errorf("%s, %s: the sweep found: %s, want %s", c.name, when, got, want)
			}
			if got := summary(p); got != changed {
				t.Errorf("%s, %s: the change summary is %s, want %s", c.name, when, got, changed)
			}
			var out []string
			for _, r := range f.Query("SELECT CONCAT(code, N'=', note) AS r FROM " + f.Table(c.name) + " ORDER BY code, note") {
				out = append(out, mssql.String(r[0]))
			}
			if got := strings.Join(out, " "); got != held {
				t.Errorf("%s, %s: the target holds %s, want %s", c.name, when, got, held)
			}
		}
	}
	each("the first run", false, "none", "3 2 0 null", "1=v2 3=v1")
	each("a sweep of an unchanged source", true, "2 compared, 0 missing, 0 different, 0 ranges", "1 1 1 null", "1=v2 3=v1")
	for _, c := range types {
		late(c)
	}
	each("an ordinary run", false, "none", "1 1 1 null", "1=v2 3=v1")
	// The range holds both versions of key 1 and of key 2, and key 4; the
	// ordinary read brings key 3.
	each("the sweep", true, "4 compared, 2 missing, 0 different, 1 ranges", "6 3 1 null", "1=v2 2=v2 3=v1 4=v1")
	each("a second sweep", true, "4 compared, 0 missing, 0 different, 0 ranges", "1 1 1 null", "1=v2 2=v2 3=v1 4=v1")
}

// Under newest a sweep tells the newest row of a key by a number as by a date
// (#326 tested a date from SQL Server alone).
func TestASweepUnderNewestOnEachSQLServerFamily(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	types := []newestSweptType{
		{"by_int", "int", "-5", "5", "10", ""},
		{"by_decimal", "decimal(38,10)", "1.0000000001", "1.0000000002", "1234567890123456789012345678.5", ""},
		// Two versions that the target rounds to one value.
		{"by_rounded", "decimal(9,2)", "1.10", "1.20", "9.75", "columns:\n  mark:\n    type: decimal(9,0)\n"},
	}
	pipelines := map[string]string{}
	for _, c := range types {
		table := f.Table("src_" + c.name)
		f.Exec("CREATE TABLE " + table + " (code int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, N'v2', %s), (1, N'v1', %s), (3, N'v1', %s)", table, c.second, c.first, c.greatest))
		pipelines[c.name] = mergePipeline(f, "src_"+c.name, c.name, "code") + "watermark: mark\nduplicate_keys: newest\n" + c.columns
	}
	dir := projectOf(t, f, pipelines)
	aSweepUnderNewestOfEachType(t, f, types,
		func(c newestSweptType) {
			f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (2, N'v2', %s), (2, N'v1', %s), (4, N'v1', %s)", f.Table("src_"+c.name), c.second, c.first, c.first))
		},
		func(sweep bool) engine.RunResult {
			result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// And from Oracle, by a number, a date and a timestamp of nine digits, which
// is staged as the text Oracle prints and cut to six; the last also under an
// override that rounds it.
func TestASweepUnderNewestOnEachOracleFamily(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	first, second, greatest := at("2026-12-01 10:00:00.123455999"), at("2026-12-01 10:00:00.123456001"), at("2026-12-20 10:00:00.123456789")
	types := []newestSweptType{
		{"by_number", "NUMBER", "-2.5", "-2.25", "7.125", ""},
		{"by_scaled", "NUMBER(10,2)", "1.10", "1.20", "9.75", "columns:\n  mark:\n    type: decimal(9,0)\n"},
		{"by_date", "DATE", at("2026-12-01 09:59:59.0"), at("2026-12-01 10:00:00.0"), at("2026-12-20 10:00:00.0"), ""},
		{"by_time", "TIMESTAMP(9)", first, second, greatest, ""},
		{"by_rounded", "TIMESTAMP(9)", first, second, greatest, "columns:\n  mark:\n    type: datetime2(0)\n"},
	}
	pipelines := map[string]string{}
	tables := map[string]string{}
	insert := func(c newestSweptType, code int, note, mark string) {
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, '%s', %s)", tables[c.name], code, note, mark))
	}
	for _, c := range types {
		tables[c.name] = o.CreateTable("SRC_"+strings.ToUpper(c.name), "CODE NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		insert(c, 1, "v2", c.second)
		insert(c, 1, "v1", c.first)
		insert(c, 3, "v1", c.greatest)
		pipelines[c.name] = "source: ora\ntable: " + tables[c.name] + "\ntarget: " + f.Table(c.name) + "\nstrategy: merge\nkey: [code]\nwatermark: mark\nduplicate_keys: newest\n" + c.columns
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	aSweepUnderNewestOfEachType(t, f, types,
		func(c newestSweptType) {
			insert(c, 2, "v2", c.second)
			insert(c, 2, "v1", c.first)
			insert(c, 4, "v1", c.first)
		},
		func(sweep bool) engine.RunResult {
			result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// By a rowversion, which the server gives and no two rows share, the version
// written last is the newest under a sweep too. Keys the target lost come
// back by it, and an older version of another key that lies between two found
// rows is not merged over that key's newer row.
func TestASweepUnderNewestByARowversion(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL, note nvarchar(5) NOT NULL, ver rowversion)")
	for _, row := range []string{"N'b1', N'v1'", "N'b1', N'v2'", "N'a1', N'v1'", "N'd1', N'v1'", "N'a1', N'v2'", "N'c1', N'v1'"} {
		f.Exec("INSERT INTO " + f.Table("src") + " (code, note) VALUES (" + row + ")")
	}
	dir := projectOf(t, f, map[string]string{"dst": newestPipeline(f, "ver")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	recorded := watermarkOf(t, f, "dst")
	each := func(when, want string) {
		t.Helper()
		result, _, err := sweep(t, f, dir)
		p := succeeded(t, result, err)
		if got := found(p); got != want {
			t.Errorf("%s: the sweep found: %s, want %s", when, got, want)
		}
		if got := notes(f); got != "a1=v2 b1=v2 c1=v1 d1=v1" {
			t.Errorf("%s: the target holds %s, want a1=v2 b1=v2 c1=v1 d1=v1", when, got)
		}
		if got := watermarkOf(t, f, "dst"); got != recorded {
			t.Errorf("%s: the watermark is %s, and was %s", when, got, recorded)
		}
	}
	each("an unchanged source", "4 compared, 0 missing, 0 different, 0 ranges")
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE code IN (N'b1', N'd1')")
	// One range from b1's newer version to d1, which reads a1's older one.
	each("two keys the target lost", "4 compared, 2 missing, 0 different, 1 ranges")
	each("a second sweep", "4 compared, 0 missing, 0 different, 0 ranges")

	// The target holds each key by an older version, as if a restore had put
	// them back: both are different, and the newest of each is loaded.
	f.Exec("UPDATE d SET note = s.note, ver = s.ver FROM " + f.Table("dst") + " AS d JOIN " + f.Table("src") + " AS s ON s.code = d.code AND s.note = N'v1' WHERE d.code IN (N'a1', N'b1')")
	each("older versions in the target", "4 compared, 0 missing, 2 different, 2 ranges")
	if exists(t, f, "scoot_load_dst") || exists(t, f, "scoot_load_dst$keys") {
		t.Error("a table is left beside the target")
	}
}
