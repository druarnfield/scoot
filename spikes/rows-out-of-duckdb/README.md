# Spike: rows out of an extract table into Go

Throwaway benchmark for issue #156. The findings are in `docs/research/rows-out-of-duckdb.md`; this says what was run.

Binding: `github.com/duckdb/duckdb-go/v2 v2.20001.0` and `github.com/duckdb/duckdb-go-bindings v0.20001.0`, the versions in the repo's `go.mod`. Built with `-tags duckdb_arrow`.

```sh
GOPROXY=off go build -tags duckdb_arrow -o rowsout .
BIN=./rowsout ./run.sh            # appends to results.jsonl
python3 summ.py results.jsonl     # the table in summary.md
./rowsout -rows 1000 -types       # types.txt: the Go type each column arrives as
./rowsout -rows 1000000 -explain  # the plan of one rowid slice
```

## What one run does

1. Opens an in-memory DuckDB (default threads: 16 here) and builds `extract` with `CREATE TABLE … AS SELECT … FROM range(n)`: an id and 29 data columns, 8 VARCHAR (pooled, unique, short and long), 5 DOUBLE, 4 BIGINT, 2 INTEGER, 1 SMALLINT, 2 DECIMAL(18,4), 1 DECIMAL(38,10), 1 HUGEINT, 2 TIMESTAMP, 1 DATE, 1 BOOLEAN, 1 BLOB, about 5% NULL in each. The id is excluded from the read, so 29 columns are read.
2. Cuts the table into `-readers` rowid slices, as `internal/pipelinerun/run.go` does (`WHERE rowid >= a AND rowid < b`), each read on its own `sql.Conn` in its own goroutine.
3. Reads every value by one mechanism and folds it into an order-free checksum (wrapping sums of an integer image of each value, NULL count, string bytes). Every run of every mechanism produced the same checksum for its row count.
4. With `-bulk`, also builds for every row the `[]any` a go-mssqldb bulk copy's `AddRow` takes: strings copied out, `DECIMAL` and `HUGEINT` as decimal text, timestamps as `time.Time`, blobs as `[]byte`. The row goes to a no-op sink. No SQL Server is involved.
5. Prints one JSON line: wall time of the read (from issuing the query to the last value), time to the first row, `runtime.MemStats` mallocs and bytes over the read divided by rows, RSS after the table was built, peak RSS (`VmHWM`), and the load average at the start and end.

Mechanisms:

| `-mech` | What it is |
|---|---|
| `sql` | `database/sql`: `Rows.Next`, `Scan` into `*any` |
| `driver` | The driver's `Rows.Next([]driver.Value)` under `sql.Conn.Raw`, skipping `database/sql`'s conversion |
| `raw` | `duckdb.WithNativeConnection` and the C API through `mapping`: `duckdb_query`, `duckdb_fetch_chunk`, `duckdb_vector_get_data`, values read in place by physical layout |
| `rawstream` | As `raw`, but the result is made with `duckdb_pending_prepared_streaming` (through `duckdb-go-bindings` directly, deprecated in the C API) |
| `arrow` | `duckdb.NewArrowFromConn(...).QueryContext`, record batches read through arrow-go's typed arrays |
| `udf` | A Go scalar function, `SELECT count(*) FROM extract WHERE scoot_sink(<29 columns>)`, that DuckDB calls a chunk at a time on its own threads; values through `ChunkIteratorState.Rows()` |

## Machine

16 cores (AMD EPYC), 62 GiB RAM, Linux 6.8, Go 1.27.5, `GODEBUG=asyncpreemptoff=1` (as scoot runs, ADR 0009). **Not an idle machine**: other sessions ran on it. The 1-minute load average ran from 2.6 to 24.6 during the matrix; each row of `summary.md` gives the range its runs saw. The spread between repetitions is large in some rows (`raw` 1 reader no-bulk: 354k to 1.48M rows/s; `arrow` 8 readers: 114k to 528k) and follows the load. Read medians as rough, and differences under about 1.5x as not shown.

Matrix: 2,000,000 rows, 3 repetitions of each configuration, fresh process each run; then one run each at 5,000,000 rows of `raw`, `rawstream` and `raw` with 8 readers. A first attempt at 5,000,000 rows for the whole matrix was stopped after two runs as too slow for this ticket; those runs are not used.

## Not measured

- Any SQL Server write. The `-bulk` row is built and dropped.
- Cancel latency of each mechanism.
- A memory limit or spilling: the default limit (80% of RAM) was in force.
- Windows.
