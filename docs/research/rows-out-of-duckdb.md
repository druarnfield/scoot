# What is the fastest way to get rows out of an extract table into Go?

Issue #156, on map #152. The write path on a driver reads the extract table out of the embedded DuckDB in Go and hands rows to a `microsoft/go-mssqldb` bulk copy. This compares what `duckdb-go` v2 offers for that read.

Every claim carries one of three labels:

- **[measured]**: by the spike on this branch, `spikes/rows-out-of-duckdb/` (its README says exactly what ran, on what machine and under what load).
- **[source]**: read in a primary source, cited by file and line or URL. Binding files are in `duckdb-go/v2@v2.20001.0` and `duckdb-go-bindings@v0.20001.0`, the versions in `go.mod` (`go list -m -f '{{.Dir}}' github.com/duckdb/duckdb-go/v2`).
- **[inference]**: my reading, not tested.

## Answer

1. **Turning DuckDB values into Go values is not the bottleneck; boxing them into the `[]any` row a bulk copy takes is.** On one reader, the mechanisms that only decode values ran from about 170,000 rows a second (`database/sql`) to about 1,400,000 (the C API read in place). Once each row also had to become the `[]any` that go-mssqldb's `AddRow` takes, every mechanism landed between about 90,000 and 250,000 rows a second, at a floor of about 41 allocations and 630 heap bytes a row for 29 columns. [measured]
2. **The binding's every query result is materialized whole before the first row comes back.** `database/sql`, the driver's own rows and the Arrow reader all go through `duckdb_pending_prepared`, not the streaming variant. At 5,000,000 rows the process went from 1,813 MiB after building the table to 3,838 MiB peak reading it; a streaming result read the same rows at 1,915 MiB peak. Slicing does not avoid this: 8 readers over the same table also peaked at 3,832 MiB. [measured; source below]
3. **Parallel readers over rowid slices work and help once the row is built.** DuckDB pushes the `rowid` range into the table scan, and separate connections read at once with no lock in the binding. With the bulk row built, 4 to 8 connections reached about 200,000 to 400,000 rows a second against 120,000 to 250,000 on one. [measured; source below]
4. **Arrow is not worth its build tag for this.** It decodes about 2.5 times faster than `database/sql` and allocates almost nothing, but it gives no gain over the C API read, and once the bulk row is built it is no faster than the others (about 174,000 rows a second on one reader). [measured]

**Recommendation** [inference]: read with the driver's `Rows.Next` under `sql.Conn.Raw` (no build tag, no unsafe code, 124,000 rows a second a reader with the bulk row built), over several rowid slices at once. Bound the memory a materialized result costs by cutting the extract into many small slices that each connection reads in turn, not one large slice per connection. Keep the C API chunk reader (about 2 times the driver's rate with the bulk row) as the step to take if #160 shows the Go read, not SQL Server, sets the rate. None of this is fast or slow until it stands beside the bulk copy's own rate; #160 measures that.

How well this is supported: the source findings are solid. The rates come from one machine that other sessions were loading (1-minute load 2.6 to 24.6), with three runs of each configuration and a wide spread in some. Read the rates as rough, and a difference under about 1.5 times as not shown. No SQL Server was involved.

## The mechanisms

### `database/sql` rows

- **Path.** `Conn.QueryContext` → `Stmt.QueryContext` (statement.go:755-775) → `executeBound` (statement.go:843-866), which calls `mapping.PendingPrepared` then `mapping.ExecutePending`. `rows.Next` (rows.go:59-92) then calls `mapping.FetchChunk` once per 2,048-row chunk and a getter per value. [source]
- **Materialized.** `PendingPrepared` wraps `duckdb_pending_prepared` (duckdb-go-bindings prepared.go:254-261). The C API has a separate `duckdb_pending_prepared_streaming` that "will create a streaming duckdb_result when executed", deprecated since v1.0.0 (duckdb.h:6460-6475, in duckdb-go-bindings `include/`). The binding never calls it, and its `mapping` package does not export it (no match for `Streaming` in mapping/mapping.go). So `QueryContext` returns only after the whole result exists. [source] Measured: first row after 1.5 to 2 s on 2,000,000 rows; peak RSS about the table's size again (771 → 1,590 MiB). [measured]
- **Allocations.** About 49 a row for 29 columns, 754 heap bytes a row. [measured] Every non-NULL value is boxed into a `driver.Value`; a VARCHAR is copied with `strings.Clone`, a BLOB with `[]byte(...)` (vector_getters.go:187-193), and `database/sql` clones a `[]byte` again when scanning into `*any` (Go 1.27.5 `src/database/sql/convert.go:289-293`). [source]
- **Rate.** About 168,000 rows a second decoding only; about 87,000 with the bulk row. [measured]

