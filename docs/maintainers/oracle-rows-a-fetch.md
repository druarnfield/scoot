# How many rows Oracle sends at a time

Scoot has Oracle send 25,000 rows at a time (`prefetchRows` in `internal/oracle/oracle.go`). For the next ones it asks again, and waits a round trip. It was 1,000 until #388, for which this was measured: what a read takes at each of six numbers, with Oracle about 15 ms away and with Oracle on the same machine.

**The owner decided on these figures: fixed at 25,000, not 65,535, not worked out from the row, not a setting.** [ADR 0015](../adr/0015-rows-read-in-go-reach-duckdb-through-one-table-function.md#amendment-oracle-sends-25000-rows-at-a-time) has the reasons.

- **At 15 ms, 25,000 rows a fetch read whole tables about two times (wide rows) to five times (narrow) as fast as 1,000,** and the two columns of a sweep's key read twelve times as fast.
- **Past 25,000 only the key read still gained,** about half a second for each million rows.
- **With Oracle close by, no read was slower with more rows a fetch.** The key read took a third of its time at 25,000.
- **More rows a fetch cost scoot at most 20 MB of memory and Oracle none,** even with wide rows and LOBs. A cancel stayed as quick.
- **The driver can ask for 65,535 rows at most.** Above that it asks for far fewer, and says nothing.

## With Oracle at a distance

Seconds, the middle one of three rounds with the least and the most in brackets. The LOBs were read once.

| Rows a fetch | Key read, 1,000,000 rows | Narrow, 1,000,000 rows | Wide, 300,000 rows | LOBs, 20,000 rows |
|---|---|---|---|---|
| 1,000 | 15.23 (15.22 to 17.30) | 19.83 (17.04 to 32.32) | 8.58 (7.84 to 9.75) | 5.65 |
| 2,500 | 6.88 (6.51 to 7.77) | 10.79 (9.17 to 12.81) | 5.48 (5.35 to 5.68) | 6.44 |
| 5,000 | 3.71 (3.44 to 4.02) | 7.34 (7.27 to 7.65) | 4.48 (4.37 to 4.54) | 6.20 |
| 10,000 | 2.12 (2.02 to 2.31) | 5.60 (4.82 to 5.87) | 4.22 (4.01 to 4.83) | 6.74 |
| 25,000 | 1.27 (1.05 to 2.14) | 3.77 (3.44 to 3.80) | 4.52 (3.69 to 6.46) | 6.27 |
| 65,535 | 0.71 (0.66 to 1.40) | 3.82 (2.79 to 4.21) | 4.14 (3.51 to 12.09) | 6.25 |

- **The time saved is round trips.** A million rows are 1,006 trips at 1,000 a fetch, 46 at 25,000 and 21 at 65,535. At 1,000 Oracle waited for scoot to ask for 15.05 of the key read's 15.23 seconds.
- **Wide rows stop gaining at about 5,000 rows a fetch,** because most of their time is the 313 MB on the link.
- **A second run of the wide rows,** three rounds, took 11.05 (8.26 to 12.97) at 1,000, 4.06 (3.70 to 4.38) at 10,000 and 4.49 (4.44 to 5.23) at 65,535.
- **The LOBs gained nothing.** They are 480 MB in 20,000 rows, so 1,000 a fetch is only 20 fetches.

## With Oracle close by

The same reads with Oracle on the machine scoot runs on, and the three tables of [the Oracle read floor](benchmarks.md#the-oracle-read-floor). Five rounds.

| Rows a fetch | Key read | Narrow | Wide | LOBs |
|---|---|---|---|---|
| 1,000 | 1.80 (1.50 to 2.36) | 4.41 (3.31 to 5.24) | 3.34 (2.59 to 4.19) | 5.59 (4.13 to 6.11) |
| 2,500 | 1.04 (1.00 to 3.19) | 3.77 (2.96 to 4.38) | 2.77 (2.55 to 4.11) | 4.51 (4.01 to 6.76) |
| 5,000 | 0.93 (0.75 to 3.57) | 3.40 (2.70 to 3.91) | 2.76 (1.98 to 3.21) | 4.14 (4.00 to 4.99) |
| 10,000 | 0.66 (0.54 to 1.15) | 2.37 (2.31 to 2.88) | 2.47 (2.29 to 2.74) | 4.13 (4.01 to 6.05) |
| 25,000 | 0.61 (0.48 to 0.75) | 2.81 (2.22 to 3.00) | 2.23 (1.99 to 3.01) | 4.28 (2.91 to 5.89) |
| 65,535 | 0.62 (0.36 to 0.80) | 2.62 (2.34 to 3.05) | 2.13 (1.79 to 2.53) | 3.82 (2.99 to 4.23) |

| Rows a fetch | Floor: fact, 1,000,000 rows | Floor: wide, 400,000 rows | Floor: dates, 400,000 rows |
|---|---|---|---|
| 1,000 | 2.41 (2.13 to 3.41) | 3.29 (2.93 to 5.86) | 1.50 (1.38 to 2.04) |
| 2,500 | 1.91 (1.66 to 2.45) | 2.96 (2.61 to 3.99) | 1.34 (0.82 to 1.52) |
| 5,000 | 1.96 (1.23 to 2.25) | 2.47 (1.99 to 3.78) | 0.79 (0.68 to 2.25) |
| 10,000 | 1.38 (1.21 to 1.53) | 3.05 (2.13 to 3.81) | 0.86 (0.58 to 1.29) |
| 25,000 | 1.20 (1.04 to 1.91) | 2.24 (2.06 to 3.55) | 0.69 (0.63 to 0.96) |
| 65,535 | 1.02 (0.93 to 1.09) | 2.44 (2.06 to 2.89) | 0.73 (0.61 to 0.79) |

**This does not measure the floor.** The floor is scoot's time over the extension's, on a GitHub runner. These figures say only that scoot's side of it does not get slower. A change of the number is a reason to measure the floor again. A local run at `ROWS=20000` says nothing about it: some reads take 35 ms there, and two of six runs failed by chance.

## What a larger number costs

| | At 1,000 | At 25,000 | At 65,535 |
|---|---|---|---|
| Scoot's own memory, wide rows, far and near | 12 and 17 MB | 18 and 34 MB | 17 and 34 MB |
| Scoot's own memory, LOBs, near | 65 MB | 57 MB | 57 MB |
| Oracle's memory for the session, any read | 3 to 5 MB | 3 to 5 MB | 3 to 5 MB |
| A cancelled read, at most | 0.08 s | 0.07 s | 0.15 s |

- **Memory does not follow the fetch, because neither side holds one.** Oracle sends it in packets, and scoot decodes each packet's rows as it arrives. 65,535 wide rows are 68 MB.
- **The memory figures are middle ones,** of each read's highest. A session that also had to make a plan for the measurement's own queries held up to 11 MB.
- **Scoot's own memory** is the most its Go objects held during a read. DuckDB's is not in it, and does not depend on the fetch.
- **A cancelled read** is timed from the cancel, at the first rows, until its connection is closed. For the far reads the close was timed only with wide rows, at 1,000, 10,000 and 65,535.

## What else bounds a fetch

- **The driver, at 65,535 rows.** The value stays clear of it. The first fetch comes with the execute and has its number in four bytes. For every other the driver writes two, and of a number that needs three it writes the first two: asked for 100,000 it brings them once and then 390 at a time. `TestAFetchHoldsAtMost65535Rows` holds this.
- **25 means something else to the driver.** It then works the number out itself, to fill 128 KB by the declared widths of the columns. By its arithmetic that is about 4,500 rows for the key read, 490 for the narrow rows and 100 for the wide ones, so fewer than 1,000 for whole tables. It was not run.
- **The packet does not bound it.** Scoot asks for packets of 2 MB and the server settles the size: about 8 KB from XE 21c and 64 KB from Free 26ai. A fetch is as many packets as it needs, with no round trip between them.

## How it was measured

- **On 27 December 2026.** The far reads were made from 18:36 to 18:48, and the near ones from 18:48 to 19:03.
- **Far** is the `oracle` [dev server](../agents/dev-servers.md) on Azure, Oracle Free 26ai with encryption required. Opening a connection to its port, which is one round trip, took 14.6 ms (13.1 to 18.6).
- **Near** is Oracle XE 21c in Docker on the dev machine, without encryption, and shared with other sessions.
- **Both Oracles use 2 CPU threads and 2 GB of memory at most,** whatever their machine has. **Take the figures as a floor:** a larger Oracle sends faster, and then round trips are a larger part of a read.
- **Scoot ran on the dev machine,** with 16 virtual processors and 62 GB of memory. Its load average was 1.4 to 3.4 during the far reads and 3 to 8 during the near ones. An earlier near run, at a load of 6 to 29, showed the same direction with wider spreads.
- **A read is scoot's own,** on a new connection, into a DuckDB table: the time from asking for the columns' types to the last row landed. Connecting is not in it. The numbers took turns, and the table was in Oracle's memory as far as it fits.
- **The rows** are like those of [the sweep across servers](merge-on-a-large-target.md#how-it-was-made): narrow ones took 138 bytes each on the network and wide ones about 1,040. The key read is the key and the watermark, 14 bytes, from a table without an index. The LOBs are CLOBs of 12,000 characters.
- **Oracle itself counted** the round trips, the bytes, the packets, its waits and its session's memory.

## Measuring again

```sh
make measure-oracle-fetch-dev-servers ROUNDS=3
make measure-oracle-fetch ROUNDS=5
```

The first needs the `oracle` dev server alone and moves about 20 GB out of Azure, about 9 of them the LOBs. The second reads the Oracle of the test databases. No test run includes either.

| Variable | Default | |
|---|---|---|
| `ROWS` | 1,000,000 | Rows of the key read, the narrow table and the floor's fact table. The other two of the floor have two for each five of it, and the LOBs one for each fifty |
| `FETCH_WIDE_ROWS` | 300,000 | Rows of the wide table |
| `FETCH_SIZES` | `1000 2500 5000 10000 25000 65535` | The numbers of rows a fetch |
| `ROUNDS` | 3 | How often each is counted, after one read that is not |
| `PARTS` | all; for the dev server all but the floor's | A `go test -run` pattern of `keys`, `narrow`, `wide`, `lobs`, `floor-fact`, `floor-wide` and `floor-dates` |
| `MEASURE_LIMIT` | 30m | When it stops by itself. Two minutes before that it ends the read under way, prints what it had and drops its tables |

The number of rows is changed by a hook of the tests alone (`ConnectFetching`). Scoot has no such setting.

## What was not measured

- **The number at more than a million rows,** or at a distance other than 15 ms. Round trips grow with both.
- **An Oracle 19c,** and one that is not held to 2 threads and 2 GB.
- **A query that Oracle is slow to find rows for.**
- **A whole run.** Only the read changes with the number.
