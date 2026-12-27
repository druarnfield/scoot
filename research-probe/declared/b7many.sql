-- parquet_schema over 500 files
SELECT count(DISTINCT file_name) AS files, count(*) AS lines, count(DISTINCT (name, duckdb_type)) AS kinds FROM parquet_schema('many/*.parquet')

-- the same again, in the same session
SELECT count(DISTINCT file_name) AS files, count(*) AS lines, count(DISTINCT (name, duckdb_type)) AS kinds FROM parquet_schema('many/*.parquet')

-- names and types, one line a file, distinct sets
SELECT count(*) AS files, types FROM (SELECT file_name, string_agg(name || ' ' || duckdb_type, ', ' ORDER BY column_id) AS types FROM parquet_schema('many/*.parquet') WHERE column_id > 0 GROUP BY file_name) GROUP BY types

-- parquet_file_metadata over 500 files
SELECT count(*), sum(num_rows) FROM parquet_file_metadata('many/*.parquet')

-- reading every column of the 500 files, for comparison
CREATE TABLE t AS SELECT * FROM read_parquet('many/*.parquet')
