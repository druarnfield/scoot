package local_test

// Parquet files load (file sources spec #394, section 9, ADR 0025; issue
// #412), tested at the engine interface: the target's columns and rows, the
// plan and its blocks, and the failures of a run. Every file is written
// here, under made-up names.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	p "github.com/druarnfield/scoot/internal/fileread/parquettest"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// newParquetDrop is a project whose one pipeline, orders, reads the Parquet
// files that match the pattern from a local source, under the strategy
// given. columns is the pipeline's columns key, or nothing.
func newParquetDrop(t *testing.T, f *testdb.Fixture, files, strategy, columns string) share {
	t.Helper()
	s := share{f: f, root: t.TempDir(), vars: f.Env()}
	s.vars["SHARE_ROOT"] = s.root
	s.dir = projectOf(t, f, map[string]string{
		"orders": "source: share\nfiles: " + files + "\nformat: parquet\ntarget: " + f.Table("orders") + "\nstrategy: " + strategy + "\n" + columns,
	})
	writeIn(t, s.dir, map[string]string{"sources/share.yaml": "type: local\nroot: {env: SHARE_ROOT}\n"})
	return s
}

// putParquet has DuckDB write a Parquet file under the root from a query,
// and returns its size.
func (s share) putParquet(t *testing.T, name, query string) int64 {
	t.Helper()
	return p.Write(t, filepath.Join(s.root, filepath.FromSlash(name)), query)
}

// setColumns gives the pipeline another columns key.
func (s share) setColumns(t *testing.T, files, strategy, columns string) {
	t.Helper()
	writeIn(t, s.dir, map[string]string{
		"pipelines/orders.yaml": "source: share\nfiles: " + files + "\nformat: parquet\ntarget: " + s.f.Table("orders") + "\nstrategy: " + strategy + "\n" + columns,
	})
}

