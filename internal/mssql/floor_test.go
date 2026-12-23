package mssql_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/sqltext"
	"github.com/druarnfield/scoot/internal/testdb"
)

// floorTable is one table of the SQL Server write floor: the DuckDB statement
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
// measured"): a fact table of ten NOT NULL columns, 5,000,000 rows; a wide
// table of thirty columns with about one NULL in twenty, 2,000,000 rows; and
// a text table of nine, 2,000,000 rows.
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
	// Six varchar columns in a Latin1 collation, holding text that is not
	// ASCII, and two nvarchar.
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

// The SQL Server write floor (Go drivers spec #209, "The floors and how each
// is measured"): three tables, each loaded into an empty heap at 1, 4 and 8
// connections by the mssql extension, as scoot loaded before the cutover,
// and by scoot's load, turn about and repeated. A figure is the middle one
// of its rounds' ratios, scoot's time over the extension's, and each may be
// at most 1.25.
//
// The extension's side is what scoot did with it: the extract cut into one
// slice per 100,000 rows up to the connections, each slice one INSERT
// through the attached catalog in a transaction of its own, every row by
// the bulk path (mssql_insert_bcp_threshold = 1).
//
// It is a measurement, so it runs only when asked, with the fact table's
// rows in SCOOT_MSSQL_FLOOR_ROWS: 5,000,000 is the spec's size, and the
// other two tables have two rows for each five of it. `make
// test-mssql-write-floor` runs it, and the workflow "SQL Server write floor"
// runs that on a GitHub runner, started by hand; it installs the extension
// from the community repository to do so. A development machine's figure is
// not the floor's.
func TestSQLServerWriteFloor(t *testing.T) {
	factRows, _ := strconv.Atoi(os.Getenv("SCOOT_MSSQL_FLOOR_ROWS"))
	if factRows <= 0 {
		t.Skip("a measurement: set SCOOT_MSSQL_FLOOR_ROWS to the fact table's rows, 5000000 for the spec's sizes")
	}
	const rounds, floor = 3, 1.25
	ctx := context.Background()
	f := testdb.New(t)
	cfg, _ := testdb.MSSQL(testdb.Database())

	// The extension's side: its own DuckDB, set up as scoot set it up.
	before, version := testdb.Yardstick(t, "mssql")
	for _, statement := range []string{
		"SET GLOBAL mssql_query_timeout = 0",
		"SET GLOBAL mssql_insert_bcp_threshold = 1",
		fmt.Sprintf("CREATE SECRET floor (TYPE mssql, host %s, port %d, database %s, user %s, password %s, trust_server_certificate true)",
			sqltext.String(cfg.Host), cfg.Port, sqltext.String(cfg.Database), sqltext.String(cfg.User), sqltext.String(cfg.Password)),
		"ATTACH '' AS floor (TYPE mssql, SECRET floor)",
	} {
		if _, err := before.ExecContext(ctx, statement); err != nil {
			t.Fatalf("set the extension up: %v", strings.ReplaceAll(err.Error(), cfg.Password, "…"))
		}
	}
	// Scoot's side: a DuckDB with no extension, and the instance.
	after := openDuck(t)
	server := f.Server()

	report := fmt.Sprintf("## SQL Server write floor\n\nEach table loaded %d times by each side at each number of connections, turn about, beside mssql %s. A figure is the middle one of its rounds' ratios, scoot's time over the extension's. The floor is %.2f on every one.\n\n"+
		"| table | rows | connections | extension, middle | scoot, middle | ratio, middle (least to most) | within the floor |\n|---|---|---|---|---|---|---|\n", rounds, version, floor)
	var over []string
	for _, table := range floorTables {
		rows := int64(max(factRows/5*table.per5, 1))
		name := "floor_" + table.name
		f.Exec("CREATE TABLE " + f.Table(name) + " (" + table.ddl + ")")
		for _, db := range []*sql.DB{before, after.DB} {
			if _, err := db.ExecContext(ctx, table.stage, rows); err != nil {
				t.Fatalf("%s: make the rows: %v", table.name, err)
			}
		}
		if _, err := before.ExecContext(ctx, "SELECT mssql_invalidate_cache('floor')"); err != nil {
			t.Fatal(err)
		}
		quoted := make([]string, len(table.columns))
		for i, column := range table.columns {
			quoted[i] = sqltext.DuckName(column)
		}
		columns := strings.Join(quoted, ", ")
		landed := func(side string, round int) {
			t.Helper()
			if got := mssql.Int(f.Query("SELECT COUNT_BIG(*) FROM " + f.Table(name))[0][0]); got != rows {
				t.Fatalf("%s, round %d: %s landed %d rows, want %d", table.name, round+1, side, got, rows)
			}
			f.Exec("TRUNCATE TABLE " + f.Table(name))
		}

		for _, connections := range []int{1, 4, 8} {
			var extension, scoot []time.Duration
			var ratios []float64
			for round := range rounds {
				started := time.Now()
				if err := loadBySlices(ctx, before, fmt.Sprintf("floor.%s.%s", sqltext.DuckName(f.Schema), sqltext.DuckName(name)), columns, rows, connections); err != nil {
					t.Fatalf("%s: the extension's load: %v", table.name, err)
				}
				extension = append(extension, time.Since(started))
				landed("the extension", round)

				started = time.Now()
				if _, err := server.Load(ctx, after, mssql.Load{Database: testdb.Database(), Schema: f.Schema, Table: name, Columns: table.columns,
					Query: "SELECT " + columns + " FROM floor_stage", Rows: rows, Connections: connections}); err != nil {
					t.Fatalf("%s: scoot's load: %v", table.name, err)
				}
				scoot = append(scoot, time.Since(started))
				landed("scoot", round)
				ratios = append(ratios, float64(scoot[round])/float64(extension[round]))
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
				over = append(over, fmt.Sprintf("%s at %d %.2f", table.name, connections, ratio))
			}
			report += fmt.Sprintf("| %s | %d | %d | %v | %v | %.2f (%.2f to %.2f) | %s |\n", table.name, rows, connections,
				middle(extension).Round(time.Millisecond), middle(scoot).Round(time.Millisecond), ratio, ratios[0], ratios[len(ratios)-1], within)
			t.Logf("%s at %d: the extension %v, scoot %v", table.name, connections, extension, scoot)
		}
		f.Exec("DROP TABLE " + f.Table(name))
		for _, db := range []*sql.DB{before, after.DB} {
			if _, err := db.ExecContext(ctx, "DROP TABLE floor_stage"); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Log("\n" + report)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if err := os.WriteFile(summary, []byte(report), 0o644); err != nil {
			t.Errorf("write the job's summary: %v", err)
		}
	}
	if len(over) > 0 {
		t.Errorf("scoot's load is over the floor of %.2f times the extension's time on: %s", floor, strings.Join(over, ", "))
	}
}

// loadBySlices loads floor_stage through the extension as scoot loaded an
// extract through it: cut into equal slices, one per 100,000 rows and no
// more than the connections, each one INSERT in a transaction on a
// connection of its own.
func loadBySlices(ctx context.Context, db *sql.DB, table, columns string, rows int64, connections int) error {
	n := min((rows+mssql.LoadRows-1)/mssql.LoadRows, int64(connections))
	size, extra := rows/n, rows%n
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
	)
	from := int64(0)
	for i := range n {
		to := from + size
		if i < extra {
			to++
		}
		wg.Add(1)
		go func(from, to int64) {
			defer wg.Done()
			err := func() error {
				conn, err := db.Conn(ctx)
				if err != nil {
					return err
				}
				defer conn.Close()
				if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
					return err
				}
				if _, err := conn.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM floor_stage WHERE rowid >= %d AND rowid < %d", table, columns, columns, from, to)); err != nil {
					_, _ = conn.ExecContext(ctx, "ROLLBACK")
					return err
				}
				_, err = conn.ExecContext(ctx, "COMMIT")
				return err
			}()
			if err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
			}
		}(from, to)
		from = to
	}
	wg.Wait()
	return first
}
