# Rows read through the Go drivers into DuckDB, against the extensions

A throwaway prototype for ticket #161 (map #152). It asks whether reading through `sijms/go-ora` and `microsoft/go-mssqldb` into an extract table is within the provisional read floor (1.25 times the extension's time), by which hand-off, and what each leap-day guard option costs.

**Answer.** No, not against that floor: on one stream no Go path came near 1.25 on any table but the LOB one. Landing a table took go-ora 2.8 to 4.7 times `oracle_query`'s time and go-mssqldb 1.7 to 3.2 times `mssql_scan`'s. The time goes in the driver's own fetch, not the hand-off. In absolute terms the Go paths landed about 160,000 to 900,000 rows a second. Every table landed was the extension's, row for row. The floor is the owner's to fix; nothing was decided here.

## The figures

Two runs of the hand-triggered workflow on 20 December 2026, each on a 4-core `ubuntu-24.04` runner with the database in a container on the same machine: runs 50610447049 and 50613844686, three repetitions each, the extension and every variant back to back in each repetition. Each figure is a variant's time over the extension's in the same repetition, the median of three; the two runs are given as first, second. Full tables are in `summary-gha-1.md` and `summary-gha-2.md`, raw runs in `results-gha-*.jsonl`.

| Table | Driver fetch, rows dropped in Go | Table function as built | Parallel table function | Arrow, 122,880-row batches |
|---|---|---|---|---|
| Oracle fact, 5,000,000 x 10 | 3.15, 3.22 | 4.19, 4.09 | 4.19, 4.17 | 3.80, 3.75 |
| Oracle wide, 2,000,000 x 30 | 2.61, 2.61 | 3.12, 3.16 | 3.09, 3.17 | 3.24, 3.20 |
| Oracle dates, 2,000,000 x 9 | 1.91, 1.93 | 2.34, 2.33 | 2.28, 2.32 | 2.08, 2.09 |
| Oracle LOB, 100,000 rows, inline | 0.99, 0.96 | 0.94, 0.93 | 0.95, 0.92 | not run |
| SQL Server fact, 5,000,000 x 10 | 2.51, 2.51 | 3.16, 3.00 | 3.16, 3.01 | 3.00, 2.86 |
| SQL Server wide, 2,000,000 x 30 | 1.46, 1.38 | 1.89, 1.67 | 1.92, 1.68 | 1.96, 1.62 |
| SQL Server text, 2,000,000 x 9 | 1.71, 1.54 | 2.01, 1.72 | 2.02, 1.72 | 1.95, 1.69 |

The Oracle columns read dates as binary with no leap-day guard, which is not shippable; the SQL Server columns are at 16 K packets.

Rows a second, for scale only. The second run's SQL Server runner was about half as fast as the first for the extension and the driver alike, which is why only ratios within a job are compared.

| Table | Extension | Go driver landed, one stream |
|---|---|---|
| Oracle fact | 2,020,000, 1,991,000 | 465,000, 458,000 (guard B, prefetch 1000) |
| Oracle wide | 540,000, 537,000 | 191,000, 185,000 (guard B, prefetch 1000) |
| Oracle dates | 1,415,000, 1,438,000 | 470,000, 475,000 (guard B, prefetch 1000) |
| Oracle LOB | 64,000, 63,000 | 68,000, 69,000 |
| SQL Server fact | 2,896,000, 1,472,000 | 903,000, 490,000 |
| SQL Server wide | 699,000, 325,000 | 364,000, 194,000 |
| SQL Server text | 951,000, 454,000 | 479,000, 263,000 |

## What the runs show

- **The driver's fetch is the limit.** With rows dropped in Go and no DuckDB, go-ora took 1.9 to 3.2 times the extension's whole read and go-mssqldb 1.4 to 2.5 times.
- **The hand-off is not.** The table function as built, the parallel table function and Arrow landed within about 10% of each other. The parallel function gained nothing over the sequential one: one reader goroutine feeds it. Arrow in large batches was 5 to 10% ahead on narrow tables and used up to twice the memory (1,696 MiB against 825 on the Oracle wide table).
- **The leap-day guard**, through the parallel table function, time over the extension's:

  | Table | No guard | A: every date as text, parsed in the statement | A, text left unparsed | B: hidden text column |
  |---|---|---|---|---|
  | dates (8 date columns of 9) | 2.28, 2.32 | 5.40, 5.49 | 5.17, 5.29 | 3.40, 3.42 |
  | fact (1 of 10) | 4.19, 4.17 | 4.52, 4.45 | 4.47, 4.43 | 4.68, 4.62 |
  | wide (3 of 30) | 3.09, 3.17 | 3.43, 3.48 | 3.42, 3.45 | 3.36, 3.37 |

  Option A's cost is in Oracle printing and go-ora carrying the text, not in DuckDB parsing it. Option B costs a second column a date; on the fact table it was the slower of the two by about 4%.
- **`PREFETCH_ROWS`.** 1,000 helped the wide table's fetch (2.61 to 2.16) and option B on the dates table (3.40 to 3.01), and changed the fact table by under 5%. 10,000 was no better than 1,000.
- **`database/sql` `Scan` against the driver's rows:** 5 to 25% slower.
- **go-mssqldb's packet size:** the extension's sessions are at 16 K. At 16 K the driver's fetch on the wide table went from 1.72 to 1.46; 32 K was no better (the server grants 16,554).
- **LOBs.** Inline, go-ora matched the extension. `LOB FETCH=STREAM` took 16 times as long, about 4,000 rows a second.
- **More streams**, each reading the rows whose key is k modulo N: four brought Oracle to 2.6 to 3.7 and SQL Server to 1.4 to 2.5. The runner's four cores are shared with the database and each stream scans the whole table, so this is not a fair test of streams.
- **Go's default preemption** against scoot's (off): no difference.
- **Same tables.** Every Go run that landed a table landed the extension's: row count, column types and a checksum of every row, in both runs. The one exception is by design: option A with the text left unparsed.

## Not measured

A database on another machine or a real network; a 19c; streams sliced by range; the check before writing, which under option A must parse every date and on the Go path no longer relabels; the appender; memory under a DuckDB limit; a query pipeline. The dev machine was used only to get the harness working on tables of 100,000 rows, and its figures are not reported.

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

It needs `SCOOT_EXTENSION_DIR` and the `SCOOT_TEST_*` variables, as the tests do. Setup creates the Oracle user `SCOOT_RR` and the SQL Server database `scoot_readrate` and leaves them; both are on the dev machine's compose databases, with tables of 100,000 rows or fewer.

## The owner's choices, 20 December 2026

- **The read floor.** One stream is enough. The ratio of 1.25 times the extension's time is dropped for reads: the Go drivers' speed is accepted as fit for purpose, in exchange for taking the community extensions out of the CLI's packaging. The build must not be slower than the figures above, measured the same way on a runner.
- **The leap-day guard.** Option B: dates read as binary, with a hidden text column for values before 1582-10-15.
- Reading through several streams stays out of the spec, as a later option.