// targetColumns are the target's columns as "name type NULL", each type as
// T-SQL writes it.
func (s share) targetColumns(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range s.f.Query(`SELECT CONCAT(c.name, N' ', t.name, CASE
	WHEN t.name IN (N'nvarchar', N'nchar') THEN CONCAT(N'(', IIF(c.max_length = -1, N'max', CONVERT(nvarchar(10), c.max_length / 2)), N')')
	WHEN t.name IN (N'varbinary', N'binary', N'varchar', N'char') THEN CONCAT(N'(', IIF(c.max_length = -1, N'max', CONVERT(nvarchar(10), c.max_length)), N')')
	WHEN t.name IN (N'decimal', N'numeric') THEN CONCAT(N'(', c.precision, N',', c.scale, N')')
	WHEN t.name IN (N'datetime2', N'datetimeoffset', N'time') THEN CONCAT(N'(', c.scale, N')') ELSE N'' END,
	IIF(c.is_nullable = 1, N' NULL', N' NOT NULL'))
FROM sys.columns AS c JOIN sys.types AS t ON t.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID(N'` + s.f.Table("orders") + `') ORDER BY c.column_id`) {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// targetRows are the target's rows in the order of one column, each column
// given as SQL Server converts it to text and a NULL as NULL.
func (s share) targetRows(t *testing.T, orderBy string, columns ...string) []string {
	t.Helper()
	shown := make([]string, len(columns))
	for i, c := range columns {
		shown[i] = "ISNULL(" + c + ", N'NULL')"
	}
	var out []string
	for _, r := range s.f.Query("SELECT CONCAT_WS(N' | ', " + strings.Join(shown, ", ") + ") FROM " + s.f.Table("orders") + " ORDER BY " + orderBy) {
		out = append(out, mssql.String(r[0]))
	}
	return out
}

// blocked is the orders pipeline's plan entry, blocked by the code.
func (s share) blocked(t *testing.T, code engine.PipelineErrorCode) engine.PipelinePlan {
	t.Helper()
	p := s.ordersPlan(t)
	if p.Outcome != engine.PlanBlocked || p.Block == nil || p.Block.Code != code {
		t.Fatalf("the plan: outcome %s, block %+v; want it blocked by %s", p.Outcome, p.Block, code)
	}
	return p
}

// codes are the codes of an entry's warnings, each with its column.
func warningCodes(warnings []engine.Warning) string {
	var out []string
	for _, w := range warnings {
		column := ""
		if w.Column != nil {
			column = " " + *w.Column
		}
		out = append(out, string(w.Code)+column)
	}
	return strings.Join(out, ", ")
}

// everyType is a row of every type DuckDB's writer has that lands in SQL
// Server, and a row of NULLs: the first file DuckDB writes marks each
// column REQUIRED when it holds no NULL, and that mark is ignored.
const everyType = `SELECT 1 AS n, true AS flag, -8::TINYINT AS i8, -16::SMALLINT AS i16, -32::INTEGER AS i32, -64::BIGINT AS i64,
	255::UTINYINT AS u8, 65535::USMALLINT AS u16, 4294967295::UINTEGER AS u32, 18446744073709551615::UBIGINT AS u64,
	1.25::FLOAT AS f32, 1.125::DOUBLE AS f64, 12345678.1234::DECIMAL(12,4) AS amount, DATE '2026-03-04' AS day,
	TIME '05:06:07.123456' AS at_time, TIMESTAMP_MS '2026-03-04 05:06:07.123' AS at_ms, TIMESTAMP '2026-03-04 05:06:07.123456' AS at_us,
	TIMESTAMPTZ '2026-03-04 05:06:07.123456+00' AS at_utc,
	'héllo' AS name, '{"a":1}'::JSON AS doc, '\x00\x01'::BLOB AS photo, '01234567-89ab-cdef-0123-456789abcdef'::UUID AS id`

func TestParquetFilesLoadUnderTheTypesTheFilesState(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "full", "")
	// The first file holds no NULL, so DuckDB marks its columns REQUIRED;
	// the second holds only NULLs but for n.
	one := s.putParquet(t, "in/orders-1.parquet", everyType)
	two := s.putParquet(t, "in/orders-2.parquet", "SELECT * REPLACE (2 AS n) FROM ("+everyType+") UNION ALL SELECT 3, "+strings.TrimSuffix(strings.Repeat("NULL, ", 21), ", "))

	// The plan reads the footers of the whole file set, and says so.
	entry := s.ordersPlan(t)
	if want := fmt.Sprintf(`{"listed":2,"matched":2,"hidden":0,"settling":0,"loaded":0,"fetched":{"files":2,"bytes":%d,"compared":2,"hashed":0},`+
		`"file_set":[{"name":"in/orders-1.parquet","reason":"new","name_parts":{}},{"name":"in/orders-2.parquet","reason":"new","name_parts":{}}]}`, one+two); filesOf(t, entry) != want {
		t.Errorf("the plan's files are\n  %s\nwant\n  %s", filesOf(t, entry), want)
	}
	if got, want := warningCodes(entry.Warnings), "unknown_string_length name, unknown_string_length doc, unknown_string_length photo"; got != want {
		t.Errorf("the plan warns %s, want %s", got, want)
	}

	result, evs := s.run(t)
	if got := loaded(t, result); got.RowsExtracted == nil || *got.RowsExtracted != 3 {
		t.Errorf("extracted %v rows, want 3", got.RowsExtracted)
	}
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{
		"n int NULL", "flag bit NULL", "i8 smallint NULL", "i16 smallint NULL", "i32 int NULL", "i64 bigint NULL",
		"u8 tinyint NULL", "u16 int NULL", "u32 bigint NULL", "u64 decimal(20,0) NULL", "f32 real NULL", "f64 float NULL",
		"amount decimal(12,4) NULL", "day date NULL", "at_time time(6) NULL", "at_ms datetime2(3) NULL", "at_us datetime2(6) NULL",
		"at_utc datetimeoffset(6) NULL", "name nvarchar(4000) NULL", "doc nvarchar(4000) NULL", "photo varbinary(8000) NULL", "id uniqueidentifier NULL",
	})
	text := func(c string) string { return "CONVERT(nvarchar(100), " + c + ")" }
	every := "1 | -8 | -16 | -32 | -64 | 255 | 65535 | 4294967295 | 18446744073709551615 | 1.25 | 1.125 | 12345678.1234 | 2026-03-04 | " +
		"05:06:07.123456 | 2026-03-04 05:06:07.123 | 2026-03-04 05:06:07.123456 | 2026-03-04 05:06:07.123456 +00:00 | héllo | {\"a\":1} | 0x0001 | 01234567-89AB-CDEF-0123-456789ABCDEF"
	sameLines(t, "the target holds", s.targetRows(t, "n", text("n"), text("flag"), text("i8"), text("i16"), text("i32"), text("i64"), text("u8"), text("u16"), text("u32"), text("u64"),
		text("f32"), text("f64"), text("amount"), "CONVERT(nvarchar(100), day, 23)", text("at_time"), "CONVERT(nvarchar(100), at_ms, 121)", "CONVERT(nvarchar(100), at_us, 121)",
		"CONVERT(nvarchar(100), at_utc, 121)", "name", "doc", "CONVERT(nvarchar(100), photo, 1)", text("id")), []string{
		"1 | " + every, "2 | " + every, "3 | " + strings.TrimSuffix(strings.Repeat("NULL | ", 21), " | "),
	})
	if w := entry.Warnings[0]; !strings.Contains(w.Message, "name is text whose length a Parquet file does not give, and lands as nvarchar(4000)") {
		t.Errorf("the warning says %q", w.Message)
	}
	var finished []string
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			finished = append(finished, fmt.Sprintf("%s %d rows %d bytes", *ev.File, *ev.Rows, *ev.Bytes))
		}
	}
	sameLines(t, "the files finished", finished, []string{
		fmt.Sprintf("in/orders-1.parquet 1 rows %d bytes", one), fmt.Sprintf("in/orders-2.parquet 2 rows %d bytes", two),
	})
}

