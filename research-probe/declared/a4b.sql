-- the file
SELECT * FROM read_csv('casts.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- plan of a cast in the SELECT over a text read
EXPLAIN SELECT CAST(v AS INTEGER) FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- plan of a TRY_CAST
EXPLAIN SELECT TRY_CAST(v AS INTEGER) FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- plan when the text column is used as well
EXPLAIN SELECT v, CAST(v AS INTEGER) FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- INTEGER from 1.6, cast in the SELECT
SELECT CAST(v AS INTEGER) FROM read_csv('cast_fraction.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- INTEGER from 1.6, declared
SELECT v FROM read_csv('cast_fraction.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'INTEGER'})

-- INTEGER from 1.6, cast from a table
CREATE OR REPLACE TABLE t AS SELECT * FROM read_csv('cast_fraction.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'}); SELECT CAST(v AS INTEGER) FROM t

-- TRY_CAST over a file with a bad value
SELECT k, v, TRY_CAST(v AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- TRY_CAST alone over a file with a bad value
SELECT TRY_CAST(v AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- an empty value cast to INTEGER, nullstr a word, cast in the SELECT
SELECT k, CAST(v AS INTEGER) FROM read_csv('cast_empty.csv', auto_detect=false, delim=',', header=true, nullstr='NA', columns={'k':'VARCHAR','v':'VARCHAR'})

-- an empty value cast to INTEGER, nullstr a word, from a table
CREATE OR REPLACE TABLE t AS SELECT * FROM read_csv('cast_empty.csv', auto_detect=false, delim=',', header=true, nullstr='NA', columns={'k':'VARCHAR','v':'VARCHAR'}); SELECT k, CAST(v AS INTEGER) FROM t

-- a slashed date cast in the SELECT, dateformat given
SELECT CAST(v AS DATE) FROM read_csv('cast_date.csv', auto_detect=false, delim=',', header=true, dateformat='%d/%m/%Y', columns={'k':'VARCHAR','v':'VARCHAR'})

-- a slashed date cast from a table, dateformat given
CREATE OR REPLACE TABLE t AS SELECT * FROM read_csv('cast_date.csv', auto_detect=false, delim=',', header=true, dateformat='%d/%m/%Y', columns={'k':'VARCHAR','v':'VARCHAR'}); SELECT CAST(v AS DATE) FROM t

-- loose values declared, one file each kind: spaces, exponent, underscore, hex
SELECT v FROM read_csv('cast_loose.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'INTEGER'})

-- loose values cast from a table
CREATE OR REPLACE TABLE t AS SELECT * FROM read_csv('cast_loose.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'}); SELECT k, CAST(v AS INTEGER) FROM t

-- strptime in the SELECT over a bad date: does the error name the row
SELECT strptime(v, '%d/%m/%Y') FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- a cast from a table: what the error names
CREATE OR REPLACE TABLE t AS SELECT * FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'}); SELECT CAST(v AS INTEGER) FROM t

-- force_not_null when only that column is selected
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', header=true, force_not_null=['b'], columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- force_not_null when every column is selected
SELECT a, b, c FROM read_csv('empties.csv', auto_detect=false, delim=',', header=true, force_not_null=['b'], columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- allow_quoted_nulls=false, every column selected
SELECT a, b, c FROM read_csv('empties.csv', auto_detect=false, delim=',', header=true, allow_quoted_nulls=false, columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- TRY_CAST beside another column, each used once
SELECT k, TRY_CAST(v AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- which optimizers there are
SELECT string_agg(name, ', ') AS names FROM duckdb_optimizers()

-- TRY_CAST with the unused_columns optimizer off
SET disabled_optimizers = 'unused_columns'; SELECT k, TRY_CAST(v AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- force_not_null with unused_columns off
SELECT b FROM read_csv('empties.csv', auto_detect=false, delim=',', header=true, force_not_null=['b'], columns={'a':'VARCHAR','b':'VARCHAR','c':'VARCHAR'})

-- optimizers on again; TRY_CAST over a materialized CTE
SET disabled_optimizers = ''; WITH r AS MATERIALIZED (SELECT * FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})) SELECT k, TRY_CAST(v AS INTEGER) AS i FROM r

-- TRY_CAST over a read with a row number
SELECT n, k, TRY_CAST(v AS INTEGER) AS i FROM (SELECT row_number() OVER () AS n, * FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'}))

-- TRY_CAST of an expression rather than the bare column
SELECT k, TRY_CAST(NULLIF(v, 'NA') AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- TRY_CAST over a Parquet file's text
COPY (SELECT * FROM (VALUES ('a','1'),('b','oops')) v(k,v)) TO 'casts.parquet'; SELECT k, TRY_CAST(v AS INTEGER) AS i FROM read_parquet('casts.parquet')

-- TRY_CAST with the type_pushdown optimizer off
SET disabled_optimizers = 'type_pushdown'; SELECT k, TRY_CAST(v AS INTEGER) AS i FROM read_csv('casts.csv', auto_detect=false, delim=',', header=true, columns={'k':'VARCHAR','v':'VARCHAR'})

-- row_number on a file with a blank line in the middle
SELECT row_number() OVER () AS n, * FROM read_csv('blank_middle.csv', auto_detect=false, delim=',', quote='"', escape='"', header=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'})