### The driver's own `Rows.Next`, under `sql.Conn.Raw`

- The same `rows` type, called directly with a reused `[]driver.Value`. It skips `database/sql`'s `convertAssign` and its locking, and nothing else. [source: rows.go:59-92]
- About 47 allocations a row; about 173,000 rows a second decoding only, about 124,000 with the bulk row (58,000 to 144,000 across runs). [measured]
- Same materialized result as above. [source]

### Arrow (`-tags duckdb_arrow`)

- **Build tag and dependency.** `arrow.go` and `arrowmapping/` in the binding, and `arrow.go` in duckdb-go-bindings, all start with `//go:build duckdb_arrow` [source]. The README says the Arrow interface "is a heavy dependency" and is opt-in from v2 (README.md:138-142) [source]. `arrow.go` imports `github.com/apache/arrow-go/v18` `arrow`, `array` and `cdata` and is itself a cgo file [source]. `go.mod` already lists `arrow-go/v18 v18.5.2` as indirect, so the module is downloaded either way; the tag decides whether it is compiled in [source: go.mod; inference on the effect].
- **Path.** `Arrow.QueryContext` (arrow.go:96-113) runs the same `Conn.QueryContext`, so the result is the same materialized one, then wraps it. Its `Next` (arrow.go:251-286) fetches one DuckDB chunk and converts it with `DataChunkToArrowArray`, so a record batch is one 2,048-row chunk. It checks the context before each batch. [source]
- **Types.** VARCHAR → `utf8`, BLOB → `binary`, DECIMAL(18,4) → `decimal(18,4)`, DECIMAL(38,10) → `decimal(38,10)`, HUGEINT → `decimal(38,0)`, TIMESTAMP → `timestamp[us]`, DATE → `date32`. [measured: `spikes/rows-out-of-duckdb/types.txt`]
- 0.1 allocations a row, about 400,000 rows a second decoding only, about 174,000 with the bulk row. [measured] The first try at the bulk row was much slower (about 63,000 rows a second at 200,000 rows) because arrow-go's `Decimal128.ToString` goes through `math/big` for every value (CPU profile); the reported runs format decimals with the same int64 code as the C API reader. [measured]

### A data-chunk level read

- **What the binding exposes.** `DataChunk` and `Vector` are public, but only a UDF's callbacks are ever given one; nothing hands a query result's chunks to the caller (`rows.chunk` is private, rows.go:20). The only typed in-place view is `VectorView`, for VARCHAR only (vector_view.go:9-12, 65). [source]
- **What it allows.** `duckdb.WithNativeConnection` hands the raw `duckdb_connection` to a callback, for a caller that owns the `driver.Conn`, such as inside `sql.Conn.Raw` (connection.go:50-70). The `mapping` package re-exports the C API: `Query`, `FetchChunk`, `DataChunkGetVector`, `VectorGetData`, `VectorGetValidity` (mapping/mapping.go:337, 607-619, 794). With those, Go reads each vector's memory in place: a BIGINT column is an `int64` array, the validity mask a bitmap, a VARCHAR a 16-byte `duckdb_string_t` whose layout (length, then 12 inline bytes or a prefix and a pointer) is in the public header (duckdb.h:122-138). [source] The binding's own getters read it the same way, and note that the 12-byte inline length "is not exposed via the C API and could change" (vector_getters.go:19-25). [source]
- **Streaming.** `duckdb-go-bindings` does export `PendingPreparedStreaming` (prepared.go:263-271, marked deprecated), and the handle types in `mapping` are aliases of the bindings' types (mapping.go:256-276), so a native-connection reader can make a streaming result too. [source] The spike did: `ResultIsStreaming` was true and `duckdb_fetch_chunk` read it. [measured]
- **Rate.** The materialized C API read: about 1,440,000 rows a second, no allocations at all, decoding only; about 249,000 with the bulk row. The streaming one: about 1,050,000 and 198,000, with the first row after 0.03 s instead of about 1 s. At 5,000,000 rows: 1,154,000 against 1,129,000 rows a second, peak RSS 3,838 against 1,915 MiB. [measured] Whether streaming is slower or only noisier is not shown at this load.
- **Cost of it** [inference]: `unsafe` code that depends on DuckDB's physical layouts (DECIMAL's internal type by width, HUGEINT as two 64-bit halves, string_t), one function per type, and a deprecated C API function for streaming. The rest of scoot touches none of that.

