package local_test

// What scoot's records keep of a failure that shows values of rows, from a
// database as from data files (file sources spec #394, section 20): the
// values are in the run's result and its log, and the record keeps the counts
// and the columns.

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// notKept ends the message of such a failure as the record holds it.
const notKept = "the values are in the run's log, and are not kept in scoot's records"

// valuesNotRecorded checks a pipeline run that failed over values of rows:
// each value is in the result and in the log and none is in the record, which
// says each of the texts of keeps.
func valuesNotRecorded(t *testing.T, f *testdb.Fixture, result engine.RunResult, sink *events, values, keeps []string) {
	t.Helper()
	textsNotRecorded(t, f, result, sink, engine.FailCheckFailed, values, append(keeps, notKept))
	if message := result.Pipelines[0].Error.Message; strings.Contains(message, notKept) {
		t.Errorf("the result says where the values are, and holds them: %s", message)
	}
}

// textsNotRecorded is that for a failure with another code: the texts are in
// the result and the log and not in the record, which says what keeps has.
func textsNotRecorded(t *testing.T, f *testdb.Fixture, result engine.RunResult, sink *events, code engine.PipelineErrorCode, values, keeps []string) {
	t.Helper()
	message := fileRunFailed(t, result, code)
	var logged strings.Builder
	for _, ev := range sink.list {
		logged.WriteString(ev.Message + "\n")
	}
	record := mssql.String(one(t, f, `SELECT error_message FROM _scoot.pipeline_runs WHERE run_id = N'`+result.RunID+`'`))
	for _, value := range values {
		if !strings.Contains(message, value) || !strings.Contains(logged.String(), value) {
			t.Errorf("the value %s is in the result: %v, and in the log: %v; want both\n  %s",
				value, strings.Contains(message, value), strings.Contains(logged.String(), value), message)
		}
		if strings.Contains(record, value) {
			t.Errorf("the record holds the value %s:\n  %s", value, record)
		}
	}
	for _, want := range keeps {
		if !strings.Contains(record, want) {
			t.Errorf("the record lacks\n  %s\nit is\n  %s", want, record)
		}
	}
}

// A merge that fails over its keys records how many keys, which columns are
// the key and how many rows a key has, and no value of a key.
func TestTheKeysAMergeFailsOverAreNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	const watermark = "watermark: changed_at\n"
	for name, c := range map[string]struct {
		// more is what the pipeline declares beside its key, and column the
		// collation of the source's key column.
		more, column string
		// before is loaded by a run that succeeds, where there is any, and
		// after takes its place. between is loaded by a run of its own, which
		// reads none of its rows: a sweep does.
		before, between, after string
		sweep                  bool
		values, keeps          []string
	}{
		"one key on more than one row": {
			after:  "(N'KX-7001', 1, '2026-01-01'), (N'KX-7001', 1, '2026-01-02'), (N'KX-7001', 1, '2026-01-03'), (N'KX-7002', 2, '2026-01-01'), (N'KX-7002', 2, '2026-01-02')",
			values: []string{"KX-7001", "KX-7002"},
			keeps:  []string{"the extract has 2 keys on more than one row", "the key is code, line (a key with 3 rows; a key with 2 rows)", "name a key that tells them apart"},
		},
		"a tie for the newest row": {
			more:   watermark + "duplicate_keys: newest\n",
			after:  "(N'KX-7001', 1, '2026-01-02'), (N'KX-7001', 1, '2026-01-02')",
			values: []string{"KX-7001"},
			keeps:  []string{"the extract has 1 key with a tie for the newest row", "the key is code, line (a key with 2 rows)", "the greatest changed_at"},
		},
		"a key equal only as the target compares": {
			before: "(N'kx-7001', 1, '2026-01-01')", after: "(N'KX-7001', 1, '2026-01-02')",
			more:   watermark,
			values: []string{"KX-7001", "kx-7001"},
			keeps:  []string{"the extract has 1 key that ", "the key is code, line", "--reread"},
		},
		"a key written in two ways": {
			more:   watermark + "duplicate_keys: newest\n",
			after:  "(N'kx-7001', 1, '2026-01-01'), (N'KX-7001', 1, '2026-01-02')",
			values: []string{"KX-7001", "kx-7001"},
			keeps:  []string{"the extract has 1 key written in more than one way", "the key is code, line"},
		},
		"a sweep, one key on more than one row": {
			more:   watermark,
			before: "(N'KX-7001', 1, '2026-01-02'), (N'KX-7009', 1, '2026-01-10')", between: "(N'KX-7001', 1, '2026-01-01')", sweep: true,
			values: []string{"KX-7001"},
			keeps:  []string{"1 key on more than one row", "the key is code, line (a key with 2 rows)", "a sweep reads the key of every row"},
		},
		"a sweep, a tie for the newest row": {
			more:   watermark + "duplicate_keys: newest\n",
			before: "(N'KX-7001', 1, '2026-01-01'), (N'KX-7009', 1, '2026-01-10')", between: "(N'KX-7001', 1, '2026-01-02'), (N'KX-7001', 1, '2026-01-02')", sweep: true,
			values: []string{"KX-7001"},
			keeps:  []string{"1 key with a tie for the newest row", "the key is code, line (a key with 2 rows)"},
		},
		"a sweep, a key written in two ways": {
			more:   watermark + "duplicate_keys: newest\n",
			before: "(N'KX-7001', 1, '2026-01-02'), (N'KX-7009', 1, '2026-01-10')", between: "(N'kx-7001', 1, '2026-01-01')", sweep: true,
			values: []string{"KX-7001", "kx-7001"},
			keeps:  []string{"1 key written in more than one way", "the key is code, line"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, line int NOT NULL, changed_at datetime2(3) NOT NULL)")
			dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code", "line") + c.more})
			for _, rows := range []string{c.before, c.between} {
				if rows == "" {
					continue
				}
				f.Exec("INSERT INTO " + f.Table("src") + " VALUES " + rows)
				result, _, err := runIn(t, f, dir)
				succeeded(t, result, err)
			}
			if c.after != "" {
				f.Exec("DELETE FROM " + f.Table("src") + "; INSERT INTO " + f.Table("src") + " VALUES " + c.after)
			}
			run := runIn
			if c.sweep {
				run = func(t *testing.T, f *testdb.Fixture, dir string) (engine.RunResult, *events, error) {
					return sweep(t, f, dir)
				}
			}
			result, sink, err := run(t, f, dir)
			failedPipeline(t, result, err, engine.FailCheckFailed)
			valuesNotRecorded(t, f, result, sink, c.values, c.keeps)
		})
	}
}