// columns is the whole table where it is given: an entry may leave its type
// off, and one that gives a type is a column override, the file's own typed
// value converted to it. A column that is not listed is not loaded, and an
// optional one a file lacks is NULL.
func TestAParquetPipelinesColumnsAreItsWholeTable(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "full", `columns:
  ID: {nullable: false}
  net: "decimal(9,2)"
  packed_at: datetime2(0)
  note: {type: nvarchar(10), optional: true}
  region: {optional: true}
`)
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1::BIGINT AS id, 12.345::DOUBLE AS net, TIMESTAMPTZ '2026-03-04 05:06:07.6+00' AS packed_at, 'a' AS note, 'north' AS region, 7 AS internal`)
	s.putParquet(t, "in/orders-2.parquet", `SELECT 99.5::DECIMAL(5,1) AS Net, 2::BIGINT AS Id, TIMESTAMPTZ '2026-03-05 00:00:00+00' AS packed_at`)

	// net is given a type, so the files may state two; note and region are
	// optional, so the second file may lack them.
	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun || warningCodes(entry.Warnings) != "unknown_string_length region" {
		t.Fatalf("the plan: %s, block %+v, warnings %s; want it to run and warn of region alone", entry.Outcome, entry.Block, warningCodes(entry.Warnings))
	}
	loaded(t, first(s.run(t)))
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{
		"ID bigint NOT NULL", "net decimal(9,2) NULL", "packed_at datetime2(0) NULL", "note nvarchar(10) NULL", "region nvarchar(4000) NULL",
	})
	sameLines(t, "the target holds", s.targetRows(t, "ID", "CONVERT(nvarchar(20), ID)", "CONVERT(nvarchar(20), net)", "CONVERT(nvarchar(30), packed_at, 121)", "note", "region"), []string{
		"1 | 12.35 | 2026-03-04 05:06:08 | a | north", "2 | 99.50 | 2026-03-05 00:00:00 | NULL | NULL",
	})

	// A value that does not convert fails the run and names the file and
	// the record, with the target as it was.
	s.putParquet(t, "in/orders-3.parquet", `SELECT 3::BIGINT AS id, 1e12::DOUBLE AS net, TIMESTAMPTZ '2026-03-06 00:00:00+00' AS packed_at`)
	message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed)
	if want := `net: 1 value does not fit decimal(9,2). in/orders-3.parquet, record 1: "1000000000000.0" is DOUBLE and does not convert.`; !strings.Contains(message, want) {
		t.Errorf("the failure is\n  %s\nwant it to hold\n  %s", message, want)
	}
	// A value longer than its declared type fails the check before writing,
	// as a column override's does.
	s.putParquet(t, "in/orders-3.parquet", `SELECT 3::BIGINT AS id, 1::DOUBLE AS net, TIMESTAMPTZ '2026-03-06 00:00:00+00' AS packed_at, 'a note too long' AS note`)
	if message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed); !strings.Contains(message, "note") {
		t.Errorf("the failure is %s, want it to name note", message)
	}
	if got := s.targetRows(t, "ID", "CONVERT(nvarchar(20), ID)", "note"); len(got) != 2 {
		t.Errorf("after two failed runs the target holds %v, want its two rows", got)
	}
}

// A type with no SQL Server type is refused by plan and by run, naming the
// column, until columns leaves it out.
func TestAParquetTypeWithNoSQLServerTypeIsRefusedUntilItIsLeftOut(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders.parquet", "full", "")
	s.putParquet(t, "in/orders.parquet", `SELECT 1 AS id, [1, 2] AS tags, {'x': 1} AS point, INTERVAL 1 DAY AS span, TIMETZ '05:06:07+00' AS at_utc`)

	want := "the Parquet files of orders have types with no SQL Server type: column tags is LIST, column point is STRUCT, column span is INTERVAL, column at_utc is TIME(MICROS,UTC); " +
		"leave each out of the pipeline's columns, which then lists every column it loads"
	if entry := s.blocked(t, engine.BlockRefusedType); entry.Block.Message != want {
		t.Errorf("the plan is blocked with\n  %s\nwant\n  %s", entry.Block.Message, want)
	}
	if message := fileRunFailed(t, first(s.run(t)), engine.BlockRefusedType); message != want {
		t.Errorf("the run failed with\n  %s\nwant\n  %s", message, want)
	}
	// A declared type does not lift it.
	s.setColumns(t, "in/orders.parquet", "full", "columns:\n  id:\n  tags: nvarchar(100)\n")
	if entry := s.blocked(t, engine.BlockRefusedType); !strings.Contains(entry.Block.Message, "column tags is LIST") {
		t.Errorf("with a type declared for tags the plan is blocked with %s", entry.Block.Message)
	}
	// With every column typed the plan reads no footer; the run finds it.
	s.setColumns(t, "in/orders.parquet", "full", "columns:\n  id: int\n  tags: nvarchar(100)\n")
	if entry := s.ordersPlan(t); entry.Outcome != engine.PlanWouldRun || entry.Files.Fetched.Files != 0 {
		t.Errorf("with every column typed the plan: %s, fetched %+v; want it to run and to have read no file", entry.Outcome, entry.Files.Fetched)
	}
	want = "the data file in/orders.parquet has the column tags as LIST, a type with no SQL Server type: leave tags out of the pipeline's columns"
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, want) {
		t.Errorf("the run failed with\n  %s\nwant it to hold\n  %s", message, want)
	}
	s.setColumns(t, "in/orders.parquet", "full", "columns:\n  id:\n")
	loaded(t, first(s.run(t)))
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{"id int NULL"})
}

// The files of one file set are compared from their footers before a row is
// read: a column some lack, or whose type differs, blocks the plan and
// fails the run, naming the column and two files.
func TestParquetFilesOfOneFileSetThatDifferFailBeforeARowIsRead(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "full", "")
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1::INTEGER AS id, 12345678.1234::DECIMAL(12,4) AS net`)
	s.putParquet(t, "in/orders-2.parquet", `SELECT 2::INTEGER AS id, 1.12::DECIMAL(12,2) AS net`)
	s.putParquet(t, "in/orders-3.parquet", `SELECT 3::INTEGER AS id, 1.1234::DECIMAL(12,4) AS net, 'x' AS extra`)

	want := "the 3 Parquet files of orders differ: the column net is DECIMAL(12,4) in in/orders-1.parquet and DECIMAL(12,2) in in/orders-2.parquet, and scoot widens nothing; " +
		"give net a type under the pipeline's columns, which every file's value is converted to, or leave it out of columns"
	if entry := s.blocked(t, engine.BlockFilesDiffer); entry.Block.Message != want {
		t.Errorf("the plan is blocked with\n  %s\nwant\n  %s", entry.Block.Message, want)
	}
	result, evs := s.run(t)
	if message := fileRunFailed(t, result, engine.BlockFilesDiffer); message != want {
		t.Errorf("the run failed with\n  %s\nwant\n  %s", message, want)
	}
	for _, ev := range evs.list {
		if ev.Event == engine.EventFileFinished {
			t.Errorf("a file was read before the files were compared: %s", ev.Message)
		}
	}

	// With net out of the way, the column only the third file has.
	s.putParquet(t, "in/orders-2.parquet", `SELECT 2::INTEGER AS id, 1.12::DECIMAL(12,4) AS net`)
	want = "the 3 Parquet files of orders differ: in/orders-3.parquet has the column extra, as STRING, and in/orders-1.parquet lacks it; " +
		"list extra under the pipeline's columns as optional, which gives NULL where a file lacks it, or leave it out of columns"
	if message := fileRunFailed(t, first(s.run(t)), engine.BlockFilesDiffer); message != want {
		t.Errorf("the run failed with\n  %s\nwant\n  %s", message, want)
	}
	// Listed as optional it loads, NULL where a file lacks it.
	s.setColumns(t, "in/orders-*.parquet", "full", "columns:\n  id:\n  net:\n  extra: {optional: true}\n")
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds", s.targetRows(t, "id", "CONVERT(nvarchar(20), id)", "CONVERT(nvarchar(20), net)", "extra"), []string{
		"1 | 12345678.1234 | NULL", "2 | 1.1200 | NULL", "3 | 1.1234 | x",
	})
}

