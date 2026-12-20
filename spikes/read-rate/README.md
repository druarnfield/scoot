# Rows read through the Go drivers into DuckDB, against the extensions

A throwaway prototype for ticket #161 (map #152). It asks whether reading through `sijms/go-ora` and `microsoft/go-mssqldb` into an extract table is within the provisional read floor (1.25 times the extension's time), by which hand-off, and what each leap-day guard option costs.

**Status: the harness works on small tables on the dev machine; no figure of record has been taken yet.** The figures of record come from the hand-triggered workflow `.github/workflows/spike-bulk-encoder.yml` on this branch (named for ticket #172's workflow, which GitHub already knew: a workflow started only by hand cannot be started from a branch under a new file name).

## What a run is

`main.go` reads one table by one path, as one `CREATE TABLE … AS`, in a fresh process, and prints one JSON line.

- **`-path ext`** is scoot today: `oracle.Database.Stage` (the generated SELECT through `oracle_query`) or `mssql.Server.Stage` (`mssql_scan`), called as the engine calls them.
- **`-path go`** reads the same table through the driver on one connection (or `-streams N`) and hands the rows to DuckDB by `-handoff`:
  - `tf`: the Go table function as ADR 0010 built it for SSAS, one DuckDB thread draining a queue of 2,048-row batches.
  - `ptf`: the binding's parallel table function over the same queue.
  - `arrow`: an Arrow view (`-batch` rows a record batch), buffers in C memory.
  - `batches`: rows decoded into batches and dropped; `discard`: rows fetched and dropped. Neither touches DuckDB.
- go-ora runs with the guards ticket #162 found: `SERVER LOCATION=UTC`, the session time zone at +00:00, no relabel, and the hidden `NVL2` column beside a LOB. `-guard` picks the leap-day guard: `none` (binary dates, not shippable), `A` (every `DATE` and `TIMESTAMP(0-6)` as `TO_CHAR` text, parsed in the same DuckDB statement), `Atext` (the same, left as text for a later parse), `B` (binary plus a hidden text column for values before 1582-10-15).
- Every Go run that lands a table checks it against the one the extension staged at setup: row count, column types and a checksum over every row (`same_as_extension`).
- Every process has asynchronous preemption off, because linking `internal/duck` restarts it so (ADR 0009); one variant asks for Go's default back.

`run.sh` runs the matrix for a table with the extension and every variant back to back in each repetition; `summ.py` prints, for each variant, the median over repetitions of its time over the extension's in the same repetition.

## Running it

    make extensions
    go build -tags duckdb_arrow -o spikes/read-rate/readrate ./spikes/read-rate
    cd spikes/read-rate
    ./readrate -db ora -shape fact -rows 100000 -setup
    ./run.sh ora fact 1 && ./summ.py

It needs `SCOOT_EXTENSION_DIR` and the `SCOOT_TEST_*` variables, as the tests do. Setup creates the Oracle user `SCOOT_RR` and the SQL Server database `scoot_readrate` and leaves them.
