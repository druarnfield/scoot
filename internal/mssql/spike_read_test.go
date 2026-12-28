package mssql_test

// SPIKE (#433): the hand-off's share of a SQL Server read. SQL Server has no
// read floor, so the tables are made here: one of 10 columns and one of 30.

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/testdb"
)

// spikeColumn is a column of a spike table: its type and the expression that
// makes its value in row $n.
type spikeColumn struct{ typ, value string }

// The ten columns of the narrow table; the wide one has them three times.
var spikeColumns = []spikeColumn{
	{"bigint NOT NULL", "$n"},
	{"int NOT NULL", "CAST($n % 50000 AS int)"},
	{"int NULL", "CASE WHEN $n % 20 = 0 THEN NULL ELSE CAST($n % 2000 AS int) END"},
	{"decimal(18,2) NOT NULL", "CAST($n % 4990000 AS decimal(18,2)) / 100"},
	{"decimal(28,6) NULL", "CAST($n AS decimal(28,6)) * 1000003.000001"},
	{"float NOT NULL", "CAST($n AS float) / 7"},
	{"bit NOT NULL", "CAST($n % 2 AS bit)"},
	{"datetime2(6) NOT NULL", "DATEADD(second, CAST($n % 90000000 AS int), CAST('2023-01-01' AS datetime2(6)))"},
	{"date NULL", "DATEADD(day, CAST($n % 1096 AS int), CAST('2023-01-01' AS date))"},
	{"nvarchar(40) NOT NULL", "CONCAT(N'order ', $n, N' of store ', $n % 200)"},
}

func TestSQLServerReadShare(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_HANDOFF_MSSQL_ROWS"))
	if rows <= 0 {
		t.Skip("a measurement: set SCOOT_HANDOFF_MSSQL_ROWS to the narrow table's rows, 5000000 for the spike's size")
	}
	const rounds = 5
	ctx := context.Background()
	f := testdb.New(t)
	s, db := session(t)

	report := fmt.Sprintf("## The bulk write beside today's, on a SQL Server read\n\nEach table read %d times by each write, turn about. The waits and the write are summed over the rounds.\n\n| table | rows | columns | %s |\n|---|---|---|%s|\n", rounds, tablefunc.ComparedHead, tablefunc.ComparedRule)
	for _, table := range []struct {
		name          string
		repeats, per5 int
	}{{"narrow", 1, 5}, {"wide", 3, 2}} {
		n := max(rows/5*table.per5, 1)
		var ddl, values []string
		for r := range table.repeats {
			for i, c := range spikeColumns {
				ddl = append(ddl, fmt.Sprintf("c%d %s", r*len(spikeColumns)+i, c.typ))
				values = append(values, strings.ReplaceAll(c.value, "$n", fmt.Sprintf("(n + %d)", r)))
			}
		}
		name := f.Table("spike_" + table.name)
		f.Exec("CREATE TABLE " + name + " (" + strings.Join(ddl, ", ") + ")")
		f.Exec(fmt.Sprintf(`WITH d AS (SELECT v FROM (VALUES (0),(1),(2),(3),(4),(5),(6),(7),(8),(9)) AS t(v)),
numbers AS (SELECT CAST(a.v + 10*b.v + 100*c.v + 1000*d4.v + 10000*e.v + 100000*f.v + 1000000*g.v AS bigint) AS n FROM d a, d b, d c, d d4, d e, d f, d g)
INSERT INTO %s WITH (TABLOCK) SELECT %s FROM numbers WHERE n < %d`, name, strings.Join(values, ", "), n))

		var today, bulk []time.Duration
		var todayTimes, bulkTimes tablefunc.Times
		for round := range rounds {
			for _, write := range []string{"", "bulk"} {
				was := tablefunc.SetWrite(write)
				taken, started := tablefunc.Took(), time.Now()
				staged, err := s.Stage(ctx, "read"+write, "SELECT * FROM "+name, nil)
				took, times := time.Since(started), tablefunc.Took().Since(taken)
				tablefunc.SetWrite(was)
				if err != nil || staged != int64(n) {
					t.Fatalf("%s, round %d, write %q: staged %d rows, want %d: %v", table.name, round+1, write, staged, n, err)
				}
				if write == "" {
					today, todayTimes = append(today, took), todayTimes.Plus(times)
				} else {
					bulk, bulkTimes = append(bulk, took), bulkTimes.Plus(times)
				}
			}
			var differ int64
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM ((SELECT * FROM read EXCEPT ALL SELECT * FROM readbulk) UNION ALL (SELECT * FROM readbulk EXCEPT ALL SELECT * FROM read))").Scan(&differ); err != nil || differ != 0 {
				t.Fatalf("%s, round %d: %d rows differ between the two writes: %v", table.name, round+1, differ, err)
			}
			if _, err := db.ExecContext(ctx, "DROP TABLE read; DROP TABLE readbulk"); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("%s: today %v, bulk %v", table.name, today, bulk)
		report += fmt.Sprintf("| %s | %d | %d | %s |\n", table.name, n, len(ddl), tablefunc.Compared(today, bulk, todayTimes, bulkTimes))
	}
	t.Log("\n" + report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
}
