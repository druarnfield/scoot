# Spike S2: parallel writes into a pre-built SQL Server table

**Question.** Can `INSERT ... SELECT` and `COPY (FORMAT bcp)` into an existing, typed SQL Server
table be made to run in parallel through the `mssql` extension, and what is the recommended write
path for typed tables, with a measured rate?

**Short answer.** Not in one statement. Across several DuckDB connections, yes: about twice the
single-statement rate into a typed heap. Once the target has a clustered key or an index, the
server's index work is the limit and nothing measured here beat 300,000 rows/sec.

## Setup

- DuckDB 2.0.1, `mssql` extension v0.3.0, `oracle_scanner` 0.9.0.
- SQL Server 2019 Developer (CU32) in a container on the same 16-core machine as DuckDB, 6 GB
  memory limit, database in `SIMPLE` recovery.
- The 5,000,000-row, 10-column fact table from wh2 spike 01 (integers, decimals, one timestamp;
  no strings).
- The typed target is created with T-SQL through `mssql_exec`: every column `NOT NULL`,
  `datetime2(0)` for the timestamp.
- A second server session samples `sys.dm_exec_requests` every 100 ms during each load. It records
  how many bulk-load sessions were **open** and, on average, how many were **busy** (running, not
  waiting for the client).

**The machine was shared.** Another spike was using the same SQL Server and the load average was
20 to 29 on 16 cores. The run was stopped partway through the third pass. Rates below are ranges
for that reason; trust the ratios and the writer counts more than the absolute numbers. A quiet
`CREATE TABLE AS` took 4.4 s in wh2 and 4.7 s in one early run here, against 6.1 to 6.6 s in the
matrix. Raw results are in [`results.tsv`](results.tsv); from `E2` onward the third pass is
discarded.

## What was found

### 1. Why the one-statement routes are slow

| Route | Seconds | Rows/sec | Writers open | Writers busy |
|---|---|---|---|---|
| A. `CREATE TABLE AS`, default writers | 6.1 – 6.6 | 760,000 – 825,000 | 8 | 4.0 – 4.8 |
| B. `CREATE TABLE AS`, one writer | 20.5 – 26.8 | 187,000 – 244,000 | 1 | 1.0 |
| C. `INSERT` into a CTAS-shaped heap | 18.4 – 18.5 | 270,000 | 8 | 1.2 – 1.4 |
| D. `COPY (FORMAT bcp)` into a CTAS-shaped heap | 20.1 – 26.7 | 187,000 – 248,000 | 1 | 1.0 |
| E1. `INSERT` into a typed `NOT NULL` heap | 17.6 – 19.2 | 260,000 – 284,000 | 8 | 1.3 – 1.5 |
| E2. `COPY (FORMAT bcp)` into a typed `NOT NULL` heap | 21.0 – 21.1 | 237,000 | 1 | 1.0 |

- **`INSERT` does get parallel writers and `TABLOCK`.** It opens eight bulk-load sessions, each
  holding a bulk-update (`BU`) lock on the heap. But only one or two are busy at a time: the rest
  sit in `ASYNC_NETWORK_IO`, waiting for DuckDB to send rows. DuckDB feeds the eight writers from
  one thread. `CREATE TABLE AS` keeps four or five busy.
- **`COPY (FORMAT bcp)` opens one writer**, whatever `mssql_copy_parallel_writers` says, with or
  without `CREATE_TABLE false`, from a table or from a query.
- **No setting changed either.** Tried: `mssql_copy_parallel_writers = 8`,
  `preserve_insertion_order = false`, reading from a local temp table, and a `UNION ALL` of eight
  slices.
- **A typed table costs nothing extra.** `NOT NULL` columns and `datetime2(0)` load at the same
  rate as the CTAS-shaped heap.

### 2. Ways round it, into a typed heap

| Route | Seconds | Rows/sec | Runs |
|---|---|---|---|
| 8 DuckDB connections, one writer and one slice each | 5.2 – 18.3, median 8.7 | 270,000 – 970,000, median 573,000 | 7 |
| 4 connections | 7.4 – 13.0 | 386,000 – 675,000 | 2 |
| 16 connections | 8.4 – 9.3 | 540,000 – 593,000 | 2 |
| `CREATE TABLE AS` a staging heap, then `INSERT ... WITH (TABLOCK) SELECT` on the server | 12.9 – 13.1 | 381,000 – 387,000 | 2 |

- **Several connections works.** Each connection runs `INSERT ... SELECT ... WHERE <slice>` with
  one writer. Six or seven of eight writers stay busy. In a quiet moment it matched
  `CREATE TABLE AS` (5.2 s); the slowest run, under load, was no better than one statement.
- **Sixteen connections was no better than eight** on this machine.
- **Stage and move works too**, at a steadier but lower rate: about 6 s to load and 7 s for the
  server to copy (it ran at a degree of parallelism of 16). It needs no slicing.
- The connections were separate DuckDB processes here, each reading a slice by key range. Several
  connections inside one Go process were not tested, and neither was slicing a table that has no
  convenient key.
- The several-connection time includes about half a second of process start and `ATTACH`.