// A merge from data files keeps which files the rows of a key are in: a
// file's name is no value of a row.
func TestTheKeysAFileMergeFailsOverAreNotWrittenToScootsRecordsAndTheFilesAre(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	s := newDrop(t, f, "in/orders-*.csv", "merge\nkey: [order_no]")
	s.put(t, "in/orders-1.csv", ordersHeader+order("KX-7001", 1)+order("KX-7002", 1)+order("KX-7002", 2))
	s.put(t, "in/orders-2.csv", ordersHeader+order("KX-7001", 2))
	result, sink := s.run(t)
	valuesNotRecorded(t, f, result, sink, []string{"KX-7001", "KX-7002"}, []string{
		"the data files have 2 keys on more than one row",
		"the key is order_no (a key with 2 rows, in in/orders-1.csv and in/orders-2.csv; a key with 2 rows, both in in/orders-1.csv)",
		"keep one row of each key in the files",
	})
}

// The check before writing records which columns do not fit, their types and
// how many rows, and none of the values it shows: for an extract and for the
// rows a sweep reads.
func TestTheValuesThatFailTheCheckAreNotWrittenToScootsRecords(t *testing.T) {
	t.Parallel()
	t.Run("an extract", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		f.Exec("CREATE TABLE " + f.Table("src") + " (id int NULL, code nvarchar(20) NULL, seen datetime2(3) NULL)")
		f.Exec("INSERT INTO " + f.Table("src") + " VALUES (1, N'KX-7001-long', '1066-10-14'), (2, N'KX', '2026-01-01')")
		dir := projectOf(t, f, map[string]string{"dst": fullPipeline(f, "src", "dst") + "columns:\n  code: {type: nvarchar(5)}\n  seen: {type: datetime}\n"})
		result, sink, err := runIn(t, f, dir)
		failedPipeline(t, result, err, engine.FailCheckFailed)
		valuesNotRecorded(t, f, result, sink, []string{"KX-7001-long", "1066-10-14"}, []string{
			"and nothing was written",
			"column code is nvarchar(5), which holds at most 5 UTF-16 code units, and 1 row holds a longer value; ",
			"column seen is datetime, which holds 1753-01-01 to 9999-12-31, and 1 row holds a value outside it; ",
			"handle the values in the query",
		})
	})
	t.Run("a sweep", func(t *testing.T) {
		t.Parallel()
		f := testdb.New(t)
		versions(f, "(N'KX', N'v1', '2026-01-01'), (N'KY', N'v1', '2026-01-10')")
		dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code") + "watermark: changed_at\ncolumns:\n  code: {type: nvarchar(5)}\n"})
		result, _, err := runIn(t, f, dir)
		succeeded(t, result, err)
		addVersions(f, "(N'KX-7001', N'v1', '2026-01-03')")
		result, sink, err := sweep(t, f, dir)
		failedPipeline(t, result, err, engine.FailCheckFailed)
		valuesNotRecorded(t, f, result, sink, []string{"KX-7001"}, []string{
			"column code is nvarchar(5), which holds at most 5 UTF-16 code units, and 1 row holds a longer value; ",
			"may never have seen these rows",
		})
	})
}

// A failure that shows no value is recorded word for word, and points at no
// values elsewhere.
func TestAFailureThatShowsNoValueIsRecordedAsItIsSaid(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NULL)")
	f.Exec("INSERT INTO " + f.Table("src") + " VALUES (NULL)")
	dir := projectOf(t, f, map[string]string{"dst": mergePipeline(f, "src", "dst", "code")})
	result, _, err := runIn(t, f, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	if _, _, message := recorded(t, f, result.RunID, "dst"); message != p.Error.Message || strings.Contains(message, notKept) {
		t.Errorf("the record holds\n  %s\nwant what the result says\n  %s", message, p.Error.Message)
	}
}
