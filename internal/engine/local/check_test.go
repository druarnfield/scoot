package local_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// says fails the test for each text a message lacks.
func says(t *testing.T, message string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(message, text) {
			t.Errorf("the error does not say %q: %s", text, message)
		}
	}
}

// grin is U+1F600 as T-SQL writes it: one character, two UTF-16 code units.
const grin = "NCHAR(55357) + NCHAR(56832)"

// The step 1 spec, section 8: nvarchar counts UTF-16 code units, so a
// character above U+FFFF counts twice. A value that fits lands exactly; one
// that does not fails the pipeline run with check_failed, and the target
// keeps the rows it held.
func TestACharacterAboveUFFFFCountsTwiceAgainstNvarchar(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("faces_src")
	f.Exec("CREATE TABLE " + src + " (id int NOT NULL, face nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + src + " VALUES (1, " + grin + "), (2, N'ab'), (3, NULL)")
	dir := projectOf(t, f, map[string]string{"faces": fullPipeline(f, "faces_src", "faces") + "columns:\n  face: {type: nvarchar(2)}\n"})

	result, _, err := runIn(t, f, dir)
	p := succeeded(t, result, err)
	if p.CheckMS == nil {
		t.Error("the check stage's duration is not in check_ms")
	}
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("faces")+" t JOIN "+src+
		" s ON s.id = t.id WHERE t.face = s.face COLLATE Latin1_General_100_BIN2 OR (t.face IS NULL AND s.face IS NULL)")); n != 3 {
		t.Errorf("%d of 3 rows landed exactly", n)
	}

	// Two characters, three code units.
	f.Exec("INSERT INTO " + src + " VALUES (4, N'a' + " + grin + "), (5, N'a' + " + grin + "), (6, N'xyz')")
	result, _, err = runIn(t, f, dir)
	p = failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message, "column face is nvarchar(2), which holds at most 2 UTF-16 code units", "3 rows hold a longer value", "'a😀', 'xyz'",
		"nothing was written", "handle the values in the query")
	if p.ExtractMS == nil || p.CheckMS != nil || p.LoadMS != nil || p.ApplyMS != nil {
		t.Errorf("stage durations: extract %v, check %v, load %v, apply %v; want only the extract's", p.ExtractMS, p.CheckMS, p.LoadMS, p.ApplyMS)
	}
	if n := rowsIn(t, f, "faces"); n != 3 {
		t.Errorf("the target holds %d rows, want the 3 it held", n)
	}
	if exists(t, f, "scoot_load_faces") {
		t.Error("a load table was made")
	}
	outcome, number, message := recorded(t, f, result.RunID, "faces")
	if outcome != "failed" || !mssql.Null(number) || strings.Contains(message, "xyz") {
		t.Errorf("pipeline_runs: outcome %s, error_number %v, error_message %q", outcome, number, message)
	}
	says(t, message, "column face is nvarchar(2), which holds at most 2 UTF-16 code units", "3 rows hold a longer value", "are not kept in scoot's records")
}

// defaultCodePage is the default code page of the test database.
func defaultCodePage(t *testing.T, f *testdb.Fixture) int64 {
	t.Helper()
	return mssql.Int(one(t, f, "SELECT CAST(COLLATIONPROPERTY(CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128)), 'CodePage') AS int)"))
}

// One failure reports every offending column: a character outside the
// target database's default code page in an overridden varchar, a NULL in a
// non-nullable column and a date before datetime's range. Nothing is
// created. With the values handled, the same pipeline loads.
func TestOneCheckFailureReportsEveryOffendingColumnAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	if page := defaultCodePage(t, f); page != 1252 {
		t.Skipf("the test database's default code page is %d; the test's characters are chosen for 1252", page)
	}
	src := f.Table("people_src")
	f.Exec("CREATE TABLE " + src + " (id int NULL, name nvarchar(20) NULL, born datetime2(0) NULL, kept nvarchar(20) NULL)")
	f.Exec("INSERT INTO " + src + ` VALUES
		(1, N'café €5', '1980-05-17', N'Ωmega'),
		(2, N'Ωmega', '1066-10-14', N'Łódź'),
		(3, N'Łódź', '1752-12-31 23:59:59', NULL),
		(NULL, N'Ωmega', '1753-01-01', NULL),
		(NULL, NULL, NULL, NULL)`)
	dir := projectOf(t, f, map[string]string{"people": fullPipeline(f, "people_src", "people") + `columns:
  ID: {nullable: false}
  name: {type: varchar(20)}
  born: {type: datetime}
`})

	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message,
		"column id is int NOT NULL, and 2 rows hold NULL",
		"column name is varchar(20), which holds only the characters of code page 1252, the default of the database "+testdb.Database(),
		"and 3 rows hold another character: 'Łódź', 'Ωmega'",
		"column born is datetime, which holds 1753-01-01 to 9999-12-31, and 2 rows hold a value outside it: 1066-10-14 00:00:00, 1752-12-31 23:59:59",
		"handle the values in the query")
	if strings.Contains(p.Error.Message, "kept") {
		t.Errorf("a column that is not overridden is reported: %s", p.Error.Message)
	}
	if exists(t, f, "people") || exists(t, f, "scoot_load_people") {
		t.Error("the target or its load table was created")
	}

	f.Exec("DELETE FROM " + src + " WHERE id IS NULL OR id > 1")
	result, _, err = runIn(t, f, dir)
	succeeded(t, result, err)
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table("people")+
		" WHERE CAST(name AS nvarchar(20)) = N'café €5' COLLATE Latin1_General_100_BIN2 AND born = '1980-05-17' AND kept = N'Ωmega' COLLATE Latin1_General_100_BIN2")); n != 1 {
		t.Error("the row that fits did not land exactly")
	}
}

