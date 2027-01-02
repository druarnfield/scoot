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

A workflow with only `workflow_dispatch` cannot be started until its file is on `main`, so each floor workflow also starts on a push to a branch of its own name, and on no other push: `oracle-floor/<name>`, `mssql-floor/<name>`, `csv-floor/<name>`, `excel-floor/<name>` and `ssas-floor/<name>`. A push for one starts no other. To measure a floor before a driver upgrade merges, here Oracle's: push the branch as `oracle-floor/<name>` (`git push origin HEAD:oracle-floor/<name>`), run it twice (push again, or re-run the workflow), and delete the branch (`git push origin --delete oracle-floor/<name>`). Ratios compare within a job only, so the two runs are two attempts, not one result.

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

## The Excel read floor

A workbook is read by scoot's own format reader and conversion (ADR 0027, ADR 0026). The build is held to a floor (file sources spec #394, section 26): the extract stage of the ledger below takes no more than 9 seconds on a runner of 4 cores. The owner ruled 9 seconds in place of 6, since the time moves with the runner's chip (#455).

- It is measured on a GitHub runner, not a development machine, by the workflow `Excel read floor`, which is started by hand (`gh workflow run "Excel read floor"`). No pull request runs it. Before its file is on `main`, push a branch named `excel-floor/<name>`.
- The measurement is `TestExcelReadFloor` in `internal/extract`, run by `make test-excel-read-floor`, which needs no database. It makes the ledger of the messy workbooks' generator (`internal/fileread/testdata/messy-workbooks`), of 400,000 rows and 30 columns: text, a date, a whole number, nine amounts, one of them a formula, a third of the analysis cells empty, titles above, a blank row between months and a total below. `ROWS` is its rows, for a quick run on a smaller size (`make test-excel-read-floor ROWS=20000`). The floor is held for 400,000 alone. The ledger stays in `.cache/excel-read-floor`, where the next run writes over it.
- What is timed is the extract stage of a pipeline that declares the 30 columns: the workbook is hashed (ADR 0020), opened, read and converted, to its last row in the extract table. Connecting, listing the folder and the load are left out. The summary also gives the time from opening the workbook on, as the run's log gives it for a data file.
- The ledger is read five times, each into a DuckDB of its own, and every read must land the table the generator says the ledger holds. The figure is the middle one of the five times.
- The memory is the most the process held during a read, as Linux counts it. It takes in DuckDB's and with it the extract table, whose own size stands beside it. It is reported and not held to a floor.
- The floor is a time and not a ratio: there is no other reader to time beside it, as DuckDB's own is for a CSV file. So it moves with the runner, and the summary names the runner's processor. Compare figures of one processor alone. A runner with a slower one than those below may be over the floor with nothing changed: measure `main` on the same kind before the change is blamed. #455 asks for a measure that does not move with the chip.
- The generator writes text into the cells themselves. Excel writes it to a table of shared strings, which scoot holds in memory, so a ledger saved by Excel is a different load, in memory above all, and is not measured here.
- A change to the format reader, to the declared read of a sheet, to the conversion or to the table function, or a move of Go (whose `compress/flate` unpacks the sheet) or DuckDB, is a reason to measure it again.

The first figure, 6 seconds, was set from two attempts on an `ubuntu-24.04` runner of 4 cores (#418, Actions run 52229718220, the workbook of 92 MiB, the middle of five rounds):

| Attempt | Processor | The extract stage, middle (least to most) | Of it from opening the workbook | Most memory held | Of it the extract table |
|---|---|---|---|---|---|
| 1 | AMD EPYC 9V45 | 4.06 s (4.03 to 4.17) | 4.01 s | 231 MiB | 142 MiB |
| 2 | Intel Xeon 6975P-C | 4.84 s (4.81 to 4.85) | 4.78 s | 233 MiB | 142 MiB |

The later figures are of the same ledger (the workbook of 92 MiB, the extract table of 142 MiB, 4 cores, the middle of five rounds). At `4e7988e`, the tip with the fixes of the review, Actions run 52326128040:

| Attempt | Processor | The extract stage, middle (least to most) | Most memory held |
|---|---|---|---|
| 1 | Intel Xeon Platinum 8370C | 7.00 s (6.86 to 7.20) | 233 MiB |
| 2 | AMD EPYC 9V74 | 5.03 s (4.97 to 5.16) | 232 MiB |

At earlier commits of the same work:

| Commit | Processor | The extract stage, middle (least to most) | Most memory held |
|---|---|---|---|
| `fd103f3`, before the fixes | Intel Xeon 6975P-C | 4.84 s (4.79 to 5.01) | 232 MiB |
| `f817403` | Intel Xeon Platinum 8370C | 6.63 s (6.51 to 6.89) | not recorded |
| `f817403` | Intel Xeon Platinum 8573C | 6.41 s (6.36 to 6.54) | not recorded |
| `f817403` | AMD EPYC 7763 | 6.71 s (6.50 to 6.74) | 234 MiB |
| `f817403` | Intel Xeon 6975P-C | 4.77 s (4.74 to 4.79) | 230 MiB |
| `ea8dff6` | Intel Xeon 6975P-C | 4.81 s (4.73 to 5.01) | 232 MiB |

- **On one chip the fixes changed nothing that can be told apart.** On the Xeon 6975P-C, `fd103f3`, `f817403` and `ea8dff6` are within 0.07 s of each other. `4e7988e` did not draw that chip. On the Xeon Platinum 8370C it took 7.00 s against `f817403`'s 6.63 s, and the two ranges meet at 6.86 to 6.89 s.
- **Between chips the time differs by nearly half.** One commit, `f817403`, took 4.77 to 6.71 s, and all the figures above run from 4.77 to 7.00 s.
- **So the floor is 9 seconds,** 29% over the slowest seen. The price is on the fast chips: from 4.77 s a read may grow by almost nine tenths before it fails. #455 is the issue for a measure that does not move with the chip.

## The SSAS read floor

An SSAS source is read by scoot's own XMLA client. Its floor (the SSAS reader spec, `docs/specs/ssas-reader.md`, section 11) is a ratio against an older scoot: each of four MDX statements is to land in no more than 0.75 of the time the 0.3.2 release takes to land it. **The job holds nothing yet.** It reports the four figures, and a figure over 0.75 does not fail it. It holds 0.75 from the change that makes compressed binary XML the default.

- It is measured on a GitHub runner, not a development machine, by the workflow `SSAS read floor`, which is started by hand (`gh workflow run "SSAS read floor"`). No pull request runs it. Before its file is on `main`, push a branch named `ssas-floor/<name>`.
- It has two jobs for each server mode, one for the floor's own statements, with [each under each response encoding](#under-each-response-encoding) and [the headroom of each](#the-headroom-and-where-a-reads-time-goes), and one for [what is reported beside them](#what-is-reported-beside-them), on `windows-2022`, with the server on `localhost`. `scripts/ssas-runner/setup.ps1` installs the server, as it does for the live suite, and `floor-databases.ps1` beside it makes the floor's database. Every value is made from its row's number. Nothing is stored in the repository or in a release.
- The measurement is `internal/tools/ssasfloor`, run by `make test-ssas-floor MODE=tabular`, or `MODE=multidimensional`. `PART=floor`, or `PART=reported`, measures one of the two parts. `STATEMENT=dense` measures one line alone, by its name in the summary.
- Both sides are scoot builds of the one small program `internal/tools/ssasfloor/read`, built in the job by `scripts/ssas-runner/floor-build.sh`: one from this checkout, one from the tag `v0.3.2` with the program laid over it. A third build, `read-split`, is no side of a ratio: it [says where a read's time goes](#the-headroom-and-where-a-reads-time-goes). The released `scoot.exe` is not used, since it cannot stop at the extract stage. The program may therefore use only what both versions have of the packages it imports. The one exception is the key `response_encoding`, which 0.3.2 does not have: the file that names it is left out of the release's build by the Go build tag `scoot_floor_release`, and that build refuses to be asked for a response encoding.
- What is timed is the extract stage as a pipeline runs it with no key set: from opening the connection to the last row in the extract table. Each read is a process of its own. Starting it and opening DuckDB are left out, for both sides alike.
- Each statement is read once by each side, not counted, and then five times by each, the side that goes first changing every round. The figure is the middle one of the five rounds' ratios, this build's time over 0.3.2's.
- On the read that is not counted the two extract tables must give the same digest, which is of the columns, their types and the rows in any order. Where they do not, or where a statement lands another number of rows than it should, or a read fails or is tried again, the job fails whatever the times. It fails for the same reasons on a line that is only reported.
- The digest does not hold every line alike. The .NET driver lands nothing, so on its lines only the number of rows and columns is compared. The line from Linux holds the two Linux builds to each other, and not to the Windows ones.
- No statement of the floor may return a 4-byte real (`xsd:float`). Since 0.3.2, scoot lands such a value as the real itself, where 0.3.2 lands the nine digits the server prints, so a real that nine digits do not name exactly gives the two builds different digests and fails its line, as intended (#587).
- The summary names the runner's processor, and the jobs often draw different ones. The times move with it. Compare ratios, and within a job.
- **A job ends at once on a processor that reads slowly.** Its first step after the checkout, `scripts/ssas-runner/floor-processor.sh`, looks at the processor before SSAS is installed. On one of its list, which today is the AMD EPYC 7763 alone, the job fails within a minute, measures nothing and says which processor it drew. The check is there for the ratios more than for the time:
  - In [attempt 4 below](#what-it-has-measured) 0.3.2 took 23.78 s over the dense Tabular statement on it, and 11.67 s on an AMD EPYC 9V45 in attempt 1. The floor's two Tabular ratios were 0.59 and 0.68 on it, where attempts 1 to 3 gave 0.65 to 0.66 and 0.74. Over the other processors each of the floor's four ratios stood within 0.03, and the reported ones moved by up to 0.09.
  - The Tabular lines that are reported took 1.05 to 1.5 times as long on it as in attempts 1 to 3, those at 100 Mbit/s aside. The whole job took 26 minutes, as it had on an Intel Xeon Platinum 8573C.
- What the check costs is a job started again: `gh run rerun <id> --failed`, once the run's other jobs have ended and within a day, since the Linux binaries are kept for one. It can draw the same processor again. `gh workflow run "SSAS read floor" -f any_processor=true` starts a run without the check.
- **The measuring stops itself after 45 minutes,** and the workflow stops a job after 60. The log says when each line and each read starts. At the 45 minutes the read that is going is stopped, the job fails and names it, and the summary has every line measured before it. A job that the workflow stops in the middle of a read can leave no log and no summary, as one of attempt 4 did.
- A change to the XMLA client, to either reader, to the decoder or to the table function, or a move of Go or DuckDB, is a reason to measure it again. A move of Go changes both sides, since one Go builds both. A move of DuckDB changes this build's alone.

| Mode | Data | Statement | Rows |
|---|---|---|---|
| Tabular | The database `bench`: a fact table of 5,000,000 rows | `dense`: customers by days, every cell filled | 1,000,000 |
| Tabular | The same | `mostly empty`: customers by days, the measures blank for three customers in four | 1,000,000 |
| Multidimensional | The cube `Bench` in the database `benchmd`: four dimensions and three measures over a fact table of 2,000,000 rows | `dense`: customers by days, empty rows left out | 2,000,000 |
| Multidimensional | The same | `mostly empty`: products by channels by days, empty rows kept, three in four of them empty | 2,000,000 |

### Under each response encoding

The job of the floor's own statements reads each of the four again under each value of the key `response_encoding` that the build accepts (#597; the spec's section 11). Today that is `text` and `binary`, so that the binary reader's figures exist before it is the default. The lines are named `dense under each response encoding` and `mostly empty under each response encoding`. They are held to nothing.

- **Three arms:** 0.3.2, this build with `response_encoding: text` on its source, and this build with `response_encoding: binary`. Both of this build's arms are `read-this-build`, the build the floor's ratio is of, started with `-response-encoding`. One read by each that is not counted, then three counted rounds, the arms in turns.
- **The digests are compared under `binary` too.** On the read that is not counted all three extract tables must give one digest, or the line fails whatever the times, and the job with it.
- **The summary sets the two values side by side** for each statement: each arm's time, each value's ratio over 0.3.2's, and `binary` over `text`, round by round.
- **The lines are read after the floor's four ratios** and before the lines beside a playback, so no read of a ratio follows one of them.
- **That a read under `binary` was answered in binary XML** is not told by these lines: their program does not hear the reply's TYPE. The lines beside a binary playback do, in the same job, and fail when a read that asked for `binary` was answered otherwise.

**The server's CPU under each response encoding** is a table of its own in the summary, as a ratio with its least and its most, round by round (the owner's ruling of 2 January 2027). It is reported and held to nothing until the binary reader is the default.

- **Over 0.3.2's,** from the lines above, in the job of the floor's statements: the server's CPU over this build's read under `text`, and under `binary`, each over what the server used over 0.3.2's read of the same round.
- **Beside the .NET driver's,** from the lines `dense beside the .NET driver` and `mostly empty beside the .NET driver`, in the job of what is reported. Each reads the statement by the driver, by this build on its default path, and by this build under `binary`, so the server's CPU of both is over the driver's in the same rounds.
- **Beside each CPU is the part of it in the kernel:** what the server's process used in kernel mode over the read, which is its sockets and the scheduler, and not its work on the statement. It is there to tell where an arm costs the server more than another that takes the same bytes.

### What is reported beside them

The workflow also measures these lines, in a job of their own for each server mode, since one job of everything takes over 30 minutes. Each line is this build's time over the other arm's, both read in that job, in three counted rounds after the read that is not counted. They are held to nothing, now and when the floor holds.

| Mode | Line | The other arm | What is read |
|---|---|---|---|
| Both | `dense at 100 Mbit/s` | 0.3.2 | The dense statement, both builds through a relay that holds what it forwards to the rate |
| Both | `dense beside the .NET driver`, `mostly empty beside the .NET driver` | ADOMD.NET on .NET 8 | The floor's four statements, by this build on its default path and then under `binary`: a row each in the summary, the second named `, binary` |
| Both | `dense from Linux` | 0.3.2's Linux binary | The dense statement, by the Linux binary of each build, under WSL 2 on the same runner |
| Tabular | `DAX fact table` | 0.3.2 | The fact table of `bench` whole: 5,000,000 rows |
| Multidimensional | `DAX customers table` | 0.3.2 | The customers of the sample cube, the Adventure Works database `awmd` that `setup.ps1` restores: 18,484 rows |
| Multidimensional | `sample cube sales` | 0.3.2 | Sales by customer, date and product: 60,391 rows |
| Multidimensional | `sample cube mostly empty` | 0.3.2 | Customers by product subcategories, empty rows kept: 683,908 rows |

- **The relay** is a part of `internal/tools/ssasfloor` and runs on the same runner. Neither build knows of it. It holds bandwidth only, with no latency and no loss. The summary says how much it carried for each build.
- **The .NET driver** is read by `internal/tools/ssasfloor/adomdread`, through a data reader, in a process that logs in as the same account. It takes every cell to its value and drops its rows while scoot lands them, so it does less than scoot does. Each process of it pays over a second for its start, so it is read on no statement that takes it under about 4 seconds.
- **The line from Linux** is read in the distribution that `scripts/ssas-runner/wsl.ps1` sets up under WSL 2, and reaches the server over the virtual network between the two. Its binaries are built in a job of their own on Linux, before the others start. Where WSL 2 does not come up on the runner, or does not reach the server, or the binaries cannot be copied into it, the line says "not measured" with the reason, and the job does not fail. Where Linux has reached the server, a read that then fails does fail the job.
- **The sample cube's statements** are mostly the server's own work, which a faster reader does not shorten.
- **Each arm's peak memory** is its process's own peak working set, or on Linux its peak resident set, until the last row. For scoot it takes in DuckDB's table.
- **The server's CPU** is what its process, `msmdsrv`, used over each read. Where that cannot be read, or has not moved over a read, the job stops the timing and fails.

What is measured is declared in `internal/tools/ssasfloor/lines.go`.

### The headroom, and where a read's time goes

The ratio against 0.3.2 says that this build is faster than the last release. It does not say whether scoot or the server limits a read. Two figures do (#618). The job of the floor's own statements reports both for each of the four statements, after the ratios, in lines named `dense beside its playback` and `mostly empty beside its playback`, and again under `binary`, in lines named `dense beside its playback, binary` and `mostly empty beside its playback, binary` (#597). They are held to nothing, and the owner has set no mark for them.

**The headroom** is the time this build takes to land the statement from the server, over the time it takes to land the same reply from a sender that has nothing to work out. At 1 scoot is the limit: the server could be infinitely fast and the read would take as long. At 3 the server and the wire are: scoot could land three times the rows in the time.

- **The sender** is the test suite's fake server (`internal/xmla/xmlatest`), in the floor's own process on the same runner. It logs the reader in as SSAS does, and answers the statement with a recording of the server's own reply.
- **The recording** is what one read of the statement heard below the seal: the plaintext of each sealed frame, which is the compression blocks as the server wrote them, and the size of each DIME record. The sender seals each frame anew, since the keys of a seal are each login's own, and sends it in records of the same sizes, as fast as the reader takes them. It compresses nothing and builds no XML.
- **That the playback is the server's bytes is checked in the job.** The frames recorded are the ones whose tokens the client checked against the server's seal. The read that records and a read from the playback each give the SHA-256 of what they heard below the seal, frames and record sizes together, and the line fails unless the two are the same. All four arms of the line must land the same digest of the extract table, as the two sides of a ratio must.
- **Both times are of the build the ratio is of,** `read-this-build`, in three counted rounds after a read that is not counted, the arms in turns. The headroom is the middle one of the rounds' own figures.
- **What a playback leaves out** is the server's silence before its first byte, its work between the bytes, and the processor it takes from the reader on a runner of four cores.

**Where the time goes** is counted by a third build of the program, `read-split`: this checkout built with the Go build tag `scoot_readsplit`. With the tag, the client, the SSAS reader and the table function each mark which part of the read they are in, in one number that is written when a part begins and put back when it ends. A goroutine of the program looks at that number about every millisecond, from opening the connection to the last row landed, and counts what it finds. So a part is told from another by where the reading goroutine was when it was looked at, and a part that waits counts as one that works does.

| Part | What the reading goroutine is doing | Where it is marked |
|---|---|---|
| Waiting for bytes | A read of the socket: the server's silence before its first byte, and each wait after | `socketReader.Read`, `internal/xmla` |
| Unsealing | A sealed frame read and unsealed, its DIME records with it | `frameReader.Read` |
| Decompression | A compression block read and decompressed | `blockReader.Read` |
| XML | A row's tags found, its cells' text checked and unescaped, in a text reply. Of a binary reply, only the call of the binary rows' reader | Around `Rows.Next`, in `internal/ssas` |
| Binary tokens | A row read from a binary XML reply, in place of XML: its tokens decoded by `internal/xmla/binxml`, and its cells found among them | Around the binary rows' reader, `binaryRows.next`, in `internal/xmla` |
| Values | A cell's text, or of a binary reply its stored bytes, read into its value | Around `parseValue`, in `Rows.cell`, and around `binaryRows.value` |
| Batches | A row's values set into the batch's columns | The rest of the reader's loop, `internal/ssas` |
| Waiting for DuckDB | A batch handed over. The reader waits here while the queue between it and DuckDB is full, and after its last row until the extract table is written | Where the reader returns its batch |
| The rest | What no part names: the login's own work, the statement sent, the head of the reply read | No mark |

- **The parts are the whole.** Every sample is in exactly one part, so the shares add up to 100% with nothing left unexplained but the rest, which is itself counted. The line fails if a sample is in a part with no name.
- **A share is as exact as its samples are many.** The summary gives them. With 10,000 samples a share is good to about half a point.
- **DuckDB works beside the reader,** on its own threads, so its work is no part of that table. A second table gives the table function's side of the hand-off over the extract alone: waiting for the reader's next batch, copying a batch into DuckDB's chunk, and DuckDB's own work, which is writing the extract table. Where the reader's "waiting for DuckDB" is near nothing, DuckDB limits nothing, and this table says how far it is from doing so.
- **What the measuring costs is in the summary:** the time of `read-split` over the time of `read-this-build`, from the server and from the playback, round by round. Each cell costs two writes of the number, and each row two more.
- **No ratio and no headroom is of the build that measures.** The builds a ratio is of are made without the tag, where every mark is an empty function that the compiler leaves nothing of. On Linux the fourteen functions that hold a mark compile to the same instructions as on the commit before, but for `Rows.cell`, where two instructions changed places. The lines beside a playback are read after the four statements' ratios, so no read of a ratio follows one of them.
- **Nothing that is released is built with the tag.** `make check` vets and lints the code with it, and `make test` runs the tests of the packages it changes with it.

**Under `binary`** a line beside its playback has the same four arms, each started with `-response-encoding binary`. What it records, plays back and splits is the binary reply: the recording is taken below the decode stage, so it holds a binary reply as it holds a text one, and the sender plays back whatever TYPE the server answered with.

- **The line fails unless the reply came as compressed binary XML.** The build that measures hears the reply's TYPE below the seal, and a read that asked for `binary` and heard another TYPE than `application/sx+xpress` is not reported as binary's.
- **The part of the binary tokens is the decoder and the rows' reader together.** One mark is set for each row, not one for each token, so the measuring costs a binary read two writes for each row and two for each value. The decoder's own share, apart from the rows' reader's, is for a profile to tell.
- **A text line's share of the binary tokens is nothing,** and a binary line's share of XML is near nothing.

### What it has measured

The four jobs run side by side, after the minute that the Linux binaries take to build. A job of the floor's statements took 9 to 15 minutes, and 17 to 20 since it also reads each statement beside its playback. One of what is reported took 19 to 23 before it had the line from Linux, and 26 to 28 and a half with it.

Compressed text, read by the text reader, in four attempts, each the middle of its rounds. Attempts 1 and 2 are Actions runs 53232357494 and 53232358220 (#585, at `0659f38`). Attempt 3 is run 53238637817 (#586, at `da51c0e`, whose reader is the same). Attempt 4 is run 53244241627, at `0463f52`, the first with the new reading of a 4-byte real and of zero in the build (#587). Its Tabular reported job was first stopped at the limit of that day, 45 minutes, and left no log, so neither its processor nor what held it up is known. Started again it took 26 minutes, and those are the figures below.

| The floor's statements | Attempt | Processor | 0.3.2 | That build | Ratio, middle (least to most) |
|---|---|---|---|---|---|
| Tabular, `dense` | 1 | AMD EPYC 9V45 | 11.67 s | 7.67 s | 0.65 (0.63 to 0.66) |
| | 2 | AMD EPYC 9V45 | 12.23 s | 8.21 s | 0.66 (0.66 to 0.67) |
| | 3 | AMD EPYC 9V74 | 15.57 s | 10.21 s | 0.66 (0.65 to 0.66) |
| | 4 | AMD EPYC 7763 | 23.78 s | 13.98 s | 0.59 (0.58 to 0.59) |
| Tabular, `mostly empty` | 1 | AMD EPYC 9V45 | 10.44 s | 7.76 s | 0.74 (0.73 to 0.74) |
| | 2 | AMD EPYC 9V45 | 10.74 s | 7.96 s | 0.74 (0.74 to 0.75) |
| | 3 | AMD EPYC 9V74 | 13.67 s | 10.17 s | 0.74 (0.74 to 0.75) |
| | 4 | AMD EPYC 7763 | 19.56 s | 13.31 s | 0.68 (0.68 to 0.69) |
| Multidimensional, `dense` | 1 | AMD EPYC 9V74 | 16.09 s | 10.78 s | 0.67 (0.66 to 0.68) |
| | 2 | AMD EPYC 9V74 | 16.04 s | 10.78 s | 0.67 (0.66 to 0.68) |
| | 3 | Intel Xeon Platinum 8573C | 19.72 s | 13.05 s | 0.67 (0.66 to 0.69) |
| | 4 | AMD EPYC 9V74 | 15.84 s | 10.91 s | 0.69 (0.67 to 0.70) |
| Multidimensional, `mostly empty` | 1 | AMD EPYC 9V74 | 13.29 s | 7.76 s | 0.58 (0.58 to 0.61) |
| | 2 | AMD EPYC 9V74 | 13.12 s | 7.75 s | 0.59 (0.58 to 0.60) |
| | 3 | Intel Xeon Platinum 8573C | 17.27 s | 9.75 s | 0.56 (0.55 to 0.57) |
| | 4 | AMD EPYC 9V74 | 13.23 s | 7.78 s | 0.59 (0.59 to 0.59) |

| Reported, and held to nothing | The other arm | Attempt 1 | Attempt 2 | Attempt 3 | Attempt 4 |
|---|---|---|---|---|---|
| Tabular, `dense at 100 Mbit/s` | 0.3.2 | 0.22 | 0.17 | 0.23 | 0.26 |
| Tabular, `dense beside the .NET driver` | ADOMD.NET | 1.04 | 0.97 | 1.06 | 1.05 |
| Tabular, `mostly empty beside the .NET driver` | ADOMD.NET | 1.01 | 0.98 | 1.04 | 1.03 |
| Tabular, `DAX fact table` | 0.3.2 | 0.69 | 0.74 | 0.75 | 0.69 |
| Multidimensional, `dense at 100 Mbit/s` | 0.3.2 | 0.10 | 0.10 | 0.13 | 0.11 |
| Multidimensional, `dense beside the .NET driver` | ADOMD.NET | 0.64 | 0.63 | 0.72 | 0.70 |
| Multidimensional, `mostly empty beside the .NET driver` | ADOMD.NET | 0.66 | 0.61 | 0.70 | 0.68 |
| Multidimensional, `sample cube sales` | 0.3.2 | 0.86 | 0.83 | 0.84 | 0.83 |
| Multidimensional, `sample cube mostly empty` | 0.3.2 | 0.92 | 0.91 | 0.88 | 0.93 |
| Multidimensional, `DAX customers table` | 0.3.2 | 0.59 | 0.61 | 0.59 | 0.66 |

- **The processors of the reported jobs:** an Intel Xeon Platinum 8573C for both modes in attempt 1, an AMD EPYC 9V74 (Tabular) and a 9V45 (Multidimensional) in attempt 2, a Xeon Platinum 8573C (Tabular) and an AMD EPYC 7763 (Multidimensional) in attempt 3, and an AMD EPYC 7763 (Tabular) and a Xeon Platinum 8573C (Multidimensional) in attempt 4.
- **Attempt 3 was worse than attempts 1 and 2 on seven of the ten reported lines:** all four beside the .NET driver, both at 100 Mbit/s, and `DAX fact table`. Attempt 4 was worse still on one of them, the Tabular `dense at 100 Mbit/s`. The floor's own statements did not move with attempt 3. Its Multidimensional job drew the EPYC 7763, the slowest processor seen in these runs, but its Tabular job drew the one attempt 1 had. Nobody has looked into why.

The server's CPU in the same attempts, in seconds, the other arm's and then that build's:

| Line | The other arm | Attempt 1 | Attempt 2 | Attempt 3 | Attempt 4 | That build used |
|---|---|---|---|---|---|---|
| Tabular, `dense` | 0.3.2 | 11.73 / 7.70 | 12.42 / 8.22 | 15.78 / 11.08 | 26.17 / 14.95 | 30 to 43% less |
| Tabular, `mostly empty` | 0.3.2 | 10.58 / 7.78 | 10.81 / 8.03 | 13.80 / 11.28 | 20.20 / 13.58 | 18 to 33% less |
| Multidimensional, `dense` | 0.3.2 | 24.16 / 17.34 | 23.84 / 17.55 | 28.81 / 21.64 | 23.53 / 17.62 | 25 to 28% less |
| Multidimensional, `mostly empty` | 0.3.2 | 22.16 / 14.84 | 21.97 / 14.72 | 28.28 / 18.06 | 22.02 / 14.86 | 33 to 36% less |
| Tabular, `dense at 100 Mbit/s` | 0.3.2 | 17.41 / 14.45 | 13.73 / 11.61 | 19.06 / 15.12 | 20.30 / 18.45 | 9 to 21% less |
| Tabular, `DAX fact table` | 0.3.2 | 53.14 / 34.55 | 40.67 / 28.56 | 54.45 / 38.92 | 61.84 / 40.17 | 29 to 35% less |
| Multidimensional, `dense at 100 Mbit/s` | 0.3.2 | 21.36 / 18.50 | 13.69 / 11.31 | 25.91 / 24.39 | 24.86 / 21.70 | 6 to 17% less |
| Multidimensional, `sample cube sales` | 0.3.2 | 2.36 / 1.97 | 1.52 / 1.23 | 2.77 / 2.23 | 2.69 / 2.25 | 16 to 19% less |
| Multidimensional, `sample cube mostly empty` | 0.3.2 | 14.92 / 12.05 | 10.30 / 8.12 | 19.08 / 14.12 | 17.41 / 13.91 | 19 to 26% less |
| Multidimensional, `DAX customers table` | 0.3.2 | 1.17 / 0.70 | 0.78 / 0.45 | 1.64 / 0.88 | 1.28 / 0.86 | 33 to 46% less |
| Tabular, `dense beside the .NET driver` | ADOMD.NET | 11.84 / 12.81 | 10.22 / 11.22 | 12.52 / 13.66 | 13.66 / 16.11 | 8 to 18% more |
| Tabular, `mostly empty beside the .NET driver` | ADOMD.NET | 11.81 / 12.17 | 10.62 / 11.00 | 12.48 / 13.19 | 13.19 / 14.03 | 3 to 6% more |
| Multidimensional, `dense beside the .NET driver` | ADOMD.NET | 15.72 / 18.44 | 11.16 / 13.47 | 21.09 / 24.00 | 18.25 / 21.19 | 14 to 21% more |
| Multidimensional, `mostly empty beside the .NET driver` | ADOMD.NET | 13.52 / 15.31 | 9.08 / 10.52 | 17.16 / 20.00 | 16.00 / 17.75 | 11 to 17% more |

- **Against 0.3.2 that build cost the server less CPU on every line.**
- **Against the .NET driver it cost the server more on all four statements, in every attempt,** also where it took less time. Nobody has looked into why.

The peak memory in the same attempts, the lowest and the highest of them:

| Read | 0.3.2 | That build | The .NET driver |
|---|---|---|---|
| Tabular, `dense` and `mostly empty` | 77 to 78 MiB | 76 to 78 MiB | 59 to 124 MiB |
| Tabular, `DAX fact table` | 605 MiB | 605 MiB | not read |
| Multidimensional, `dense` | 115 to 117 MiB | 115 to 117 MiB | 59 to 124 MiB |
| Multidimensional, `mostly empty` | 126 MiB | 126 MiB | 59 to 124 MiB |
| Multidimensional, `sample cube sales` | 45 to 46 MiB | 45 MiB | not read |
| Multidimensional, `sample cube mostly empty` | 77 MiB | 77 MiB | not read |
| Multidimensional, `DAX customers table` | 55 MiB | 55 to 56 MiB | not read |

- **The two builds of scoot held the same memory,** to within 1 MiB in each job.
- **The .NET driver held 59 MiB on the AMD processors and 123 to 124 MiB on the Intel one.** Nobody has looked into why.

The line from Linux, the middle of three rounds (#586). It was measured in attempts 3 and 4 above, runs 53238637817 and 53244241627, and alone in run 53238637878, at `af727bb`, a throwaway commit on `da51c0e` that changes the workflow's file and nothing else. Both builds landed the same digest each time:

| `dense from Linux` | Run | Processor | 0.3.2 on Linux | That build on Linux | Ratio, middle (least to most) |
|---|---|---|---|---|---|
| Tabular | 53238637817 | Intel Xeon Platinum 8573C | 24.55 s | 15.29 s | 0.63 (0.61 to 0.63) |
| | 53238637878 | AMD EPYC 7763 | 29.76 s | 16.40 s | 0.55 (0.53 to 0.56) |
| | 53244241627 | AMD EPYC 7763 | 30.22 s | 16.12 s | 0.53 (0.53 to 0.55) |
| Multidimensional | 53238637817 | AMD EPYC 7763 | 30.44 s | 15.38 s | 0.50 (0.49 to 0.51) |
| | 53238637878 | Intel Xeon Platinum 8573C | 26.25 s | 13.91 s | 0.53 (0.52 to 0.54) |
| | 53244241627 | Intel Xeon Platinum 8573C | 25.06 s | 13.58 s | 0.54 (0.54 to 0.54) |

From Linux too that build cost the server less CPU than 0.3.2, by 34 to 46%, and the two held the same memory: 107 and 115 MiB on Tabular, 146 to 154 MiB on Multidimensional, to within 1 MiB in each job.

Setting up WSL 2 took 48 to 57 seconds in those four jobs, 30 to 37 of them the update of WSL.

The headroom and where the time goes, for the text reader as it is on `main`, reading compressed text (#618). One attempt, Actions run 53287901539, at `038f8a7`, whose read path is `main`'s at `14b79b1`. The Tabular job drew an AMD EPYC 9V74 and the Multidimensional one an Intel Xeon Platinum 8573C. Each time is the middle of three rounds, and each headroom the middle of the rounds' own:

| Statement | From the server | Rows a second | From the playback | Rows a second | Headroom, middle (least to most) |
|---|---|---|---|---|---|
| Tabular, `dense` | 13.48 s | 74,195 | 4.12 s | 242,903 | 3.28 (3.26 to 3.28) |
| Tabular, `mostly empty` | 12.99 s | 77,008 | 2.11 s | 473,140 | 6.16 (6.14 to 6.18) |
| Multidimensional, `dense` | 12.84 s | 155,732 | 7.93 s | 252,260 | 1.62 (1.60 to 1.65) |
| Multidimensional, `mostly empty` | 9.76 s | 204,991 | 5.01 s | 399,428 | 1.95 (1.93 to 1.97) |

- **On Tabular the server is the limit.** scoot lands the same reply in a third and a sixth of the time when nothing holds the bytes back.
- **On Multidimensional scoot is near it.** With the server taken away the read is not twice as fast.
- **A trial before it,** run 53286203720, gave 3.23 (3.22 to 3.31) for the Tabular `dense` statement on a Xeon Platinum 8573C: 13.12 s from the server and 4.07 s from the playback.

The share of the read's time in each part, by the build that measures, the three rounds together:

| Statement | Read from | Whole | Waiting for bytes | Unsealing | Decompression | XML | Values | Batches | Waiting for DuckDB | The rest | Samples |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Tabular, `dense` | The server | 14.48 s | 93.3% | 0.3% | 0.3% | 4.9% | 0.9% | 0.2% | 0.0% | 0.1% | 41,044 |
| | The playback | 4.41 s | 1.1% | 5.1% | 6.0% | 76.4% | 7.5% | 3.6% | 0.1% | 0.1% | 13,077 |
| Tabular, `mostly empty` | The server | 13.65 s | 94.0% | 0.1% | 0.2% | 4.7% | 0.6% | 0.3% | 0.0% | 0.1% | 40,092 |
| | The playback | 2.23 s | 1.0% | 3.9% | 4.8% | 77.5% | 7.4% | 4.8% | 0.4% | 0.2% | 6,573 |
| Multidimensional, `dense` | The server | 13.27 s | 43.5% | 2.9% | 4.3% | 43.2% | 3.9% | 2.1% | 0.1% | 0.1% | 35,536 |
| | The playback | 8.45 s | 1.3% | 5.6% | 7.1% | 73.2% | 8.6% | 4.0% | 0.1% | 0.0% | 25,266 |
| Multidimensional, `mostly empty` | The server | 9.69 s | 57.6% | 1.1% | 2.0% | 34.2% | 3.0% | 1.8% | 0.1% | 0.1% | 23,665 |
| | The playback | 5.40 s | 1.0% | 4.1% | 5.3% | 77.5% | 7.3% | 4.4% | 0.4% | 0.2% | 16,081 |

- **From a Tabular server, 93 to 94% of the read is waiting for its bytes.** From a Multidimensional one it is 44 and 58%, and finding the rows in the XML is 43 and 34%.
- **Of scoot's own work, finding the rows in the XML is about three quarters:** 73 to 78% of every read from the playback. Unsealing and decompression together are 9 to 13%, reading the cells into values 7 to 9%, and setting them into batches 4 to 5%.
- **The rest is 0.2% at most,** and it is counted, not left over.
- **DuckDB limits nothing.** The reader waited for it for 0.4% of a read at most. On its own side the table function was waiting for the reader's rows for 91 to 95% of the extract from the server, and for 75 to 88% from the playback, where copying batches into chunks was 8 to 18% and DuckDB's own work 4 to 7%.
- **The measuring cost 0 to 8% of a read from the server and 6 to 8% from the playback:** the time of the build that measures over this build's, the middle of three rounds, was 1.08, 1.05, 1.03 and 1.00 from the server and 1.07, 1.06, 1.07 and 1.08 from the playback. The marks are in the XML and the values, so those two shares are a little larger than they are in the build the ratio is of.
- **The ratios of the same jobs were 0.66, 0.73, 0.66 and 0.56,** where attempts 1 to 3 above gave 0.65 to 0.66, 0.74, 0.67 and 0.56 to 0.59. On the Xeon Platinum 8573C, which attempt 3 also drew for Multidimensional, this build took 13.04 s and 9.57 s where it took 13.05 s and 9.75 s then.
- **The replies** were 54.1 MB (Tabular `dense`), 21.1 MB (Tabular `mostly empty`), 125.1 MB (Multidimensional `dense`) and 54.2 MB (Multidimensional `mostly empty`) below the seal, each in one sealed frame to a DIME record. The Tabular `dense` reply had the same SHA-256 in the trial and in the attempt, on two runners.

An earlier run, 53221927955, measured a build whose reader was still 0.3.2's own, so its ratios show how far two equal sides can stand apart (#584, at `9c93b0c`, the middle of five rounds):

| Statement | Processor | 0.3.2 | That build | Ratio, middle (least to most) |
|---|---|---|---|---|
| Tabular, `dense` | Intel Xeon Platinum 8573C | 20.39 s | 20.43 s | 1.00 (0.99 to 1.02) |
| Tabular, `mostly empty` | The same | 17.79 s | 17.77 s | 0.99 (0.99 to 1.01) |
| Multidimensional, `dense` | AMD EPYC 9V74 | 16.07 s | 16.18 s | 1.00 (0.98 to 1.01) |
| Multidimensional, `mostly empty` | The same | 13.16 s | 13.14 s | 1.00 (0.99 to 1.01) |
