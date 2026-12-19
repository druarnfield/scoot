# Spike: rows produced in Go into an in-memory DuckDB table

Throwaway benchmark. Question: how fast, and with how much memory, can a Go program put rows it
produces itself into a DuckDB table, by each mechanism the pinned binding offers.
Binding: `github.com/duckdb/duckdb-go/v2 v2.20001.0` (DuckDB v2.0.1), pinned in this spike's own `go.mod`.

Labels used below: **[measured]** by running the code here, **[source]** read in the binding's source,
**[judgement]** my opinion.

## What was run

- Machine: 16 cores (AMD EPYC), 62 GB RAM, Linux 6.8, Go 1.27.5. Not an idle machine: other sessions run on it.
  Load average at the start was 1.1; during runs it was 1.6 to 3.6 (the benchmark itself uses several cores
  in DuckDB), with one run at 20.9 (a 10M 2GB chunk run; its spread shows in the table). Per-run load is in `results.jsonl`.
- Every run: `GODEBUG=asyncpreemptoff=1`, fresh process, 3 repetitions, binary built with `-tags duckdb_arrow`.
  Table below is the median, with min-max in brackets.
- Rows: 30 columns (12 VARCHAR, 10 DOUBLE, 4 BIGINT, 2 TIMESTAMP, 2 BOOLEAN), about 5% NULL per column.
  String columns 0-9 draw from small pools (many repeats), columns 10 and 11 are unique per row (allocate in the generator).
- Payload estimate: 248.7 bytes per row (string bytes + 8 per number/timestamp + 1 per bool), measured by the generator.
  MiB/s = rows/s x 248.7 / 2^20. It is payload, not DuckDB's stored size.
- `gen` is the baseline: rows generated into a reused batch, then discarded. `-chan` means a second goroutine
  generates batches of 2000 rows (fresh slice each) into a channel of capacity 4, and the single writer consumes.
- `memory_limit` default (about 80% of RAM = 50 GB) except the `2GB` rows, which are 10M rows with
  `SET memory_limit='2GB'` and `temp_directory` set to a `mktemp -d` directory.
- Peak RSS = `VmHWM` at the end of the process. Go alloc = `runtime.MemStats.TotalAlloc`.
- All 22 configurations loaded identical data. [measured] 1M: count 1,000,000, sum(i0) 474,638,712,893,
  null s0 49,999, null f0 49,907, sum(length(s11)) 8,477,912. 10M: count 10,000,000, sum(i0) 4,750,653,011,219,
  null s0 500,070, null f0 500,228, sum(length(s11)) 84,737,492. Every run of every mechanism matched. (Timestamps
  also agreed: checksum `sum(epoch_us(t0) % 1e6)` is in `results.jsonl`.)

## Mechanisms

1. `app`: `Appender.AppendRow` per row (30 boxed `driver.Value`s per row), `CloseWithCancel` at the end.
2. Appender per DataChunk: **not available** [source: `appender.go`]. `appendDataChunk` is unexported; the Appender's
   public API is `AppendRow`, `Flush`, `Clear`, `Close`. Skipped.
3. `chunk` / `row`: `RegisterTableUDF` with a `ChunkTableFunction` / `RowTableFunction`, then
   `CREATE TABLE t AS SELECT * FROM gen_rows()`. Chunk variant uses typed `SetChunkValue` (`-typed=false` uses `SetValue`; not benchmarked).
   Both wrappers force `MaxThreads: 1` [source: `table_source.go`, `parallelChunkTSWrapper.Init`].