// What section 8 marks not run and the test containers can settle: every
// character the code page holds, U+0000 included if the server says so,
// lands exactly in an overridden varchar column once the check has passed
// it, in values of 50 characters, in an extract of 1,000 rows or fewer and
// in a larger one. (The extension would write the smaller one as INSERT
// statements; scoot sends both by the bulk path.)
func TestEveryCharacterTheCheckPassesLandsExactlyInASmallAndALargeExtract(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("chars")
	f.Exec("CREATE TABLE " + src + " (i int NOT NULL, c nvarchar(60) NULL)")
	// Every code point the database's default code page holds, asked of the
	// server as scoot asks it, fifty times over.
	f.Exec(`WITH n AS (SELECT TOP (65536) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS int) AS i FROM sys.all_columns a CROSS JOIN sys.all_columns b)
		INSERT INTO ` + src + ` SELECT i, REPLICATE(NCHAR(i), 50) FROM n WHERE i NOT BETWEEN 55296 AND 57343
		AND CAST(CAST(NCHAR(i) AS varchar(8)) AS nvarchar(8)) COLLATE Latin1_General_100_BIN2 = NCHAR(i) AND DATALENGTH(CAST(NCHAR(i) AS varchar(8))) > 0`)
	held := rowsIn(t, f, "chars")
	if n := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+src+" WHERE i = 0")); n != 1 {
		t.Errorf("the server does not say the code page holds U+0000, so it is not settled here")
	}
	if held < 128 || held > 1000 {
		t.Fatalf("the code page is said to hold %d code points; the test wants a single-byte one", held)
	}
	f.Exec("CREATE VIEW " + f.Table("chars_many") + " AS SELECT s.i + 100000 * k.k AS i, s.c FROM " + src +
		" s CROSS JOIN (VALUES (0), (1), (2), (3), (4), (5), (6), (7)) k(k)")
	override := "columns:\n  c: {type: varchar(60)}\n"
	dir := projectOf(t, f, map[string]string{
		"few":  fullPipeline(f, "chars", "few") + override,
		"many": fullPipeline(f, "chars_many", "many") + override,
	})

	result, _, err := runIn(t, f, dir)
	everySucceeded(t, result, err)
	if rowsIn(t, f, "many") <= 1000 {
		t.Fatalf("the larger extract is only %d rows", rowsIn(t, f, "many"))
	}
	for target, source := range map[string]string{"few": "chars", "many": "chars_many"} {
		rows := f.Query("SELECT s.i FROM " + f.Table(source) + " s LEFT JOIN " + f.Table(target) + ` t ON t.i = s.i
			AND CAST(t.c AS nvarchar(60)) COLLATE Latin1_General_100_BIN2 = s.c AND DATALENGTH(t.c) = 50 AND LEN(REPLACE(s.c, NCHAR(s.i % 100000), N'')) = 0
			WHERE t.i IS NULL ORDER BY s.i`)
		var lost []string
		for _, row := range rows {
			lost = append(lost, fmt.Sprintf("U+%04X", mssql.Int(row[0])%100000))
		}
		if len(lost) > 0 {
			t.Errorf("%s: %d values did not land exactly: %s", target, len(lost), strings.Join(lost[:min(len(lost), 20)], " "))
		}
	}
}

