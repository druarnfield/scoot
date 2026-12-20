package main

import (
	"fmt"
	"strings"
)

// oraShape is one Oracle table: its columns, and the select list that
// generates row i of it.
type oraShape struct {
	rows int64
	ddl  string
	gen  string
}

// nul makes about one value in twenty NULL.
func nul(seed int, expr string) string {
	return fmt.Sprintf("CASE WHEN ORA_HASH(i, 19, %d) = 0 THEN NULL ELSE %s END", 100+seed, expr)
}

const oraSchema = "SCOOT_RR"

var oraShapes = map[string]oraShape{
	// The fact table of the bulk-write tickets, as Oracle would hold it:
	// ten NOT NULL columns, nine NUMBERs with a precision and one DATE.
	"fact": {
		rows: 5_000_000,
		ddl: `SALE_ID NUMBER(18) NOT NULL, DATE_KEY NUMBER(8) NOT NULL, CUSTOMER_KEY NUMBER(10) NOT NULL,
  PRODUCT_KEY NUMBER(10) NOT NULL, STORE_KEY NUMBER(10) NOT NULL, QUANTITY NUMBER(5) NOT NULL,
  UNIT_PRICE NUMBER(12,2) NOT NULL, DISCOUNT NUMBER(5,4) NOT NULL, NET_AMOUNT NUMBER(18,4) NOT NULL, SOLD_AT DATE NOT NULL`,
		gen: `i, TO_NUMBER(TO_CHAR(DATE '2023-01-01' + ORA_HASH(i, 1095, 1), 'YYYYMMDD')),
  1 + ORA_HASH(i, 49999, 2), 1 + ORA_HASH(i, 1999, 3), 1 + ORA_HASH(i, 199, 4), 1 + ORA_HASH(i, 11, 5),
  1 + ORA_HASH(i, 49899, 6) / 100, ORA_HASH(i, 29, 7) / 100,
  ROUND((1 + ORA_HASH(i, 11, 5)) * (1 + ORA_HASH(i, 49899, 6) / 100) * (1 - ORA_HASH(i, 29, 7) / 100), 4),
  DATE '2023-01-01' + ORA_HASH(i, 1095, 1) + ORA_HASH(i, 86399, 8) / 86400`,
	},
	// Thirty columns, about 5% NULL in each but the first: strings, binary
	// doubles, NUMBERs of several shapes, timestamps, a date and a RAW.
	"wide": {
		rows: 2_000_000,
		ddl: `ID NUMBER(18) NOT NULL,
  V0 VARCHAR2(100), V1 VARCHAR2(100), V2 VARCHAR2(100), V3 VARCHAR2(100), V4 VARCHAR2(100), V5 VARCHAR2(100), V6 VARCHAR2(100), V7 VARCHAR2(100),
  F0 BINARY_DOUBLE, F1 BINARY_DOUBLE, F2 BINARY_DOUBLE, F3 BINARY_DOUBLE, F4 BINARY_DOUBLE,
  I0 NUMBER(18), I1 NUMBER(18), I2 NUMBER(18), I3 NUMBER(18), N0 NUMBER(10), N1 NUMBER(10), S0 NUMBER(5),
  D0 NUMBER(18,4), D1 NUMBER(18,4), D2 NUMBER(38,10), H0 NUMBER(38),
  T0 TIMESTAMP(6), T1 TIMESTAMP(0), DT0 DATE, B0 NUMBER(1), BL0 RAW(50)`,
		gen: strings.Join([]string{"i",
			nul(1, "'pool_' || ORA_HASH(i, 49, 1)"), nul(2, "'k' || ORA_HASH(i, 6, 2)"), nul(3, "'category_' || ORA_HASH(i, 299, 3)"),
			nul(4, "'AB' || ORA_HASH(i, 9, 4)"), nul(5, "'customer number ' || MOD(i, 100000)"),
			nul(6, "'unique-' || i || '-' || LOWER(RAWTOHEX(STANDARD_HASH(TO_CHAR(i), 'MD5')))"),
			nul(7, "RPAD('x', 1 + ORA_HASH(i, 59, 7), 'x')"), nul(8, "LOWER(RAWTOHEX(STANDARD_HASH(TO_CHAR(i * 7), 'MD5')))"),
			nul(9, "ORA_HASH(i, 999999, 9) / 7"), nul(10, "ORA_HASH(i, 999, 10)"), nul(11, "i * 1.5"), nul(12, "-ORA_HASH(i, 99998, 12) / 3"), nul(13, "ORA_HASH(i, 999, 13) / 1000"),
			nul(14, "ORA_HASH(i, 4294967295, 14) * 200"), nul(15, "i * 3"), nul(16, "ORA_HASH(i, 99, 16)"), nul(17, "-i"),
			nul(18, "ORA_HASH(i, 99999, 18)"), nul(19, "MOD(i, 1000)"), nul(20, "ORA_HASH(i, 29999, 20)"),
			nul(21, "ORA_HASH(i, 99999999, 21) / 100"), nul(22, "i / 4"), nul(23, "ORA_HASH(i, 999999999, 23) / 3"), nul(24, "i * 1000000007"),
			nul(25, "TIMESTAMP '2020-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(i, 99999999, 25) + ORA_HASH(i, 999999, 26) / 1000000, 'SECOND')"),
			nul(27, "TIMESTAMP '2024-06-01 12:00:00' + NUMTODSINTERVAL(i, 'SECOND')"),
			nul(28, "DATE '2000-01-01' + ORA_HASH(i, 9999, 28)"), nul(29, "ORA_HASH(i, 1, 29)"),
			nul(30, "UTL_RAW.CAST_TO_RAW('blob' || MOD(i, 997))"),
		}, ",\n  "),
	},
	// The worst case for reading every date as text: eight date and
	// timestamp columns beside the key, all after 1582.
	"dates": {
		rows: 2_000_000,
		ddl: `ID NUMBER(18) NOT NULL, D0 DATE, D1 DATE, D2 DATE, D3 DATE,
  T0 TIMESTAMP(6), T1 TIMESTAMP(6), T2 TIMESTAMP(3), L0 TIMESTAMP(6) WITH LOCAL TIME ZONE`,
		gen: strings.Join([]string{"i",
			nul(1, "DATE '1990-01-01' + ORA_HASH(i, 20000, 1)"),
			nul(2, "DATE '1990-01-01' + ORA_HASH(i, 20000, 2) + ORA_HASH(i, 86399, 3) / 86400"),
			nul(4, "DATE '2020-01-01' + MOD(i, 1500)"),
			nul(5, "DATE '1900-01-01' + ORA_HASH(i, 60000, 5) + ORA_HASH(i, 86399, 6) / 86400"),
			nul(7, "TIMESTAMP '2020-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(i, 99999999, 7) + ORA_HASH(i, 999999, 8) / 1000000, 'SECOND')"),
			nul(9, "TIMESTAMP '2000-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(i, 599999999, 9) + ORA_HASH(i, 999999, 10) / 1000000, 'SECOND')"),
			nul(11, "TIMESTAMP '2024-06-01 12:00:00' + NUMTODSINTERVAL(i + ORA_HASH(i, 999, 11) / 1000, 'SECOND')"),
			nul(12, "TIMESTAMP '2010-01-01 00:00:00' + NUMTODSINTERVAL(ORA_HASH(i, 399999999, 12) + ORA_HASH(i, 999999, 13) / 1000000, 'SECOND')"),
		}, ",\n  "),
	},
	// LOBs of 200 to 2,000 characters and 100 to 1,000 bytes.
	"lob": {
		rows: 200_000,
		ddl:  `ID NUMBER(18) NOT NULL, V VARCHAR2(100), CL CLOB, BL BLOB`,
		gen: strings.Join([]string{"i",
			nul(1, "'row ' || i"),
			nul(2, "TO_CLOB(RPAD('lorem ipsum ' || i || ' ', 200 + ORA_HASH(i, 1800, 2), 'abcdefghij '))"),
			nul(3, "TO_BLOB(UTL_RAW.CAST_TO_RAW(RPAD('b' || i, 100 + ORA_HASH(i, 900, 3), 'z')))"),
		}, ",\n  "),
	},
}

// oraGenerator yields i from 1 to rows.
func oraGenerator(rows int64) string {
	hi := (rows + 9999) / 10000
	return fmt.Sprintf(`(SELECT (a.n - 1) * 10000 + b.n AS i
  FROM (SELECT LEVEL AS n FROM DUAL CONNECT BY LEVEL <= %d) a
  CROSS JOIN (SELECT LEVEL AS n FROM DUAL CONNECT BY LEVEL <= 10000) b) g WHERE g.i <= %d`, hi, rows)
}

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
