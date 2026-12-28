package oracle_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/tablefunc"
	"github.com/druarnfield/scoot/internal/testdb"
)

// floorTable is one table of the Oracle read floor: its columns, the select
// list that makes row I of it, and its rows for each five of the fact
// table's.
type floorTable struct {
	name    string
	per5    int
	columns string
	row     string
}

// sparse is an expression that is NULL in about one row of twenty.
func sparse(seed int, expression string) string {
	return fmt.Sprintf("CASE WHEN ORA_HASH(I, 19, %d) = 0 THEN NULL ELSE %s END", 100+seed, expression)
}

// make makes the table with so many rows, and returns its name.
func (table floorTable) make(o *testdb.OracleFixture, rows int) string {
	name := o.CreateTable("FLOOR_"+table.name, table.columns)
	// A million rows a statement, each committed, so no statement needs more
	// undo or memory than XE has.
	const step = 1000
	for from := 0; from < rows; from += step * step {
		o.Exec(fmt.Sprintf(`INSERT /*+ APPEND */ INTO %s SELECT %s
			FROM (SELECT %d + (a.L - 1) * %d + b.L AS I FROM (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %d) a
				CROSS JOIN (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %d) b)
			WHERE I <= %d`, name, table.row, from, step, step, step, rows))
	}
	return name
}