4. `arrow`: `NewArrowFromConn`, `RegisterView` over a hand-written `array.RecordReader` building batches with
   arrow-go builders on the `mallocator` (C memory, as `RegisterView`'s doc requires), then `CREATE TABLE t AS SELECT * FROM v`.
   Batch sizes 2048 and 122,880 rows. Note: `ExecContext` cannot be called inside `conn.Raw` (it deadlocks on the conn), so the view is registered inside `Raw` and the CTAS is run outside it.

## Results

| run | wall s median (min-max) | rows/s | MiB/s | peak RSS MiB | Go TotalAlloc MiB |
|---|---|---|---|---|---|
| 1M-gen (baseline) | 0.89 (0.83-1.02) | 1,120,562 | 266 | 27 | 44 |
| 1M-gen-chan | 1.66 (1.49-2.18) | 604,044 | 143 | 30 | 360 |
| 1M-app | 9.18 (8.75-11.25) | 108,978 | 26 | 589 | 380 |
| 1M-app-chan | 8.83 (8.49-12.00) | 113,271 | 27 | 593 | 696 |
| 1M-chunk | 5.44 (5.23-5.68) | 183,814 | 44 | 370 | 47 |
| 1M-chunk-chan | 4.97 (4.64-7.10) | 201,334 | 48 | 376 | 363 |
| 1M-row | 8.15 (7.34-9.90) | 122,698 | 29 | 370 | 366 |
| 1M-arrow-122880 | 2.97 (2.69-3.08) | 337,221 | 80 | 741 | 45 |
| 1M-arrow-2048 | 3.72 (3.53-3.96) | 268,871 | 64 | 501 | 74 |
| 10M-gen (baseline) | 7.61 (7.33-7.85) | 1,313,252 | 311 | 28 | 446 |
| 10M-gen-chan | 13.86 (13.82-15.75) | 721,435 | 171 | 48 | 3610 |
| 10M-app | 91.55 (88.41-116.97) | 109,230 | 26 | 3306 | 3803 |
| 10M-app-chan | 79.70 (72.33-85.52) | 125,468 | 30 | 3310 | 6967 |
| 10M-chunk | 55.75 (55.56-60.09) | 179,377 | 43 | 3022 | 476 |
| 10M-chunk-chan | 51.54 (50.72-57.02) | 194,029 | 46 | 3027 | 3640 |
| 10M-row | 79.30 (77.37-96.04) | 126,108 | 30 | 3022 | 3664 |
| 10M-arrow-122880 | 24.29 (24.01-30.23) | 411,632 | 98 | 4540 | 454 |
| 10M-arrow-2048 | 39.92 (37.88-43.72) | 250,470 | 59 | 3195 | 741 |
| 10M-2GB-app | 89.10 (81.77-102.85) | 112,234 | 27 | 2094 | 3803 |
| 10M-2GB-chunk | 56.48 (54.59-64.48) | 177,039 | 42 | 1926 | 476 |
| 10M-2GB-chunk-chan | 58.20 (53.39-61.37) | 171,819 | 41 | 1981 | 3640 |
| 10M-2GB-arrow (122880) | 22.16 (21.88-25.25) | 451,276 | 107 | 2362 | 454 |

All [measured]. Reading it [judgement]:

- Hand-off dominates. The generator alone makes ~1.1-1.3M rows/s; the Appender makes ~110k, the chunk
  table function ~180k, the row table function ~125k, Arrow ~340-450k. The costs are per-value Go-to-DuckDB writes
  (30 values per row), not DuckDB's storage.
- Arrow with big batches is 2 to 4 times faster than the others, but uses the most memory (4.5 GB RSS at 10M with
  122,880-row batches vs about 3.0-3.3 GB for the others) and cancels slowly (see below). 2048-row batches cost about 1.5x more time.
- The second goroutine through a channel is a mild win (10-15%) for the Appender and chunk function, because
  generation overlaps the write. Real readers (XML parsing) will make this gap bigger. The baseline with a channel is slower than without (extra allocation per batch).
- Memory: all mechanisms end with about 3 GB RSS at 10M rows (default limit), the in-memory table's size.
  Go's own heap stays small for chunk/arrow (alloc total 450-750 MiB); the Appender's per-row boxing allocates ~3.8 GB total over the run (garbage, not retained).
- `memory_limit=2GB` with a temp directory: all four mechanisms completed 10M rows without error, RSS about 1.9-2.4 GB.
  It did spill: on one extra chunk run the temp directory peaked at about 790 MiB. [measured]
  Wall time was the same as without the limit.

## Behaviour questions

**Error mid-stream (fail after 500,000 rows).** [measured]
- Appender: `AppendRow` itself never failed; the error is the caller's. The rows already handed over are in the table:
  409,600 rows were already visible from another connection before `Close` (DuckDB auto-flushes full 200-chunk groups, so a failed load
  leaves a partial table). Calling `Close` then commits all 500,000 appended rows; calling `Clear()` first then `Close` leaves
  409,600 (only what was already auto-flushed). So there is no all-or-nothing behaviour unless the caller wraps it in a transaction
  (not tested here) or drops the table itself. [source: `appender.go` `Clear`, `appendDataChunk`; the 409,600 figure is measured.]
- Table function (chunk and row, also via channel) and Arrow: the Go error comes back from `CREATE TABLE AS` (as
  `Invalid Input Error: injected failure`; Arrow as `arrow_scan: get_next failed(): injected failure`) and the table does not exist afterwards. All-or-nothing.
  [source: `table_udf_callback` calls `FunctionSetError`.]

**Context cancellation (cancel after 1 s of a 10M run).** [measured]
- Appender: the binding gives `AppendRow` no context; only `FlushWithCancel` / `CloseWithCancel` take one. A loop that does not check
  `ctx` itself ignored the cancel and ran to completion (3M-row run: returned 21.7 s after cancel). A loop that checks `ctx` per batch stopped and returned 0.48 s after cancel (that is mostly the final close/flush); 141,312 rows had been appended.
- Chunk function: returned 0.07 s after cancel, error `context canceled` / `INTERRUPT Error`; no table. Row function: 0.05 s. Chunk via channel: 0.06 s.
- Arrow: depends on batch size, because DuckDB only checks for interrupt between batches, and the batch is built inside the Go callback:
  122,880 rows: 4.27 s; 16,384: 0.64 s; 2048: 0.19 s. No table left.
- A callback blocked in a channel receive delays cancellation by exactly that long: with a 5 s producer stall the call returned 4.99 s after cancel. [measured]
  To cancel promptly the callback needs its own `select` on a context or stop channel. (`BindArgumentsContext` gives the bind callback a ctx.) [source: `udfBindTyped`]

**Which thread runs the table function callback; any warning about blocking?**
- It runs on a DuckDB-owned thread, called from C through a cgo export (`table_udf_callback` in `table_udf.go`), not on the goroutine
  that called `ExecContext`. [measured: the callback's OS thread id differed from the thread the calling goroutine was locked to; source: `//export table_udf_callback`.]
  With the wrappers (`RowTableFunction`, `ChunkTableFunction`) `MaxThreads` is 1, so calls are sequential, though not necessarily always the same thread (I saw one thread in a 3M-row run). [source: `table_source.go`]
- No documentation or test in the binding warns about blocking in the callback or mentions threads other than the parallelism comments. (grep of `table_udf.go`, `table_source.go`, `table_udf_test.go`, `README.md`.)
- A callback that blocks on a channel for 2 s caused no problem: the 1M chunk and row runs with a 2 s stall at row 100,000 completed with the correct count. The only cost
  is cancellation latency (above), and that a blocked callback holds a DuckDB worker thread. [measured]

**What bind needs.** [source: `table_udf.go` `udfBindTyped`, `table_source.go`]
- `BindArguments` (or `BindArgumentsContext`) must return the source, and `ColumnInfos()` is called right then: a name and a non-nil `TypeInfo` for every column, in order. A nil type is a bind error. `Cardinality()` is optional (nil is fine).
  No row can be produced before this, so the schema must be known before `CREATE TABLE AS` runs. For XMLA that means reading the rowset schema (or the first response) before issuing the statement. `Init()` runs after bind; rows are only requested after it.
- Projection pushdown is on by default: columns the query does not select are skipped silently by `SetValue`.

## Surprises

- Appender and table-function per-value writes are slow: ~4 to 9 microseconds per 30-column row, so 110k to 180k rows/s on this machine, which is far below
  what a parser can produce. Arrow with large batches is about 3x faster, at the price of memory and coarse cancellation.
- There is no public way to append a whole DataChunk through the Appender, so the "chunk at a time appender" path does not exist.
- A failed Appender load leaves a partial table (409,600 rows) with no error from `AppendRow` itself; failed `CREATE TABLE AS` leaves nothing.
- `asyncpreemptoff=1` makes no visible difference here: 1M runs with and without it were within noise (gen 0.85 vs 0.94 s, app 8.1 vs 7.6, chunk 4.8 vs 4.9, arrow 2.5 vs 2.8). [measured, single runs]
  Early one-off 200k Arrow runs ranged 1.2 to 4.4 s on the busy machine, so single runs on this host are noisy; use the medians.
- Wall times are from a shared machine; 3 runs only. The spread column is the honest error bar.

## Files

- `gen.go` row generator and DDL; `feed.go` direct and channel row sources; `main.go` flags, verification, appender;
  `tablefunc.go` chunk/row table functions; `arrowmech.go` Arrow reader; `run.sh` the benchmark matrix; `results.jsonl` raw output (one JSON line per run).
- Build: `go build -tags duckdb_arrow -o spike .` Run: `GODEBUG=asyncpreemptoff=1 ./spike -mech chunk -rows 1000000`.
  Flags for the behaviour tests: `-fail N`, `-failclear`, `-cancel 1s`, `-nocheck`, `-stallat N -stallfor 2s`, `-tid`.
