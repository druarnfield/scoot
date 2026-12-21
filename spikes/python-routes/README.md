# The Python routes beside the extensions and the Go drivers

A throwaway prototype for ticket #178 (map #152). It asks how fast the Go drivers and the DuckDB extensions are beside the Python tools the owner's team uses today for the same loads, so the owner can judge whether the floors on the map are the right bar.

## The answer

Figures of record: Actions run 50620414780 (full size, 5 repetitions, every variant interleaved in one job a comparison, 4-core `ubuntu-24.04` runners with the database on the runner). Raw results are `results-gha-py-*.jsonl` and the tables are `summary-gha-*.md`, here. An earlier check at 2% size was run 50619794955. Only multiples within a job carry weight.

Time as a multiple of the extension's on one connection, medians of 5, rows a second in brackets.

SQL Server write:

| Route | fact, 5,000,000 | wide, 2,000,000 | text, 2,000,000 |
|---|---|---|---|
| Extension, 1 connection | 1.00 (848,000) | 1.00 (248,000) | 1.00 (470,000) |
| Extension, 8 connections | 0.54 (1,579,000) | 0.59 (416,000) | 0.62 (743,000) |
| Go vector encoder, 1 connection | 0.94 (893,000) | 1.02 (243,000) | 0.82 (577,000) |
| Go vector encoder, one scan, 8 connections | 0.50 (1,694,000) | 0.53 (466,000) | 0.58 (798,000) |
| Stock go-mssqldb bulk copy, 1 connection | 1.86 (452,000) | 2.12 (117,000) | not run: it garbles the table |
| Stock go-mssqldb bulk copy, 8 connections | 1.41 (606,000) | 1.62 (152,000) | not run |
| `bcp` from a file | 1.79 (462,000) | 2.28 (108,000) | 2.20 (215,000) |
| `pyodbc` `fast_executemany` | 12.7 (66,000) | 8.7 (29,000) | 6.7 (70,000) |
| pandas `to_sql` | 11.5 (74,000) | 10.2 (25,000) | 9.0 (52,000) |

Against the extension at eight connections the encoder is 0.88 to 0.93. `pyodbc` and `to_sql` peaked at 2,500 to 4,500 MiB of memory and wrote 740 to 1,200 MiB of log; the extension and the encoder stayed at 400 to 840 MiB and 5 to 13 MiB. `bcp` in character mode landed every empty string in one wide column as NULL (0 of 33,103), `to_sql` lost digits in the `decimal(38,10)` column, and `pyodbc` landed the extension's values on all three tables.

SQL Server read, against `mssql_scan`:

| Route | fact | wide | text |
|---|---|---|---|
| Extension | 1.00 (2,414,000) | 1.00 (572,000) | 1.00 (780,000) |
| go-mssqldb, table landed | 3.53 (686,000) | 2.04 (278,000) | 2.06 (380,000) |
| go-mssqldb, rows dropped | 2.91 (831,000) | 1.66 (344,000) | 1.82 (429,000) |
| `pyodbc` fetch, rows dropped | 5.79 (420,000) | 4.24 (135,000) | 2.36 (329,000) |
| pandas `read_sql` | 13.0 (186,000) | 8.24 (69,000) | 4.13 (188,000) |
| `pymssql` fetch, rows dropped | 24.1 (100,000) | 13.9 (41,000) | 6.88 (112,000) |

Oracle read, against `oracle_query`:

| Route | fact | wide | dates | LOB, 100,000 |
|---|---|---|---|---|
| Extension | 1.00 (1,870,000) | 1.00 (468,000) | 1.00 (1,277,000) | 1.00 (58,000) |
| go-ora, table landed | 5.01 (372,000) | 2.98 (158,000) | 3.21 (399,000) | 1.01 (57,000) |
| go-ora, rows dropped | 3.65 (517,000) | 2.39 (197,000) | 2.10 (613,000) | 1.12 |
| `python-oracledb`, default `arraysize`, rows dropped | 4.55 (410,000) | 2.49 (190,000) | 2.63 (485,000) | 11.5 (5,000) |
| `python-oracledb`, `arraysize` 1,000, rows dropped | 2.95 (641,000) | 2.07 (227,000) | 1.48 (866,000) | 11.3 (5,000) |
| pandas `read_sql` | 10.9 (171,000) | 5.33 (88,000) | 5.93 (215,000) | 0.88 (65,000) |

