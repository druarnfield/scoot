#!/usr/bin/env python3
"""Writes b7many-write.sql (500 Parquet files of 20 columns by 1,000 rows, in
./many) and b7many.sql (timing their footers)."""
import os

os.makedirs("files/many", exist_ok=True)
cols = ", ".join(["i AS id"] + [f"'text ' || i AS t{k}" for k in range(10)] + [f"(i * {k + 2})::DECIMAL(18,2) AS d{k}" for k in range(9)])
one = "; ".join(f"COPY (SELECT {cols} FROM range({n * 1000}, {n * 1000 + 1000}) r(i)) TO 'many/{n:03d}.parquet'" for n in range(500))
open("b7many-write.sql", "w").write(f"-- write 500 files\n{one}\n")
open("b7many.sql", "w").write("""-- parquet_schema over 500 files
SELECT count(DISTINCT file_name) AS files, count(*) AS lines, count(DISTINCT (name, duckdb_type)) AS kinds FROM parquet_schema('many/*.parquet')

-- the same again, in the same session
SELECT count(DISTINCT file_name) AS files, count(*) AS lines, count(DISTINCT (name, duckdb_type)) AS kinds FROM parquet_schema('many/*.parquet')

-- names and types, one line a file, distinct sets
SELECT count(*) AS files, types FROM (SELECT file_name, string_agg(name || ' ' || duckdb_type, ', ' ORDER BY column_id) AS types FROM parquet_schema('many/*.parquet') WHERE column_id > 0 GROUP BY file_name) GROUP BY types

-- parquet_file_metadata over 500 files
SELECT count(*), sum(num_rows) FROM parquet_file_metadata('many/*.parquet')

-- reading every column of the 500 files, for comparison
CREATE TABLE t AS SELECT * FROM read_parquet('many/*.parquet')
""")
