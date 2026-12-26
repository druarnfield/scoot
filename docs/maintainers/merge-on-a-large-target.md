# Merge on a large target

For the contributor who changes how a merge works, or the advice about it. It says what a merge into ten million rows takes beside `full`, what the indexes at the target and at the source are worth, and how to measure again. [A sweep](#a-sweep-as-the-table-grows) has been measured up to a million rows only. [The authoring guide's advice](../authoring.md#when-merge-is-worth-it-and-which-indexes-to-have) rests on these figures: change them together (#299).

## What the figures say

- **At 0.1% and 1% of the rows changed, a merge took less time than `full`** on every target. At 10% it gained nothing that can be told from the spread, and on an index that starts with another column it was slower. Where between 1% and 10% the two meet was not measured.
- **A merge locks the target for far longer.** The lock lasts from the start of the delete to the commit: about 1 to 3 seconds at 0.1%, 5 to 25 at 1% and 37 to 76 at 10%, against less than 0.1 seconds for `full`.
- **An index on the key is used to find the rows only at 0.1%.** At 1% and 10% SQL Server reads the whole target, as it does with a heap.
- **An index that starts with another column is never used to find them,** and the insert still pays for it: like the index on the key, it makes the insert read far more pages than a heap does.
- **With a key of text, the test for keys that are only alike takes nearly half the run** at 10% with an index on the key. It comes before the lock.
- **A source's index on the watermark is used at 0.1%,** and beyond that only by Oracle, for rows that lie together.

## Measuring

```sh
SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-merge DATABASE_SET=2 ROWS=10000000 ROUNDS=3 MEASURE=
```

That is all of it, and takes hours. Without variables, `make measure-merge` tries the harness on 100,000 rows in about a minute. The tests are in `internal/engine/local/measure_merge_test.go` and skip themselves in every other test run.

| Variable | Default | |
|---|---|---|
| `SCOOT_TEST_MSSQL_MEMORY_MB` | 3072 | SQL Server 2019's memory. The figures below need 16384 |
| `ROWS` | 100,000 | Rows of the source and the target, a multiple of 10,000 |
| `ROUNDS` | 1 | How often each case is counted, after a first time that is not. 0 counts that first time alone |
| `CHANGED` | all | The percentages to measure, of `0.1 1 10`, and `100` for the newest version of each key |
| `MEASURE` | `IntoATarget/plain,_scattered` | A `go test -run` pattern: `IntoATarget`, `BesideFull`, `KeepingTheNewest`, `ReadOfASQLServerSource`, `ReadOfAnOracleSource`, [those of a sweep](#measuring-a-sweep), or a case within one, such as `IntoATarget/tested,_scattered/index_on_the_key` |
| `CASES` | all | For `UnderASweep`, a regular expression that a case's name must match, such as `scattered` |
| `MEASURE_LIMIT` | 12h | How long it may go on. A minute before the end, and 4 more for ten million rows, the run under way is cancelled, and the measurement drops its databases and fails |

- **The memory needs a set of test databases of its own,** which `DATABASE_SET=2` is. Give both on every `make` call: without the memory, `make` stops, because it would put the server back to 3 GB.
- **It stops on a server that is too small:** one with less memory than eight times the table. Such a server times its disk.
- **Have the machine to yourself.** Do not run two parts at once. The measurement makes and drops its own databases, and needs about 20 GB of disk for them. A run that is killed leaves them behind.

### How it is measured

- **The orders are made up:** rows of about 170 bytes, 1.5 GB in all. *Scattered* changes lie evenly over the whole table. *Newest keys* are the rows added last, which lie together.
- **A run is scoot's own,** from the read of the source to the commit, with nothing of either database in memory at its start. Each round reads the same rows again and replaces them. Source and target are on one server.
- **A plain merge** has a key of whole numbers and no overlap. **A tested one** has a key of text, so keys that are only alike are looked for, and an overlap that takes in every row it reads but one, so late rows are counted. That is the most the late-row count can cost.
- **SQL Server itself says** how long each statement took, how many 8 KB pages it read and when the target was let go, through an event session. The plans are those it kept.
- **A figure is the middle one in seconds,** with the least and the most in brackets. Pages are those of the last round.

### How far to trust them

Measured on 26 December 2026, and the 3 GB figures in the night before, on a machine with an AMD EPYC processor, 16 virtual processors and 62 GB of memory, under Ubuntu 24.04. SQL Server 2019 (15.0.4520) Developer ran in Docker with 16 GB; Oracle was XE 21c, which uses two threads.

**The machine was not steady.** It also ran other services, and its disk took 6 to 11 ms to answer a request while the plain merges were timed, against 2 to 4 ms at quieter times. The cause is not known. The parts took turns, so a layout may have had a slower disk than another. Compare two times only where their spreads are far apart. The plans and the pages do not depend on this.

## Merge into ten million rows

Three rounds each. A plain merge, changes scattered:

| Target | Changed | Extract | Load | Delete | Insert | Locked | Whole run |
|---|---|---|---|---|---|---|---|
| Heap | 0.1% | 1.73 (1.35 to 3.06) | 0.198 (0.172 to 0.930) | 2.47 (2.13 to 3.90) | 0.018 (0.017 to 0.027) | 2.57 (2.19 to 4.02) | 5.06 (4.10 to 8.94) |
| | 1% | 3.62 (3.53 to 6.90) | 1.30 (0.98 to 1.59) | 4.62 (2.89 to 5.56) | 1.58 (1.26 to 2.99) | 5.95 (5.94 to 7.21) | 11.49 (10.89 to 15.82) |
| | 10% | 10.37 (10.02 to 11.43) | 3.96 (2.67 to 4.47) | 34.93 (17.72 to 47.03) | 8.11 (2.91 to 22.11) | 43.12 (20.68 to 69.88) | 59.13 (35.71 to 82.83) |
| Index on the key | 0.1% | 1.62 (1.24 to 2.02) | 0.183 (0.173 to 0.191) | 1.01 (0.94 to 6.19) | 0.19 (0.17 to 7.12) | 1.22 (1.17 to 13.47) | 3.28 (3.08 to 16.01) |
| | 1% | 1.05 (1.00 to 4.97) | 0.92 (0.87 to 1.49) | 3.02 (2.26 to 13.29) | 1.93 (1.88 to 2.11) | 5.00 (4.18 to 15.45) | 7.24 (6.48 to 23.59) |
| | 10% | 9.75 (9.11 to 10.43) | 2.33 (2.09 to 8.02) | 15.71 (13.38 to 32.74) | 20.93 (18.89 to 22.89) | 36.68 (32.30 to 55.70) | 49.30 (43.78 to 74.89) |
| Index on the date, then the key | 0.1% | 1.87 (1.80 to 1.88) | 0.221 (0.200 to 0.473) | 2.65 (2.11 to 8.99) | 0.22 (0.19 to 1.17) | 2.97 (2.47 to 10.71) | 5.38 (5.26 to 13.29) |
| | 1% | 4.77 (1.88 to 4.77) | 1.54 (1.12 to 3.00) | 7.51 (3.08 to 9.15) | 21.01 (16.12 to 25.40) | 25.43 (24.16 to 32.97) | 33.85 (27.77 to 41.62) |
| | 10% | 19.14 (11.70 to 22.06) | 5.82 (3.03 to 6.15) | 43.20 (40.99 to 57.57) | 26.62 (26.49 to 32.80) | 76.18 (67.56 to 84.32) | 102.15 (82.89 to 113.06) |

The same with the newest keys, on the index on the key alone:

| Changed | Extract | Load | Delete | Insert | Locked | Whole run |
|---|---|---|---|---|---|---|
| 0.1% | 0.202 (0.130 to 0.315) | 0.186 (0.164 to 0.392) | 0.735 (0.717 to 0.776) | 0.233 (0.147 to 0.248) | 1.01 (0.97 to 1.02) | 1.75 (1.62 to 2.11) |
| 1% | 1.59 (1.58 to 2.24) | 0.884 (0.792 to 0.927) | 1.16 (0.91 to 1.55) | 1.11 (0.76 to 1.38) | 2.36 (1.71 to 3.02) | 6.01 (4.46 to 6.08) |
| 10% | 6.25 (3.68 to 8.42) | 2.83 (2.67 to 4.29) | 33.69 (27.57 to 64.86) | 14.97 (13.38 to 27.32) | 47.12 (42.61 to 92.22) | 56.35 (54.24 to 100.73) |

`full`, which loads all ten million rows whatever changed:

| Target | Rounds | Extract | Load, with the index | The index build | Locked | Whole run |
|---|---|---|---|---|---|---|
| Heap | 3 | 31.22 (26.76 to 41.37) | 12.55 (11.81 to 17.67) | none | 0.036 (0.030 to 0.038) | 44.41 (39.32 to 59.89) |
| Index on the key | 5 | 29.45 (25.83 to 32.61) | 26.53 (25.47 to 38.62) | 14.29 (13.39 to 21.74) | 0.045 (0.037 to 0.091) | 56.18 (54.90 to 72.11) |
| Index on the date, then the key | 3 | 29.23 (25.85 to 32.42) | 38.38 (25.32 to 42.40) | 16.39 (13.53 to 25.16) | 0.039 (0.036 to 0.039) | 64.73 (58.28 to 72.15) |

How the delete found the rows, and the pages it and the insert read, with changes scattered. The plan was the same in every round:

| Target | Changed | The target was read by | Delete, pages | Insert, pages |
|---|---|---|---|---|
| Heap | 0.1% | A scan | 230,617 | 804 |
| | 1% | A scan | 343,693 | 21,469 |
| | 10% | A scan | 1,418,073 | 52,869 |
| Index on the key | 0.1% | A seek for each row | 175,227 | 44,923 |
| | 1% | A scan | 625,166 | 446,451 |
| | 10% | A scan | 4,470,654 | 4,478,213 |
| Index on the date, then the key | 0.1% | A scan | 247,524 | 44,659 |
| | 1% | A scan | 625,112 | 446,854 |
| | 10% | A scan | 4,474,547 | 4,482,807 |

With the newest keys, the index on the key was sought at 0.1% and 1% and scanned at 10%.

**A heap grew:** from 1,529 to 1,682 MiB over twelve merges that replaced 4,440,000 rows in all. The two indexed targets kept their size.

## The two tests before the lock

A key of text and an overlap, changes scattered, index on the key, three rounds. Both tests are part of the load:

| Changed | Load | Keys only alike | Late rows | Locked | Whole run |
|---|---|---|---|---|---|
| 0.1% | 1.51 (1.24 to 1.79) | 0.95 (0.86 to 1.26) | 0.266 (0.217 to 0.330) | 0.440 (0.418 to 0.544) | 3.79 (3.23 to 4.44) |
| 1% | 3.64 (2.14 to 3.68) | 1.89 (0.95 to 2.01) | 0.85 (0.52 to 1.10) | 7.57 (3.98 to 16.73) | 13.10 (7.48 to 21.73) |
| 10% | 51.92 (47.22 to 57.11) | 46.43 (43.39 to 48.90) | 1.81 (1.04 to 2.78) | 38.87 (32.53 to 40.73) | 103.87 (89.47 to 106.20) |

Both join the load table to the target by the key. At 10% SQL Server chose an adaptive join for the late rows, which read 227,684 pages. For the keys it chose to seek each of the million rows by itself, on one processor, and read 6,631,083.

**A hash join was tried** for the keys at 10%, by a hint that is not in scoot, three rounds: the test took 13.44 seconds (3.23 to 18.30) in place of 46.43, and read 223,771 pages, 30 times fewer. The whole run took 93.23 (73.59 to 125.26), which cannot be told from the run without it. What the hint does to 0.1% and 1%, or on the other targets, was not tried.

## The newest version of each key

One full refresh under `duplicate_keys: newest`, with a key of whole numbers and two versions of each key in ten million rows, **timed once**: 219 seconds in all. Leaving out the older versions took 177 of them and read 5,988,848 pages. The target was locked for 0.1 seconds.

## The read of the source

Extracts from ten million rows, by a filter on the watermark. The nullable column is NULL in one row of 100,000, and scoot asks for those rows on every run.

### SQL Server

Three rounds. "Seek" means that the filter used the index and fetched each row from the table:

| Watermark | Index on it | 0.1% | 1% | 10% |
|---|---|---|---|---|
| NOT NULL, scattered | No | Scan, 0.91 (0.79 to 1.02) | Scan, 0.918 (0.830 to 0.957) | Scan, 9.92 (9.73 to 12.28) |
| | Yes | **Seek**, 1.56 (1.40 to 1.67) | Scan, 1.17 (1.02 to 1.25) | Scan, 9.77 (9.65 to 11.09) |
| nullable, scattered | No | Scan, 1.26 (0.83 to 1.29) | Scan, 1.57 (1.27 to 1.59) | Scan, 8.36 (8.31 to 9.96) |
| | Yes | **Seek**, 0.446 (0.288 to 0.906) | Scan, 1.29 (0.97 to 1.65) | Scan, 9.52 (8.39 to 11.20) |
| NOT NULL, newest keys | Yes | **Seek**, 0.134 (0.112 to 0.150) | Scan, 1.17 (1.11 to 1.35) | Scan, 6.04 (3.97 to 6.26) |

The NULLs do not keep SQL Server from the index: it seeks twice, once for them. With scattered changes the index showed no sure gain even where it was used: it was slower on one column and faster on the other.

### Oracle

Five rounds:

| Watermark | Index | 0.1% | 1% | 10% |
|---|---|---|---|---|
| NOT NULL, scattered | None | Scan, 1.42 (1.30 to 1.55) | Scan, 1.86 (1.83 to 2.14) | Scan, 5.29 (5.09 to 5.61) |
| | `(changed_at)` | **Index**, 0.360 (0.299 to 0.397) | Scan, 1.90 (1.86 to 2.16) | Scan, 7.64 (6.39 to 9.37) |
| nullable, scattered | None | Scan, 2.16 (1.87 to 2.70) | Scan, 2.35 (2.31 to 2.56) | Scan, 6.12 (5.01 to 7.03) |
| | `(changed_at)` | Scan, 1.79 (1.72 to 1.89) | Scan, 2.23 (2.18 to 3.83) | Scan, 4.93 (4.56 to 5.20) |
| | `(changed_at, 0)` | **Index**, 0.306 (0.288 to 0.320) | Scan, 2.03 (1.97 to 2.24) | Scan, 5.07 (4.94 to 7.89) |
| NOT NULL, newest keys | `(changed_at)` | **Index**, 0.091 (0.047 to 0.144) | **Index**, 0.588 (0.425 to 0.663) | **Index**, 4.20 (3.87 to 10.53) |

**An index on a nullable column alone is never used.** Oracle leaves a row out of an index when all the index's columns are NULL, so the index cannot find the NULLs that scoot asks for. A constant as a second column puts every row in it. In two of the five rounds with `(changed_at, 0)` at 0.1% the plan was not caught: the lookup took that of scoot's query for the columns, which reads no row. The lookup is mended, and the times of all five rounds lie together.

## A server short of memory

The same target on SQL Server 2019 held to 3 GB, of which it gave itself 2 GB, five rounds each. No conclusion here rests on these times:

| | Changed | Locked | Whole run |
|---|---|---|---|
| Merge, plain, scattered, heap | 0.1% | 4.00 (3.37 to 7.39) | 6.77 (5.95 to 9.86) |
| | 1% | 5.08 (4.69 to 8.18) | 8.69 (7.51 to 11.60) |
| | 10% | 17.78 (14.65 to 25.91) | 30.98 (29.16 to 47.44) |
| the same, index on the key | 0.1% | 2.92 (1.35 to 3.63) | 5.42 (3.75 to 7.20) |
| | 1% | 19.82 (8.95 to 21.65) | 24.52 (11.84 to 27.39) |
| | 10% | 100.57 (64.84 to 108.18) | 112.93 (84.97 to 123.74) |
| the same, index on the date, then the key | 0.1% | 5.42 (3.26 to 8.88) | 8.96 (5.91 to 11.62) |
| | 1% | 29.90 (13.82 to 31.61) | 33.52 (18.37 to 35.69) |
| | 10% | 98.24 (93.68 to 108.84) | 116.25 (105.23 to 140.96) |
| `full`, heap | all | 0.048 (0.031 to 0.136) | 52.35 (43.84 to 57.11) |
| `full`, index on the key | all | 0.076 (0.049 to 0.093) | 77.10 (68.03 to 105.42) |
| `full`, index on the date, then the key | all | 0.057 (0.045 to 0.088) | 90.20 (86.11 to 97.14) |

The heap was quicker here at 10% than with 16 GB, which more memory cannot explain. It shows how far the machine alone moves these times.

## A sweep as the table grows

A small trial, up to a million rows, to find what a sweep costs before anything large is measured (#330). `make measure-sweep` repeats it:

```sh
SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-sweep DATABASE_SET=2
```

It measures 150,000, 500,000 and 1,000,000 rows, each with a key of whole numbers and with a key of text: six measurements, one after the other, which took 8 to 15 minutes each and 67 in all. Each stops by itself after 30. `ROWS="150000 500000"` and `ROUNDS=1` make it shorter. One size and one target by itself is `make measure-merge MEASURE=UnderASweep/order_code/index_on_the_key ROWS=1000000`.

**The trial's figures below were measured on commit `9be383a`, before the comparison also chose the ranges to read again (#324) and before the rows the source no longer has were counted (#325):** the command now measures the sweep as it is, with both, so its figures will differ from these.

### What the trial says

- **A sweep that finds nothing takes a time that grows no faster than the rows,** up to a million. There it took 5 to 9 seconds, and the whole run 6 to 11, where an ordinary run took 1 to 2.5. For 6.7 times the rows the comparison read 4.1 to 4.5 times the pages.
- **One statement did not, and is mended.** The comparison of the key table with the target could read a heap once for each row it found ([below](#the-comparison-that-read-a-heap-for-each-row)).
- **The comparison is the largest part of a sweep in most cases,** and the test for one row for each key the next. The read and the fill of the key table took under 2 seconds together at a million rows in most.
- **Scattered rows cost most, and not in the sweep.** The one range takes in nearly the whole table, and the delete of the rows the target already holds then took 13 to 16 of the 32 to 39 seconds. It reads a little over a page for each row it deletes.
- **The target was locked for 0.5 to 0.9 seconds with 1% found together,** and 0.7 to 2.3 with 1% scattered.

### How the trial was made

- **The orders, the harness and the server are those of the merge.** The ordinary read takes in the last 0.1% of the rows, by an overlap. The sweep reads one range.
- **Each case first changes the target:** 1% of the rows deleted, next to each other by the watermark as after an outage, or evenly over the table; or 1% next to each other given an older watermark, as before a change. The sweep loads them again.
- **Three rounds,** after one sweep that is not counted and makes the target's statistics. The figures are the middle one, with the least and the most, in seconds. "The rest" is DuckDB's check and scoot itself.
- **The machine was busy.** Other tests ran on it: its load average was 8 to 68, with 23 in the middle, on 16 processors. It was busiest at 150,000 rows, which is why some times there are longer than at 500,000. **Go by the pages and the processor time for how a part grows,** and compare two times only where they are far apart.

### Nothing missing

| Key and target | Rows | Key read | Key table filled | One row for each key | Comparison | The rest | The sweep | Locked | Whole run |
|---|---|---|---|---|---|---|---|---|---|
| Whole numbers, heap | 150,000 | 0.619 (0.113 to 0.709) | 1.29 (0.36 to 3.41) | 0.97 (0.58 to 1.90) | 2.46 (1.26 to 5.57) | 1.14 (0.38 to 1.51) | 6.85 (2.69 to 12.73) | 0.320 (0.199 to 0.340) | 8.93 (4.80 to 21.07) |
| Whole numbers, heap | 500,000 | 0.276 (0.231 to 0.373) | 0.450 (0.320 to 0.459) | 0.75 (0.62 to 1.65) | 1.81 (1.31 to 2.57) | 0.235 (0.168 to 0.461) | 3.55 (2.75 to 5.37) | 0.295 (0.142 to 0.526) | 4.72 (3.65 to 6.72) |
| Whole numbers, heap | 1,000,000 | 0.756 (0.488 to 0.765) | 1.17 (0.50 to 1.80) | 2.31 (1.25 to 4.80) | 4.69 (2.25 to 5.05) | 0.294 (0.205 to 0.616) | 7.42 (6.84 to 12.70) | 0.435 (0.217 to 0.706) | 9.08 (8.94 to 19.34) |
| Whole numbers, index | 150,000 | 0.101 (0.098 to 0.254) | 0.397 (0.163 to 0.534) | 0.94 (0.51 to 2.14) | 4.53 (0.76 to 5.42) | 0.826 (0.130 to 0.986) | 7.98 (1.67 to 8.15) | 0.074 (0.049 to 0.693) | 12.54 (2.33 to 12.79) |
| Whole numbers, index | 500,000 | 0.291 (0.265 to 0.305) | 0.304 (0.284 to 0.416) | 0.863 (0.604 to 0.972) | 1.52 (1.50 to 2.72) | 0.466 (0.278 to 0.590) | 3.65 (3.28 to 4.45) | 0.088 (0.076 to 0.246) | 4.85 (4.32 to 5.25) |
| Whole numbers, index | 1,000,000 | 0.528 (0.521 to 0.744) | 0.79 (0.36 to 1.50) | 1.63 (1.18 to 1.84) | 1.54 (1.38 to 1.80) | 0.474 (0.191 to 0.966) | 4.57 (4.25 to 6.63) | 0.086 (0.084 to 0.130) | 5.63 (5.32 to 7.82) |
| Text, heap | 150,000 | 0.160 (0.136 to 0.196) | 0.23 (0.22 to 1.79) | 0.68 (0.64 to 2.41) | 3.35 (1.72 to 4.98) | 0.346 (0.195 to 0.533) | 4.74 (2.95 to 9.91) | 0.223 (0.149 to 0.279) | 6.09 (4.40 to 15.79) |
| Text, heap | 500,000 | 0.480 (0.418 to 0.697) | 0.742 (0.476 to 0.784) | 1.74 (0.80 to 5.62) | 2.41 (1.45 to 7.04) | 0.344 (0.286 to 0.435) | 5.09 (4.74 to 13.90) | 0.389 (0.257 to 0.998) | 8.63 (6.26 to 15.85) |
| Text, heap | 1,000,000 | 0.931 (0.909 to 0.982) | 0.683 (0.510 to 0.847) | 2.34 (1.91 to 3.93) | 3.86 (1.40 to 8.21) | 0.258 (0.173 to 0.397) | 9.40 (5.81 to 12.14) | 0.276 (0.251 to 0.396) | 10.93 (7.41 to 14.81) |
| Text, index | 150,000 | 0.163 (0.135 to 0.180) | 0.246 (0.196 to 0.275) | 0.87 (0.77 to 1.68) | 1.91 (1.80 to 3.41) | 0.170 (0.150 to 0.172) | 4.08 (3.26 to 4.79) | 0.079 (0.052 to 0.101) | 4.64 (4.10 to 5.85) |
| Text, index | 500,000 | 1.33 (0.72 to 1.54) | 1.14 (0.76 to 1.38) | 1.61 (1.42 to 2.68) | 5.42 (4.78 to 9.08) | 0.470 (0.382 to 0.740) | 9.97 (9.36 to 14.14) | 0.100 (0.070 to 0.134) | 12.33 (11.66 to 17.83) |
| Text, index | 1,000,000 | 0.96 (0.90 to 1.15) | 0.59 (0.56 to 1.25) | 1.25 (1.23 to 2.06) | 2.70 (1.39 to 7.09) | 0.304 (0.260 to 0.629) | 5.73 (4.66 to 11.93) | 0.120 (0.086 to 0.189) | 6.61 (5.55 to 13.60) |

The whole of an ordinary run on the same targets:

| Key and target | 150,000 | 500,000 | 1,000,000 |
|---|---|---|---|
| Whole numbers, heap | 1.36 (1.15 to 3.19) | 1.65 (1.62 to 3.25) | 2.42 (1.28 to 2.89) |
| Whole numbers, index | 1.59 (0.74 to 3.12) | 1.42 (1.11 to 1.50) | 1.14 (0.91 to 1.87) |
| Text, heap | 0.93 (0.89 to 2.75) | 5.49 (1.62 to 7.57) | 2.46 (2.12 to 2.47) |
| Text, index | 0.834 (0.775 to 0.991) | 2.55 (2.25 to 4.82) | 1.70 (1.24 to 1.96) |

The pages of 8 KB each part read in the last round, and the seconds all threads of the comparison were on a processor:

| Key and target | Rows | Key read | Key table filled | One row for each key | Comparison | Comparison, processor |
|---|---|---|---|---|---|---|
| Whole numbers, heap | 150,000 | 456 | 1,088 | 1,876 | 10,432 | 2.13 (2.02 to 2.77) |
| Whole numbers, heap | 500,000 | 1,372 | 3,389 | 3,156 | 24,367 | 4.82 (4.09 to 5.66) |
| Whole numbers, heap | 1,000,000 | 2,672 | 6,531 | 5,167 | 46,459 | 8.27 (4.77 to 8.56) |
| Whole numbers, index | 150,000 | 456 | 1,086 | 1,875 | 10,661 | 3.02 (1.79 to 3.24) |
| Whole numbers, index | 500,000 | 1,372 | 3,385 | 3,171 | 25,029 | 4.44 (4.00 to 5.46) |
| Whole numbers, index | 1,000,000 | 2,672 | 6,445 | 5,181 | 46,193 | 5.85 (4.94 to 6.15) |
| Text, heap | 150,000 | 2,995 | 1,344 | 3,581 | 11,546 | 6.53 (4.13 to 6.63) |
| Text, heap | 500,000 | 9,860 | 4,401 | 3,938 | 25,147 | 7.21 (5.40 to 10.55) |
| Text, heap | 1,000,000 | 19,666 | 8,812 | 6,690 | 47,978 | 8.28 (7.28 to 9.65) |
| Text, index | 150,000 | 2,995 | 1,340 | 4,395 | 11,803 | 3.93 (3.72 to 5.42) |
| Text, index | 500,000 | 9,860 | 4,398 | 3,947 | 25,873 | 5.57 (5.47 to 6.19) |
| Text, index | 1,000,000 | 19,666 | 8,727 | 6,753 | 48,113 | 7.81 (7.67 to 10.66) |

### 1% missing or changed, of a million rows

| Key and target | Found | The sweep | Comparison | Read | Load | of it the delete of what is held | Locked | Whole run |
|---|---|---|---|---|---|---|---|---|
| Whole numbers, heap | 1% missing together | 6.74 (4.08 to 6.90) | 2.46 (1.80 to 3.10) | 0.417 (0.299 to 0.616) | 1.10 (0.80 to 2.43) | 0.435 (0.347 to 0.846) | 0.54 (0.28 to 1.65) | 9.76 (5.89 to 12.92) |
| Whole numbers, heap | 1% changed together | 8.15 (5.78 to 17.57) | 4.92 (1.76 to 10.03) | 0.297 (0.159 to 0.826) | 0.86 (0.78 to 3.18) | 0.37 (0.28 to 1.84) | 0.593 (0.312 to 0.838) | 11.95 (7.93 to 25.16) |
| Whole numbers, heap | 1% missing scattered | 5.24 (3.18 to 5.76) | 2.11 (1.33 to 2.63) | 4.47 (2.84 to 8.46) | 20.51 (18.31 to 25.91) | 13.05 (11.72 to 17.43) | 1.54 (1.34 to 2.41) | 33.22 (27.72 to 42.94) |
| Whole numbers, index | 1% missing together | 9.44 (2.93 to 12.70) | 6.06 (1.29 to 6.26) | 0.284 (0.268 to 0.698) | 1.12 (0.84 to 1.51) | 0.367 (0.333 to 0.702) | 0.79 (0.47 to 1.16) | 12.70 (4.93 to 16.35) |
| Whole numbers, index | 1% changed together | 5.29 (3.00 to 15.97) | 1.69 (1.00 to 8.43) | 0.310 (0.229 to 0.989) | 0.79 (0.48 to 1.39) | 0.328 (0.204 to 0.663) | 0.660 (0.414 to 0.674) | 7.50 (4.50 to 20.54) |
| Whole numbers, index | 1% missing scattered | 5.56 (4.12 to 8.07) | 2.62 (1.79 to 2.75) | 3.32 (3.24 to 4.58) | 23.10 (14.16 to 31.49) | 16.35 (10.30 to 24.11) | 0.746 (0.691 to 0.800) | 34.57 (23.00 to 46.36) |
| Text, heap | 1% missing together | 18.68 (5.48 to 22.92) | 6.90 (2.31 to 16.94) | 0.210 (0.113 to 0.440) | 2.80 (1.08 to 4.76) | 0.949 (0.351 to 0.986) | 0.47 (0.34 to 1.46) | 23.19 (7.52 to 30.42) |
| Text, heap | 1% changed together | 9.09 (6.92 to 10.10) | 3.99 (3.47 to 7.80) | 0.131 (0.118 to 0.152) | 1.57 (1.19 to 2.27) | 0.570 (0.400 to 0.584) | 0.551 (0.373 to 0.957) | 12.19 (10.18 to 12.55) |
| Text, heap | 1% missing scattered | 8.75 (7.70 to 36.98) | 5.91 (2.64 to 30.68) | 3.21 (2.87 to 7.04) | 18.04 (14.99 to 43.00) | 13.63 (11.20 to 35.40) | 2.26 (1.59 to 2.42) | 31.85 (29.19 to 90.80) |
| Text, index | 1% missing together | 5.69 (5.01 to 6.96) | 2.39 (1.77 to 3.30) | 0.108 (0.076 to 0.124) | 1.26 (1.18 to 1.66) | 0.369 (0.350 to 0.656) | 0.702 (0.556 to 0.990) | 8.41 (7.75 to 9.81) |
| Text, index | 1% changed together | 6.53 (4.58 to 17.12) | 2.66 (1.64 to 5.86) | 0.114 (0.071 to 0.154) | 1.83 (1.25 to 3.38) | 0.517 (0.341 to 0.667) | 0.86 (0.69 to 1.57) | 9.36 (7.69 to 22.81) |
| Text, index | 1% missing scattered | 12.38 (6.12 to 17.11) | 5.22 (3.37 to 5.28) | 3.94 (3.35 to 4.38) | 17.00 (15.66 to 26.62) | 12.75 (11.47 to 18.66) | 1.14 (0.95 to 1.16) | 39.20 (33.11 to 40.03) |

### The plans

The same in every round:

| Part | How SQL Server read |
|---|---|
| Key read, whole numbers | A scan of the source's index on the watermark, which holds the clustered key as well |
| Key read, text | A scan of the source's table |
| One row for each key | A scan of the key table into a hash, on one thread at 150,000 rows and in parallel from 500,000 |
| Comparison | A hash join and a merge join: two scans of the target, on 16 threads, whatever the target's index |
| Delete of what is held | A hash join with one scan of the target, on 16 threads at every size when scattered |
| Keys only alike, text | A hash join on a heap. With an index on the key a seek for each row when the run read only the ordinary 0.1%, and a merge join with one scan of the target otherwise |
| The read of the range | A scan of the source's table |

**Threads waited for each other and for memory to be handed out, not for the disk:** `CXPACKET`, `CXCONSUMER`, `LATCH_EX` and `RESERVED_MEMORY_ALLOCATION_EXT` lead the server's waits. At a million rows the comparison took 254 to 358 MB of memory, against 81 to 87 at 150,000, and the test for one row for each key up to 277. Nothing was written to tempdb.

### The comparison that read a heap for each row

Before it was mended, SQL Server expected the comparison to find nothing and joined what it did find row by row. On a heap that is a scan of the target for each row found. It chose so where the key table and the target had as many rows, as when rows are changed and none is missing. A key of whole numbers, 1% changed together, one round:

| Rows | Found | Comparison, pages | Comparison, seconds | Whole run, seconds |
|---|---|---|---|---|
| 150,000 | 1,500 | 2,214,952 | 27.20 | 33.11 |
| 500,000 | 5,000 | 24,502,695 | 91.14 | 95.15 |

In a second round at 150,000 rows the comparison took 1.12 seconds with the same plan, probably because the rows the first had loaded again stood where the scans met them sooner.

The pages grow with the square of the rows: at ten million they would be 400 times those of 500,000. **It may be what made the prototype's run on 500,000 rows slow;** that was not tried. The comparison now ends in `OPTION (HASH JOIN, MERGE JOIN)`, which leaves SQL Server any plan but that one. The price is a second scan of the target where a target with an index on the key was sought: 11,803 pages in place of 7,246 at 150,000 rows with a key of text.

## Measuring a sweep

```sh
SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-sweep-large DATABASE_SET=2
```

That is all of it, at ten million rows and three rounds, one part after the other. `SHORT=1` is the two targets furthest apart, a heap with a key of whole numbers and an index on a key of text, with the cases that decide most. It stops by itself after `LARGE_MINUTES`, 1440 for all of it and 180 for the short one, and no single run goes on for more than an hour. A part that fails leaves the others to run, and the command then fails at its end and names it. What a stopped part had measured is printed.

| Part | What it measures |
|---|---|
| `UnderASweep` | Whole runs on six targets: a heap, an index on the key and one that starts with the date, each with a key of whole numbers and of text. The cases are below |
| `RereadBesideASweep` | The rows of the two cases of 1% missing, loaded by a reread in place of a sweep, on the two targets furthest apart |
| `BesideFull` | `full` on three targets |
| `SourceOfASweepOnSQLServer`, `SourceOfASweepOnOracle` | The read of every key, and the ordinary read with ranges beside it, 1, 200, and 1,000 on SQL Server or 50 on Oracle: without an index, with one on the watermark, and with one that holds the key as well; from the table, from a query of it, and from a query with a filter on a column that no index holds |
| `KeyTableOfASweep` | Scoot's own statements on a key table, as they are, without their hint, and with a clustered index on the key table, which scoot does not make, on the two targets furthest apart |
| `LogOfASweep` | One sweep of each key into a database in `FULL` recovery, for what the key table writes to the log |

`LARGE_PARTS` names the parts to run, and `ROWS` and `ROUNDS` are as for `make measure-merge`, which runs one part by itself with `MEASURE`.

**The cases of `UnderASweep`.** An ordinary run; nothing missing; 0.1% and 1% missing together, and 1% changed together; 0.1% and 1% missing scattered; 200 rows missing in 200 places; a target with 1% more rows, whose keys the source does not have; and an ordinary merge of the rows that the sweep of 1% loads, together and scattered, which reads a view of only those.

The key table's size and what is written to the log are read from the target's database ten times a second during each run.

## What was not measured

- **A sweep of more than a million rows,** of an Oracle source, of a query, on an index that starts with another column, or with more than one range.
- **A target larger than the server's memory.** This one is about 1.5 GB, so it fits.
- **Between 1% and 10% changed,** where merge and `full` meet.
- **The two tests on a heap and on an index that starts with the date,** with 16 GB.
- **A key of text under `duplicate_keys: newest`,** with 16 GB, and so what the test for a key written in two ways costs (#305). The attempt with 3 GB did not finish.
- **`duplicate_keys: newest` more than once,** or with fewer rows than all of them.
- **A source on another server, readers at work on the target,** and a target database in `FULL` recovery.