// Oracle sources included: an overridden varchar column of an Oracle
// extract is tested against the target database's default code page, an
// Oracle date before year 1 is found by the relabel and shown as Oracle
// prints it, and a BINARY_DOUBLE that is not a finite number is found.
func TestAnOracleExtractIsCheckedBeforeWriting(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	if page := defaultCodePage(t, f); page != 1252 {
		t.Skipf("the test database's default code page is %d; the test's characters are chosen for 1252", page)
	}
	o := testdb.NewOracle(t)
	table := o.CreateTable("PEOPLE", "ID NUMBER(10), NAME VARCHAR2(20 CHAR), BORN DATE, RATE BINARY_DOUBLE")
	o.Exec("INSERT INTO " + table + " VALUES (1, 'café', DATE '1980-05-17', 1.5d)")
	o.Exec("INSERT INTO " + table + " VALUES (2, 'Ωmega', DATE '1980-05-17', BINARY_DOUBLE_NAN)")
	o.Exec("INSERT INTO " + table + " VALUES (3, 'ok', TO_DATE('-0044-03-15', 'SYYYY-MM-DD'), -BINARY_DOUBLE_INFINITY)")
	dir, vars := oracleProject(t, f, o, map[string]string{"people": oraclePipeline(f, table, "people") + "columns:\n  name: {type: varchar(20)}\n"})

	result, err := oracleRun(t, vars, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message,
		"column NAME is varchar(20), which holds only the characters of code page 1252",
		"1 row holds another character: 'Ωmega'",
		"column BORN is datetime2(0), and 1 row holds an Oracle date the calendar SQL Server uses does not have (a year before 1, or a 29 February of the Julian calendar alone): -0044-03-15 00:00:00;",
		// SQL Server's float holds no NaN and no infinity.
		"column RATE is float, which holds finite numbers only, and 2 rows hold a value outside it: -inf, nan")
	if exists(t, f, "people") || exists(t, f, "scoot_load_people") {
		t.Error("the target or its load table was created")
	}
}

// The check runs on every way a later run writes: a group replace and a
// full refresh of it are stopped by the same violation, and the target is
// left as it was.
func TestTheCheckStopsAGroupReplaceAndAFullRefreshAlike(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	sales(f, "(1, N'north', 10), (2, N'south', 20)")
	dir := projectOf(t, f, map[string]string{
		"dst": groupReplacePipeline(f, "src", "dst", "period") + "columns:\n  region: {nullable: false}\n",
	})
	result, _, err := runIn(t, f, dir)
	succeeded(t, result, err)
	before := held(f, "dst")

	restate(f, "(2, NULL, 30), (3, N'east', 40)")
	for name, run := range map[string]func() (engine.RunResult, *events, error){
		"a group replace": func() (engine.RunResult, *events, error) { return runIn(t, f, dir) },
		"a full refresh":  func() (engine.RunResult, *events, error) { return refresh(t, f, dir) },
	} {
		result, _, err := run()
		p := failedPipeline(t, result, err, engine.FailCheckFailed)
		if !strings.Contains(p.Error.Message, "column region is nvarchar(8) NOT NULL, and 1 row holds NULL") {
			t.Errorf("%s: %s", name, p.Error.Message)
		}
		if got := held(f, "dst"); !reflect.DeepEqual(got, before) {
			t.Errorf("%s changed the target: %q, was %q", name, got, before)
		}
		if exists(t, f, "scoot_load_dst") {
			t.Errorf("%s left a load table", name)
		}
	}
}

// An extract of a few rows, or of one, lands as exactly as a large one. A
// backslash before a line break is what a T-SQL string literal drops, so it
// shows that no value travels as a literal.
func TestAnExtractOfAFewRowsOrOfOneLandsExactly(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("few_src") + " (id int NOT NULL, note nvarchar(20) NULL, zero float NULL)")
	f.Exec("INSERT INTO " + f.Table("few_src") + ` VALUES (1, N'a\' + NCHAR(10) + N'b', -0e0), (2, N'a\' + NCHAR(13) + NCHAR(10) + N'b', 0.1), (3, N'\', NULL)`)
	f.Exec("CREATE VIEW " + f.Table("one_src") + " AS SELECT * FROM " + f.Table("few_src") + " WHERE id = 1")
	dir := projectOf(t, f, map[string]string{
		"few": fullPipeline(f, "few_src", "few"),
		"one": fullPipeline(f, "one_src", "one"),
	})
	result, _, err := runIn(t, f, dir)
	everySucceeded(t, result, err)
	for target, want := range map[string]int64{"few": 3, "one": 1} {
		if n := rowsIn(t, f, target); n != want {
			t.Errorf("%s holds %d rows, want %d", target, n, want)
		}
		exact := mssql.Int(one(t, f, "SELECT COUNT(*) FROM "+f.Table(target)+" t JOIN "+f.Table("few_src")+` s ON s.id = t.id
			WHERE (CAST(t.note AS varbinary(40)) = CAST(s.note AS varbinary(40)))
			AND (CAST(t.zero AS binary(8)) = CAST(s.zero AS binary(8)) OR (t.zero IS NULL AND s.zero IS NULL))`))
		if exact != want {
			t.Errorf("%s: %d of %d rows landed exactly", target, exact, want)
		}
	}
}