### A Go scalar function as a sink

- Not in the ticket's list, but the binding's only public chunk read of table data: `SELECT count(*) FROM extract WHERE sink(<columns>)` with a `ChunkContextExecutor`. DuckDB runs it on its own threads, several at once (the comment in `internal/duck/rows.go` on the scalar UDF binder, and the binding's `setCtx` race it describes). Values reach Go one at a time through `chunk.GetValue`, boxed (chunk_iterator_state.go:56-70, "Could likely be replaced with a vectorized getter function"). [source]
- About 286,000 rows a second decoding only, 223,000 with the bulk row, 47 allocations a row; peak RSS stayed at the table's size (802 MiB) because no result is materialized. [measured]
- [inference] Its rows come in an order DuckDB chooses, on DuckDB threads, with no way to slow DuckDB down but blocking the callback. Feeding a bulk copy from it means a queue between DuckDB's threads and the bulk copy's goroutines; it is the mirror image of the SSAS table function (ADR 0010) and has the same cancel caveat. Not recommended over slices on connections, which give the same parallelism in the open.

## Parallel readers over rowid slices

- **The filter reaches the scan.** `EXPLAIN SELECT … WHERE rowid >= 250000 AND rowid < 500000` on a 1,000,000-row table plans a `Seq Scan` whose `Filters:` line holds the rowid range, estimated at about 200,000 rows. [measured: spike `-explain`] The load stage cuts slices this way today (`internal/pipelinerun/run.go:712`). [source]
- **Several connections at once.** Each `Conn` is its own `duckdb_connection` from the shared database; the connector's only mutex guards connecting and closing (duckdb.go:48-56, 112-121). [source] Four and eight readers ran at once in the spike and every run's checksum matched. [measured]
- **Rates, 2,000,000 rows, bulk row built** (median of 3, min-max) [measured]:

| Readers | Driver `Rows.Next` | C API, materialized | Arrow |
|---|---|---|---|
| 1 | 124,000 (58,000-144,000) | 249,000 (127,000-262,000) | 174,000 (157,000-182,000) |
| 4 | 202,000 (196,000-237,000) | 393,000 (344,000-635,000) | 359,000 (341,000-376,000) |
| 8 | 338,000 (120,000-386,000) | 394,000 (377,000-425,000) | 196,000 (114,000-528,000) |

- Decoding only, the C API read was no faster with slices (1 reader 1,445,000, 4 readers 623,000, 8 readers 771,000 rows a second at 2,000,000 rows; 1,262,000 with 8 at 5,000,000). [measured] [inference] With nothing to do per value, the read is bound by DuckDB materializing the result on its shared thread pool, and slicing only splits that work; slices pay off once each row has work in Go to spread over goroutines.
- **Memory.** Every reader's result is a copy of its slice, so the slices together hold the whole table again, however many there are: 3,832 MiB peak with 8 readers at 5,000,000 rows, as with one. [measured] [inference] A connection that reads many small slices in turn holds one slice's copy at a time: memory follows connections × slice size, not the table. Whether a materialized result spills under DuckDB's memory limit was not tested.

## How typed values arrive

Through `database/sql` or the driver's rows [measured: `types.txt`; source: rows.go:99-162, vector_getters.go]:

| DuckDB | Go value | Cost |
|---|---|---|
| VARCHAR | `string`, copied (`strings.Clone`) | One allocation |
| BLOB | `[]byte`, copied; copied again by `database/sql` into `*any` | One or two |
| DOUBLE, BIGINT, INTEGER, SMALLINT, BOOLEAN | `float64`, `int64`, `int32`, `int16`, `bool` | Boxing |
| DECIMAL(w,s) | `duckdb.Decimal{Width, Scale, Value *big.Int}`, whatever the width (vector_getters.go:235-254; types.go:739-743) | A `big.Int` and boxing |
| HUGEINT | `*big.Int` (vector_getters.go:144-147) | A `big.Int` |
| TIMESTAMP | `time.Time` in UTC, from microseconds (vector_getters.go:47-71) | Boxing |
| DATE | `time.Time` at midnight UTC | Boxing |

Through Arrow they arrive as typed arrays (above) and through the C API as the raw physical values: a DECIMAL as int16, int32, int64 or a 128-bit integer by width, with the scale from the logical type. [source: bindings `DecimalInternalType`, logical_type.go:128]

**What go-mssqldb wants** [source: `bulkcopy.go` on go-mssqldb's `main` branch, https://raw.githubusercontent.com/microsoft/go-mssqldb/main/bulkcopy.go, read through a fetch tool; go-mssqldb is not in scoot's `go.mod`, so no pinned version was read]: `AddRow(row []interface{})`; a decimal or numeric column takes an `int`, `int8` … `int64`, `float32`, `float64` or `string`, not a `big.Int`; a `datetime2` column takes `time.Time` or `string`; a binary column takes only `[]byte`; a `driver.Valuer` is converted first. [inference] So a DuckDB DECIMAL or HUGEINT goes to the bulk copy as text (a float loses digits), and `duckdb.Decimal.String()` (types.go:754) or a hand formatter has to make it. That conversion is part of the bulk-row cost measured above; it is the same for every read mechanism.

## Things that need a decision elsewhere

- **Memory of the load stage** (#167) [inference]: with the extension today, it is the extension that reads the extract table. A Go read through any public binding path holds a second copy of what it reads until the slice's result is closed. Small slices read in turn bound it; streaming through the deprecated C API removes it.
- **One atomic insert per slice** [inference]: the step 1 spec makes each slice one bulk `INSERT` on its own connection (`docs/specs/step-1-engine-cli.md:407`). A bulk copy in Go can take its rows from several DuckDB queries one after another, so a connection's share of the load can be one bulk copy fed by many small slices, if the write design wants that.
- **Context and cancel** [source]: `QueryContext` interrupts DuckDB on cancel only while the statement runs (statement.go:755-775, context.go:77-107); afterwards the driver's `rows.Next` takes no context. `database/sql` closes its rows when the context ends; a `Raw` or C API reader must check the context itself between chunks. Not measured.

## Sources

- duckdb-go v2.20001.0: `rows.go`, `statement.go`, `connection.go`, `duckdb.go`, `context.go`, `arrow.go`, `arrowmapping/arrow_mapping.go`, `data_chunk.go`, `vector.go`, `vector_view.go`, `vector_getters.go`, `chunk_iterator_state.go`, `types.go`, `mapping/mapping.go`, `README.md`.
- duckdb-go-bindings v0.20001.0: `prepared.go`, `query.go`, `handles.go`, `logical_type.go`, `arrow.go`, `include/duckdb.h`.
- DuckDB C API reference, https://duckdb.org/docs/2.0/clients/c/api.html: `duckdb_stream_fetch_chunk` and `duckdb_result_is_streaming` deprecated since v1.0.0 and "scheduled for removal"; `duckdb_fetch_chunk` not deprecated.
- Go 1.27.5 `src/database/sql/convert.go`.
- go-mssqldb `bulkcopy.go`, `main` branch (above).
- In the repo: `internal/duck/`, `internal/pipelinerun/run.go` and `slices.go`, ADRs 0010 and 0011, `docs/specs/step-1-engine-cli.md` section on the load, `docs/maintainers/benchmarks.md`, and the earlier spike `spikes/xmla-rows-into-duckdb/README.md` on `spike/xmla-rows-into-duckdb` (the opposite direction, same binding and machine).