// A file with a BSON column cannot be read at all, and fails by name. Two
// columns of one name fail when the name would be loaded.
func TestAParquetFileThatCannotBeReadFailsByName(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders.parquet", "full", "")
	path := filepath.Join(s.root, "in", "orders.parquet")
	p.Footer(t, path, p.Column{Name: "id", Type: p.Int32, Converted: p.NoConverted}, p.Column{Name: "doc", Type: p.ByteArray, Converted: p.BSON})

	want := "the data file in/orders.parquet cannot be read: it has a BSON column, and scoot's DuckDB reads no file that has one, whatever the pipeline lists"
	if entry := s.blocked(t, engine.FailExtractFailed); !strings.Contains(entry.Block.Message, want) {
		t.Errorf("the plan is blocked with\n  %s\nwant it to hold\n  %s", entry.Block.Message, want)
	}
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, want) {
		t.Errorf("the run failed with\n  %s\nwant it to hold\n  %s", message, want)
	}
	// Leaving the column out does not help: every column typed, so that
	// only the run opens the file.
	s.setColumns(t, "in/orders.parquet", "full", "columns:\n  id: int\n")
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, want) {
		t.Errorf("with the column left out the run failed with\n  %s\nwant it to hold\n  %s", message, want)
	}

	p.Footer(t, path, p.Column{Name: "id", Type: p.Int32, Converted: p.NoConverted},
		p.Column{Name: "Code", Type: p.Int32, Converted: p.NoConverted}, p.Column{Name: "code", Type: p.Int32, Converted: p.NoConverted})
	s.setColumns(t, "in/orders.parquet", "full", "")
	want = "the data file in/orders.parquet has two columns named Code, Code and code: a column is found by its name, whatever its case, so neither can be loaded"
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, want) {
		t.Errorf("the run failed with\n  %s\nwant it to hold\n  %s", message, want)
	}
	// Left out, the name is in nobody's way: the file has no row, which is
	// an empty extract and not a fault of its columns.
	s.setColumns(t, "in/orders.parquet", "full", "columns:\n  id:\n")
	if entry := s.ordersPlan(t); entry.Outcome != engine.PlanWouldRun {
		t.Errorf("with the name left out the plan: %s, block %+v; want it to run", entry.Outcome, entry.Block)
	}
}

