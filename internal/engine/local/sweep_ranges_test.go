package local_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// minutes is a source of n rows, one for each minute from the start of 2026,
// and a merge of it by id past changed_at with no overlap, after its first
// run. An ordinary read of it reads one row again: the newest.
func minutes(t *testing.T, f *testdb.Fixture, n int) string {
	t.Helper()
	f.Exec("CREATE TABLE " + f.Table("src") + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	f.Exec(fmt.Sprintf("INSERT INTO %s SELECT n.id, N'a', DATEADD(minute, n.id, '2026-01-01') "+
		"FROM (SELECT TOP (%d) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS id FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b) AS n", f.Table("src"), n))
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	return dir
}

// nothingLeftToFind checks that the target holds every row of the source once
// and that a second sweep of it finds nothing.
func nothingLeftToFind(t *testing.T, f *testdb.Fixture, dir string, rows int64) {
	t.Helper()
	if got := rowsIn(t, f, "dst"); got != rows {
		t.Errorf("after the sweep the target holds %d rows, want %d", got, rows)
	}
	lacking := "SELECT COUNT_BIG(*) FROM " + f.Table("src") + " AS s WHERE NOT EXISTS (SELECT 1 FROM " + f.Table("dst") + " AS d WHERE d.id = s.id AND d.changed_at = s.changed_at)"
	if got := mssql.Int(one(t, f, lacking)); got != 0 {
		t.Errorf("after the sweep the target lacks %d rows of the source", got)
	}
	again, _, err := sweep(t, f, dir)
	if got, want := found(succeeded(t, again, err)), fmt.Sprintf("%d compared, 0 missing, 0 different, 0 ranges", rows); got != want {
		t.Errorf("a second sweep found: %s, want %s", got, want)
	}
}

// Rows missing in three places far apart are read in three ranges, and the
// rows between them are not read at all (#321, section 3; #324).
func TestASweepReadsRowsMissingInPlacesFarApartInARangeEach(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := minutes(t, f, 1000)
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id IN (100, 101, 500, 900)")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "1000 compared, 4 missing, 0 different, 3 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The four rows that were found and the newest row, which every run reads
	// again: none of the 995 between them.
	if got := summary(p); got != "5 5 1 null" {
		t.Errorf("the change summary is %s, want 5 5 1 null", got)
	}
	says(t, closing(t, sink), ": 4 missing, 0 different, read again in 3 ranges")
	said := strings.Join(saidOfSweep(sink, "dst"), "\n")
	says(t, said, "the read takes in 3 ranges of changed_at as well, the lowest from 2026-01-01 01:40:00.000000 and the highest to 2026-01-01 15:00:00.000000")
	nothingLeftToFind(t, f, dir, 1000)
}

// Where rows are missing in more places than a sweep reads ranges, places are
// joined and the rows between them read as well. Every row that was found is
// loaded all the same, and the places joined are those with the fewest rows
// between them, so that the fewest rows are read. A gap is as wide as the
// rows in it are many, whatever the time between its ends (#324).
func TestASweepJoinsThePlacesWithTheFewestRowsBetweenWhereThereAreTooMany(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src, dst := f.Table("src"), f.Table("dst")
	f.Exec("CREATE TABLE " + src + " (id int NOT NULL, note nvarchar(5) NOT NULL, changed_at datetime2(3) NULL)")
	// A minute to each row, and thirty days with no row before row 752.
	f.Exec("INSERT INTO " + src + " SELECT n.id, N'a', DATEADD(minute, n.id + CASE WHEN n.id >= 752 THEN 43200 ELSE 0 END, '2026-01-01') " +
		"FROM (SELECT TOP (2000) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS id FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b) AS n")
	dir := projectOf(t, f, map[string]string{"dst": watermarkPipeline(f, "src", "dst", "changed_at")})
	first, _, err := runIn(t, f, dir)
	succeeded(t, first, err)
	// 203 places: every fifth row up to row 1000, with four rows between each
	// and the next, and rows 52, 252 and 752, with one row between each and the
	// place before it. Row 752 is thirty days after that place.
	f.Exec("DELETE FROM " + dst + " WHERE (id % 5 = 0 AND id <= 1000) OR id IN (52, 252, 752)")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "2000 compared, 203 missing, 0 different, 200 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The 203 rows found, rows 51, 251 and 751 between the places that were
	// joined, and the newest row. Any other three gaps hold more rows.
	if got := summary(p); got != "207 204 1 null" {
		t.Errorf("the change summary is %s, want 207 204 1 null", got)
	}
	says(t, closing(t, sink), "left out 3 rows the target already holds", ": 203 missing, 0 different, read again in 200 ranges")
	nothingLeftToFind(t, f, dir, 2000)
}

// A found row whose watermark value many other rows share is read once, with
// all of them, and those the target already holds are dropped before the
// merge (#324).
func TestASweepReadsAFoundRowOnceAmongManyOfItsWatermarkValue(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	dir := minutes(t, f, 500)
	// Rows 201 to 300 were all written in one statement.
	f.Exec("UPDATE " + f.Table("src") + " SET changed_at = '2026-01-01T03:21:00' WHERE id BETWEEN 201 AND 300")
	f.Exec("UPDATE " + f.Table("dst") + " SET changed_at = '2026-01-01T03:21:00' WHERE id BETWEEN 201 AND 300")
	f.Exec("DELETE FROM " + f.Table("dst") + " WHERE id = 250")

	result, sink, err := sweep(t, f, dir)
	p := succeeded(t, result, err)
	if got := found(p); got != "500 compared, 1 missing, 0 different, 1 ranges" {
		t.Errorf("the sweep found: %s", got)
	}
	// The hundred rows of that value, once each, and the newest row: the row
	// found and the newest are merged.
	if got := summary(p); got != "101 2 1 null" {
		t.Errorf("the change summary is %s, want 101 2 1 null", got)
	}
	says(t, closing(t, sink), "left out 99 rows the target already holds")
	nothingLeftToFind(t, f, dir, 500)
}

// endsOfARange is a type a watermark can be of, with the values of three
// rows in order: the two a range runs between, and the newest.
type endsOfARange struct {
	typ, low, high, greatest string
}

// bothEndsAreRead checks, for a pipeline of each type whose target has lost
// the two lower of its three rows, that a sweep reads both in one range and
// finds nothing after that. The row at each end of a range must be inside it,
// whatever the read of the key made of its value. Pipeline i loads dst_NN;
// run runs them all.
func bothEndsAreRead(t *testing.T, f *testdb.Fixture, types []string, run func(sweep bool) engine.RunResult) {
	t.Helper()
	target := func(i int) string { return f.Table(fmt.Sprintf("dst_%02d", i)) }
	each := func(when string, sweep bool, want string) {
		t.Helper()
		for i, p := range run(sweep).Pipelines {
			if p.Error != nil {
				t.Errorf("%s: %s: %s: %s", types[i], when, p.Error.Code, p.Error.Message)
				continue
			}
			if got := found(p); want != "" && got != want {
				t.Errorf("%s: %s found: %s, want %s", types[i], when, got, want)
			}
		}
	}
	each("the first run", false, "")
	for i := range types {
		f.Exec("DELETE FROM " + target(i) + " WHERE id IN (1, 2)")
	}
	each("the sweep", true, "3 compared, 2 missing, 0 different, 1 ranges")
	for i, typ := range types {
		if got := mssql.Int(one(t, f, "SELECT COUNT_BIG(*) FROM "+target(i)+" WHERE id IN (1, 2, 3)")); got != 3 {
			t.Errorf("%s: after the sweep the target holds %d of the three rows", typ, got)
		}
	}
	each("a second sweep", true, "3 compared, 0 missing, 0 different, 0 ranges")
}

// The row at each end of a range is inside it on SQL Server, for the types
// whose values a read cuts down or the server rounds (#324; #291).
func TestTheRowsAtBothEndsOfARangeAreReadOnSQLServer(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	cases := []endsOfARange{
		// A datetime counts in 300ths of a second.
		{"datetime", "'2026-12-01T10:00:00.003'", "'2026-12-03T10:00:00.997'", "'2026-12-20T10:00:00.007'"},
		{"smalldatetime", "'2026-12-01T00:01:00'", "'2026-12-03T23:59:00'", "'2026-12-20T10:00:00'"},
		// The read cuts the seventh digit off.
		{"datetime2(7)", "'2026-12-01T10:00:00.1234561'", "'2026-12-03T10:00:00.7654329'", "'2026-12-20T10:00:00.1234567'"},
		{"decimal(38,10)", "-1234567890123456789012345678.0000000001", "2.0000000009", "1234567890123456789012345678.0000000001"},
		{"decimal(9,2)", "-20.99", "-1.51", "7.25"},
	}
	var types []string
	pipelines := map[string]string{}
	for i, c := range cases {
		table := fmt.Sprintf("src_%02d", i)
		f.Exec("CREATE TABLE " + f.Table(table) + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark " + c.typ + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, N'a', %s), (2, N'a', %s), (3, N'a', %s)", f.Table(table), c.low, c.high, c.greatest))
		pipelines[fmt.Sprintf("dst_%02d", i)] = watermarkPipeline(f, table, fmt.Sprintf("dst_%02d", i), "mark")
		types = append(types, c.typ)
	}
	// A rowversion is the server's to give: three rows have three in order.
	rowversion := fmt.Sprintf("src_%02d", len(cases))
	f.Exec("CREATE TABLE " + f.Table(rowversion) + " (id int NOT NULL, note nvarchar(5) NOT NULL, mark rowversion)")
	for id := 1; id <= 3; id++ {
		f.Exec(fmt.Sprintf("INSERT INTO %s (id, note) VALUES (%d, N'a')", f.Table(rowversion), id))
	}
	pipelines[fmt.Sprintf("dst_%02d", len(cases))] = watermarkPipeline(f, rowversion, fmt.Sprintf("dst_%02d", len(cases)), "mark")
	types = append(types, "rowversion")

	dir := projectOf(t, f, pipelines)
	bothEndsAreRead(t, f, types, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

// And on Oracle, where a timestamp of nine digits is cut as it is read and a
// NUMBER with no precision is rounded, up or down, to ten places.
func TestTheRowsAtBothEndsOfARangeAreReadOnOracle(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	cases := []endsOfARange{
		{"TIMESTAMP(9)", at("2026-12-01 00:00:00.123456001"), at("2026-12-03 00:00:00.765432999"), at("2026-12-20 10:00:00.123456789")},
		// The low end is rounded up as it is read, and the high end down.
		{"NUMBER", "1.00000000006", "2.00000000004", "9.5"},
		// And the other way about.
		{"NUMBER", "1.00000000004", "2.00000000006", "9.5"},
		{"NUMBER(10,2)", "-20.99", "-1.51", "7.25"},
		{"DATE", at("2026-12-01 00:00:07.0"), at("2026-12-03 23:59:59.0"), at("2026-12-20 10:00:00.0")},
	}
	var types []string
	pipelines := map[string]string{}
	for i, c := range cases {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, NOTE VARCHAR2(5) NOT NULL, MARK "+c.typ+" NOT NULL")
		for id, value := range []string{c.low, c.high, c.greatest} {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, 'a', %s)", table, id+1, value))
		}
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = "source: ora\ntable: " + table + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: mark\n"
		types = append(types, c.typ)
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	bothEndsAreRead(t, f, types, func(sweep bool) engine.RunResult {
		result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	})
}

// typeChangedUnderARange is a watermark column that changes type within its
// family, with the values of three rows in order as they are written before
// the change: the two a range runs between, and the newest. pin is the type
// the target keeps for the column.
type typeChangedUnderARange struct {
	was, now, low, high, greatest, pin string
}

// bothEndsAreReadAfterATypeChange checks, for a pipeline of each case that
// loaded its three rows before change gave the watermark column another type,
// that a sweep after it loads the two lower rows the target has lost, and
// that a second sweep finds nothing. The ends of the range are values read
// from the column as it is now, and the start is the recorded value cut down
// to it (#291). Pipeline i loads dst_NN; run runs them all.
func bothEndsAreReadAfterATypeChange(t *testing.T, f *testdb.Fixture, cases []typeChangedUnderARange, change func(i int), run func(sweep bool) engine.RunResult) {
	t.Helper()
	target := func(i int) string { return f.Table(fmt.Sprintf("dst_%02d", i)) }
	each := func(when string, sweep bool, check func(c typeChangedUnderARange, p engine.PipelineResult)) {
		t.Helper()
		for i, p := range run(sweep).Pipelines {
			c := cases[i]
			if p.Error != nil {
				t.Errorf("%s to %s: %s: %s: %s", c.was, c.now, when, p.Error.Code, p.Error.Message)
				continue
			}
			check(c, p)
		}
	}
	each("the first run", false, func(typeChangedUnderARange, engine.PipelineResult) {})
	for i := range cases {
		change(i)
		f.Exec("DELETE FROM " + target(i) + " WHERE id IN (1, 2)")
	}
	each("the sweep", true, func(c typeChangedUnderARange, p engine.PipelineResult) {
		if p.Sweep == nil || p.Sweep.Missing != 2 || p.Sweep.Ranges == 0 {
			t.Errorf("%s to %s: the sweep found: %s, want 2 missing", c.was, c.now, found(p))
		}
	})
	for i, c := range cases {
		if got := mssql.Int(one(t, f, "SELECT COUNT_BIG(*) FROM "+target(i)+" WHERE id IN (1, 2, 3)")); got != 3 {
			t.Errorf("%s to %s: after the sweep the target holds %d of the three rows", c.was, c.now, got)
		}
	}
	each("a second sweep", true, func(c typeChangedUnderARange, p engine.PipelineResult) {
		if got := found(p); got != "3 compared, 0 missing, 0 different, 0 ranges" {
			t.Errorf("%s to %s: a second sweep found: %s", c.was, c.now, got)
		}
	})
}

// sqlServerRangeTypeChanges are the changes of a SQL Server watermark column's
// type within its family that a range's ends are tried on.
func sqlServerRangeTypeChanges() []typeChangedUnderARange {
	const day, number = "datetime2(6)", "decimal(38,10)"
	return []typeChangedUnderARange{
		{"datetime2(7)", "datetime", "'2026-12-01T10:00:00.1234567'", "'2026-12-03T10:00:00.7654329'", "'2026-12-20T10:00:00.0049999'", day},
		{"datetime", "datetime2(7)", "'2026-12-01T10:00:00.003'", "'2026-12-03T10:00:00.997'", "'2026-12-20T10:00:00.007'", day},
		{"datetime", "smalldatetime", "'2026-12-01T00:00:29.997'", "'2026-12-03T23:58:30.000'", "'2026-12-20T10:00:29.997'", day},
		{"datetime2(3)", "date", "'2026-12-01T10:00:00.600'", "'2026-12-03T23:59:59.999'", "'2026-12-20T10:00:00.600'", day},
		{"decimal(9,3)", "numeric(9,1)", "-20.149", "1.951", "10.149", number},
		// The server cuts a decimal on its way to an int.
		{"decimal(9,2)", "int", "-20.99", "1.51", "10.99", number},
		{"int", "decimal(9,2)", "-5", "5", "10", number},
	}
}

// oracleRangeTypeChanges are those of an Oracle watermark column.
func oracleRangeTypeChanges() []typeChangedUnderARange {
	const day, number = "datetime2(6)", "decimal(38,10)"
	at := func(text string) string { return "TO_TIMESTAMP('" + text + "', 'YYYY-MM-DD HH24:MI:SS.FF9')" }
	return []typeChangedUnderARange{
		{"TIMESTAMP(9)", "TIMESTAMP(6)", at("2026-12-01 00:00:00.123456001"), at("2026-12-03 00:00:00.765432999"), at("2026-12-20 10:00:00.123456789"), day},
		{"TIMESTAMP(6)", "TIMESTAMP(9)", at("2026-12-01 00:00:00.123456"), at("2026-12-03 00:00:00.765432"), at("2026-12-20 10:00:00.123456"), day},
		{"TIMESTAMP(6)", "DATE", at("2026-12-01 00:00:00.6"), at("2026-12-03 23:59:58.6"), at("2026-12-20 10:00:00.6"), day},
		{"NUMBER(10,2)", "NUMBER", "-20.99", "1.51", "10.49", number},
		{"NUMBER(10,2)", "NUMBER(10)", "-20.99", "1.51", "10.49", number},
		// Rounded as they are read, to ten places, and then to three.
		{"NUMBER", "NUMBER(20,3)", "1.00000000006", "1.99949999996", "2.00049999996", number},
		{"NUMBER(20,3)", "NUMBER", "1.001", "1.999", "2.001", number},
	}
}

// The rows at both ends of a range are read after a SQL Server watermark
// column changed type within its family since the watermark was recorded
// (#324; #291).
func TestTheRowsAtBothEndsOfARangeAreReadAfterASQLServerTypeChange(t *testing.T) {
	t.Parallel()
	aSweepAfterASQLServerTypeChange(t, pinned)
}

// aSweepAfterASQLServerTypeChange makes a table of SQL Server for each change,
// which the pipeline given merges, and checks both ends of the range.
func aSweepAfterASQLServerTypeChange(t *testing.T, pipeline pipelineOf) {
	t.Helper()
	cases := sqlServerRangeTypeChanges()
	f := testdb.New(t)
	table := func(i int) string { return f.Table(fmt.Sprintf("src_%02d", i)) }
	pipelines := map[string]string{}
	for i, c := range cases {
		f.Exec("CREATE TABLE " + table(i) + " (id int NOT NULL, mark " + c.was + " NOT NULL)")
		f.Exec(fmt.Sprintf("INSERT INTO %s VALUES (1, %s), (2, %s), (3, %s)", table(i), c.low, c.high, c.greatest))
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = pipeline("src", table(i), f.Table(name), c.pin)
	}
	dir := projectOf(t, f, pipelines)
	bothEndsAreReadAfterATypeChange(t, f, cases,
		func(i int) { f.Exec("ALTER TABLE " + table(i) + " ALTER COLUMN mark " + cases[i].now + " NOT NULL") },
		func(sweep bool) engine.RunResult {
			result, _, err := runWith(t, env(f.Env()), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}

// The same on Oracle, where the column is made anew, as a table that is
// rebuilt has it.
func TestTheRowsAtBothEndsOfARangeAreReadAfterAnOracleTypeChange(t *testing.T) {
	t.Parallel()
	aSweepAfterAnOracleTypeChange(t, pinned)
}

// aSweepAfterAnOracleTypeChange is aSweepAfterASQLServerTypeChange for tables
// of Oracle.
func aSweepAfterAnOracleTypeChange(t *testing.T, pipeline pipelineOf) {
	t.Helper()
	cases := oracleRangeTypeChanges()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	pipelines := map[string]string{}
	var tables []string
	for i, c := range cases {
		table := o.CreateTable(fmt.Sprintf("SRC_%02d", i), "ID NUMBER(9) NOT NULL, MARK "+c.was)
		tables = append(tables, table)
		for id, value := range []string{c.low, c.high, c.greatest} {
			o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s)", table, id+1, value))
		}
		name := fmt.Sprintf("dst_%02d", i)
		pipelines[name] = pipeline("ora", table, f.Table(name), c.pin)
	}
	dir, vars := oracleProject(t, f, o, pipelines)
	bothEndsAreReadAfterATypeChange(t, f, cases,
		func(i int) {
			o.Exec("ALTER TABLE " + tables[i] + " ADD ANEW " + cases[i].now)
			o.Exec("UPDATE " + tables[i] + " SET ANEW = MARK")
			o.Exec("ALTER TABLE " + tables[i] + " DROP COLUMN MARK")
			o.Exec("ALTER TABLE " + tables[i] + " RENAME COLUMN ANEW TO MARK")
		},
		func(sweep bool) engine.RunResult {
			result, _, err := runWith(t, env(vars), engine.RunRequest{ProjectDir: dir, Sweep: sweep}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return result
		})
}