// The three tables of the spec (#209, "The floors and how each is
// measured"), in the shapes the read rate was first measured on.
var floorTables = []floorTable{
	// A fact table: ten NOT NULL columns, nine NUMBERs with a precision and
	// one DATE. 5,000,000 rows.
	{name: "FACT", per5: 5,
		columns: `SALE_ID NUMBER(18) NOT NULL, DATE_KEY NUMBER(8) NOT NULL, CUSTOMER_KEY NUMBER(10) NOT NULL,
			PRODUCT_KEY NUMBER(10) NOT NULL, STORE_KEY NUMBER(10) NOT NULL, QUANTITY NUMBER(5) NOT NULL,
			UNIT_PRICE NUMBER(12,2) NOT NULL, DISCOUNT NUMBER(5,4) NOT NULL, NET_AMOUNT NUMBER(18,4) NOT NULL, SOLD_AT DATE NOT NULL`,
		row: `I, TO_NUMBER(TO_CHAR(DATE '2023-01-01' + ORA_HASH(I, 1095, 1), 'YYYYMMDD')),
			1 + ORA_HASH(I, 49999, 2), 1 + ORA_HASH(I, 1999, 3), 1 + ORA_HASH(I, 199, 4), 1 + ORA_HASH(I, 11, 5),
			1 + ORA_HASH(I, 49899, 6) / 100, ORA_HASH(I, 29, 7) / 100,
			ROUND((1 + ORA_HASH(I, 11, 5)) * (1 + ORA_HASH(I, 49899, 6) / 100) * (1 - ORA_HASH(I, 29, 7) / 100), 4),
			DATE '2023-01-01' + ORA_HASH(I, 1095, 1) + ORA_HASH(I, 86399, 8) / 86400`},
	// A wide table: thirty columns, about one NULL in twenty in each but the
	// first: strings, binary doubles, NUMBERs of several shapes, timestamps,
	// a date and a RAW. 2,000,000 rows.
	{name: "WIDE", per5: 2,
		columns: `ID NUMBER(18) NOT NULL,
			V0 VARCHAR2(100), V1 VARCHAR2(100), V2 VARCHAR2(100), V3 VARCHAR2(100), V4 VARCHAR2(100), V5 VARCHAR2(100), V6 VARCHAR2(100), V7 VARCHAR2(100),
			F0 BINARY_DOUBLE, F1 BINARY_DOUBLE, F2 BINARY_DOUBLE, F3 BINARY_DOUBLE, F4 BINARY_DOUBLE,
			I0 NUMBER(18), I1 NUMBER(18), I2 NUMBER(18), I3 NUMBER(18), N0 NUMBER(10), N1 NUMBER(10), S0 NUMBER(5),
			D0 NUMBER(18,4), D1 NUMBER(18,4), D2 NUMBER(38,10), H0 NUMBER(38),
			T0 TIMESTAMP(6), T1 TIMESTAMP(0), DT0 DATE, B0 NUMBER(1), BL0 RAW(50)`,
		row: strings.Join([]string{"I",
			sparse(1, "'pool_' || ORA_HASH(I, 49, 1)"), sparse(2, "'k' || ORA_HASH(I, 6, 2)"), sparse(3, "'category_' || ORA_HASH(I, 299, 3)"),
			sparse(4, "'AB' || ORA_HASH(I, 9, 4)"), sparse(5, "'customer number ' || MOD(I, 100000)"),
			sparse(6, "'unique-' || I || '-' || LOWER(RAWTOHEX(STANDARD_HASH(TO_CHAR(I), 'MD5')))"),
			sparse(7, "RPAD('x', 1 + ORA_HASH(I, 59, 7), 'x')"), sparse(8, "LOWER(RAWTOHEX(STANDARD_HASH(TO_CHAR(I * 7), 'MD5')))"),
			sparse(9, "ORA_HASH(I, 999999, 9) / 7"), sparse(10, "ORA_HASH(I, 999, 10)"), sparse(11, "I * 1.5"), sparse(12, "-ORA_HASH(I, 99998, 12) / 3"), sparse(13, "ORA_HASH(I, 999, 13) / 1000"),
			sparse(14, "ORA_HASH(I, 4294967295, 14) * 200"), sparse(15, "I * 3"), sparse(16, "ORA_HASH(I, 99, 16)"), sparse(17, "-I"),
			sparse(18, "ORA_HASH(I, 99999, 18)"), sparse(19, "MOD(I, 1000)"), sparse(20, "ORA_HASH(I, 29999, 20)"),
			sparse(21, "ORA_HASH(I, 99999999, 21) / 100"), sparse(22, "I / 4"), sparse(23, "ORA_HASH(I, 999999999, 23) / 3"), sparse(24, "I * 1000000007"),
			sparse(25, "TIMESTAMP '2020-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(I, 99999999, 25) + ORA_HASH(I, 999999, 26) / 1000000, 'SECOND')"),
			sparse(27, "TIMESTAMP '2024-06-01 12:00:00' + NUMTODSINTERVAL(I, 'SECOND')"),
			sparse(28, "DATE '2000-01-01' + ORA_HASH(I, 9999, 28)"), sparse(29, "ORA_HASH(I, 1, 29)"),
			sparse(30, "UTL_RAW.CAST_TO_RAW('blob' || MOD(I, 997))"),
		}, ",\n")},
	// A table of dates: eight date and timestamp columns beside the key, all
	// after 1582, one of them WITH LOCAL TIME ZONE. 2,000,000 rows.
	{name: "DATES", per5: 2,
		columns: `ID NUMBER(18) NOT NULL, D0 DATE, D1 DATE, D2 DATE, D3 DATE,
			T0 TIMESTAMP(6), T1 TIMESTAMP(6), T2 TIMESTAMP(3), L0 TIMESTAMP(6) WITH LOCAL TIME ZONE`,
		row: strings.Join([]string{"I",
			sparse(1, "DATE '1990-01-01' + ORA_HASH(I, 20000, 1)"),
			sparse(2, "DATE '1990-01-01' + ORA_HASH(I, 20000, 2) + ORA_HASH(I, 86399, 3) / 86400"),
			sparse(4, "DATE '2020-01-01' + MOD(I, 1500)"),
			sparse(5, "DATE '1900-01-01' + ORA_HASH(I, 60000, 5) + ORA_HASH(I, 86399, 6) / 86400"),
			sparse(7, "TIMESTAMP '2020-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(I, 99999999, 7) + ORA_HASH(I, 999999, 8) / 1000000, 'SECOND')"),
			sparse(9, "TIMESTAMP '2000-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(I, 599999999, 9) + ORA_HASH(I, 999999, 10) / 1000000, 'SECOND')"),
			sparse(11, "TIMESTAMP '2024-06-01 12:00:00' + NUMTODSINTERVAL(I + ORA_HASH(I, 999, 11) / 1000, 'SECOND')"),
			sparse(12, "TIMESTAMP '2010-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(I, 399999999, 12) + ORA_HASH(I, 999999, 13) / 1000000, 'SECOND')"),
		}, ",\n")},
}

