//go:build scoot_stagepoints

package local_test

// PROTOTYPE (#259): throwaway. `make prototype-window` runs every scenario
// against the compose databases, and a fake SSAS server for the chunked
// ones, and writes what happened to prototypes/window-on-group-replace/
// transcript/. The checks hold what the README claims, losses included: a
// check that a row was lost is not a check that losing it is right.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/cli"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/testdb"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"

	"bytes"
	"context"

	"github.com/druarnfield/scoot/internal/engine/local"
)

const measures = "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [month]\nwindow:\n  column: month\n  period: month\n  length: 3\n"

// months is one row for each month, all with the same amount.
func months(amount int, list ...string) string {
	var rows []string
	for _, m := range list {
		rows = append(rows, fmt.Sprintf("('%s', %d)", m, amount))
	}
	return "INSERT INTO {s}.src VALUES " + strings.Join(rows, ", ")
}

func (d *demo) validate() {
	var out, errs bytes.Buffer
	app := cli.App{Stdout: &out, Stderr: &errs, LookupEnv: env(d.vars()), Engine: func(o engine.Options) engine.Engine { return local.New(o) }}
	app.Run(context.Background(), []string{"validate", "--project-dir", writeProject(d.t, d.files)})
	fmt.Fprintf(&d.out, "\n    $ scoot validate\n    %s\n", strings.ReplaceAll(strings.TrimSpace(out.String()+errs.String()), "\n", "\n    "))
}

// cubeOf gives the demo a fake SSAS server as the source `cube`.
func (d *demo) cubeOf() *xmlatest.Server {
	srv := xmlatest.Start(d.t, xmlatest.Options{})
	d.files["sources/cube.yaml"] = fmt.Sprintf("type: ssas\nhost: %s\nport: %d\ndatabase: Sales\nuser: %s\\%s\npassword: %s\n",
		srv.Host(), srv.Port(), xmlatest.Domain, xmlatest.User, "{env: CUBE_PASSWORD}")
	d.extra = map[string]string{"CUBE_PASSWORD": xmlatest.Password}
	return srv
}

const holdsMonth = "month + '=' + CAST(amount AS varchar(10))"