// Under append the footers compared are those of the files a run reads: a
// loaded file that differs from today's is not in the file set.
func TestAnAppendComparesOnlyTheFilesItReads(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "append", "")
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1::BIGINT AS id, 'a' AS note`)
	loaded(t, first(s.run(t)))

	// The next file has a column more, which is a new column of the target.
	three := s.putParquet(t, "in/orders-2.parquet", `SELECT 2::BIGINT AS id, 'b' AS note, DATE '2026-03-04' AS day`)
	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun || entry.Files.Fetched.Files != 1 || entry.Files.Fetched.Bytes != three {
		t.Fatalf("the plan: %s, block %+v, fetched %+v; want it to run, having read the 1 new file", entry.Outcome, entry.Block, entry.Files.Fetched)
	}
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds", s.targetRows(t, "id", "CONVERT(nvarchar(20), id)", "note", "CONVERT(nvarchar(10), day, 23)"), []string{"1 | a | NULL", "2 | b | 2026-03-04"})

	// With nothing new no footer is read, and the run changes nothing.
	entry = s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun || entry.Files.Fetched.Files != 0 || len(entry.Files.FileSet) != 0 {
		t.Errorf("with nothing new the plan: %s, block %+v, files %s", entry.Outcome, entry.Block, filesOf(t, entry))
	}
	loaded(t, first(s.run(t)))
}

// A file written in nanoseconds lands in units of 100 ns, which is all its
// column holds: a finer value fails the check before writing.
func TestParquetNanosecondsLandInUnitsOfAHundred(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "full", "")
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1 AS n, TIMESTAMP_NS '2026-03-04 05:06:07.123456700' AS at, TIMESTAMP_NS '1969-12-31 23:59:59.999999900' AS before,
	'05:06:07.1234567'::TIME_NS AS at_time, '2026-03-04 05:06:07.1234567+00'::TIMESTAMPTZ_NS AS at_utc`)
	loaded(t, first(s.run(t)))
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{
		"n int NULL", "at datetime2(7) NULL", "before datetime2(7) NULL", "at_time time(7) NULL", "at_utc datetimeoffset(7) NULL",
	})
	sameLines(t, "the target holds", s.targetRows(t, "n", "CONVERT(nvarchar(40), at, 121)", "CONVERT(nvarchar(40), before, 121)", "CONVERT(nvarchar(40), at_time)", "CONVERT(nvarchar(40), at_utc, 121)"), []string{
		"2026-03-04 05:06:07.1234567 | 1969-12-31 23:59:59.9999999 | 05:06:07.1234567 | 2026-03-04 05:06:07.1234567 +00:00",
	})

	s.putParquet(t, "in/orders-2.parquet", `SELECT 2 AS n, TIMESTAMP_NS '2026-03-04 05:06:07.123456789' AS at, TIMESTAMP_NS '1969-12-31 23:59:59.999999900' AS before,
	'05:06:07.1234567'::TIME_NS AS at_time, '2026-03-04 05:06:07.1234567+00'::TIMESTAMPTZ_NS AS at_utc`)
	if message := fileRunFailed(t, first(s.run(t)), engine.FailCheckFailed); !strings.Contains(message, "at") || !strings.Contains(message, "whole units of 100 nanoseconds") {
		t.Errorf("the failure is %s, want it to name at and say what its column holds", message)
	}
	// A declared type is converted to, and rounds.
	s.setColumns(t, "in/orders-*.parquet", "full", "columns:\n  n:\n  at: datetime2(3)\n")
	loaded(t, first(s.run(t)))
	sameLines(t, "the target holds", s.targetRows(t, "n", "CONVERT(nvarchar(40), n)", "CONVERT(nvarchar(40), at, 121)"), []string{
		"1 | 2026-03-04 05:06:07.123", "2 | 2026-03-04 05:06:07.123",
	})
}

