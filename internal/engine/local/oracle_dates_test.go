package local_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Oracle dates keep their printed date (ADR 0003, the step 1 spec's section
// 7). The cases are the probes of the spike oracle-early-dates: each is
// written here as Oracle prints it, and that text is what the target must
// show.

// earlyDates are the spike's probes that have a date in the calendar SQL
// Server uses, as SYYYY-MM-DD HH24:MI:SS.
var earlyDates = []string{
	"0001-01-01 00:00:00", // the commonest placeholder: arrives in 1 BC
	"0001-01-02 00:00:00",
	"0001-01-03 00:00:00",
	"0001-01-01 13:14:15",
	"0001-12-31 00:00:00",
	"0100-02-28 00:00:00",
	"0100-03-01 00:00:00", // the day after a Julian-only leap day
	"0200-03-01 00:00:00",
	"0300-03-01 00:00:00",
	"0400-02-29 00:00:00", // a leap day both calendars have
	"1000-01-01 00:00:00",
	"1500-03-01 00:00:00",
	"1582-10-04 23:59:59", // the last Julian day
	"1582-10-15 00:00:00", // the first Gregorian day
	"1582-10-16 00:00:00",
	"1600-02-29 00:00:00",
	"1752-12-31 00:00:00",
	"1753-01-01 00:00:00",
	"1900-03-01 00:00:00",
	"2026-12-17 13:14:15",
	"9999-12-31 23:59:59",
}

// julianOnlyLeapDays are the twelve Oracle dates with no Gregorian label.
var julianOnlyLeapDays = []string{
	"0100-02-29", "0200-02-29", "0300-02-29", "0500-02-29", "0600-02-29", "0700-02-29",
	"0900-02-29", "1000-02-29", "1100-02-29", "1300-02-29", "1400-02-29", "1500-02-29",
}

const (
	oracleSeconds = "'SYYYY-MM-DD HH24:MI:SS'"
	// How SQL Server prints each kind of target column to the second, the
	// offset one at +00:00.
	msSeconds       = "CONVERT(varchar(19), %s, 120)"
	msOffsetSeconds = "CONVERT(varchar(19), CAST(SWITCHOFFSET(%s, '+00:00') AS datetime2(0)), 120)"
)

// datesTable is an Oracle table holding each given date in a DATE, a
// TIMESTAMP(6) and a TIMESTAMP(6) WITH LOCAL TIME ZONE column, the last at
// +00:00, one row a date, the ID counting from 1.
func datesTable(t *testing.T, o *testdb.OracleFixture, name string, dates []string) string {
	t.Helper()
	table := o.CreateTable(name, "ID NUMBER(4) NOT NULL, D DATE, TS TIMESTAMP(6), TL TIMESTAMP(6) WITH LOCAL TIME ZONE")
	for i, d := range dates {
		if len(d) == len("0001-01-01") || len(d) == len("-0001-01-01") {
			d += " 00:00:00"
		}
		ts := fmt.Sprintf("TO_TIMESTAMP('%s', %s)", d, oracleSeconds)
		o.Exec(fmt.Sprintf("INSERT INTO %s VALUES (%d, TO_DATE('%s', %s), %s, FROM_TZ(%s, '+00:00'))", table, i+1, d, oracleSeconds, ts, ts))
	}
	return table
}

// shown is what a target shows of each date column, by ID.
func landedAs(f *testdb.Fixture, target string, columns map[string]string) map[string][]string {
	out := map[string][]string{}
	for column, form := range columns {
		for _, row := range f.Query(fmt.Sprintf("SELECT "+form+" FROM %s ORDER BY ID", "["+column+"]", f.Table(target))) {
			out[column] = append(out[column], mssql.String(row[0]))
		}
	}
	return out
}

func TestAnOracleDateLandsAsTheDateOraclePrintsUnderTableQueryAndQueryFile(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := datesTable(t, o, "EARLY", earlyDates)

	// The fixture is what it says: Oracle prints each date as written.
	for i, row := range o.Query(fmt.Sprintf("SELECT TO_CHAR(D, %[1]s), TO_CHAR(TS, %[1]s), TO_CHAR(SYS_EXTRACT_UTC(TL), %[1]s) FROM %[2]s ORDER BY ID", oracleSeconds, table)) {
		for _, v := range row {
			if got := strings.TrimSpace(fmt.Sprint(v)); got != earlyDates[i] {
				t.Fatalf("Oracle prints row %d as %s, and the fixture wrote %s", i+1, got, earlyDates[i])
			}
		}
	}

	query := "SELECT ID, D, TS, TL FROM " + table
	dir, vars := oracleProject(t, f, o, map[string]string{
		"from_table": oraclePipeline(f, table, "from_table"),
		"from_query": oracleQueryPipeline(f, query, "from_query", ""),
		"from_file":  fmt.Sprintf("source: ora\nquery_file: early.sql\ntarget: %s\nstrategy: full\n", f.Table("from_file")),
		// The relabel comes before the conversion to a declared type.
		"declared": oraclePipeline(f, table, "declared") + "columns:\n  d: {type: date}\n  ts: {type: datetime2(3)}\n",
	})
	if err := os.MkdirAll(filepath.Join(dir, "queries"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "queries", "early.sql"), []byte(query+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	for _, target := range []string{"from_table", "from_query", "from_file", "declared"} {
		got := landedAs(f, target, map[string]string{"D": msSeconds, "TS": msSeconds, "TL": msOffsetSeconds})
		for column, values := range got {
			if len(values) != len(earlyDates) {
				t.Errorf("%s.%s holds %d rows, want %d", target, column, len(values), len(earlyDates))
				continue
			}
			for i, want := range earlyDates {
				if target == "declared" && column == "D" {
					want = want[:10]
				}
				if values[i] != want {
					t.Errorf("%s.%s: Oracle prints %s, and the target shows %s", target, column, want, values[i])
				}
			}
		}
	}
	// No date column became anything else on the way.
	if got, want := targetColumns(t, f, "from_table"), []string{"ID bigint NULL", "D datetime2(0) NULL", "TS datetime2(6) NULL", "TL datetimeoffset(6) NULL"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("from_table columns: %q, want %q", got, want)
	}
	if got, want := targetColumns(t, f, "declared"), []string{"ID bigint NULL", "D date NULL", "TS datetime2(3) NULL", "TL datetimeoffset(6) NULL"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("declared columns: %q, want %q", got, want)
	}
}

// The spike's sweep, thinned: every thirteenth day from Oracle's 0001-01-01
// to 1600, each beside the date Oracle prints for it, through a query.
// Generated rows, as a sweep must be; the 29 Februaries are left out,
// since twelve of them cannot load.
func TestASweepOfOracleDaysBefore1600EachLandAsTheDateOraclePrints(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	query := `SELECT N, D, PRINTED FROM (
  SELECT CAST(LEVEL AS NUMBER(7)) AS N, DATE '0001-01-01' + (LEVEL - 1) * 13 AS D,
         TO_CHAR(DATE '0001-01-01' + (LEVEL - 1) * 13, 'YYYY-MM-DD') AS PRINTED
  FROM dual CONNECT BY DATE '0001-01-01' + (LEVEL - 1) * 13 <= DATE '1600-01-01'
) WHERE PRINTED NOT LIKE '%-02-29'`
	dir, vars := oracleProject(t, f, o, map[string]string{"sweep": oracleQueryPipeline(f, query, "sweep", "")})

	result, err := oracleRun(t, vars, dir)
	everySucceeded(t, result, err)

	row := f.Query("SELECT COUNT(*), SUM(CASE WHEN CONVERT(varchar(10), D, 23) = PRINTED THEN 0 ELSE 1 END), MIN(PRINTED), MAX(PRINTED) FROM " + f.Table("sweep"))[0]
	rows, wrong := mssql.Int(row[0]), mssql.Int(row[1])
	if rows < 44000 || wrong != 0 || mssql.String(row[2]) != "0001-01-01" || !strings.HasPrefix(mssql.String(row[3]), "1599-") {
		t.Errorf("%d days from %s to %s, %d not the date Oracle prints", rows, mssql.String(row[2]), mssql.String(row[3]), wrong)
		for _, bad := range f.Query("SELECT TOP 10 PRINTED, CONVERT(varchar(10), D, 23) FROM " + f.Table("sweep") + " WHERE CONVERT(varchar(10), D, 23) <> PRINTED ORDER BY N") {
			t.Errorf("Oracle prints %s, and the target shows %s", mssql.String(bad[0]), mssql.String(bad[1]))
		}
	}
}

// A date before year 1 and the twelve 29 Februaries only the Julian
// calendar has fail the check before writing, under a table and a query
// alike, each shown as Oracle prints it; nothing is written. The table also
// holds a date that loads, which is not counted.
func TestAnOracleDateWithNoGregorianLabelFailsTheCheck(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := datesTable(t, o, "UNLOADABLE", append([]string{"2020-02-29 12:00:00", "-0044-03-15 12:34:56", "-0001-12-31"}, julianOnlyLeapDays...))
	dir, vars := oracleProject(t, f, o, map[string]string{
		"from_table": oraclePipeline(f, table, "from_table"),
		"from_query": oracleQueryPipeline(f, "SELECT ID, D, TS, TL FROM "+table, "from_query", ""),
	})

	result, err := oracleRun(t, vars, dir)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string][]string{
		"from_table": {"datetime2(0)", "datetime2(6)", "datetimeoffset(6)"},
		"from_query": {"datetime2(6)", "datetime2(6)", "datetimeoffset(6)"},
	}
	if len(result.Pipelines) != 2 {
		t.Fatalf("%d pipelines ran, want 2", len(result.Pipelines))
	}
	for _, p := range result.Pipelines {
		if p.Error == nil || p.Error.Code != engine.FailCheckFailed {
			t.Errorf("%s: error %+v, want check_failed", p.Pipeline, p.Error)
			continue
		}
		const what = ", and 14 rows hold an Oracle date the calendar SQL Server uses does not have (a year before 1, or a 29 February of the Julian calendar alone): "
		const five = "-0001-12-31 00:00:00%[1]s, -0044-03-15 12:34:56%[1]s, 0100-02-29 00:00:00%[1]s, 0200-02-29 00:00:00%[1]s, 0300-02-29 00:00:00%[1]s, …"
		// The one loss, which the spec accepts: a TIMESTAMP WITH LOCAL TIME
		// ZONE a query selects as it is arrives from the extension with
		// each of the twelve leap days already on the day after it, the
		// same instant as 1 March, so only the years before 1 are found.
		// SYS_EXTRACT_UTC in the query, as the generated SELECT has it,
		// keeps them apart.
		local := "column TL is " + types[p.Pipeline][2] + what + fmt.Sprintf(five, " +00:00")
		if p.Pipeline == "from_query" {
			local = "column TL is datetimeoffset(6), and 2 rows hold an Oracle date the calendar SQL Server uses does not have " +
				"(a year before 1, or a 29 February of the Julian calendar alone): -0001-12-31 00:00:00 +00:00, -0044-03-15 12:34:56 +00:00;"
		}
		says(t, p.Error.Message,
			"column D is "+types[p.Pipeline][0]+what+fmt.Sprintf(five, ""),
			"column TS is "+types[p.Pipeline][1]+what+fmt.Sprintf(five, ""),
			local,
			"handle the values in the query")
		if exists(t, f, p.Pipeline) || exists(t, f, "scoot_load_"+p.Pipeline) {
			t.Errorf("%s: the target or its load table was created", p.Pipeline)
		}
	}
}

// The check tests the date Oracle prints, since the relabel comes first:
// Oracle's 1753-01-01 fits a datetime, and what does not fit is shown under
// Oracle's label.
func TestTheCheckTestsTheDateOraclePrints(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	o := testdb.NewOracle(t)
	table := datesTable(t, o, "RANGED", []string{"1753-01-01", "2020-01-01", "1500-03-01 13:14:15", "0001-01-01"})
	dir, vars := oracleProject(t, f, o, map[string]string{
		"ranged": oraclePipeline(f, table, "ranged") + "columns:\n  d: {type: datetime}\n",
	})

	result, err := oracleRun(t, vars, dir)
	p := failedPipeline(t, result, err, engine.FailCheckFailed)
	says(t, p.Error.Message,
		"column D is datetime, which holds 1753-01-01 to 9999-12-31, and 2 rows hold a value outside it: 0001-01-01 00:00:00, 1500-03-01 13:14:15;")
}
