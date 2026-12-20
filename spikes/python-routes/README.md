# The Python routes beside the extensions and the Go drivers

A throwaway prototype for ticket #178 (map #152). It asks how fast the Go drivers and the DuckDB extensions are beside the Python tools the owner's team uses today for the same loads, so the owner can judge whether the floors on the map are the right bar. No figures of record yet: see the ticket.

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