// File columns are declared for a Parquet pipeline as for any other, and
// load beside the file's own columns: the record's number counts from 1, and
// each file is numbered on its own.
func TestFileColumnsLoadBesideAParquetFilesColumns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	const files = "in/{month}/orders-*.parquet"
	s := newParquetDrop(t, f, files, "full", `columns:
  source_row: {from: row_number, nullable: false}
  id:
  month: {type: date, format: yyyy-MM, nullable: false}
  net: "decimal(9,2)"
  source_file: {from: file_name, type: nvarchar(200)}
clustered_index: [month, source_file, source_row]
`)
	s.putParquet(t, "in/2026-10/orders-1.parquet", `SELECT * FROM (VALUES (11::BIGINT, 1.5::DOUBLE), (12, 2.5), (13, NULL)) AS t(id, net)`)
	s.putParquet(t, "in/2026-11/orders-2.parquet", `SELECT * FROM (VALUES (3.5::DOUBLE, 21::BIGINT), (4.5, 22)) AS t(net, id)`)

	entry := s.ordersPlan(t)
	if entry.Outcome != engine.PlanWouldRun || entry.Files.Fetched.Compared != 2 {
		t.Fatalf("the plan: %s, block %+v, fetched %+v; want it to run, having compared 2 files", entry.Outcome, entry.Block, entry.Files.Fetched)
	}
	loaded(t, first(s.run(t)))
	// The data's columns, the name part, and then the from: columns.
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{
		"id bigint NULL", "net decimal(9,2) NULL", "month date NOT NULL", "source_row int NOT NULL", "source_file nvarchar(200) NULL",
	})
	rows := func() []string {
		return s.targetRows(t, "id", "CONVERT(nvarchar(20), id)", "CONVERT(nvarchar(20), net)", "CONVERT(nvarchar(10), month, 23)", "CONVERT(nvarchar(20), source_row)", "source_file")
	}
	want := []string{
		"11 | 1.50 | 2026-10-01 | 1 | in/2026-10/orders-1.parquet", "12 | 2.50 | 2026-10-01 | 2 | in/2026-10/orders-1.parquet", "13 | NULL | 2026-10-01 | 3 | in/2026-10/orders-1.parquet",
		"21 | 3.50 | 2026-11-01 | 1 | in/2026-11/orders-2.parquet", "22 | 4.50 | 2026-11-01 | 2 | in/2026-11/orders-2.parquet",
	}
	sameLines(t, "the target holds", rows(), want)
	// The live table is the definition: a second run finds no change.
	if again := s.ordersPlan(t); len(again.DefinitionChanges) != 0 || again.Block != nil {
		t.Errorf("the second plan has the changes %+v and the block %+v, want neither", again.DefinitionChanges, again.Block)
	}
	loaded(t, first(s.run(t)))
	sameLines(t, "after a second run the target holds", rows(), want)

	// A column of the file with a file column's name, listed or not: plan and
	// the run say so where the footers are compared, and preview shows it.
	s.putParquet(t, "in/2026-11/orders-2.parquet", `SELECT 21::BIGINT AS id, 3.5::DOUBLE AS net, 'x' AS Source_File`)
	clash := `the data file in/2026-11/orders-2.parquet has a column "Source_File", the 3rd, and source_file is a file column of the pipeline: give the file column another name`
	if entry := s.blocked(t, engine.FailExtractFailed); !strings.Contains(entry.Block.Message, clash) {
		t.Errorf("the plan is blocked with\n  %s\nwant it to hold\n  %s", entry.Block.Message, clash)
	}
	if message := fileRunFailed(t, first(s.run(t)), engine.FailExtractFailed); !strings.Contains(message, clash) {
		t.Errorf("the run failed with\n  %s\nwant it to hold\n  %s", message, clash)
	}
	r, err := local.New(engine.Options{LookupEnv: env(s.vars)}).Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders", File: "in/2026-11/orders-2.parquet"})
	if err != nil {
		t.Fatal(err)
	}
	sameLines(t, "a run would fail on", r.Problems, []string{clash})
	sameLines(t, "after a failed run the target holds", rows(), want)

	// A name part that does not fit its type stops plan before a footer is read.
	s.putParquet(t, "in/2026-11/orders-2.parquet", `SELECT 21::BIGINT AS id, 3.5::DOUBLE AS net`)
	s.putParquet(t, "in/total/orders-3.parquet", `SELECT 31::BIGINT AS id, 3.5::DOUBLE AS net`)
	if entry := s.blocked(t, engine.BlockInvalidNamePart); entry.Files.Fetched.Files != 0 {
		t.Errorf("the plan fetched %+v, want nothing", entry.Files.Fetched)
	}
}

