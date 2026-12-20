# What go-mssqldb's bulk copy offers, and where its limits are

Research for [issue #154](https://github.com/druarnfield/scoot/issues/154), on the map [#152](https://github.com/druarnfield/scoot/issues/152). Reading only. Nothing here was run against a database. The only code run was two small Go programs that do arithmetic: one checks the driver's time-scale divisors, the other checks how Go treats an empty `[]byte`. Neither touched a driver or a server.

Every claim carries one of three labels:

- **[source]**: read in source code, with the file and line.
- **[docs]**: read in documentation, an issue or a pull request, with the URL.
- **[inference]**: my own reasoning from the two above. Nobody has checked it.

## Answer

**go-mssqldb's bulk copy can carry every type scoot loads, and it sends the same TDS bulk-load stream the extension sends. Swapping it in as it stands would change one class of value, and it would remove some safety nets the extension has.**

1. **`varchar` / `char` in a collation that is not UTF-8 is the only value that would change, and it changes silently.** The driver sends a Go string's UTF-8 bytes as they are, labelled with the column's own code-page type, so any non-ASCII character lands as mojibake. The extension sends UTF-16 instead, and the server converts it. The driver has no option to change this. Fixing it means a fork or upstream patch, or scoot transcoding the strings itself.
2. **Narrowing a timestamp truncates where the extension rounds.** This matters only when a DuckDB value carries more fractional digits than the target `datetime2(n)` or `time(n)` holds. A target derived from its source never has that, but a column override can (see "Value differences").
3. **Where the extension refuses a value, the driver loads something else without an error.** Dates outside 0001–9999 are clamped to the boundary. Integers too big for the column wrap around (open issue #491). A NULL in a `NOT NULL` fixed-length column throws the row out of step and can store garbage (open issue #476). Scoot's check before writing (ADR 0002) already rejects every one of these before a byte is sent, so the check becomes load-bearing rather than belt-and-braces.
4. **Some Go types must be converted before they are sent:**
   - `int8`, `int16` and `uint8` are refused with an error, so widen them to `int64`.
   - `duckdb.Decimal` is refused, so send it as its string.
   - A DuckDB UUID must be wrapped in `mssql.UniqueIdentifier`. Sent as raw bytes, it lands with its first three groups byte-swapped, a different value and no error.
5. **Transactions, options and failure behave like any `INSERT BULK`.**
   - A bulk copy prepared on a `Tx` runs inside that transaction.
   - Without one, a copy is one batch that commits at the end or not at all.
   - `RowsPerBatch` and `KilobytesPerBatch` are hints. They do not split the load.
   - `Tablock` gives a heap the bulk-update lock that lets several connections load it in parallel. It is also one of the conditions for minimal logging.
6. **Rows go one at a time.** Through `database/sql` that means one `Stmt.Exec` per row, each converting its arguments. The `*mssql.Bulk` API, reached through `sql.Conn.Raw`, skips `database/sql` but is still one `AddRow` call per row. Rows stream out in packets (4,096 bytes by default), so nothing larger than one row and one packet is held.
7. **Cancelling mid-copy is up to the caller.** `AddRow` never checks a context. A failed or abandoned copy leaves the connection in the middle of a bulk-load message, and only discarding that connection is safe.
8. **SQL Server 2017 and 2019 are tested on every pull request,** in the project's CI matrix. Releases have come every one to three months in 2026. Use v1.10.0 or later: before it, `time(n)` with n < 7 failed in bulk copy. v1.11.0 or later also quotes the table name.

How well this is supported: the type paths, options, transaction wiring and buffering come straight from the driver source. Its known bugs come from its issue tracker, whose reports include reproductions. How SQL Server treats what the driver sends (over-length values, NaN, a cancel at `Done`) is inference, and so is anything about speed. The measured rate is #160.

## Sources

- **go-mssqldb**, <https://github.com/microsoft/go-mssqldb>, read at commit `97760b19de8c57ba590c99b1df1e9496ac8fe2c1` on `main`, which is one commit past the `v1.12.0` tag. That one commit changes only the text parsing of `UniqueIdentifier`. Line numbers below are for this commit. Files read: `bulkcopy.go`, `bulkcopy_sql.go`, `types.go`, `tds.go`, `buf.go`, `net.go`, `mssql.go`, `mssql_go19.go`, `token.go`, `uniqueidentifier.go`, `internal/decimal/decimal.go`, `error.go`, `msdsn/conn_str.go`, `bulkcopy_test.go`, `bulkimport_example_test.go`, `README.md`, `CHANGELOG.md`, `.github/workflows/pr-validation.yml`, `appveyor.yml`.
- **The `mssql` extension**, `hugr-lab/mssql-extension` at tag `v0.3.0` (`bfd347ffa89dc520eb0fb82c857b3c7af12673dc`), the version scoot pins. It is read only to compare value encoding with the driver.
- **duckdb-go** `v2.20001.0`, the version in scoot's `go.mod`, read from the module cache. It shows which Go types the rows arrive as.
- **Go's `database/sql`** (go1.27.5): `src/database/sql/ctxutil.go` and `sql.go`, plus the `Stmt` documentation at <https://pkg.go.dev/database/sql#Stmt>.
- **Microsoft documentation:**
  - [MS-TDS 2.2.6.1 Bulk Load BCP](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-tds/ab4a7d62-cd1f-4db1-b67d-ecae58f493e3)
  - [BULK INSERT (Transact-SQL)](https://learn.microsoft.com/en-us/sql/t-sql/statements/bulk-insert-transact-sql)
  - [Prerequisites for minimal logging in bulk import](https://learn.microsoft.com/en-us/sql/relational-databases/import-export/prerequisites-for-minimal-logging-in-bulk-import)
  - [Transaction locking and row versioning guide, "Bulk update locks"](https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-transaction-locking-and-row-versioning-guide)
- **Issues and pull requests** on `microsoft/go-mssqldb` and on its upstream `denisenkom/go-mssqldb`, cited where used.
- **In this repo:** ADR 0002 (both), ADR 0004, ADR 0008, the step 1 spec (type mapping, check before writing, load stage), `docs/maintainers/step-1-build-notes.md`, `internal/mssql/server.go`, and the parallel-writes spike README on `origin/spike/parallel-writes`, which measured the extension only.

## How a bulk copy works in the driver

There are two entry points, and both end in the same `*mssql.Bulk`:

- **`mssql.CopyIn(table, opts, cols...)`** returns a pseudo-statement string that starts `INSERTBULK` (`bulkcopy_sql.go:70-81`). `Conn.PrepareContext` recognises that prefix and builds a `copyin` statement (`mssql.go:1317-1323`). Each `stmt.Exec(row...)` calls `Bulk.AddRow`. A final `stmt.Exec()` with no arguments calls `Bulk.Done` and returns the row count (`bulkcopy_sql.go:91-113`). **[source]**
- **`(*mssql.Conn).CreateBulkContext(ctx, table, cols)`**, then `AddRow([]interface{})` per row, then `Done()` (`bulkcopy.go:56-66`, `181-206`, `238-264`). From `database/sql` this is reached through `sql.Conn.Raw`. **[source]**

On the first row, the driver works out the target's columns and starts the load (`bulkcopy.go:68-177`, `302-364`): **[source]**

1. It runs `SET FMTONLY ON`, then `select * from <table> SET FMTONLY OFF`, and reads the column metadata. A deferred `SET FMTONLY OFF` covers the failure path, which was a bug fixed in #278.
2. It matches each requested column by exact, case-sensitive name (`bulkcopy.go:79-83`). An unknown name is an error.
3. It sends `INSERT BULK <quoted table> (<col> <declared type>, …) WITH (…)`. The declared type comes from the server's own metadata (`makeDecl`).
4. It opens a TDS packet of type 0x07 (`packBulkLoadBCP`) and writes `COLMETADATA`.

After that:

- **Each row** is encoded by `makeRowData`, which calls `makeParam` per value and then the column's writer, and is written into the session's packet buffer (`bulkcopy.go:208-236`).
- **`Done`** writes the `DONE` token, finishes the packet, and only then reads the server's reply (`bulkcopy.go:243-263`).

This is the stream MS-TDS 2.2.6.1 defines: COLMETADATA, then ROW tokens, then DONE **[docs]**. The driver applies the two type rules that page states. XML is sent as `nvarchar` (`bulkcopy.go:86-92`). A UDT is sent as `varbinary` (`bulkcopy.go:94-97`). **[source]**

The extension sends an `INSERT BULK` and the same kind of stream (`src/copy/bulk_load_session.cpp:42-100`) **[source]**. The two clients differ in how they encode values, not in which server operation they drive.

## Types: which SQL Server types, from which Go types

`makeParam` (`bulkcopy.go:366-708`) switches on the **destination column's** TDS type, then on the Go type of the value.

Through `database/sql`, each argument first passes `Conn.CheckNamedValue` → `convertInputParameter` (`mssql_go19.go:52-100`, `102-158`):

- `int`, `int8`, `int16`, `int32`, `int64`, `byte` and `float32` pass through unchanged, and so does any `driver.Valuer`.
- Everything else goes through `driver.DefaultParameterConverter`.

`makeParam` itself unwraps a `driver.Valuer` (`bulkcopy.go:376-386`). **[source]**

DuckDB's Go driver hands scoot these Go types (duckdb-go `rows.go:105-160`, `vector_getters.go`) **[source]**:

- `BOOLEAN` → `bool`
- `TINYINT` → `int8`, `SMALLINT` → `int16`, `INTEGER` → `int32`, `BIGINT` → `int64`, `UTINYINT` → `uint8`
- `FLOAT` → `float32`, `DOUBLE` → `float64`
- `VARCHAR` → `string`, `BLOB` → `[]byte`
- `DECIMAL` → `duckdb.Decimal`
- `UUID` → `[]byte` in RFC 4122 big-endian order (`types.go:130-137`)
- `DATE`, `TIME`, `TIMESTAMP` and `TIMESTAMPTZ` → `time.Time` in UTC (`vector_getters.go:66-110`)

| Target type (scoot) | What the driver accepts | What it sends | Notes |
|---|---|---|---|
| `bigint` | `int`, `int32`, `int64`, `float32`, `float64` | 8 little-endian bytes | **[source]** `bulkcopy.go:395-423`. A float is cut toward zero (`int64(val)`); the driver's own test expects `1234.56` to land as `1234` (`bulkcopy_test.go`, `test_intf`). |
| `int`, `smallint`, `tinyint` | The same, **not** `int8`, `int16`, `uint8` | The value's low 4, 2 or 1 bytes | **[source]** `bulkcopy.go:398-422`: an `int16` from DuckDB `SMALLINT` fails with `invalid type for int column`. There is no range check: an out-of-range value wraps silently, open issue [#491](https://github.com/microsoft/go-mssqldb/issues/491), fix in open PR [#492](https://github.com/microsoft/go-mssqldb/pull/492) **[docs]**. |
| `decimal(p,s)`, `decimal(38,s)` | `int*`, `float32`/`float64`, `string`; `shopspring/decimal` as a `Valuer` | Sign byte and magnitude, 4/8/12/16 bytes by precision | **[source]** `bulkcopy.go:622-684`; `internal/decimal/decimal.go:183-233`. **A string is exact:** a string with more fractional digits than the column's scale is an error, not rounded (`decimal.go:205-207`), and `-0.00` is sent as positive zero (`decimal.go:229`). A float is rounded to the scale (`decimal.go:123-157`; the driver's test expects `1234.0001` into `decimal(18,0)` to land as `1234`). Precision is checked only against the 16-byte buffer, not against p. `duckdb.Decimal` is not a `Valuer`, so it is refused unless converted. Its `String()` gives a plain decimal string with no exponent (duckdb-go `types.go:754-782`). |
| `float` | `float32`, `float64`, `int`, `int64` | `math.Float64bits`, 8 bytes | **[source]** `bulkcopy.go:424-447`. The value's bits are sent as they are, so **−0 and subnormals keep their bits**. NaN and ±Inf are sent too. What the server does with them is unverified **[inference]**; scoot's check refuses them anyway. |
| `real` | Same | `math.Float32bits(float32(v))`, 4 bytes | **[source]** A DuckDB `FLOAT` (`float32`) widened to `float64` and back is exact **[inference]**. |
| `nvarchar(n)`, `nvarchar(max)`, `nchar(n)` | `string`; also `int*` (as decimal text) and `[]byte` (sent as raw UTF-16!) | `str2ucs2`: UTF-16LE | **[source]** `bulkcopy.go:448-469`; `tds.go:612-620` (`utf16.Encode([]rune(s))`). Characters above U+FFFF become surrogate pairs. Invalid UTF-8 becomes U+FFFD, which cannot arise from a DuckDB `VARCHAR` **[inference]**. Over 8,000 bytes, or `max`, goes as PLP in **one chunk** holding the whole value (`types.go:233-237`, `791-813`). |
| `varchar(n)`, `varchar(max)`, `char(n)` | `string`, `[]byte`, `int*` | **`[]byte(val)`, the Go string's UTF-8 bytes, unconverted** | **[source]** `bulkcopy.go:471-491`. The column is declared with its own collation (`types.go:248-252`), so the server reads the UTF-8 bytes as that code page. **Any non-ASCII character in a non-UTF-8 collation lands as different text, with no error.** Reported in [#220](https://github.com/microsoft/go-mssqldb/issues/220) (open, 2024) and upstream [denisenkom#574](https://github.com/denisenkom/go-mssqldb/issues/574) (open) **[docs]**. Correct for a `_UTF8` collation **[inference]**. |
| `varbinary(n)`, `varbinary(max)`, `binary(n)` | `[]byte` only | The bytes; PLP in one chunk for `max` | **[source]** `bulkcopy.go:685-693`. A typed nil `[]byte` passes the `val == nil` test and then goes out as NULL (`types.go:545-548`, `792-795`) **[source, inference on the consequence]**. duckdb-go returns a non-nil empty slice for an empty `BLOB` (`vector_getters.go:187-193`), so an empty value stays empty **[source + local check of Go's `[]byte("")`]**. |
| `uniqueidentifier` | `[]byte` only, or `mssql.UniqueIdentifier` (a `Valuer`) | The 16 bytes as given, in SQL Server's mixed-endian wire order | **[source]** `bulkcopy.go:694-702`; `types.go:491-510`; `uniqueidentifier.go:47-62`. `UniqueIdentifier.Value()` reverses the first three groups into wire order. **Raw RFC-order bytes, which DuckDB gives, would land as a different GUID** unless the connection sets `guid conversion=true` (`msdsn/conn_str.go:90`, `653-663`). Wrap the bytes **or** set the option, not both **[inference]**. A `[]byte` that is not 16 long panics in `writeGuidType` (`types.go:492-494`) **[source]**. |
| `bit` | `bool` only (by reflection) | 1 byte | **[source]** `bulkcopy.go:493-503`. |
| `date` | `time.Time`, or a string `2006-01-02` | 3-byte day count from 0001-01-01 | **[source]** `bulkcopy.go:536-551`; `types.go:968-975`, `1081-1097`. Year 1 is day 0 and 9999-12-31 is the maximum. It uses the value's own wall-clock date. **A date before year 1 is clamped to 0001-01-01 and one after 9999 to 9999-12-31, with no error.** |
| `datetime2(n)`, `datetime2(6)` | `time.Time`, or a string in `2006-01-02 15:04:05.999999999Z07:00` | Time of day at scale n, then 3-byte date | **[source]** `bulkcopy.go:504-519`; `types.go:1005-1022`, `1038-1048`. It uses the value's wall clock in its own `Location`, not UTC; DuckDB values are already UTC. **Fractional digits beyond n are truncated** (integer division, `types.go:1007`). A local run of the divisor arithmetic gave exact powers of ten for scales 0–7. The out-of-range clamp is the one `date` has, with 23:59:59.9999999 on the last day. |
| `time(n)`, `time(6)` | `time.Time` (its clock part), or a string | 3–5 bytes at scale n | **[source]** `bulkcopy.go:575-590`. Truncated beyond n. Correct only from **v1.10.0** for n < 7: PR [#346](https://github.com/microsoft/go-mssqldb/pull/346), merged 2026-04-06, fixed both the byte width and the declared scale **[docs]**. |
| `datetimeoffset(6)` | `time.Time`, or a string | UTC time and date, then the offset in minutes from `val.Zone()` | **[source]** `bulkcopy.go:520-535`; `types.go:1060-1075`. A DuckDB `TIMESTAMPTZ` arrives in UTC, so it lands at `+00:00`, as scoot's spec says it should. |
| `datetime` | `time.Time`, or a string | Days since 1900 and 1/300 s ticks, rounded | **[source]** `types.go:303-340`. Silently clamped to 1753-01-01 … 9999-12-31. Midnight rollover fixed in #271 (v1.9.x). |
| `smalldatetime` | `time.Time`, or a string | Days since 1900 and minutes | **[source]** `types.go:284-300`. **Seconds are dropped, not rounded**, where the server rounds to the minute. A date before 1900 becomes 1900-01-01 00:00. No upper bound is checked: `uint16(days)` wraps after 2079-06-06. |
| `money`, `smallmoney` | `string`, `Money[shopspring.Decimal]` | Scaled integer | **[source]** `bulkcopy.go:591-621`. Out-of-range values wrap, per #491 **[docs]**. |

**NULL.** `nil` sends an empty buffer (`bulkcopy.go:388-391`) **[source]**:

- **Variable-length columns** (`intN`, `decimalN`, `nvarchar`, `varbinary`, `datetime2` …) turn that into a proper NULL.
- **Fixed-length columns** (`writeFixedType`, `types.go:180-183`) write nothing. SQL Server describes a `NOT NULL` `int`, `bigint`, `bit`, `real`, `float`, `datetime` … column as a fixed-length type. A `nil` there throws the row out of step: the load fails with error 4815 or 4804, or **commits garbage with no error**, reproduced in open issue [#476](https://github.com/microsoft/go-mssqldb/issues/476), fix in open PR [#490](https://github.com/microsoft/go-mssqldb/pull/490) **[docs]**.
- **For scoot:** the load table's columns are nullable unless an override says `nullable: false`, and the check before writing refuses a NULL in those **[inference from the spec]**.

**Over-length values.** The driver sends each value's actual length (`res.ti.Size = len(res.buffer)`) under a `COLMETADATA` that declares the column's bound **[source]**. Whether the server then errors or truncates is not stated anywhere I read **[inference: most likely an error]**. The extension truncates silently (ADR 0002). Scoot's length check makes this moot.

## The options, and what they do on a heap

`BulkOptions` (`bulkcopy.go:38-46`) has these fields: `CheckConstraints`, `FireTriggers`, `KeepNulls`, `KilobytesPerBatch`, `RowsPerBatch`, `Order` and `Tablock`. Each one becomes a `WITH (…)` clause on the `INSERT BULK` statement (`bulkcopy.go:117-148`) **[source]**. There is **no `BATCHSIZE`**: one `CopyIn` is always one batch.

What each one does, per the `BULK INSERT` reference, which documents the same hints **[docs]**:

- **`TABLOCK`** takes a table-level lock for the whole load. "A table can be loaded concurrently by multiple clients if the table has no indexes and `TABLOCK` is specified."
  - On a rowstore table that lock is the **bulk-update (BU) lock**. The locking guide says BU locks are used when a bulk API (it names SqlBulkCopy, OLEDB fast load and ODBC bulk copy) loads with `TABLOCK` or the `table lock on bulk load` option, and that BU "allow[s] multiple threads to bulk load data concurrently into the same table while preventing other processes that aren't bulk loading data from accessing the table".
  - `TABLOCK` is also a precondition for **minimal logging**. A heap with no indexes has its data pages minimally logged under the `SIMPLE` or `BULK_LOGGED` recovery model, and fully logged under `FULL`. Extent allocations are always logged.
  - These are the same conditions the spike measured for the extension: eight writers each holding BU on the heap.
- **`ROWS_PER_BATCH`**: "Indicates the approximate number of rows". It is an optimiser hint. It does **not** split the load into batches. "By default, all the data in the data file is sent to the server as a single transaction."
- **`KILOBYTES_PER_BATCH`**: "the approximate number of kilobytes", also a hint.
- **`CHECK_CONSTRAINTS`**: without it, `CHECK` and `FOREIGN KEY` constraints are skipped and marked not trusted afterwards. `UNIQUE` and `PRIMARY KEY` are always enforced. Without it, the load also needs `ALTER TABLE` permission **if the table has constraints**. A bare load-table heap has none **[inference]**.
- **`KEEP_NULLS`**: keep NULL rather than apply a column default. The load table has no defaults, so it makes no difference there **[inference]**.
- **`FIRE_TRIGGERS`**: none on a load table.
- **`ORDER`**: ignored when there is no clustered index, so it does nothing on a heap.

The extension sends `TABLOCK` and `ROWS_PER_BATCH`. It also sends `CHECK_CONSTRAINTS`, `FIRE_TRIGGERS` and `KEEP_NULLS` when a catalog `INSERT` asks for statement semantics (`src/copy/bulk_load_session.cpp:42-100`) **[source]**. For scoot's load table, `Tablock: true` is the setting that matters, and `KeepNulls: true` costs nothing **[inference]**.

## Transactions, and what a failure leaves behind

- **Inside a transaction.** A statement prepared on a `sql.Tx` is bound to that transaction's connection ([`database/sql` `Stmt` doc](https://pkg.go.dev/database/sql#Stmt)), and the driver issues `FMTONLY`, `INSERT BULK` and the bulk-load packets on that same session (`b.cn`) **[source]**. The driver's own example runs `CopyIn` inside `db.Begin()` and commits after `Done` (`bulkimport_example_test.go`) **[source]**. The `BULK INSERT` docs: "can be executed within a user-defined transaction … If a multiple-batch transaction is rolled back, every batch that the transaction sent to SQL Server is rolled back." **[docs]** So a Go bulk copy can be part of the control transaction. Under ADR 0004 it runs on worker connections and does not need to be **[inference]**.
- **Outside a transaction.** One `CopyIn` is one `INSERT BULK`, so one batch and one transaction **[docs]**. A server error in it rolls back that whole copy **[inference from the docs; not run]**. The driver never splits a copy.
- **When an error is seen.** `AddRow` only writes. It never reads a reply. A server-side error about row data surfaces at `Done` (`bulkcopy.go:257-261`) **[source]**. The error arrives as `mssql.Error` with its number (`error.go:14-21`), which the extension's bulk path cannot give scoot today **[source; inference on the improvement]**. Only a `DONE` flagged `DONE_SRVERROR`, a severe server error, marks the connection bad (`token.go:1098-1099`, `mssql.go:291-292`). An ordinary SQL error leaves it marked good **[source]**.
- **A client-side error part-way.** A Go value of the wrong type fails in `makeParam`, before that row is written (`bulkcopy.go:194-197`). But the session is still inside an unfinished bulk-load message: earlier packets may already have gone, and nothing marks the connection bad **[source]**. What that means for a caller **[inference]**:
  - Calling the final `Exec()` / `Done()` after such an error would **commit the rows sent so far**, outside a transaction.
  - Returning the connection to the pool would leave the next user writing a new message into the middle of an unfinished one.
  - The safe response is to discard the connection: return `driver.ErrBadConn` from `sql.Conn.Raw`, which `database/sql` then closes (`sql.go:2072-2103`). The server rolls back the open bulk insert when the connection drops.
- **Never use a `*sql.DB`-level `Prepare` for `CopyIn`.** Such a statement re-prepares itself on whatever connection is free ([`database/sql` `Stmt` doc](https://pkg.go.dev/database/sql#Stmt)) **[docs]**, so successive rows could start separate bulk copies on different sessions **[inference]**. Upstream [denisenkom#701](https://github.com/denisenkom/go-mssqldb/issues/701), "Bulk insert is losing data", uses exactly `repo.db.Prepare(mssql.CopyIn(...))` and reports fewer rows than sent, with no error **[docs]**. That this is the cause is my inference.

## Buffering, and whether rows go through `Exec` one at a time

**Through `CopyIn`, yes: one `Stmt.Exec` per row.** For each row, `database/sql` **[source]**:

1. grabs the connection,
2. runs `CheckNamedValue` on every argument,
3. builds a `[]driver.Value`,
4. checks the context (`ctxutil.go:63-78`, because `copyin` implements only `driver.Stmt.Exec`).

`copyin.Exec` then copies the arguments into a `[]interface{}` (`bulkcopy_sql.go:102-107`).

**The `Bulk` API skips `database/sql`** (`CreateBulkContext`, `AddRow`, `Done` are exported) but still takes one row per call. Neither API takes a batch or a column vector. Per row, the driver allocates a fresh `bytes.Buffer` and a buffer per value (`bulkcopy.go:208-235`, `366-708`) **[source]**. What that costs is #160's to measure.

**On the wire,** each encoded row is copied into the session's TDS packet buffer, which is flushed to the socket every time a packet fills (`buf.go:85-123`). The packet size defaults to 4,096 bytes (`tds.go:216`), and the `packet size` connection setting can raise it to 32,767; encrypted connections are capped at 16,383 (`msdsn/conn_str.go:455-472`). Memory per copy is therefore one row plus one packet, except that a `max` value is held whole, and as UTF-16 a string is twice its UTF-8 length **[source]**.

## Cancel by context mid-copy

- **No cancellation point inside a row.** `Bulk.ctx` is the context given to `PrepareContext` or `CreateBulkContext` (`bulkcopy_sql.go:35`, `bulkcopy.go:62-66`). It is used for the metadata queries and for reading the reply in `Done`. `AddRow` never looks at it **[source]**.
- **Through `database/sql`**, each `ExecContext(ctx, row...)` checks its own `ctx` before calling the driver and returns `ctx.Err()` without sending the row (`ctxutil.go:72-76`). That gives a cancellation point between rows **[source]**.
- **A cancel during `Done`** sends an attention signal, then drains the reply (`token.go:1296-1340`). By then `DONE` has already been sent, so the server may have committed the copy before the attention arrives **[source; inference on the race]**.
- **To abandon a copy:** stop sending, do not call `Done`, and discard the connection (above) **[inference]**.
- **A write that blocks.** One stuck because the server stopped reading is bounded only by the socket deadline. That deadline is set from `connection timeout` on **every** read and write for the connection's whole life (`net.go:21-39`, `tds.go:1215`), which is open issue [#474](https://github.com/microsoft/go-mssqldb/issues/474), with opt-in fix PR [#475](https://github.com/microsoft/go-mssqldb/pull/475) open **[docs]**. With `connection timeout` unset or 0 there is no bound. Nothing like the extension's fixed 30-second bulk round trip exists. A bulk insert into scoot's own load table has nothing to wait on, so this is mostly harmless **[inference]**.

## Known bugs and open issues on bulk copy

| Item | State | Effect on scoot |
|---|---|---|
| [#491](https://github.com/microsoft/go-mssqldb/issues/491) / PR [#492](https://github.com/microsoft/go-mssqldb/pull/492): out-of-range `tinyint`/`smallint`/`int`/`money`/`smallmoney` (and `bigint` from a float) wrap silently | Open, 2026-11 | Scoot's targets match their source's width, so no value overflows. Defence lost, not data **[inference]** |
| [#476](https://github.com/microsoft/go-mssqldb/issues/476) / PR [#490](https://github.com/microsoft/go-mssqldb/pull/490): `nil` into a `NOT NULL` fixed-length column desyncs the row, sometimes storing garbage with no error | Open, 2026-09 | The check before writing refuses such NULLs. Keep it **[inference]** |
| [#220](https://github.com/microsoft/go-mssqldb/issues/220), upstream [denisenkom#574](https://github.com/denisenkom/go-mssqldb/issues/574): non-ASCII into `varchar` is garbled | Open, no fix proposed | **Changes loaded values** for every `char`/`varchar` target in a single-byte or DBCS collation |
| [#474](https://github.com/microsoft/go-mssqldb/issues/474) / PR [#475](https://github.com/microsoft/go-mssqldb/pull/475): `connection timeout` acts as a socket deadline on every read and write, for the connection's whole life | Open | Leave `connection timeout` unset, or set it longer than any statement, including the control transaction's lock waits **[inference]** |
| [#127](https://github.com/microsoft/go-mssqldb/issues/127): bulk copy does not support Always Encrypted | Open since 2023 | Not used by scoot |
| upstream [denisenkom#701](https://github.com/denisenkom/go-mssqldb/issues/701): rows lost with a pool-level `Prepare` | Open upstream | Avoided by binding to one `sql.Conn` or `Tx` |
| Fixed in 2025–2026: #271 (datetime near midnight), #278 (FMTONLY left on after a failure), #287 (shopspring decimal), #239 (types), #346 (`time(n)`, v1.10.0), #416 (table name and `ORDER` quoted, v1.11.0) | Merged | Pin v1.11.0 or later |

`CHANGELOG.md`, the PR list for "bulk" and the issue search were read on 2026-12-20 **[docs]**.

## SQL Server 2017 and 2019 support, and the release cadence

- **Server versions in CI.** Every pull request runs the test suite against the `mcr.microsoft.com/mssql/server` images `2017-latest`, `2019-latest`, `2022-latest` and `2025-latest`, crossed with Go 1.25, 1.26 and 1.27 (`.github/workflows/pr-validation.yml:22-27`). AppVeyor adds Windows SQL Server 2025 (`appveyor.yml:3-19`) **[source]**. Those are Linux containers; Windows SQL Server 2017 and 2019 are not in CI **[source]**.
- **The README** states no support matrix. It recommends "2017 or later" for development (`README.md:697`), and notes a pre-2012 TLS issue only for 2008 **[docs]**.
- **The SQL Server 2017 image's** self-signed certificate has a negative serial number, which Go 1.23+ refuses unless `GODEBUG=x509negativeserial=1`. The CI uses that override for 2017 only, and says it "MUST NOT be used in production" (`pr-validation.yml:56-60`) **[source]**. A production 2017 server presenting a self-signed certificate would meet the same refusal **[inference]**.
- **TDS level.** The driver speaks TDS 7.4 (`tds.go:122-132`), which 2012 and later accept **[source]**.
- **Releases** (`gh release list`): v1.9.4 2025-11-14, v1.9.6 2026-01-20, v1.9.7 2026-02-27, v1.9.8 2026-03-02, v1.10.0 2026-04-30, v1.11.0 2026-08-24, v1.11.1 and v1.11.2 2026-09-23, v1.12.0 2026-11-17. That is one to three months apart in 2026, against roughly yearly releases in 2023–2024, managed by release-please. Bulk-copy fixes arrive in ordinary releases **[docs]**.
- **Go version.** The driver needs Go 1.25 or later (`go.mod`). Scoot builds with 1.27 **[source]**.

## Value differences from what the extension loads

The extension's encodings below were read at v0.3.0. Scoot's measured behaviour comes from its build notes. Each item compares, for the same staged DuckDB value, what each path would land.

1. **`char` / `varchar` / `text` in a collation that is not UTF-8: different.**
   - The extension declares such a column as `nvarchar` on the wire ("Use NVARCHAR for all char types in BCP", `src/copy/target_resolver.cpp:934-935`) and sends UTF-16. The server converts it into the column's code page, which is where ADR 0002's "lookalike or `?`" comes from.
   - It uses a `varchar` wire type only for a `_UTF8` collation (`target_resolver.cpp:1133-1142`; `src/tds/encoding/bcp_row_encoder.cpp:93-99`) **[source]**.
   - go-mssqldb sends UTF-8 bytes under the code-page type, so `é` into `Latin1_General_CI_AS` lands as two characters (`Ã©`) **[inference from source; matches #220's report]**.
   - Every `table` pipeline from a SQL Server source carries its `varchar` columns with their source collation (step 1 spec, type mapping). Every `char`/`varchar` column override takes the database's single-byte default. Both would be hit **[inference]**.
2. **`datetime2(n)` / `time(n)` with more fractional digits than n: truncated rather than rounded.**
   - Scoot's build notes record that "the extension's own `INSERT` rounds a microsecond timestamp into `datetime2(n)`/`time(n)`", and its encoder rounds `time` (`bcp_row_encoder.cpp:1238-1262`) **[docs; source]**.
   - go-mssqldb truncates (`types.go:1007`) **[source]**.
   - Derived targets never meet this: Oracle `TIMESTAMP(n)` → `datetime2(n)`, SQL Server `datetime2(n)` → itself, `(7)` → `(6)` with the 7th digit already cut in DuckDB. A column override declaring a narrower scale (for example `datetime2(0)` on a microsecond column) would load a different value **[inference]**. The same applies to `smalldatetime`, where the driver drops the seconds and the server rounds.
3. **Dates outside 0001-01-01 … 9999-12-31 (and `datetime` / `smalldatetime` ranges): clamped by the driver, refused by the extension.**
   - The extension checks with `RequireServerDay` and `RequireFiniteTimestamp` (`bcp_row_encoder.cpp:1220`, `1397-1403`) **[source]**.
   - Scoot's check refuses these first (spec, check before writing), so no difference reaches a table **[inference]**.
4. **Over-length strings and binary:** the extension cuts them to the bound silently (ADR 0002). The driver sends them whole, and the server's reply is unverified. The length check makes both moot.
5. **Out-of-range integers and NULL in fixed `NOT NULL` columns:** the driver stores wrong values silently (#491, #476). The extension's handling of these was not read. The check covers NULLs, and matching widths cover overflow **[inference]**.
6. **Same value on both paths** (given the conversions in the Answer, item 4) **[source on the driver side; extension side from scoot's own measurement for `float`]**:
   - `bit`
   - `bigint`, and `int`/`smallint`/`tinyint` once widened
   - `float` and `real`, including −0 and subnormals, which the build notes measured as exact through the extension
   - `decimal(p,s)` sent as its DuckDB string
   - `nvarchar` / `nchar` / `nvarchar(max)`
   - `varbinary` / `binary`
   - `date`
   - `datetime2(n)` and `time(n)` when the value already fits the scale
   - `datetimeoffset(6)` at `+00:00`
   - `uniqueidentifier`, wrapped in `UniqueIdentifier`
   - `varchar` in a `_UTF8` collation

## What would have to be true for scoot to switch

All **[inference]**:

- **`varchar` needs a fix before go-mssqldb can carry it.** Three ways:
  - **(a)** Patch the driver so a non-UTF-8 `char`/`varchar` column is declared `nvarchar` in `INSERT BULK` and `COLMETADATA`, as it already does for XML (`bulkcopy.go:86-92`), and as the extension does. This is small. It has to go upstream or into a fork.
  - **(b)** Transcode in scoot and send `[]byte`. This is risky: the build notes found that client codec tables disagree with the server for unassigned single-byte slots. It would be exact only for characters the check has already proved are in the code page.
  - **(c)** Make the load table's column `nvarchar` and convert on the server. This breaks full's `SWITCH`, which needs identical columns.
- **The check before writing must stay, and grow.** Range, NULL and length are already in it. With this driver it is the only thing standing between a bad value and a wrong row.
- **Convert values in one place before `AddRow`:**
  - `int8`/`int16`/`uint8` → `int64`
  - `duckdb.Decimal` → `String()`
  - UUID `[]byte` → `mssql.UniqueIdentifier`
  - a timestamp narrowed by an override → rounded in DuckDB first
- **One bulk copy per `sql.Conn` from a dedicated pool, driven through `Conn.Raw`,** and returning `driver.ErrBadConn` on any error or cancel, so a half-sent copy never goes back to the pool.
- **Pin `>= v1.11.0`** for `time(n)` and name quoting. Watch #490 and #492.

## What was not checked

- Nothing was run against SQL Server. The server's reaction to an over-length value, a NaN, a cancel during `Done`, a rollback sent mid-message, and a dropped connection mid-copy are all unverified.
- The extension's columnar `datetime2` kernel (the one that "rounds", spec 057) was not read line by line. The row-path function `TimestampToDatetime2Components` truncates (`bcp_row_encoder.cpp:1386-1420`). Rounding is taken from scoot's own measurement.
- No speed figure. Per-row allocation and `database/sql` overhead are described, not measured.
- Windows SQL Server 2017 and 2019 are not in the driver's CI; only the Linux images are.
