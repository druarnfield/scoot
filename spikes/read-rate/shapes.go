package main

// msShape is one SQL Server table: the DuckDB statement that generates its
// rows (one ? for the count) and the table's columns. They are the three
// tables of the bulk-write tickets (#160, #172).
type msShape struct {
	rows    int64
	stage   string
	ddl     string
	columns []string
}

const msSchema = "scoot_rr"

var msShapes = map[string]msShape{
	"fact": {
		rows: 5_000_000,
		stage: `CREATE TABLE stage AS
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
	"wide": {
		rows: 2_000_000,
		stage: `CREATE TABLE stage AS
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
	"text": {
		rows: 2_000_000,
		stage: `CREATE TABLE stage AS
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