// The Oracle read floor (Go drivers spec #209, "The floors and how each is
// measured"): three tables, each read into a DuckDB table on one stream by
// the oracle_scanner extension's oracle_query and by scoot's read of a
// table, turn about and repeated, with PREFETCH_ROWS at 25,000 as scoot
// always has it. Both sides send Oracle the same SELECT, the one scoot
// generates for the table. A table's figure is the middle one of its
// rounds' ratios, scoot's time over the extension's, and on every table it
// may be at most 1.25.
//
// It is a measurement, so it runs only when asked, with the fact table's
// rows in SCOOT_ORACLE_FLOOR_ROWS: 5,000,000 is the spec's size, and the
// other two tables have two rows for each five of it. `make
// test-oracle-floor` runs it, and the workflow "Oracle read floor" runs
// that on a GitHub runner, started by hand; it installs the extension from
// the community repository to do so. A development machine's figure is not
// the floor's.
func TestOracleReadFloor(t *testing.T) {
	factRows, _ := strconv.Atoi(os.Getenv("SCOOT_ORACLE_FLOOR_ROWS"))
	if factRows <= 0 {
		t.Skip("a measurement: set SCOOT_ORACLE_FLOOR_ROWS to the fact table's rows, 5000000 for the spec's sizes")
	}
	const rounds, floor = 5, 1.25
	ctx := context.Background()
	o := testdb.NewOracle(t)
	cfg, _ := testdb.Oracle()

	// The extension's side: its own DuckDB, with the setting scoot gave it.
	before, version := testdb.Yardstick(t, "oracle_scanner")
	t.Logf("measured beside oracle_scanner %s", version)
	for _, statement := range []string{
		"SET GLOBAL oracle_unconstrained_number = 'decimal(38,10)'",
		fmt.Sprintf("CREATE SECRET floor (TYPE oracle, HOST %s, PORT %d, SERVICE_NAME %s, USER %s, PASSWORD %s)",
			sqltext.String(cfg.Host), cfg.Port, sqltext.String(cfg.ServiceName), sqltext.String(cfg.User), sqltext.String(cfg.Password)),
	} {
		if _, err := before.ExecContext(ctx, statement); err != nil {
			t.Fatalf("set the extension up: %v", strings.ReplaceAll(err.Error(), cfg.Password, "…"))
		}
	}
	d := connected(t)

	report := fmt.Sprintf("## Oracle read floor\n\nEach table read %d times by each side, turn about. A table's figure is the middle one of its rounds' ratios, scoot's time over the extension's. The floor is %.2f on every table.\n\n"+
		"| table | rows | columns | oracle_query, middle | scoot, middle | ratio, middle (least to most) | within the floor |\n|---|---|---|---|---|---|---|\n", rounds, floor)
	// SPIKE (#433): the hand-off's share of scoot's reads, summed over a
	// table's rounds.
	handoff := "## The bulk write beside today's, on an Oracle read\n\nIn each round scoot reads the table a second time with the bulk write. The waits and the write are summed over the rounds.\n\n| table | " + tablefunc.ComparedHead + " |\n|---|" + tablefunc.ComparedRule + "|\n"
	var over []string
	for _, table := range floorTables {
		rows := factRows / 5 * table.per5
		if rows == 0 {
			rows = 1
		}
		name := table.make(o, rows)
		object, err := source.ParseOracleObject(name)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := d.TableColumns(ctx, object)
		if err != nil {
			t.Fatal(err)
		}
		statement := source.OracleSelect(object, columns, nil)

		var extension, scoot []time.Duration
		var times, bulkTimes tablefunc.Times
		var bulk []time.Duration
		var ratios []float64
		for round := range rounds {
			started := time.Now()
			if _, err := before.ExecContext(ctx, "CREATE OR REPLACE TABLE floor_read AS SELECT * FROM oracle_query('floor', ?)", statement); err != nil {
				t.Fatalf("%s: the extension's read: %v", table.name, err)
			}
			extension = append(extension, time.Since(started))

			taken := tablefunc.Took()
			started = time.Now()
			staged, err := d.Stage(ctx, fmt.Sprintf("floor_%s_%d", strings.ToLower(table.name), round), object, columns, nil)
			if err != nil {
				t.Fatalf("%s: scoot's read: %v", table.name, err)
			}
			scoot = append(scoot, time.Since(started))
			times = times.Plus(tablefunc.Took().Since(taken))
			ratios = append(ratios, float64(scoot[round])/float64(extension[round]))

			var landed int64
			if err := before.QueryRowContext(ctx, "SELECT count(*) FROM floor_read").Scan(&landed); err != nil {
				t.Fatal(err)
			}
			if staged != int64(rows) || landed != int64(rows) {
				t.Fatalf("%s, round %d: scoot staged %d rows and the extension %d, want %d of each", table.name, round+1, staged, landed, rows)
			}
			// SPIKE (#433): the same read by the bulk write.
			was := tablefunc.SetWrite("bulk")
			taken, started = tablefunc.Took(), time.Now()
			again, err := d.Stage(ctx, fmt.Sprintf("bulk_%s_%d", strings.ToLower(table.name), round), object, columns, nil)
			bulk = append(bulk, time.Since(started))
			bulkTimes = bulkTimes.Plus(tablefunc.Took().Since(taken))
			tablefunc.SetWrite(was)
			if err != nil || again != int64(rows) {
				t.Fatalf("%s, round %d: the bulk write staged %d rows: %v", table.name, round+1, again, err)
			}
			var differ int64
			if err := duckOf(d).QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM ((SELECT * FROM floor_%[1]s_%[2]d EXCEPT ALL SELECT * FROM bulk_%[1]s_%[2]d) UNION ALL (SELECT * FROM bulk_%[1]s_%[2]d EXCEPT ALL SELECT * FROM floor_%[1]s_%[2]d))",
				strings.ToLower(table.name), round)).Scan(&differ); err != nil || differ != 0 {
				t.Fatalf("%s, round %d: %d rows differ between the two writes: %v", table.name, round+1, differ, err)
			}
			if _, err := duckOf(d).ExecContext(ctx, fmt.Sprintf("DROP TABLE bulk_%s_%d", strings.ToLower(table.name), round)); err != nil {
				t.Fatal(err)
			}
			// The DuckDB scoot stages into keeps nothing between rounds.
			if _, err := duckOf(d).ExecContext(ctx, fmt.Sprintf("DROP TABLE floor_%s_%d", strings.ToLower(table.name), round)); err != nil {
				t.Fatal(err)
			}
		}

		middle := func(times []time.Duration) time.Duration {
			sorted := slices.Clone(times)
			slices.Sort(sorted)
			return sorted[len(sorted)/2]
		}
		sort.Float64s(ratios)
		ratio, within := ratios[len(ratios)/2], "yes"
		if ratio > floor {
			within = "**no**"
			over = append(over, fmt.Sprintf("%s %.2f", strings.ToLower(table.name), ratio))
		}
		report += fmt.Sprintf("| %s | %d | %d | %v | %v | %.2f (%.2f to %.2f) | %s |\n", strings.ToLower(table.name), rows, len(columns),
			middle(extension).Round(time.Millisecond), middle(scoot).Round(time.Millisecond), ratio, ratios[0], ratios[len(ratios)-1], within)
		t.Logf("%s: oracle_query %v, scoot %v", table.name, extension, scoot)
		handoff += fmt.Sprintf("| %s | %s |\n", strings.ToLower(table.name), tablefunc.Compared(scoot, bulk, times, bulkTimes))
	}
	report += "\n" + handoff
	t.Log("\n" + report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
	if len(over) > 0 {
		t.Errorf("scoot's read is over the floor of %.2f times the extension's time on: %s", floor, strings.Join(over, ", "))
	}
}