// The row's number with nothing of the file's name, whose rows need no second
// table, and a name part with no columns key, where every column of the files
// loads and the name part after them.
func TestAFileColumnAloneBesideAParquetFilesColumns(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders.parquet", "full", "columns:\n  line: {from: row_number, type: bigint}\n  id: int\n")
	s.putParquet(t, "in/orders.parquet", `SELECT * FROM (VALUES (7), (8)) AS t(id)`)
	loaded(t, first(s.run(t)))
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{"id int NULL", "line bigint NULL"})
	sameLines(t, "the target holds", s.targetRows(t, "id", "CONVERT(nvarchar(20), id)", "CONVERT(nvarchar(20), line)"), []string{"7 | 1", "8 | 2"})

	g := testdb.New(t)
	s = newParquetDrop(t, g, "in/{month}.parquet", "full", "")
	s.putParquet(t, "in/10.parquet", `SELECT 1 AS id, 'a' AS note`)
	s.putParquet(t, "in/11.parquet", `SELECT 'b' AS note, 2 AS id`)
	loaded(t, first(s.run(t)))
	sameLines(t, "the target's columns are", s.targetColumns(t), []string{"id int NULL", "note nvarchar(4000) NULL", "month nvarchar(450) NULL"})
	sameLines(t, "the target holds", s.targetRows(t, "id", "CONVERT(nvarchar(20), id)", "note", "month"), []string{"1 | a | 10", "2 | b | 11"})
}

