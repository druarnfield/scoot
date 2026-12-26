# Merge on a large target

For the contributor who changes how a merge works, or the advice about it. It says what a merge into ten million rows takes beside `full`, what the indexes at the target and at the source are worth, and how to measure again. [The authoring guide's advice](../authoring.md#when-merge-is-worth-it-and-which-indexes-to-have) rests on these figures: change them together (#299).

## What the figures say

- **At 0.1% and 1% of the rows changed, a merge took less time than `full`** on every target. At 10% it gained nothing that can be told from the spread, and on an index that starts with another column it was slower. Where between 1% and 10% the two meet was not measured.
- **A merge locks the target for far longer.** The lock lasts from the start of the delete to the commit: about 1 to 3 seconds at 0.1%, 5 to 25 at 1% and 37 to 76 at 10%, against less than 0.1 seconds for `full`.
- **An index on the key is used to find the rows only at 0.1%.** At 1% and 10% SQL Server reads the whole target, as it does with a heap.
- **An index that starts with another column is never used to find them,** and the insert still pays for it: like the index on the key, it makes the insert read far more pages than a heap does.
- **With a key of text, the test for keys that are only alike takes nearly half the run** at 10% with an index on the key. It comes before the lock.
- **A source's index on the watermark is used at 0.1%,** and beyond that only by Oracle, for rows that lie together.

## Measuring

```sh
SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-merge ROWS=10000000 ROUNDS=3 MEASURE=
```

That is all of it, and takes hours. Without variables, `make measure-merge` tries the harness on 100,000 rows in about a minute. The tests are in `internal/engine/local/measure_merge_test.go` and skip themselves in every other test run.

| Variable | Default | |
|---|---|---|
| `SCOOT_TEST_MSSQL_MEMORY_MB` | 3072 | SQL Server 2019's memory. The figures below need 16384 |
| `ROWS` | 100,000 | Rows of the source and the target, a multiple of 10,000 |
| `ROUNDS` | 1 | How often each case is counted, after a first time that is not. 0 counts that first time alone |
| `CHANGED` | all | The percentages to measure, of `0.1 1 10`, and `100` for the newest version of each key |
| `MEASURE` | `IntoATarget/plain,_scattered` | A `go test -run` pattern: `IntoATarget`, `BesideFull`, `KeepingTheNewest`, `ReadOfASQLServerSource`, `ReadOfAnOracleSource`, or a case within one, such as `IntoATarget/tested,_scattered/index_on_the_key` |

- **The memory needs a set of test databases of its own.** Another value recreates the SQL Server container, under every worktree that uses it. Set `COMPOSE_PROJECT_NAME` and every `SCOOT_TEST_*_PORT` variable of `compose.yaml` together for a second set. Give the memory on every `make` call: a call without it puts the server back to 3 GB.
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

## What was not measured

- **A target larger than the server's memory.** This one is about 1.5 GB, so it fits.
- **Between 1% and 10% changed,** where merge and `full` meet.
- **The two tests on a heap and on an index that starts with the date,** with 16 GB.
- **A key of text under `duplicate_keys: newest`,** with 16 GB, and so what the test for a key written in two ways costs (#305). The attempt with 3 GB did not finish.
- **`duplicate_keys: newest` more than once,** or with fewer rows than all of them.
- **A source on another server, readers at work on the target,** and a target database in `FULL` recovery.
