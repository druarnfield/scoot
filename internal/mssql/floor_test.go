package mssql_test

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

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// floorTable is one table of the SQL Server read floor: the DuckDB statement
// that makes its rows (one ? for how many), its columns on SQL Server, and
// its rows for each five of the fact table's.
type floorTable struct {
	name    string
	per5    int
	stage   string
	ddl     string
	columns []string
}

// The three tables of the spec (#209, "The floors and how each is
// measured"), in the shapes the read rate was first measured on (#161,
// #231): a fact table of ten NOT NULL columns, 5,000,000 rows; a wide table
// of thirty columns with about one NULL in twenty, 2,000,000 rows; and a
// text table of nine, 2,000,000 rows.
var floorTables = []floorTable{
	{
		name: "fact",
		per5: 5,
		stage: `CREATE TABLE floor_stage AS
WITH base AS (
  SELECT i AS sale_id, hash(i) AS h1, hash(i + 1000000007) AS h2, hash(i + 2000000011) AS h3
  FROM range(1, ? + 1) AS t(i)
),
shaped AS (
  SELECT
    CAST(sale_id AS BIGINT) AS sale_id,
    DATE '2023-01-01' + CAST(h1 % 1096 AS INTEGER)            AS d,
    CAST(1 + h2 % 50000 AS INTEGER)                           AS customer_key,
    CAST(1 + h3 % 2000 AS INTEGER)                            AS product_key,
    CAST(1 + (h1 >> 20) % 200 AS INTEGER)                     AS store_key,
    CAST(1 + (h2 >> 20) % 12 AS INTEGER)                      AS quantity,
    CAST(1 + ((h3 >> 20) % 49900) / 100.0 AS DECIMAL(12, 2))  AS unit_price,
    CAST(((h1 >> 40) % 30) / 100.0 AS DECIMAL(5, 4))          AS discount,
    CAST((h2 >> 30) % 86400 AS BIGINT)                        AS sec_of_day
  FROM base
)
SELECT
  sale_id,
  CAST(strftime(d, '%Y%m%d') AS INTEGER)                         AS date_key,
  customer_key, product_key, store_key, quantity, unit_price, discount,
  CAST(quantity * unit_price * (1 - discount) AS DECIMAL(18, 4)) AS net_amount,
  CAST(d AS TIMESTAMP) + to_seconds(sec_of_day)                  AS sold_at
FROM shaped`,
		ddl: `sale_id bigint NOT NULL, date_key int NOT NULL, customer_key int NOT NULL,
  product_key int NOT NULL, store_key int NOT NULL, quantity int NOT NULL,
  unit_price decimal(12,2) NOT NULL, discount decimal(5,4) NOT NULL,
  net_amount decimal(18,4) NOT NULL, sold_at datetime2(0) NOT NULL`,
		columns: []string{"sale_id", "date_key", "customer_key", "product_key", "store_key", "quantity", "unit_price", "discount", "net_amount", "sold_at"},
	},
	{
		name: "wide",
		per5: 2,
		stage: `CREATE TABLE floor_stage AS
SELECT
  i AS id,
  CASE WHEN hash(i,1) % 20 = 0 THEN NULL ELSE 'pool_' || (hash(i,2) % 50)::VARCHAR END AS v0,
  CASE WHEN hash(i,3) % 20 = 0 THEN NULL ELSE 'k' || (hash(i,4) % 7)::VARCHAR END AS v1,
  CASE WHEN hash(i,5) % 20 = 0 THEN NULL ELSE 'category_' || (hash(i,6) % 300)::VARCHAR END AS v2,
  CASE WHEN hash(i,7) % 20 = 0 THEN NULL ELSE 'AB' || (hash(i,8) % 10)::VARCHAR END AS v3,
  CASE WHEN hash(i,9) % 20 = 0 THEN NULL ELSE 'customer number ' || (i % 100000)::VARCHAR END AS v4,
  CASE WHEN hash(i,10) % 20 = 0 THEN NULL ELSE 'unique-' || i::VARCHAR || '-' || md5(i::VARCHAR) END AS v5,
  CASE WHEN hash(i,11) % 20 = 0 THEN NULL ELSE repeat('x', (hash(i,12) % 60)::INT) END AS v6,
  CASE WHEN hash(i,13) % 20 = 0 THEN NULL ELSE md5((i*7)::VARCHAR) END AS v7,
  CASE WHEN hash(i,14) % 20 = 0 THEN NULL ELSE (hash(i,15) % 1000000)::DOUBLE / 7 END AS f0,
  CASE WHEN hash(i,16) % 20 = 0 THEN NULL ELSE (hash(i,17) % 1000)::DOUBLE END AS f1,
  CASE WHEN hash(i,18) % 20 = 0 THEN NULL ELSE i::DOUBLE * 1.5 END AS f2,
  CASE WHEN hash(i,19) % 20 = 0 THEN NULL ELSE -(hash(i,20) % 99999)::DOUBLE / 3 END AS f3,
  CASE WHEN hash(i,21) % 20 = 0 THEN NULL ELSE (hash(i,22) % 1000)::DOUBLE / 1000 END AS f4,
  CASE WHEN hash(i,23) % 20 = 0 THEN NULL ELSE (hash(i,24) % 1000000000000)::BIGINT END AS i0,
  CASE WHEN hash(i,25) % 20 = 0 THEN NULL ELSE i * 3 END AS i1,
  CASE WHEN hash(i,26) % 20 = 0 THEN NULL ELSE (hash(i,27) % 100)::BIGINT END AS i2,
  CASE WHEN hash(i,28) % 20 = 0 THEN NULL ELSE -i END AS i3,
  CASE WHEN hash(i,29) % 20 = 0 THEN NULL ELSE (hash(i,30) % 100000)::INTEGER END AS n0,
  CASE WHEN hash(i,31) % 20 = 0 THEN NULL ELSE (i % 1000)::INTEGER END AS n1,
  CASE WHEN hash(i,32) % 20 = 0 THEN NULL ELSE (hash(i,33) % 30000)::SMALLINT END AS s0,
  CASE WHEN hash(i,34) % 20 = 0 THEN NULL ELSE ((hash(i,35) % 100000000) / 100)::DECIMAL(18,4) END AS d0,
  CASE WHEN hash(i,36) % 20 = 0 THEN NULL ELSE (i / 4)::DECIMAL(18,4) END AS d1,
  CASE WHEN hash(i,37) % 20 = 0 THEN NULL ELSE ((hash(i,38) % 1000000000) / 3)::DECIMAL(38,10) END AS d2,
  CASE WHEN hash(i,39) % 20 = 0 THEN NULL ELSE (i::HUGEINT * 1000000007)::DECIMAL(38,0) END AS h0,
  CASE WHEN hash(i,40) % 20 = 0 THEN NULL ELSE TIMESTAMP '2020-01-01' + to_microseconds((hash(i,41) % 100000000000000)::BIGINT) END AS t0,
  CASE WHEN hash(i,42) % 20 = 0 THEN NULL ELSE TIMESTAMP '2024-06-01 12:00:00' + to_seconds(i) END AS t1,
  CASE WHEN hash(i,43) % 20 = 0 THEN NULL ELSE DATE '2000-01-01' + (hash(i,44) % 10000)::INT END AS dt0,
  CASE WHEN hash(i,45) % 20 = 0 THEN NULL ELSE hash(i,46) % 2 = 0 END AS b0,
  CASE WHEN hash(i,47) % 20 = 0 THEN NULL ELSE ('blob' || (i % 997)::VARCHAR)::BLOB END AS bl0
FROM range(?) t(i)`,
		ddl: `id bigint NOT NULL,
  v0 nvarchar(100) NULL, v1 nvarchar(100) NULL, v2 nvarchar(100) NULL, v3 nvarchar(100) NULL,
  v4 nvarchar(100) NULL, v5 nvarchar(100) NULL, v6 nvarchar(100) NULL, v7 nvarchar(100) NULL,
  f0 float NULL, f1 float NULL, f2 float NULL, f3 float NULL, f4 float NULL,
  i0 bigint NULL, i1 bigint NULL, i2 bigint NULL, i3 bigint NULL,
  n0 int NULL, n1 int NULL, s0 smallint NULL,
  d0 decimal(18,4) NULL, d1 decimal(18,4) NULL, d2 decimal(38,10) NULL, h0 decimal(38,0) NULL,
  t0 datetime2(6) NULL, t1 datetime2(0) NULL, dt0 date NULL, b0 bit NULL, bl0 varbinary(50) NULL`,
		columns: []string{"id", "v0", "v1", "v2", "v3", "v4", "v5", "v6", "v7", "f0", "f1", "f2", "f3", "f4", "i0", "i1", "i2", "i3", "n0", "n1", "s0", "d0", "d1", "d2", "h0", "t0", "t1", "dt0", "b0", "bl0"},
	},
	// Six varchar columns in a Latin1 collation, which the generated SELECT
	// casts to nvarchar on the source, and two nvarchar.
	{
		name: "text",
		per5: 2,
		stage: `CREATE TABLE floor_stage AS
SELECT
  i AS id,
  CASE WHEN hash(i,1) % 20 = 0 THEN NULL ELSE 'café nº ' || (hash(i,2) % 5000)::VARCHAR END AS c0,
  CASE WHEN hash(i,3) % 20 = 0 THEN NULL ELSE 'Ærøskøbing ' || (i % 100000)::VARCHAR END AS c1,
  CASE WHEN hash(i,5) % 20 = 0 THEN NULL ELSE 'price €' || (hash(i,6) % 100000)::VARCHAR || ',50' END AS c2,
  CASE WHEN hash(i,7) % 20 = 0 THEN NULL ELSE 'plain ascii ' || (hash(i,8) % 1000)::VARCHAR END AS c3,
  CASE WHEN hash(i,9) % 20 = 0 THEN NULL ELSE repeat('ñü', (hash(i,10) % 20)::INT) || 'ß' END AS c4,
  CASE WHEN hash(i,11) % 20 = 0 THEN NULL ELSE 'naïve Zoë — “' || md5(i::VARCHAR) || '”' END AS c5,
  CASE WHEN hash(i,13) % 20 = 0 THEN NULL ELSE 'Ærøskøbing ' || (i % 100000)::VARCHAR END AS n0,
  CASE WHEN hash(i,15) % 20 = 0 THEN NULL ELSE 'naïve Zoë — “' || md5(i::VARCHAR) || '”' END AS n1
FROM range(?) t(i)`,
		ddl: `id bigint NOT NULL,
  c0 varchar(60) COLLATE Latin1_General_CI_AS NULL, c1 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  c2 varchar(60) COLLATE Latin1_General_CI_AS NULL, c3 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  c4 varchar(60) COLLATE Latin1_General_CI_AS NULL, c5 varchar(60) COLLATE Latin1_General_CI_AS NULL,
  n0 nvarchar(60) NULL, n1 nvarchar(60) NULL`,
		columns: []string{"id", "c0", "c1", "c2", "c3", "c4", "c5", "n0", "n1"},
	},
}

