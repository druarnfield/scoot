# Prototype: a bulk encoder that writes TDS rows from DuckDB's vectors

Throwaway, for the ticket [Can a bulk encoder that writes TDS rows from DuckDB's vectors meet the write floor?](https://github.com/druarnfield/scoot/issues/172). Never merged. It extends the harness of [`README.md`](README.md) (issue #160); read that first.

## Answer

**Yes at one and four connections on every table, on both machines. At eight connections it depends on the machine:** within the floor on a quiet 4-core GitHub runner on all three tables, and on this shared VM within it on the fact table but over it on the two tables with strings in three of four sets of runs. The floor is 1.25 times the extension's time on the same table and connections. Whether that is a pass is the owner's call.

Encoder time over the extension's time, medians, both at 16 K packets, into a typed bare heap:

| Table | Machine | Runs | 1 conn | 4 conns | 8 conns |
|---|---|---|---|---|---|
| fact, 5,000,000 x 10 | this VM | 5 | 0.82 | 0.83 | 0.82 |
| | GitHub runner | 3 | 0.90 | 1.06 | 0.96 |
| wide, 2,000,000 x 30 | this VM | 3 | 0.93 | 0.67 | **1.64** |
| | this VM, second set | 5 | | | 1.20 |
| | GitHub runner | 3 | 1.00 | 1.08 | 1.20 |
| text, 2,000,000 x 9, non-ASCII `varchar` in Latin1 | this VM | 3 | 0.84 | 0.98 | **2.32** |
| | this VM, second set | 5 | | | **1.35** |
| | GitHub runner | 3 | 0.79 | 0.91 | 0.99 |

go-mssqldb's own bulk copy, rerun beside these: 1.9 to 4.2 times on this VM, 1.7 to 3.1 on the runner.

Full tables, with seconds, ranges, rows a second, CPU, memory, log and the load average of every row: [`summary-encoder.md`](summary-encoder.md). Raw runs: `results-encoder.jsonl` (the matrix here), `results-encoder-8.jsonl` (the second set at eight connections), `results-encoder-full.jsonl` (full recovery), `results-gha.jsonl` (the runner).

- **The landed data is the same.** One distinct checksum a table across the extension, the encoder and go-mssqldb's bulk copy, on both machines.
- **Non-ASCII `varchar` in a Latin1 collation lands as the extension lands it.** [`varchar-check-encoder.md`](varchar-check-encoder.md): nine rows byte-identical, among them `café` as `63 61 66 E9`, an empty string, a NULL, and text code page 1252 lacks (a `?` a UTF-16 code unit, on both paths). The text table is the same thing at 2,000,000 rows, and its checksums match. On the runner the nine-row check did not run (a bug in the check on a new database, since fixed); the text table's checksums matched there.
- **Log written is the same:** 4 MiB against the extension's 5 for the fact table in simple recovery, 349 to 350 MiB against 351 in full recovery (two runs each at eight connections).
- **CPU in the scoot process is higher than the extension's:** on this VM about twice on the fact table (4.1 to 4.9 s against 2.1 to 2.5 s) and 0.8 to 4 times on the string tables; go-mssqldb's bulk copy used 45 to 235 s on the same tables in #160.
- **Memory is 40 to 190 MiB over the extension's peak on this VM** (fact 543 to 575 MiB against 385 to 393; wide 852 to 970 against 811 to 839; text 677 to 763 against 617 to 642), with a streaming read. With a materialized read, as #160's Go path had, wide peaks at 1,635 MiB.
- **Use 16 K packets.** At the driver's default 4 K the encoder ran 0.81 to 1.04 on the fact table and 0.91 to 2.48 on the wide one here, and 1.17 to 1.39 on the wide one on the runner.

## The eight-connection miss on this VM

Not explained. What is known:

- **It is not the encoder's own code.** In a CPU profile at eight connections on the wide table the encoder and its UTF-16 conversion are 23% of samples and TLS and the socket 11%. In a slow run of the same binary minutes later, 77% of samples are inside DuckDB's `duckdb_fetch_chunk`.
- **The slow runs are mostly kernel time** (up to 78 s system against 65 s user in one process), with few system calls (about 13,000 `madvise`, 8,000 `futex`) and about four times the extension's page faults (100,000 against 24,000). `perf` is not permitted on this machine, so the kernel side was not profiled.
- **The same run varies by three times here** (wide at eight connections: 6.4 to 12.7 s for the encoder and 5.9 to 10.8 s for the extension in the second set, at a 1-minute load of 7 to 23). On the runner the ranges are within 15%.
- **The compose SQL Server 2019 used about 1.8 cores while idle** throughout (its two resource monitor tasks; no user request running). It was left alone.
- **Not a fix:** DuckDB on 8 threads (0.89 on wide, 1.93 on text), a materialized read (1.18 and 2.33), DuckDB's allocator background threads (slower in two runs).

The encoder needs more CPU than the extension at eight connections (about 3 to 4 cores against 1.6 to 2.5 on the string tables here), so a machine short of CPU hurts it more. That is an inference from these figures, not a measurement.

## What was built

- **`encoder.go`**: reads each DuckDB chunk's vectors in place through the C API and appends ROW tokens to one buffer a chunk, no value boxed, no allocation a row. It covers the benchmark's types: the integers, `float`, `bit`, `decimal` (from DuckDB's 16-, 32-, 64- and 128-bit decimals), `datetime2(n)`, `date`, `nvarchar`, `varchar` in code page 1252, `varbinary`, with NULLs and the `(max)` forms. It refuses anything else.
- **The read is a streaming result** (`duckdb_execute_prepared_streaming`), so no second copy of the slice is held. The binding marks that call deprecated.
- **It sends through go-mssqldb's connection.** The driver's packet buffer is private, so this needs a change to the driver: [`driverpatch/bulkraw.go`](driverpatch/bulkraw.go), one new file of about 40 lines adding `Bulk.Start` (send `INSERT BULK` and the column metadata, return the columns' types) and `Bulk.WriteRows` (send encoded rows). Nothing in the driver is edited. The driver still logs in, encrypts, frames packets, ends the copy and reads the reply. A real build would carry this as a fork or get it accepted upstream; neither was tried.

## Not done, and known gaps

- **Only code page 1252, chosen by LCID 0x409.** A real encoder maps every collation to its code page and passes UTF-8 through for a UTF8 collation.
- **A timestamp finer than the column's scale is truncated**; what the extension does there was not compared (the tables hold none).
- **Not built:** `time`, `datetimeoffset`, `uniqueidentifier`, `money`, `real` from a DuckDB `FLOAT`, the legacy `datetime`, unsigned and out-of-range values, cancel during a copy.
- **Not measured:** the server's own CPU, a 2017 server, a real network, tables with a key or an index.

## Running it

```sh
./patch-driver.sh            # go-mssqldb v1.12.0 plus driverpatch/, into ./go-mssqldb-patched
go build -o bulkwrite .
. ./env.sh
./run.sh encfact 5 && ./run.sh encwide 3 && ./run.sh enctext 3    # OUT=results-encoder.jsonl
./summ.py results-encoder.jsonl
./bulkwrite -rows 1000 -varcharcheck
```

The runner's copy is `.github/workflows/spike-bulk-encoder.yml` on this branch (4 cores, client and server on one machine, DuckDB 2.0.1, `mssql` extension v0.3.0, SQL Server 2019 CU32).
