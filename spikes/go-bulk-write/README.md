# Prototype: a Go bulk write against the mssql extension's

Throwaway benchmark for the ticket [Measure a Go bulk write against the mssql extension, and set the floor](https://github.com/druarnfield/scoot/issues/160). Never merged.

## Answer

**No: go-mssqldb's bulk copy as shipped is not fast enough to replace the extension's into a bare heap, which is the only shape scoot's load table has.** It took 1.9 times the extension's time on one connection, 3.2 to 4.1 times on four and 3.2 to 4.4 times on eight, against a provisional floor of 1.25. It used 24 to 33 times the CPU in the scoot process on the fact table (8 to 16 times on the wide one) and about 300 MiB more memory on the fact table (about 850 MiB more on the wide one). The log written is the same.

The floor itself is the owner's decision and is not fixed here.

## The numbers

Medians; full tables with ranges and the load average of every row are in [`summary.md`](summary.md), raw runs in [`results.jsonl`](results.jsonl) and [`results-full.jsonl`](results-full.jsonl). "Go" is the best Go variant: `Bulk.AddRow` under `Conn.Raw`, rows read by the C API, 16 K packets.

| Table into a typed heap | Conns | Extension rows/s | Go rows/s | Go time / extension | Extension CPU s | Go CPU s | Extension peak RSS MiB | Go peak RSS MiB |
|---|---|---|---|---|---|---|---|---|
| fact, 5,000,000 x 10 columns | 1 | 261,000 | 136,000 | 1.92 | 1.9 | 45 | 386 | 658 |
| | 4 | 844,000 | 264,000 | 3.20 | 2.3 | 65 | 389 | 678 |
| | 8 | 1,387,000 | 338,000 | 4.11 | 2.1 | 70 | 394 | 680 |
| wide, 2,000,000 x 30 columns | 1 | 75,000 | 35,000 | 2.13 | 7.8 | 110 | 811 | 1,630 |
| | 4 | 200,000 | 49,000 | 4.07 | 14.9 | 235 | 824 | 1,677 |
| | 8 | 237,000 | 74,000 | 3.22 | 16.4 | 125 | 841 | 1,667 |

- **Log written** into a heap is the same on both paths: 4 to 5 MiB for the fact table in simple recovery, about 351 MiB in full recovery (two runs each at eight connections). Both send `INSERT BULK ... WITH (TABLOCK)`.
- **The Go variants rank the same everywhere.** `CopyIn` through `database/sql` is the slowest (4.0 to 9.7 times the extension). The binding's rows under `Conn.Raw` are slower than the C API read (2.8 to 6.3 times). A 16 K packet against the default 4 K changed nothing outside the noise.
- **Go does not scale with connections.** Eight goroutines used 4.7 cores and kept 3 of 8 server sessions busy; the extension kept 7 of 8 busy on 0.6 of a core.
- **Memory.** The binding materializes each slice's result in full, so the Go path holds a second copy of the table while it loads; the extension reads the stage in place.
- **Every run landed the same data:** one distinct checksum (`CHECKSUM_AGG(BINARY_CHECKSUM(*))`) a shape across all paths.

### Where the Go time goes

A CPU profile at eight connections on the fact table (not committed): 63% of samples are inside the driver's `Bulk.AddRow` (18% of all samples are it turning a decimal's text back into a number through `math/big`), 13% are boxing values on scoot's side, and 8% are TLS and the socket. The allocator accounts for 23% of all samples, spread across those. The read from DuckDB is not the limit, and neither is the server, which takes 1,387,000 rows a second from the extension.

So the gap is the driver's one-row-at-a-time encoder (about 46 allocations a row here), not Go as such. **An encoder that writes TDS rows straight from DuckDB's column vectors was not built or measured**; whether it reaches the floor is unknown.

### Tables with a key or an index (fact table, two runs each)

Scoot never loads these, the load table being a bare heap; they are here because the parallel-writes spike measured them. The Go path ran without `TABLOCK` on them.

| Target | Conns 1 | Conns 4 | Conns 8 |
|---|---|---|---|
| Clustered primary key | 1.68 | 2.12 | 2.05 |
| Clustered columnstore | 1.30 | 1.03 | 0.98 |
| Heap with one nonclustered index | 0.94 | 1.92 (1 of 2 failed) | 2.33 (1 of 2 failed) |

Go time over extension time. Where the server's index work is the limit the two paths converge, as the spike predicted. The two failures were error 1204 (the server could not get a lock) from several Go connections taking row locks on a 3 GB server; the extension uses one busy writer there.

## Non-ASCII `varchar` in a Latin1 collation: confirmed garbled

The bulk copy research predicted it; [`varchar-check.md`](varchar-check.md) is the run. go-mssqldb lands `café` in a `varchar ... COLLATE Latin1_General_CI_AS` column as the bytes `63 61 66 C3 A9`, which read back `cafÃ©`, with no error. The extension lands `63 61 66 E9`. `nvarchar` is right on both.

## What was run

- `main.go`: one run is one process. It builds the staged table in an in-memory DuckDB, makes the empty typed table, loads it over N connections cut into row-number slices as `internal/pipelinerun` cuts them, and prints one JSON line.
  - `-path ext`: the extension set up as `internal/mssql` sets it up, one `INSERT` in a transaction a slice (what scoot does today). Run with `GODEBUG=asyncpreemptoff=1`, as scoot runs.
  - `-path go`: go-mssqldb v1.12.0, `Tablock: true`, encrypted like the extension's connections. Decimals go as exact text, `smallint` widened.
- `run.sh`: the matrix. Within a repetition and connection count the extension and the Go variants run back to back. Five repetitions for the fact heap (two for `CopyIn`), three for the wide heap, two for the indexed targets.
- Versions: DuckDB 2.0.1 (duckdb-go v2.20001.0), `mssql` extension v0.3.0, go-mssqldb v1.12.0, Go 1.27.5, SQL Server 2019 CU32 from `compose.yaml` (3 GB memory limit) on the same 16-core machine.
- A scratch database `scoot_bulkwrite`, simple recovery, 3 GB data and 2 GB log pre-sized, so the log figure is this benchmark's alone.

```sh
go build -o bulkwrite .
export SCOOT_TEST_MSSQL_HOST=127.0.0.1 SCOOT_TEST_MSSQL_PORT=11433 SCOOT_TEST_MSSQL_USER=sa SCOOT_TEST_MSSQL_PASSWORD=...
./run.sh heap 5 && ./run.sh wide 3 && ./run.sh indexed 2
./summ.py
go run ./varcharcheck
```

## How far to trust it

- **The machine was shared.** The 1-minute load average ran from 2.2 to 17.9 on 16 cores; every row of `summary.md` gives the range its runs saw. Single runs spread up to 3 times (the extension at four connections: 5.3 to 13.9 s). The smallest heap ratio is 1.9 and the worst-case extension run still beats the best-case Go run at every connection count, so the verdict does not rest on the noise; the exact ratios do.
- **The extension is faster here than in the parallel-writes spike** (1,387,000 against a median 573,000 rows a second at eight connections). That spike ran a process a connection and counted its start and `ATTACH`; this runs the connections in one process, as scoot does.
- **Client and server share one machine**, so Go's CPU use also took cores from the server. On a separate server the ratio could differ; the CPU seconds would not.
- **Not measured:** the server's own CPU, a 2017 server, a real network, a table with `varchar` columns, cancel.
