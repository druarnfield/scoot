# Benchmarking the SSAS source

The XMLA client and the extract it feeds carry benchmarks (the SSAS source spec, issue #123, section 15). They are a tool for seeing whether a change made the client faster or slower. They promise no speed: the fake server seals every frame in the same process, so a figure means something only beside another from the same machine in the same sitting. No baseline is stored, and CI compiles the benchmarks and never runs them.

| Command | Does |
|---|---|
| `make bench-ssas` | Runs each benchmark once |
| `make bench-ssas-compare` | Runs `main` and the working tree by turns, six times each, and prints the `benchstat` table |
| `make bench-ssas-profile` | Runs each once, writes a CPU and a heap profile of each package to `.cache/bench`, and prints the CPU profile's top |

| Variable | Default | |
|---|---|---|
| `BENCH` | `.` | A `go test -bench` pattern: `BENCH=Client/wide` |
| `BENCH_ROWS` | 1,000,000; 100,000 to compare | Rows of each reply to the client alone |
| `BENCH_EXTRACT_ROWS` | 10,000,000; 200,000 to compare | Rows of the reply to the whole extract |
| `BENCH_BASE` | `main` | The commit to compare with. It must have the benchmarks |
| `BENCH_COUNT` | 6 | Turns of each side of a comparison. `benchstat` needs six for a 95% interval |

At the default sizes `make bench-ssas` reads tens of GB and takes many minutes. Close what else is running first.

## What is measured

- `BenchmarkClient` (`internal/xmla`) is the client alone: `Query` to the last row, values dropped, for each workload.
- `BenchmarkExtract` (`internal/ssas`) is the client, the table function and a DuckDB table, for the wide mixed workload. It also reports `peak-RSS-MiB`, the most memory the process has held as the OS counts it, which takes in DuckDB's.

Each reports `rows/s`, `MB/s` of reply, `allocs/row` and `heap-B/row`.

The workloads are in `internal/xmla/xmlatest/workload.go`: narrow typed, wide mixed, long strings and untyped MDX. Their rows come from a seed, and a block of 256 different rows is repeated to any length. A test holds each to the form of a recorded reply of Adventure Works. To record the replies again, set the live suite's variables to a server with Adventure Works in both modes, and:

```sh
go test -count=1 -run '^TestLiveAWorkloadsStatementIsAnsweredInItsForm$' ./internal/xmla -update
```

Leave the fake's functions out when you read a profile: `go tool pprof -ignore '/xmlatest\.'`. The Go runtime's and the socket's share is still both sides'.

## What a test holds

`internal/xmla/alloc_test.go`, in `make test`:

- Reading a row of each workload allocates no more than its ceiling. Counts are the same on any machine. Raising a ceiling is a deliberate edit: say why in the commit. The test also fails when a ceiling could be lower, so that what a change wins is kept.
- The client's Go heap holds no more at the end of a long result than near its start.

## Running a floor before a driver upgrade merges

A workflow with only `workflow_dispatch` cannot be started until its file is on `main`, so each floor workflow also starts on a push to a branch of its own name, and on no other push: `oracle-floor/<name>`, `mssql-floor/<name>` and `csv-floor/<name>`. A push for one starts no other. To measure a floor before a driver upgrade merges, here Oracle's: push the branch as `oracle-floor/<name>` (`git push origin HEAD:oracle-floor/<name>`), run it twice (push again, or re-run the workflow), and delete the branch (`git push origin --delete oracle-floor/<name>`). Ratios compare within a job only, so the two runs are two attempts, not one result.

## The Oracle read floor

Oracle is read through scoot's copy of go-ora and scoot's own decoders. The build is held to a floor (ADR 0015's amendment): each of three tables lands in no more than 1.25 times the time `oracle_query` of the `oracle_scanner` extension took to land it, on one stream, with `PREFETCH_ROWS` at 25,000, as scoot sets it.

- It is measured on a GitHub runner, not a development machine, by the workflow `Oracle read floor`, which is started by hand (`gh workflow run "Oracle read floor"`). No pull request runs it.
- The measurement is `TestOracleReadFloor` in `internal/oracle`, run by `make test-oracle-floor`. It makes the spec's three tables in the Oracle XE of the test databases: a fact table of 5,000,000 rows and 10 columns, a wide table of 2,000,000 rows and 30 columns, and a table of dates of 2,000,000 rows and 9 columns. `ROWS` is the fact table's rows, for a quick run on a smaller size (`make test-oracle-floor ROWS=500000`); the other two tables have two rows for each five of it.
- Each table is read five times by each side, turn about, into a DuckDB table, on one stream: the extension through `oracle_query`, installed from the community repository for the measurement alone, and scoot through its read of a table. Both send Oracle the SELECT scoot generates for the table.
- A table's figure is the middle one of its five rounds' ratios, scoot's time over the extension's. The job's summary has a row for each table, and the job fails when any is over 1.25.
- A move of go-ora, or a change to the decoders, the table function or the rows a fetch, is a reason to measure it again.
- The rows a fetch were 1,000 until #388. What scoot's side takes at that and other numbers, near and far, is in [How many rows Oracle sends at a time](oracle-rows-a-fetch.md).
- The extension is installed at test time, on purpose, through `testdb.Yardstick`, into a DuckDB of the test's own: it is the yardstick a newer go-ora is measured against. It stays until the extension can no longer be installed for scoot's DuckDB. Nothing in the product or the pull-request suite loads an extension.
- When the extension can no longer be installed for scoot's DuckDB, the measurement goes and the floor is held by the figure last recorded.

It was measured before the Oracle read cutover merged, at 1,000 rows a fetch, and recorded on its ticket, #218 (Actions run 51084376927, two attempts on an `ubuntu-24.04` runner against `oracle_scanner` 0.9.1, scoot's time over the extension's, the middle of five rounds):

| Table | Attempt 1 | Attempt 2 |
|---|---|---|
| Fact, 5,000,000 rows and 10 columns | 1.13 | 1.14 |
| Wide, 2,000,000 rows and 30 columns | 1.19 | 1.19 |
| Dates, 2,000,000 rows and 9 columns | 1.15 | 1.14 |


## The SQL Server read floor

A SQL Server source is read through scoot's copy of go-mssqldb, by its raw row sink, and scoot's own decoders. The build was held to a floor (the Go drivers spec, #209, as amended on #221): each of three tables landed in no more than 1.25 times the time `mssql_scan` of the `mssql` extension took to land it, on one stream, at 16 K packets.

Its measurement was removed with the SQL Server load cutover (#224), and the floor is held by the figure last recorded, on #221 (two attempts on an `ubuntu-24.04` runner, scoot's time over the extension's, the middle of five rounds). The `mssql` extension can still be installed at test time, as the write floor below installs it, should the read be measured again:

| Table | Attempt 1 | Attempt 2 |
|---|---|---|
| Fact, 5,000,000 rows and 10 columns | 1.17 | 1.19 |
| Wide, 2,000,000 rows and 30 columns | 1.10 | 1.08 |
| Text, 2,000,000 rows and 9 columns, six of them `varchar` in a Latin1 collation | 1.07 | 1.01 |

## The SQL Server write floor

The load is written by scoot's bulk encoder through scoot's copy of go-mssqldb (ADR 0014). The build is held to a floor: scoot's load of each of three tables, a fact table, a wide table and a text table of non-ASCII `varchar` in a Latin1 collation, takes no more than 1.25 times the time the `mssql` extension takes to load the same table, at 1, 4 and 8 load connections.

- It is measured on a GitHub runner, not a development machine, by the workflow `SQL Server write floor`, which is started by hand (`gh workflow run "SQL Server write floor"`). No pull request runs it. Ratios compare within a job only.
- The measurement is `TestSQLServerWriteFloor` in `internal/mssql`, run by `make test-mssql-write-floor`. It makes the read floor's three tables in DuckDB and loads each into an empty heap in the SQL Server 2019 of the test databases, three times by each side at each number of connections, turn about. `ROWS` is the fact table's rows, for a quick run on a smaller size (`make test-mssql-write-floor ROWS=500000`).
- The extension's side is what scoot did with it before the cutover: the extract cut into one slice for each 100,000 rows up to the connections, each slice one `INSERT` through the attached catalog in a transaction of its own, with `mssql_insert_bcp_threshold = 1`. The `mssql` extension is installed from the community repository, into a DuckDB of the test's own, for this measurement alone.
- A figure is the middle one of its three rounds' ratios, scoot's time over the extension's. The job's summary has a row for each table at each number of connections, and the job fails when any is over 1.25.
- A move of go-mssqldb or DuckDB, or a change to the encoder or the load, is a reason to measure it again.
- The extension is installed at test time, on purpose, through `testdb.Yardstick`: it is the yardstick a newer go-mssqldb is measured against. It stays until the extension can no longer be installed for scoot's DuckDB. Nothing in the product or the pull-request suite loads an extension.
- When the extension can no longer be installed for scoot's DuckDB, the measurement goes and the floor is held by the figure last recorded.

It was measured before the SQL Server load cutover merged, and recorded on its ticket, #224 (Actions run 51135410513, two attempts on an `ubuntu-24.04` runner, scoot's time over the extension's, the middle of three rounds):

| Table | Connections | Attempt 1 | Attempt 2 |
|---|---|---|---|
| Fact, 5,000,000 rows | 1 | 1.00 | 0.78 |
| Fact | 4 | 0.88 | 0.84 |
| Fact | 8 | 0.91 | 0.97 |
| Wide, 2,000,000 rows | 1 | 0.92 | 0.74 |
| Wide | 4 | 0.92 | 1.00 |
| Wide | 8 | 0.98 | 1.03 |
| Text, 2,000,000 rows | 1 | 1.08 | 0.90 |
| Text | 4 | 1.06 | 0.89 |
| Text | 8 | 0.89 | 0.84 |

## The CSV read floor

A CSV data file is read by scoot's own tokenizer and conversion (ADR 0025 as amended, ADR 0026): every field is text, and scoot makes of it the type the pipeline declares. The build is held to a floor (file sources spec #394, section 26): today, scoot's read of the file below takes no more than 2.5 times the time DuckDB's own typed read of it takes.

- It is measured on a GitHub runner, not a development machine, by the workflow `CSV read floor`, which is started by hand (`gh workflow run "CSV read floor"`). No pull request runs it.
- The measurement is `TestCSVReadFloor` in `internal/fileread`, run by `make test-csv-read-floor`, which needs no database. It writes a file of 3,000,000 rows and 20 columns of made-up orders: whole numbers, decimals, floats, dates, timestamps, yes-or-no values and text, some of it quoted or empty. `ROWS` is the file's rows, for a quick run on a smaller size (`make test-csv-read-floor ROWS=300000`).
- DuckDB's side is `read_csv` into a table with every column's type declared and nothing sniffed. Scoot's side is `fileread.Read.Into`, which for one data file with no name part is what writes the extract table. Each read has a DuckDB of its own, and both must land the same values.
- It measures the reader and the conversion, not the whole of an extract. Listing and fetching the file, hashing it (ADR 0020) and, for a file set or a pattern with a name part, moving each file's rows into the extract table are left out: none of them is the reader, and they would hide a change to it.
- The file is read five times by each side, turn about. The figure is the middle one of the five rounds' ratios, scoot's time over DuckDB's, and the job fails when it is over 2.5.
- The ratio depends on the runner's cores, since both reads use them all and not equally well: compare figures of one kind of runner alone.
- A change to the tokenizer, to the conversion or to the table function, or a move of DuckDB, is a reason to measure it again.
- #433, writing DuckDB's chunks directly, is expected to lower the ratio. The floor is to be measured again and tightened when it is built.

The figure was set from two attempts on an `ubuntu-24.04` runner of 4 cores (#404, Actions run 52156376531, the file of 671 MiB, the middle of five rounds):

| Attempt | DuckDB's typed read | Scoot's read | Ratio, middle (least to most) |
|---|---|---|---|
| 1 | 1.82 s | 3.76 s | 2.06 (1.97 to 2.07) |
| 2 | 1.29 s | 2.82 s | 2.18 (1.86 to 2.23) |

2.5 is about 15% over the higher of the two, and over every one of their ten rounds. It leaves room for a runner unlike these two, and still fails a read that has lost a fifth of its speed.

Measured again at `4e7988e`, with the fixes of the review (Actions run 52326128170, two attempts, the same file and runner kind):

| Attempt | DuckDB's typed read | Scoot's read | Ratio, middle (least to most) |
|---|---|---|---|
| 1 | 1.856 s | 4.182 s | 2.26 (2.20 to 2.30) |
| 2 | 1.286 s | 2.85 s | 2.22 (2.15 to 2.51) |

The figure is within the floor of 2.50 both times. One round of the second attempt, at 2.51, was over it: the floor holds the middle round.