`read_sql` peaked at about 4,600 to 5,300 MiB on the fact and wide tables against 360 to 770 MiB for the Go drivers landing them. The Python row fetches return decimals as `Decimal` (SQL Server) or float (Oracle `NUMBER` with a scale); pandas turns decimals and nullable integers into float64. The row fetches drop their rows, so they are not like for like with a landed table: go-ora landing a table is slower than a bare `python-oracledb` fetch with `arraysize` 1,000.

Decided by the owner on 21 December 2026: the write floor stays at 1.25 times the extension's time and is treated as met; stock go-mssqldb bulk copy does not ship first, because it garbles non-ASCII `varchar` in a Latin1 collation; the eight-connection check on another machine is dropped and the one-scan read is accepted outright; the read floor stands as it was, with no ratio against the extension.

The routes are the ones the owner named on 20 December 2026, and no others:

- **SQL Server write:** `pyodbc` with `fast_executemany`, pandas `to_sql` (SQLAlchemy over pyodbc, `fast_executemany` on), and `bcp` loading a file.
- **SQL Server read:** `pyodbc` fetch, `pymssql` fetch, pandas `read_sql`.
- **Oracle read:** `python-oracledb` thin fetch (the driver's default `arraysize` of 100, and 1,000), pandas `read_sql`.

Nothing here starts again: the tables, the extension and Go variants, and the measurements are those of `../go-bulk-write` (tickets #160, #172, #175) and `../read-rate` (ticket #161). This directory adds two scripts their `run.sh` files call.

- `pywrite.py` stages the table `bulkwrite` stages (the statement comes from `bulkwrite -stagesql`, in `stage-<shape>.json`), makes the same typed heap and loads it on one connection. Its clock runs from the table staged in DuckDB to the rows committed, as the extension's does, and it reports how much of that was getting rows out of DuckDB in the route's own form (a list of tuples, a DataFrame, a tab-separated file). Batches are 100,000 rows.
- `pyread.py` reads one of `readrate`'s tables with `SELECT *` on one connection. A row fetch drops each batch, as `readrate`'s `discard` does, so it lands nothing; `read_sql` ends with the table in a DataFrame; the extension ends with it in DuckDB. A LOB locator is read, since the locator is not the value.
- `../go-bulk-write/run.sh py` and `SET=py ../read-rate/run.sh` interleave the routes with the extension and the Go paths, the order turning with the repetition.
- `summ.py` gives each route's time as a multiple of the extension's in the same repetition first, then rows a second.

## What the small-table runs on the dev machine showed about values

Seen while getting the harness working (50,000 to 100,000 rows); rates from those runs are not reported.

- **`bcp` in character mode loads an empty string as NULL**, and SQL Server's `BINARY_CHECKSUM` does not tell the two apart, so the checksum column still says yes.
- **`bcp -c` with a UTF-8 file refuses the text table** (`String data, right truncation`, 8 of 50,000 rows landed): it counts a Latin1 `varchar(60)` in the file's UTF-8 bytes, with `-C 65001` or without. The file turned into UTF-16 and loaded with `-w` lands the extension's checksum; the run uses that for the text table and counts the conversion.
- **pandas `to_sql` lands a different wide table:** DuckDB's `.df()` gives decimals as `float64`, so `decimal(38,10)` and `decimal(38,0)` lose digits before the load.
- **pandas `read_sql` returns decimals, and any integer column with a NULL, as `float64`;** python-oracledb returns a `NUMBER` with a scale as `float` unless told otherwise; pyodbc and pymssql return `Decimal`.

## Running it

Figures of record come from the hand-triggered workflow `.github/workflows/spike-bulk-encoder.yml` on this branch (`gh workflow run spike-bulk-encoder.yml --ref prototype/python-routes -f job=all -f scale=100 -f reps=3`), which installs the tools with `tools.sh`. The dev machine has no ODBC driver and no `bcp`; there the scripts ran inside the image `Dockerfile` builds, on small tables only.