// preview shows one file's columns against the declaration, and with all
// files the whole file set compared. It reads no environment.
func TestPreviewShowsAParquetFilesColumnsAgainstTheDeclaration(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newParquetDrop(t, f, "in/orders-*.parquet", "append", "columns:\n  id:\n  net: \"decimal(9,2)\"\n  note: {type: nvarchar(10), optional: true}\n  tags:\n  gone:\n")
	s.putParquet(t, "in/orders-1.parquet", `SELECT 1::BIGINT AS id, 1.5::DOUBLE AS net, [1] AS tags`)
	s.putParquet(t, "in/orders-2.parquet", `SELECT 2::INTEGER AS ID, 1.5::DOUBLE AS net, [1] AS tags, 'x' AS extra`)
	// Only the source's variable is set: no environment is resolved.
	eng := local.New(engine.Options{LookupEnv: env(map[string]string{"SHARE_ROOT": s.root})})
	show := func(c engine.PreviewColumn) string {
		or := func(s *string) string {
			if s == nil {
				return "-"
			}
			return *s
		}
		return fmt.Sprintf("%s | %s | %s | %s | %s | %v | %s", c.Column, or(c.InFile), or(c.FileType), or(c.Declared), or(c.LandsAs), c.Optional, c.Note)
	}
	columnsOf := func(r engine.PreviewResult) (out []string) {
		for _, c := range r.Columns {
			out = append(out, show(c))
		}
		return out
	}

	// The newest matching file, which is the later name of two as new.
	r, err := eng.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if r.File != "in/orders-2.parquet" || r.Matched != 2 || r.Format != "parquet" || r.Source != "share" || r.Compared != nil {
		t.Errorf("the preview is of %+v", r)
	}
	sameLines(t, "the columns are", columnsOf(r), []string{
		"id | ID | INT32 | - | int | false | ",
		"net | net | DOUBLE | decimal(9,2) | decimal(9,2) | false | converted from the file's type",
		"note | - | - | nvarchar(10) | nvarchar(10) | true | not in the file: NULL",
		"tags | tags | LIST | - | - | false | no SQL Server type",
		"gone | - | - | - | - | false | not in the file",
	})
	if len(r.NotLoaded) != 1 || r.NotLoaded[0] != (engine.PreviewFileColumn{Name: "extra", Position: 4, Type: "STRING"}) {
		t.Errorf("not loaded: %+v, want extra", r.NotLoaded)
	}
	sameLines(t, "a run would fail on", r.Problems, []string{
		"the column tags is LIST, a type with no SQL Server type: leave it out of the pipeline's columns, which then lists every column it loads",
		"the data file in/orders-2.parquet has no column gone: list it as optional, which gives NULL where a file lacks it, or take it out of columns",
	})

	// The file asked for, and every file compared.
	r, err = eng.Preview(t.Context(), engine.PreviewRequest{ProjectDir: s.dir, Pipeline: "orders", File: "in/orders-1.parquet", AllFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.File != "in/orders-1.parquet" || columnsOf(r)[0] != "id | id | INT64 | - | bigint | false | " {
		t.Errorf("the preview is of %s, its first column %s", r.File, columnsOf(r)[0])
	}
	if c := r.Compared; c == nil || c.Files != 2 || c.Differ == nil || c.Differ.Column != "id" || c.Differ.OneType != "INT64" || c.Differ.OtherType == nil || *c.Differ.OtherType != "INT32" ||
		c.Differ.One != "in/orders-1.parquet" || c.Differ.Other != "in/orders-2.parquet" {
		t.Errorf("compared: %+v, differ %+v; want id as INT64 in the first file and INT32 in the second", c, c.Differ)
	}

	// What cannot be previewed is refused, in words.
	for request, want := range map[engine.PreviewRequest]string{
		{ProjectDir: s.dir, Pipeline: "orders", File: "in/other.parquet"}: "in/other.parquet is not a data file that matches in/orders-*.parquet on the source share",
		{ProjectDir: s.dir, Pipeline: "nothing"}:                          `there is no pipeline "nothing"`,
	} {
		if _, err := eng.Preview(t.Context(), request); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v; want an error that says %s", request, err, want)
		}
	}
}