// The SQL Server read floor (Go drivers spec #209 as amended on #221, "The
// floors and how each is measured"): three tables, each read into a DuckDB
// table on one stream by the mssql extension's mssql_scan, as a source was
// read before the cutover, and by scoot's read through go-mssqldb's raw row
// sink and its own decoders, turn about and repeated. Both sides send SQL
// Server the same SELECT, the one scoot generates for the table. A table's
// figure is the middle one of its rounds' ratios, scoot's time over the
// extension's, and on every table it may be at most 1.25.
//
// It is a measurement, so it runs only when asked, with the fact table's
// rows in SCOOT_MSSQL_FLOOR_ROWS: 5,000,000 is the spec's size, and the
// other two tables have two rows for each five of it. `make
// test-mssql-floor` runs it, and the workflow "SQL Server read floor" runs
// that on a GitHub runner, started by hand. A development machine's figure
// is not the floor's. It goes with the extension: when mssql is no longer
// loaded there is nothing to measure beside.
func TestSQLServerReadFloor(t *testing.T) {
	factRows, _ := strconv.Atoi(os.Getenv("SCOOT_MSSQL_FLOOR_ROWS"))
	if factRows <= 0 {
		t.Skip("a measurement: set SCOOT_MSSQL_FLOOR_ROWS to the fact table's rows, 5000000 for the spec's sizes")
	}
	const rounds, floor = 5, 1.25
	ctx := context.Background()
	f := testdb.New(t)
	cfg, _ := testdb.MSSQL(testdb.Database())

	// The extension's side, which also fills the tables: its own DuckDB.
	before, scan := scanned(t, cfg)
	// Scoot's side: a DuckDB with no extension, and one connection.
	after := openDuck(t)
	session, err := mssql.OpenSession(ctx, after, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	report := fmt.Sprintf("## SQL Server read floor\n\nEach table read %d times by each side, turn about. A table's figure is the middle one of its rounds' ratios, scoot's time over the extension's. The floor is %.2f on every table.\n\n"+
		"| table | rows | columns | mssql_scan, middle | scoot, middle | ratio, middle (least to most) | within the floor |\n|---|---|---|---|---|---|---|\n", rounds, floor)
	var over []string
	for _, table := range floorTables {
		rows := max(factRows/5*table.per5, 1)
		name := "floor_" + table.name
		f.Exec("CREATE TABLE " + f.Table(name) + " (" + table.ddl + ")")
		if _, err := before.ExecContext(ctx, table.stage, rows); err != nil {
			t.Fatalf("%s: make the rows: %v", table.name, err)
		}
		if err := scan.InvalidateCache(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := scan.BulkInsert(ctx, testdb.Database(), f.Schema, name, table.columns, "SELECT * FROM floor_stage", int64(rows)); err != nil {
			t.Fatalf("%s: fill the table: %v", table.name, err)
		}
		if _, err := before.ExecContext(ctx, "DROP TABLE floor_stage"); err != nil {
			t.Fatal(err)
		}
		object, err := source.ParseSQLServerObject(f.Table(name))
		if err != nil {
			t.Fatal(err)
		}
		columns, err := mssql.Columns(ctx, session, object)
		if err != nil {
			t.Fatal(err)
		}
		statement := source.SQLServerSelect(object, columns)

		var extension, scoot []time.Duration
		var ratios []float64
		for round := range rounds {
			started := time.Now()
			scannedRows, err := scan.StageByScan(ctx, "floor_read", statement)
			if err != nil {
				t.Fatalf("%s: the extension's read: %v", table.name, err)
			}
			extension = append(extension, time.Since(started))

			started = time.Now()
			staged, err := session.Stage(ctx, "floor_read", statement, nil)
			if err != nil {
				t.Fatalf("%s: scoot's read: %v", table.name, err)
			}
			scoot = append(scoot, time.Since(started))
			ratios = append(ratios, float64(scoot[round])/float64(extension[round]))

			if staged != int64(rows) || scannedRows != int64(rows) {
				t.Fatalf("%s, round %d: scoot staged %d rows and the extension %d, want %d of each", table.name, round+1, staged, scannedRows, rows)
			}
			// Neither DuckDB keeps anything between rounds.
			for _, db := range []*duck.DB{before, after} {
				if _, err := db.ExecContext(ctx, "DROP TABLE floor_read"); err != nil {
					t.Fatal(err)
				}
			}
		}
		f.Exec("DROP TABLE " + f.Table(name))

		middle := func(times []time.Duration) time.Duration {
			sorted := slices.Clone(times)
			slices.Sort(sorted)
			return sorted[len(sorted)/2]
		}
		sort.Float64s(ratios)
		ratio, within := ratios[len(ratios)/2], "yes"
		if ratio > floor {
			within = "**no**"
			over = append(over, fmt.Sprintf("%s %.2f", table.name, ratio))
		}
		report += fmt.Sprintf("| %s | %d | %d | %v | %v | %.2f (%.2f to %.2f) | %s |\n", table.name, rows, len(columns),
			middle(extension).Round(time.Millisecond), middle(scoot).Round(time.Millisecond), ratio, ratios[0], ratios[len(ratios)-1], within)
		t.Logf("%s: mssql_scan %v, scoot %v", table.name, extension, scoot)
	}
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