### 3. Targets with a clustered key or an index

| Route | Seconds | Rows/sec | Writers open / busy |
|---|---|---|---|
| F1. `INSERT` into a clustered primary key | 50.6 – 56.1 | 89,000 – 99,000 | 1 / 0.9 |
| S4. 8 connections into a clustered primary key | 18.7 – 37.1 | 135,000 – 267,000 | 8 / 2.6 |
| T2. CTAS stage, then server `INSERT` into a clustered primary key | 107 – 169 | 30,000 – 47,000 | |
| U. 8 connections into a typed heap, then `ADD PRIMARY KEY CLUSTERED` | 11 – 13 load + 96 – 129 build | about 40,000 | |
| G1. `INSERT` into a heap with one nonclustered index | 78.5 – 83.2 | 60,000 – 64,000 | 1 / 1.0 |
| S6. 8 connections into a heap with one nonclustered index | 76.3 – 87.9 | 57,000 – 66,000 | 7 / 1.0 |
| H1. `INSERT` into a clustered columnstore | 34.8 – 40.0 | 125,000 – 144,000 | 8 / 1.5 |
| S5. 8 connections into a clustered columnstore | 17.0 – 33.7 | 148,000 – 294,000 | 8 / 7.2 |
| T3. CTAS stage, then server `INSERT` into a clustered columnstore | 66 – 232 | 22,000 – 76,000 | |

- **Nothing here beat 300,000 rows/sec.** The best was eight connections straight into the
  clustered primary key, with rows arriving in key order.
- **The server is the limit, not the writer count.** With a clustered key or a nonclustered index
  the extension uses one writer, as its source says, and that writer is busy the whole time. A
  bulk loader written in Go would meet the same limit.
- **Loading a heap and building the key afterwards was the slowest route** on this server: the
  build took 96 to 129 s for 5,000,000 rows. This looks like the 6 GB, shared dev server rather
  than a general rule, and should be measured again somewhere quieter before it decides anything.
- **A nonclustered index removes all benefit from several connections:** the writers queue behind
  each other.
- In the third pass, under the heaviest load, the eight-connection loads into the clustered key
  and into the indexed heap failed, with `Query timeout` reading the table's shape and
  `Failed to receive BCP response`. The cause was not investigated.

### 4. Swapping a loaded table in

Both are metadata-only and took under half a second, usually under a tenth:

- `ALTER TABLE staging SWITCH TO target`, into an empty table with identical columns and keys.
- Two `sp_rename` calls in one transaction.

### 5. The slow one-statement Oracle copy

1,000,000 rows.

| Route | Seconds | Rows/sec | Writers open |
|---|---|---|---|
| Oracle to SQL Server in one `CREATE TABLE AS` | 11.1 – 11.9 | 84,000 – 90,000 | 1 |
| Oracle into a local DuckDB table only | 1.4 – 2.0 | | |
| Oracle into DuckDB, then `CREATE TABLE AS` | 3.1 – 3.8 | 262,000 – 325,000 | 8 |

Confirmed as the same family of cause: a single-stream source gives the write a single thread, so
the one-statement copy opens **one** writer. Staging in DuckDB first restores eight. One writer
does not explain all of the gap (a one-writer load of local data runs at about 230,000 rows/sec),
and the rest was not looked into.

## Recommended write path

1. Stage the source rows in DuckDB. Never stream source to target in one statement.
2. Create the typed table on the server with T-SQL through `mssql_exec`, as a **heap with no
   indexes**.
3. Load it over several DuckDB connections, one slice and one writer each. Eight is enough.
   Measured: a median of **573,000 rows/sec**, between 270,000 and 970,000 on a busy shared
   machine, against 270,000 for one `INSERT`.
4. Add keys and indexes after the load if the table needs them, then swap it in with a partition
   switch or a rename.

If slicing across connections is unwanted, `CREATE TABLE AS` into a staging heap followed by a
server-side `INSERT ... WITH (TABLOCK) SELECT` gives about 385,000 rows/sec end to end.

The 300,000 rows/sec bar is beaten for heaps. It is **not** beaten for a table that carries a
clustered key or an index while it loads, and a bulk loader in Go would not change that, because
the time goes on the server.

## Not established

- Several connections inside one Go process rather than several processes.
- Slicing a staged table that has no natural key.
- Tables with string columns, and wider tables.
- A database in `FULL` recovery, where bulk loads are fully logged.
- Whether building the clustered key after the load is still the slow route on a quiet server
  with more memory.
- Why two loads failed under heavy contention.
- A load of several connections is several transactions: if one fails the table is left part
  loaded. This is fine for a staging table that is swapped in afterwards and not for loading a
  live table in place.

## Running it

Set the `SPIKE_*` variables listed at the top of [`env.sh`](env.sh), then `./run.sh 3`. Results
append to `out/results.tsv`. The spike creates and drops only its own tables in the `scoot_spike`
schema.

## Verdict

**Works with caveats.** Parallel writes into a pre-built typed table work across several DuckDB
connections, not within one statement, and only pay off while the table is a bare heap.