func TestPrototypeWindow(t *testing.T) {
	t.Run("01-ordinary-life", func(t *testing.T) {
		d := newDemo(t, "First run, a restated month, a new month, a failed run, a full refresh")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-04", "2026-05", "2026-06", "2026-07", "2026-08"))
		d.pipeline("measures", measures)
		d.plan()
		d.want(d.run(), 5)
		d.say("July is restated and September arrives.")
		d.exec("UPDATE {s}.src SET amount = 2 WHERE month = '2026-07'")
		d.exec(months(1, "2026-09"))
		d.plan()
		d.say("The run fails inside the control transaction, just before the commit.")
		d.point = engine.StagePointBeforeCommit
		d.fails(d.run(), engine.FailApplyFailed)
		d.want(d.run(), 4)
		d.holds(holdsMonth, "2026-04=1 2026-05=1 2026-06=1 2026-07=2 2026-08=1 2026-09=1")
		d.say("Nothing is new. The window is read and replaced all the same.")
		d.want(d.run(), 3)
		d.plan("--full-refresh")
		d.want(d.run(true), 6)
	})
	t.Run("02-down-for-longer-than-the-window", func(t *testing.T) {
		d := newDemo(t, "The pipeline is down for six months, twice its window")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-01", "2026-02", "2026-03"))
		d.pipeline("measures", measures)
		d.want(d.run(), 3)
		d.exec(months(1, "2026-04", "2026-05", "2026-06", "2026-07", "2026-08", "2026-09"))
		d.plan()
		d.want(d.run(), 9)
		d.holds(holdsMonth, "2026-01=1 2026-02=1 2026-03=1 2026-04=1 2026-05=1 2026-06=1 2026-07=1 2026-08=1 2026-09=1")
	})
	t.Run("03-loss-restated-before-the-window", func(t *testing.T) {
		d := newDemo(t, "LOSS: a month before the window is restated")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-05", "2026-06", "2026-07", "2026-08"))
		d.pipeline("measures", measures)
		d.want(d.run(), 4)
		d.exec("UPDATE {s}.src SET amount = 9 WHERE month = '2026-05'")
		d.want(d.run(), 3)
		d.holds(holdsMonth, "2026-05=1 2026-06=1 2026-07=1 2026-08=1")
		d.say("Nothing says so. A longer window for one run repairs it.")
		d.pipeline("measures", strings.Replace(measures, "length: 3", "length: 4", 1))
		d.want(d.run(), 4)
		d.holds(holdsMonth, "2026-05=9 2026-06=1 2026-07=1 2026-08=1")
	})
	t.Run("04-vanished-period", func(t *testing.T) {
		d := newDemo(t, "A month inside the window vanishes from the source: kept, then removed")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-05", "2026-06", "2026-07", "2026-08"))
		d.pipeline("measures", measures)
		d.want(d.run(), 4)
		d.exec("DELETE FROM {s}.src WHERE month IN ('2026-05', '2026-07')")
		d.want(d.run(), 2)
		d.holds(holdsMonth, "2026-05=1 2026-06=1 2026-07=1 2026-08=1")
		d.pipeline("measures", measures+"  vanished: remove\n")
		d.want(d.run(), 2)
		d.say("July is gone. May is before the window: nothing was read of it, so nothing is known.")
		d.holds(holdsMonth, "2026-05=1 2026-06=1 2026-08=1")
	})
	t.Run("05-finer-grouping", func(t *testing.T) {
		d := newDemo(t, "Grouped finer than the period: a corrected region counts twice")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, region varchar(10) NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES ('2026-07', 'North', 10), ('2026-08', 'Nroth', 20), ('2026-08', 'South', 5)")
		finer := strings.Replace(measures, "group_by: [month]", "group_by: [month, region]", 1)
		d.pipeline("measures", finer)
		d.want(d.run(), 3)
		d.say("The mistyped region is corrected at the source. August is still 25 there.")
		d.exec("UPDATE {s}.src SET region = 'North' WHERE region = 'Nroth'")
		d.want(d.run(), 3)
		shown := "month + ' ' + region + '=' + CAST(amount AS varchar(10))"
		d.holds(shown, "2026-07 North=10 2026-08 North=20 2026-08 Nroth=20 2026-08 South=5")
		d.say("August is 45 in the target. With `vanished: remove`:")
		d.pipeline("measures", finer+"  vanished: remove\n")
		d.want(d.run(), 3)
		d.holds(shown, "2026-07 North=10 2026-08 North=20 2026-08 South=5")
	})
	t.Run("06-grouping-without-the-period", func(t *testing.T) {
		d := newDemo(t, "Grouped by something that is not the period: refused, and what would happen if it were not")
		d.exec("CREATE TABLE {s}.src (month nchar(7) NOT NULL, region nvarchar(10) NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES ('2026-01', 'North', 1), ('2026-07', 'North', 7), ('2026-08', 'North', 8)")
		d.pipeline("measures", strings.Replace(measures, "group_by: [month]", "group_by: [region]", 1))
		d.validate()
		d.say("What it would do, made with a filter written by hand under plain group replace:")
		d.pipeline("measures", "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [region]\n")
		d.want(d.run(), 3)
		d.pipeline("measures", "source: src\nquery: SELECT * FROM {s}.src WHERE month >= '2026-06'\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [region]\n")
		d.want(d.run(), 2)
		d.say("January is lost, and the run succeeded.")
		d.holds("month + ' ' + region", "2026-07 North 2026-08 North")
	})
	t.Run("07-one-far-future-period", func(t *testing.T) {
		d := newDemo(t, "One mistyped month, 2062-08")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-06", "2026-07", "2026-08", "2062-08"))
		d.pipeline("measures", measures)
		d.want(d.run(), 4)
		d.say("The month still to begin is loaded and is not recorded as the newest. The window goes on working.")
		d.exec("UPDATE {s}.src SET amount = 2 WHERE month = '2026-08'")
		d.want(d.run(), 4)
		d.say("Corrected at the source, it stays in the target unless vanished groups are removed.")
		d.exec("DELETE FROM {s}.src WHERE month = '2062-08'")
		d.want(d.run(), 3)
		d.holds(holdsMonth, "2026-06=1 2026-07=1 2026-08=2 2062-08=1")
	})
	t.Run("08-forecasts", func(t *testing.T) {
		d := newDemo(t, "Forecast months to the end of next year, beside the actuals")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "2026-08", "2026-09", "2026-10", "2026-11", "2027-06", "2027-12"))
		d.pipeline("measures", measures)
		d.want(d.run(), 6)
		d.exec("UPDATE {s}.src SET amount = 2 WHERE month IN ('2026-10', '2027-06')")
		d.plan()
		d.want(d.run(), 5)
		d.say("Counted from 2027-12 the window would hold forecasts alone, and October's restatement would be missed.")
		d.holds(holdsMonth, "2026-08=1 2026-09=1 2026-10=2 2026-11=1 2027-06=2 2027-12=1")
	})
	t.Run("09-loss-far-future-number", func(t *testing.T) {
		d := newDemo(t, "LOSS: period: number, and a placeholder of 9999")
		d.exec("CREATE TABLE {s}.src (period_id int NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (310, 1), (311, 1), (312, 1), (9999, 0)")
		d.pipeline("measures", "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [period_id]\nwindow:\n  column: period_id\n  period: number\n  length: 3\n")
		d.want(d.run(), 4)
		d.exec("INSERT INTO {s}.src VALUES (313, 1)")
		d.want(d.run(), 1)
		d.say("A plain number has no calendar to say it is still to come. Period 313 is never loaded, and every run succeeds.")
		d.holds("period_id", "310 311 312 9999")
	})
	t.Run("10-loss-fiscal-year-end", func(t *testing.T) {
		d := newDemo(t, "LOSS: fiscal periods with a thirteenth month")
		d.exec("CREATE TABLE {s}.src (period int NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES (202511, 1), (202512, 1), (202513, 1), (202601, 1)")
		fiscal := "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [period]\nwindow:\n  column: period\n  period: month\n  length: 3\n"
		d.pipeline("measures", fiscal)
		d.fails(d.run(), engine.FailCheckFailed)
		d.say("The way round that suggests itself is period: number.")
		d.pipeline("measures", strings.Replace(fiscal, "period: month", "period: number", 1))
		d.want(d.run(), 4)
		d.exec("UPDATE {s}.src SET amount = 2 WHERE period = 202513")
		d.plan()
		d.want(d.run(), 1)
		d.say("202601 less 2 is 202599: the window of 3 holds one period, and the restated 202513 is missed.")
		d.holds("CAST(period AS varchar(6)) + '=' + CAST(amount AS varchar(5))", "202511=1 202512=1 202513=1 202601=1")
	})
	t.Run("11-no-usable-record", func(t *testing.T) {
		d := newDemo(t, "A window added to a pipeline, moved to another column, and dropped")
		d.exec("CREATE TABLE {s}.src (month char(7) NOT NULL, closed char(7) NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES ('2026-05', '2026-06', 1), ('2026-06', '2026-07', 1), ('2026-07', '2026-08', 1), ('2026-08', '2026-09', 1)")
		grouped := "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [month, closed]\n"
		d.pipeline("measures", grouped)
		d.want(d.run(), 4)
		d.say("Added. Nothing is recorded, so this run reads everything, as every run so far did. It needs no full refresh.")
		window := grouped + "window:\n  column: month\n  period: month\n  length: 2\n"
		d.pipeline("measures", window)
		d.plan()
		d.want(d.run(), 4)
		d.want(d.run(), 2)
		d.say("Moved to another column: read whole once more, then a window again.")
		d.pipeline("measures", strings.Replace(window, "column: month", "column: closed", 1))
		d.want(d.run(), 4)
		d.want(d.run(), 2)
		d.say("Dropped: every run reads everything, and the record goes.")
		d.pipeline("measures", grouped)
		d.want(d.run(), 4)
		d.holds("month", "2026-05 2026-06 2026-07 2026-08")
	})
	t.Run("12-changed-query", func(t *testing.T) {
		d := newDemo(t, "The query is widened: a warning, and older periods stay as they were")
		d.exec("CREATE TABLE {s}.src (month nchar(7) NOT NULL, region nvarchar(10) NOT NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES ('2026-05', 'North', 1), ('2026-05', 'South', 1), ('2026-07', 'North', 1), ('2026-08', 'North', 1), ('2026-08', 'South', 1)")
		query := func(q string) string { return strings.Replace(measures, "table: {s}.src", "query: "+q, 1) }
		d.pipeline("measures", query("SELECT * FROM {s}.src WHERE region = 'North'"))
		d.want(d.run(), 3)
		d.pipeline("measures", query("SELECT * FROM {s}.src"))
		d.plan()
		d.want(d.run(), 3)
		d.say("May has no South, and only a full refresh or a longer window brings it.")
		d.holds("month + ' ' + region", "2026-05 North 2026-07 North 2026-08 North 2026-08 South")
	})
	t.Run("13-writing-changes", func(t *testing.T) {
		d := newDemo(t, "The source starts to write 2026-08 where it wrote 202608")
		d.exec("CREATE TABLE {s}.src (month varchar(7) NOT NULL, amount int NOT NULL)")
		d.exec(months(1, "202606", "202607", "202608"))
		d.pipeline("measures", measures)
		d.want(d.run(), 3)
		d.exec("UPDATE {s}.src SET month = STUFF(month, 5, 0, '-')")
		d.exec(months(1, "2026-09"))
		d.say("'2026-09' sorts before '202606', so the filter finds nothing. Only the warning tells.")
		d.want(d.run(), 0)
		d.holds(holdsMonth, "202606=1 202607=1 202608=1")
		d.pipeline("measures", measures+"  vanished: remove\n")
		d.fails(d.run(), engine.FailEmptyExtract)
	})
	t.Run("14-nulls-and-strays", func(t *testing.T) {
		d := newDemo(t, "Rows with no period, and values that are not one")
		d.exec("CREATE TABLE {s}.src (month varchar(7) NULL, amount int NOT NULL)")
		d.exec("INSERT INTO {s}.src VALUES ('2026-05', 1), ('2026-07', 1), ('2026-08', 1), (NULL, 1)")
		d.pipeline("measures", measures)
		d.want(d.run(), 4)
		d.say("Rows with no period are read on every run, so their group stays whole.")
		d.exec("INSERT INTO {s}.src VALUES (NULL, 2)")
		d.want(d.run(), 4)
		d.holds("ISNULL(month, 'none') + '=' + CAST(amount AS varchar(5))", "2026-05=1 2026-07=1 2026-08=1 none=1 none=2")
		d.exec("INSERT INTO {s}.src VALUES ('Total', 3)")
		d.fails(d.run(), engine.FailCheckFailed)
	})
	t.Run("15-chunks", func(t *testing.T) {
		d := newDemo(t, "A chunked extract: the window picks the chunks (fake SSAS server)")
		srv := d.cubeOf()
		fields := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:string"}, {Name: "[Amount]", Type: "xsd:decimal"}}
		value := func(list ...string) {
			var rows [][]string
			for _, m := range list {
				rows = append(rows, []string{m})
			}
			srv.Reply("EVALUATE VALUES(Sales[Month])", cubeRowset(fields[:1], rows...))
		}
		month := func(m, amount string) {
			srv.Reply(`EVALUATE FILTER(Sales, Sales[Month] = "`+m+`")`, cubeRowset(fields, []string{m, amount}))
		}
		value("2026-05", "2026-06", "2026-07", "2026-08")
		for _, m := range []string{"2026-05", "2026-06", "2026-07", "2026-08", "2026-09"} {
			month(m, "1")
		}
		chunked := "source: cube\nlanguage: dax\nquery: EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)\nchunks:\n  query: EVALUATE VALUES(Sales[Month])\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [Month]\nwindow:\n  column: Month\n  period: month\n  length: 2\n"
		d.pipeline("measures", chunked)
		d.want(d.run(), 4)
		value("2026-05", "2026-06", "2026-07", "2026-08", "2026-09")
		month("2026-07", "2")
		d.say("July is restated and September arrives. The values statement returns five months.")
		before := srv.Stats().Statements
		d.plan()
		d.want(d.run(), 3)
		d.say("Statements sent by that plan and that run together: %d (the values statement twice, one chunk for plan, three for run).", srv.Stats().Statements-before)
		d.holds("Month + '=' + CAST(CAST(Amount AS int) AS varchar(5))", "2026-05=1 2026-06=1 2026-07=2 2026-08=1 2026-09=1")
		d.say("August is withdrawn: the values statement no longer returns it, so nothing is asked and nothing is said, whatever `vanished` is.")
		value("2026-05", "2026-06", "2026-07", "2026-09")
		d.pipeline("measures", chunked+"  vanished: remove\n")
		d.want(d.run(), 1)
		d.holds("Month", "2026-05 2026-06 2026-07 2026-08 2026-09")
	})
	t.Run("16-chunks-first-chunk-moves", func(t *testing.T) {
		d := newDemo(t, "STRAIN: the first chunk of the window is blank in a measure (fake SSAS server)")
		srv := d.cubeOf()
		full := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:string"}, {Name: "[Amount]", Type: "xsd:decimal"}}
		blank := []xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:string"}, {Name: "[Amount]", Type: "xsd:long"}}
		for _, m := range []string{"2026-05", "2026-06", "2026-08"} {
			srv.Reply(`EVALUATE FILTER(Sales, Sales[Month] = "`+m+`")`, cubeRowset(full, []string{m, "1"}))
		}
		srv.Reply(`EVALUATE FILTER(Sales, Sales[Month] = "2026-07")`, cubeRowset(blank, []string{"2026-07", ""}))
		d.pipeline("measures", "source: cube\nlanguage: dax\nquery: EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)\nchunks:\n  type: text\n  values: [\"2026-05\", \"2026-06\", \"2026-07\", \"2026-08\"]\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [Month]\nwindow:\n  column: Month\n  period: month\n  length: 2\n")
		d.want(d.run(), 4)
		d.say("The window begins at July, which holds no amount. SSAS types an all-blank column xsd:long, and the first chunk fixes the columns.")
		d.fails(d.run(), engine.BlockDefinitionChangeNeedsFullRefresh)
	})
	t.Run("17-chunks-that-are-not-periods", func(t *testing.T) {
		d := newDemo(t, "Chunks by region, and SSAS with no chunks: both refused (fake SSAS server)")
		srv := d.cubeOf()
		srv.Reply(`EVALUATE FILTER(Sales, Sales[Region] = "North")`, cubeRowset([]xmlatest.Field{{Name: "Sales[Month]", Type: "xsd:string"}}, []string{"2026-05"}))
		tail := "target: {s}.dst\nstrategy: group_replace\ngroup_by: [Month]\nwindow:\n  column: Month\n  period: month\n  length: 2\n"
		d.pipeline("measures", "source: cube\nlanguage: dax\nquery: EVALUATE FILTER(Sales, Sales[Region] = <<chunk>>)\nchunks:\n  type: text\n  values: [North, South]\n"+tail)
		d.fails(d.run(), engine.BlockInvalidChunkValues)
		d.pipeline("measures", "source: cube\nlanguage: dax\nquery: EVALUATE Sales\n"+tail)
		d.validate()
	})

	// Every way of writing a period: a first run of four, then a restated
	// one inside a window of two and one outside it.
	for _, c := range []struct{ name, typ, period, a, b, c, d string }{
		{"int-yyyymm", "int", "month", "202511", "202512", "202601", "202602"},
		{"int-yyyymmdd", "int", "day", "20260226", "20260227", "20260228", "20260301"},
		{"int-year", "smallint", "year", "2023", "2024", "2025", "2026"},
		{"text-yyyymm", "nvarchar(6)", "month", "N'202511'", "N'202512'", "N'202601'", "N'202602'"},
		{"date-by-month", "date", "month", "'2025-11-30'", "'2025-12-31'", "'2026-01-01'", "'2026-02-28'"},
		{"datetime-by-day", "datetime", "day", "'20260226 23:59:59.997'", "'20260227 23:59:59.997'", "'20260228 00:00'", "'20260301 12:00'"},
		{"datetime2-by-day", "datetime2(7)", "day", "'2026-02-26'", "'2026-02-27 23:59:59.9999999'", "'2026-02-28'", "'2026-03-01 12:00'"},
	} {
		t.Run("20-sql-server-"+c.name, func(t *testing.T) {
			d := newDemo(t, "SQL Server "+c.typ+", counted by "+c.period)
			d.exec("CREATE TABLE {s}.src (id int NOT NULL, p " + c.typ + " NOT NULL, amount int NOT NULL)")
			d.exec(fmt.Sprintf("INSERT INTO {s}.src VALUES (1, %s, 1), (2, %s, 1), (3, %s, 1), (4, %s, 1)", c.a, c.b, c.c, c.d))
			d.pipeline("measures", "source: src\ntable: {s}.src\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [p]\nwindow: {column: p, period: "+c.period+", length: 2}\n")
			d.want(d.run(), 4)
			d.exec("UPDATE {s}.src SET amount = 2")
			d.want(d.run(), 2)
			d.holds("CAST(id AS varchar(2)) + '=' + CAST(amount AS varchar(2))", "1=1 2=1 3=2 4=2")
		})
	}
	for _, c := range []struct{ name, typ, period, a, b, c, d string }{
		{"number-yyyymm", "NUMBER(6)", "month", "202511", "202512", "202601", "202602"},
		{"varchar2-dashed", "VARCHAR2(7)", "month", "'2025-11'", "'2025-12'", "'2026-01'", "'2026-02'"},
		{"date-by-month", "DATE", "month", "DATE '2025-11-30'", "TO_DATE('2025-12-31 23:59:59','YYYY-MM-DD HH24:MI:SS')", "DATE '2026-01-01'", "DATE '2026-02-28'"},
		{"timestamp-9-by-day", "TIMESTAMP(9)", "day", "TIMESTAMP '2026-02-26 00:00:00'", "TIMESTAMP '2026-02-27 23:59:59.123456789'", "TIMESTAMP '2026-02-28 00:00:00'", "TIMESTAMP '2026-03-01 12:00:00'"},
	} {
		for _, query := range []bool{false, true} {
			name := "21-oracle-" + c.name
			if query {
				name += "-query"
			}
			t.Run(name, func(t *testing.T) {
				d := newDemo(t, "Oracle "+c.typ+", counted by "+c.period)
				d.o = testdb.NewOracle(t)
				d.files["sources/ora.yaml"] = d.o.SourceFile()
				table := d.o.CreateTable("SRC", "ID NUMBER(5) NOT NULL, P "+c.typ+" NOT NULL, AMOUNT NUMBER(5) NOT NULL")
				for i, v := range []string{c.a, c.b, c.c, c.d} {
					d.o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, %s, 1)", table, i+1, v))
				}
				read := "table: " + table
				if query {
					read = "query: SELECT * FROM " + table + " ORDER BY ID"
				}
				d.pipeline("measures", "source: ora\n"+read+"\ntarget: {s}.dst\nstrategy: group_replace\ngroup_by: [P]\nwindow: {column: P, period: "+c.period+", length: 2}\n")
				d.want(d.run(), 4)
				d.o.Exec("UPDATE " + table + " SET AMOUNT = 2")
				d.want(d.run(), 2)
				d.holds("CAST(CAST(ID AS int) AS varchar(2)) + '=' + CAST(CAST(AMOUNT AS int) AS varchar(2))", "1=1 2=1 3=2 4=2")
			})
		}
	}
}
