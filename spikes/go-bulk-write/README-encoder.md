# Prototype: a bulk encoder that writes TDS rows from DuckDB's vectors

Throwaway, for the ticket [Can a bulk encoder that writes TDS rows from DuckDB's vectors meet the write floor?](https://github.com/druarnfield/scoot/issues/172). Never merged. It extends the harness of [`README.md`](README.md) (issue #160); read that first.

## Answer

**Yes, with a condition. At one and four connections the encoder is within the floor on every table on both machines. At eight connections it is within it on a 4-core GitHub runner as built, and on this shared VM only when DuckDB's threads are capped while the slices load;** at DuckDB's default 16 threads it missed here on the tables with strings in four of five sets of runs. The floor is 1.25 times the extension's time on the same table and connections. Whether the condition makes this a pass is the owner's call.

Encoder time over the extension's time, medians, both at 16 K packets, into a typed bare heap. Bold is over the floor.

| Table | Machine and set | Runs | 1 conn | 4 conns | 8 conns | 8 conns, 4 DuckDB threads | 8 conns, 2 DuckDB threads |
|---|---|---|---|---|---|---|---|
| fact, 5,000,000 x 10 | this VM, matrix | 5 | 0.82 | 0.83 | 0.82 | | |
| | this VM, quiet set | 5 | | | **1.83** | | |
| | this VM, thread set | 5 | | | 1.11 | 0.96 | 1.00 |
| | GitHub runner, two runs | 3 each | 0.90, 0.91 | 1.06, 1.22 | 0.96, 0.90 | | |
| wide, 2,000,000 x 30 | this VM, matrix | 3 | 0.93 | 0.67 | **1.64** | | |
| | this VM, second set | 5 | | | 1.20 | | |
| | this VM, quiet set | 5 | | | **1.84** | | |
| | this VM, thread set | 5 | | | 1.06 | 1.22 | 0.88 |
| | GitHub runner, two runs | 3 each | 1.00, 0.99 | 1.08, 1.12 | 1.20, 1.17 | | |
| text, 2,000,000 x 9, non-ASCII `varchar` in Latin1 | this VM, matrix | 3 | 0.84 | 0.98 | **2.32** | | |
| | this VM, second set | 5 | | | **1.35** | | |
| | this VM, quiet set | 5 | | | **1.37** | | |
| | this VM, thread set | 5 | | | **1.77** | 1.04 | 1.04 |
| | GitHub runner, two runs | 3 each | 0.79, 0.80 | 0.91, 0.90 | 0.99, 0.97 | | |

The sets on this VM, in order: the matrix (1-minute load 5.4 to 16.6); a second set at eight connections (7.1 to 28.7); the quiet set, after the compose SQL Server 2019 was restarted and other sessions were asked to hold (5.3 to 17.9, nearly all of it the benchmark and the server); the thread set straight after (4.1 to 14.2). Single runs spread up to five times on this VM in every set, so no one ratio here is exact. On the runner (load 1.6 to 5.0) ranges are mostly within 15%.

go-mssqldb's own bulk copy, rerun beside these: 1.9 to 4.2 times on this VM, 1.7 to 3.1 on the runner.

Full tables for the matrix and the first runner run, with seconds, ranges, rows a second, CPU, memory, log and the load average of every row: [`summary-encoder.md`](summary-encoder.md). Raw runs, every one with its load average: `results-encoder.jsonl` (the matrix), `results-encoder-8.jsonl` (second set), `results-encoder-quiet.jsonl`, `results-encoder-threads.jsonl`, `results-encoder-full.jsonl` (full recovery), `results-gha.jsonl` and `results-gha-2.jsonl` (the runner).

- **The landed data is the same.** One distinct checksum a table across the extension, the encoder and go-mssqldb's bulk copy, in every set on both machines.
- **Non-ASCII `varchar` in a Latin1 collation lands as the extension lands it.** [`varchar-check-encoder.md`](varchar-check-encoder.md): nine rows byte-identical here and on the runner's second run, among them `café` as `63 61 66 E9`, an empty string, a NULL, and text code page 1252 lacks (a `?` a UTF-16 code unit, on both paths). The text table is the same thing at 2,000,000 rows, and its checksums match.
- **Log written is the same:** 4 MiB against the extension's 5 for the fact table in simple recovery, 349 to 350 MiB against 351 in full recovery (two runs each at eight connections).
- **CPU in the scoot process is higher than the extension's.** At eight connections in the thread set, medians: fact 8.2 s against 2.0 (4.2 at 4 threads); wide 19 s against 11 (11 at 2 threads); text 33 s against 8 (12 at 2 threads). go-mssqldb's bulk copy used 45 to 235 s on the fact and wide tables in #160.
- **Memory is 40 to 190 MiB over the extension's peak on this VM** (fact 533 to 581 MiB against 385 to 393; wide 852 to 985 against 811 to 840; text 677 to 794 against 617 to 643), with a streaming read. With a materialized read, as #160's Go path had, wide peaks at 1,635 MiB.
- **Use 16 K packets.** At the driver's default 4 K the encoder ran 0.81 to 1.04 on the fact table and 0.91 to 2.48 on the wide one here, and 1.17 to 1.39 on the wide one on the runner.

## The eight-connection miss on this VM

**The slices' reads contend inside DuckDB, not in the encoder, the server or the network.** Each slice is its own query, and DuckDB runs every one of them across all 16 of its threads.

- **It happens with nothing sent.** With the rows read and encoded and no row sent to the server (`-nosend`), eight slices of the wide table took 1.1 to 12.9 s on identical runs; the slow ones used up to 73 s of user and 85 s of kernel CPU.
- **Capping DuckDB's threads removes most of it.** The same probe at 4 threads took 0.7 to 1.9 s. On the real load, 2 threads brought the string tables to 0.88 and 1.04 of the extension's time and cut the encoder's CPU to about the extension's (table above, five runs a cell). Outliers remain under the cap (13.4 and 13.9 s on wide at 4 threads).
- **It is not the encoder's own code.** In a CPU profile at eight connections on the wide table the encoder and its UTF-16 conversion are 23% of samples and TLS and the socket 11%; in a slow run of the same binary, 77% are inside DuckDB's `duckdb_fetch_chunk`.
- **Why it costs so much here is not known.** The slow runs are mostly kernel time with few system calls (about 13,000 `madvise`, 8,000 `futex`) and about four times the extension's page faults. `perf` is not permitted on this machine, so the kernel side was not profiled. The 4-core runner, where DuckDB has 4 threads by default, never showed it.
- **Not a fix:** a materialized read (1.18 on wide, 2.33 on text), DuckDB's allocator thresholds or background threads, glibc's malloc settings, Go's preemption signal turned off.
- **The compose SQL Server 2019 was a second source of noise.** Before its restart it used about 1.8 cores while idle (its two resource monitor tasks); after it, about 0.1, until loads brought it back to its 3 GB memory limit.

**What this means for a build.** `SET threads` is one setting for the whole DuckDB instance, so the prototype's cap also slowed staging (unmeasured). A build would set it around the load and restore it, or read the slices in a way that does not start a parallel query each. Neither was built; which is a decision for the spec.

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

The runner's copy is `.github/workflows/spike-bulk-encoder.yml` on this branch (runs 50599690310 and 50601486668; 4 cores, client and server on one machine, DuckDB 2.0.1, `mssql` extension v0.3.0, SQL Server 2019 CU32).
