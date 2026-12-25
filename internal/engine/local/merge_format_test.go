package local_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// recordsWatermark checks the whole document a merge left as the watermark of
// a target. Each document here is written by hand from the section "The
// watermark, format 1" of docs/maintainers/changing-the-records.md, and the
// SHA-256 of a query is what sha256sum gives. A released format never changes:
// a document that no longer matches is a new format, and not a case to edit.
func recordsWatermark(t *testing.T, f *testdb.Fixture, target, want string) {
	t.Helper()
	rows := f.Query("SELECT format, document FROM _scoot.load_state WHERE kind = N'watermark' AND project = N'" + f.Project +
		"' AND target = LOWER(N'" + testdb.Database() + "." + f.Table(target) + "')")
	if len(rows) != 1 || mssql.Int(rows[0][0]) != 1 {
		t.Errorf("%s: the watermark recorded is %v, want one of format 1", target, rows)
		return
	}
	var got, wanted any
	if err := json.Unmarshal([]byte(mssql.String(rows[0][1])), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wanted) {
		t.Errorf("%s: the watermark recorded is\n %s, want\n %s", target, mssql.String(rows[0][1]), want)
	}
}

// What a merge from SQL Server writes is format 1 as its section has it, for
// each type family, for a query and with no value.
func TestAMergeFromSQLServerRecordsItsWatermarkInFormat1(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	src := f.Table("src")
	f.Exec("CREATE TABLE " + src + " (id int NOT NULL, note nvarchar(5) NOT NULL, Changed_At datetime2(3) NOT NULL, amount decimal(9,2) NOT NULL, share decimal(5,5) NOT NULL, unset date NULL, ver rowversion)")
	f.Exec("INSERT INTO " + src + " (id, note, Changed_At, amount, share) VALUES (1, N'a', '2026-12-20T10:00:00.123', -1204000.50, -0.5), (2, N'a', '2026-12-19', -1204001, -0.75)")
	// Written as a block in the pipeline file, so its text ends in a line break.
	const query = "SELECT CAST(1 AS int) AS id, CAST('2026-12-20T10:00:00.123' AS datetime2(3)) AS changed_at"
	dir := projectOf(t, f, map[string]string{
		"dated":    watermarkPipeline(f, "src", "dated", "changed_at"),
		"numbered": watermarkPipeline(f, "src", "numbered", "amount"),
		"places":   watermarkPipeline(f, "src", "places", "share"),
		"queried":  watermarkedQuery(f, "src", query, "queried", "changed_at"),
		"unset":    watermarkPipeline(f, "src", "unset", "unset"),
		"version":  watermarkPipeline(f, "src", "version", "ver"),
	})
	result, _, err := runIn(t, f, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(result))
	}
	version := mssql.String(one(t, f, "SELECT CONVERT(nvarchar(20), MAX(CAST(ver AS binary(8))), 2) FROM "+src))
	const rest = `, "source": "src", "reads": "`
	for target, want := range map[string]string{
		"dated":    `{"column": "Changed_At", "family": "datetime", "source_type": "datetime2(3)", "value": "2026-12-20 10:00:00.123000"` + rest + src + `"}`,
		"numbered": `{"column": "amount", "family": "number", "source_type": "decimal(9,2)", "value": "-1204000.50"` + rest + src + `"}`,
		"places":   `{"column": "share", "family": "number", "source_type": "decimal(5,5)", "value": "-0.50000"` + rest + src + `"}`,
		"queried": `{"column": "changed_at", "family": "datetime", "source_type": "datetime2(3)", "value": "2026-12-20 10:00:00.123000"` + rest +
			`90a971012f1d434c2caa03834df6bf694c98b6b5e54b68ebcf125658039d7392"}`,
		"unset":   `{"column": "unset", "family": "datetime", "source_type": "date", "value": null` + rest + src + `"}`,
		"version": `{"column": "ver", "family": "rowversion", "source_type": "timestamp", "value": "` + version + `"` + rest + src + `"}`,
	} {
		recordsWatermark(t, f, target, want)
	}
}

// The same from Oracle, whose tables and queries name a source type in two
// ways.
func TestAMergeFromOracleRecordsItsWatermarkInFormat1(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	src := o.CreateTable("SRC", "ID NUMBER(9) NOT NULL, CHANGED DATE NOT NULL, STAMPED TIMESTAMP(9) NOT NULL, AMOUNT NUMBER(18,2) NOT NULL, PLAIN NUMBER NOT NULL")
	o.Exec("INSERT INTO " + src + " VALUES (1, TO_DATE('2026-12-20 10:00:00', 'YYYY-MM-DD HH24:MI:SS'), TIMESTAMP '2026-12-20 10:00:00.123456789', -1204000.5, 0.25)")
	const (
		numbers = "SELECT CAST(1 AS NUMBER(9)) AS id, CAST(-0.5 AS NUMBER(5,5)) AS mark FROM dual"
		dates   = "SELECT CAST(1 AS NUMBER(9)) AS id, TO_DATE('2026-12-20 10:00:00', 'YYYY-MM-DD HH24:MI:SS') AS mark FROM dual"
	)
	merge := func(name, reads, watermark string) string {
		return "source: ora\n" + reads + "\ntarget: " + f.Table(name) + "\nstrategy: merge\nkey: [id]\nwatermark: " + watermark + "\n"
	}
	dir, vars := oracleProject(t, f, o, map[string]string{
		"dated":        merge("dated", "table: "+src, "changed"),
		"stamped":      merge("stamped", "table: "+src, "stamped"),
		"numbered":     merge("numbered", "table: "+src, "amount"),
		"plain":        merge("plain", "table: "+src, "plain"),
		"query_number": merge("query_number", "query: "+numbers, "mark"),
		"query_date":   merge("query_date", "query: "+dates, "mark"),
	})
	result, err := oracleRun(t, vars, dir)
	if err != nil || result.Outcome != engine.OutcomeSucceeded {
		t.Fatalf("%v, %s", err, reasons(result))
	}
	const rest = `, "source": "ora", "reads": "`
	for target, want := range map[string]string{
		"dated":    `{"column": "CHANGED", "family": "datetime", "source_type": "DATE", "value": "2026-12-20 10:00:00.000000"` + rest + src + `"}`,
		"stamped":  `{"column": "STAMPED", "family": "datetime", "source_type": "TIMESTAMP(9)", "value": "2026-12-20 10:00:00.123456"` + rest + src + `"}`,
		"numbered": `{"column": "AMOUNT", "family": "number", "source_type": "NUMBER(18,2)", "value": "-1204000.50"` + rest + src + `"}`,
		"plain":    `{"column": "PLAIN", "family": "number", "source_type": "NUMBER", "value": "0.2500000000"` + rest + src + `"}`,
		"query_number": `{"column": "MARK", "family": "number", "source_type": "DECIMAL(5,5)", "value": "-0.50000"` + rest +
			`fdf5dab97d682b3af4931331c8347a182e4e404570ba41c541655ef63ad7c27c"}`,
		"query_date": `{"column": "MARK", "family": "datetime", "source_type": "TIMESTAMP", "value": "2026-12-20 10:00:00.000000"` + rest +
			`f41fb631eb80bc90eb370c3c97afbd01148e342e3d001af202c13225d70d9074"}`,
	} {
		recordsWatermark(t, f, target, want)
	}
}
