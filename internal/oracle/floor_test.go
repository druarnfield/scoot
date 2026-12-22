package oracle_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// The extension the Oracle read was cut over from, as its last lock entry
// named it. Nothing but this measurement installs it.
var oracleScanner = engine.Extension{Name: "oracle_scanner", Version: "0.9.1", SHA256: "4ac112ed09942c48623325042f94abb86079c6bc1f1457ecd305353a009cf704"}

// The Oracle read floor (Go drivers spec #209): one table, read into a
// DuckDB table on one stream by the oracle_scanner extension's oracle_query
// and by scoot's read, turn about. Scoot's time may be at most 1.25 times
// the extension's.
//
// It is a measurement, so it runs only when asked, with the number of rows
// in SCOOT_ORACLE_FLOOR_ROWS: the workflow "Oracle read floor" runs it on a
// GitHub runner, started by hand, and installs the extension from the
// community repository to do so. A development machine's figure is not the
// floor's.
func TestOracleReadFloor(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("SCOOT_ORACLE_FLOOR_ROWS"))
	if rows <= 0 {
		t.Skip("a measurement: set SCOOT_ORACLE_FLOOR_ROWS to the number of rows to read")
	}
	const rounds, floor = 5, 1.25
	ctx := context.Background()
	o := testdb.NewOracle(t)
	cfg, _ := testdb.Oracle()

	// Five columns, as the table the extension's rate was first measured on.
	table := o.CreateTable("FLOOR", "ID NUMBER(10) NOT NULL, AMOUNT NUMBER(12,2), NAME VARCHAR2(40 CHAR), PLACED DATE, NOTE VARCHAR2(100 CHAR)")
	const step = 1000
	for from := 0; from < rows; from += step * step {
		o.Exec(fmt.Sprintf(`INSERT /*+ APPEND */ INTO %s
			SELECT N, MOD(N, 100000) + MOD(N, 100) / 100, 'name ' || N, DATE '2000-01-01' + MOD(N, 9000), RPAD('note ' || N, 60, '.')
			FROM (SELECT %d + (a.L - 1) * %d + b.L AS N FROM (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %d) a
				CROSS JOIN (SELECT LEVEL AS L FROM DUAL CONNECT BY LEVEL <= %d) b)
			WHERE N <= %d`, table, from, step, step, step, rows))
	}
	query := "SELECT ID, AMOUNT, NAME, PLACED, NOTE FROM " + table

	// The extension's side: its own DuckDB, with the setting scoot gave it.
	dir := t.TempDir()
	if err := duck.Install(ctx, dir, []engine.Extension{oracleScanner}); err != nil {
		t.Fatalf("install the extension to measure against: %v", err)
	}
	before, err := duck.Open(ctx, duck.Options{ExtensionDir: dir, Extensions: []engine.Extension{oracleScanner}})
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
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

	var extension, scoot []time.Duration
	for round := range rounds {
		started := time.Now()
		if _, err := before.ExecContext(ctx, fmt.Sprintf("CREATE OR REPLACE TABLE floor_%d AS SELECT * FROM oracle_query('floor', ?)", round), query); err != nil {
			t.Fatalf("the extension's read: %v", err)
		}
		extension = append(extension, time.Since(started))

		started = time.Now()
		columns, err := d.QueryColumns(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		staged, err := d.StageQuery(ctx, fmt.Sprintf("floor_%d", round), query, columns)
		if err != nil {
			t.Fatal(err)
		}
		scoot = append(scoot, time.Since(started))

		var landed int64
		if err := before.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM floor_%d", round)).Scan(&landed); err != nil {
			t.Fatal(err)
		}
		if staged != int64(rows) || landed != int64(rows) {
			t.Fatalf("round %d: scoot staged %d rows and the extension %d, want %d of each", round+1, staged, landed, rows)
		}
	}

	middle := func(times []time.Duration) time.Duration {
		sorted := slices.Clone(times)
		slices.Sort(sorted)
		return sorted[len(sorted)/2]
	}
	ratio := float64(middle(scoot)) / float64(middle(extension))
	report := fmt.Sprintf("Oracle read floor: %d rows, %d rounds, the middle time of each side\n\n"+
		"- oracle_query: %v (each round: %v)\n- scoot: %v (each round: %v)\n- scoot's time is %.2f times the extension's; the floor is %.2f\n",
		rows, rounds, middle(extension).Round(time.Millisecond), extension, middle(scoot).Round(time.Millisecond), scoot, ratio, floor)
	t.Log(report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
	if ratio > floor {
		t.Errorf("scoot's read took %.2f times the extension's, over the floor of %.2f", ratio, floor)
	}
}
