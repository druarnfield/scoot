# The run record's indexes

For the contributor who changes a query of the run record or thinks of another index for it. It says what each index is for, what the choice was measured by and how to measure again. An index is created by a migration, and [a released migration is never edited](changing-the-records.md#what-a-migration-may-do).

## The indexes

Migration 2 creates them (#278). Until then `runs` and `pipeline_runs` had their primary keys alone.

| Index | On | Serves |
|---|---|---|
| `ix_scoot_runs_run_key` | `runs` (`project`, `environment`, `run_key`) | The run key's check, `SucceededUnder`: at the start of a run with a run key, and again before each of its pipeline runs |
| `ix_scoot_runs_started_at` | `runs` (`project`, `environment`, `started_at`) | `status --runs`, `RecentRuns` |
| `ix_scoot_runs_running` | `runs` (`project`, `environment`), only rows that are `running` | The marking of dead runs, `MarkDeadRunsInterrupted`, at the start of every run |
| `ix_scoot_pipeline_runs_running` | `pipeline_runs` (`run_id`, `pipeline`), only rows that are `running` | The same |
| `ix_scoot_pipeline_runs_pipeline` | `pipeline_runs` (`pipeline`, `started_at`), with `outcome` and `finished_at` | Plain `status`, `Latest`, and `status --history`, `ReadPipelineRuns`. Pruning's search, `FindPrunable`, reads it too and gains little |

`TestEachIndexOfTheRunRecordServesAQuery` holds this list: it fails when a query stops reading its index, and when there is an index no query is named for.

`status --run` and pruning's deletes go by primary key and need no other.

## Measuring

```sh
make measure-run-record RUNS=100000 MEASURE=Queries
make measure-run-record RUNS=300000 MEASURE=Migration
```

Both tests are in `internal/state/measure_test.go` and skip themselves in every other test run. Each makes a database of its own on the SQL Server 2019 of the test databases, fills it, and drops it when it ends. `RUNS` is how many runs the run record holds; the queries need at least 30,000. At 100,000 `Queries` takes about three minutes and `Migration` one.

- **The run record is made up** (`growRunRecord` in `internal/state/indexes_test.go`): runs evenly over three years, about five pipeline runs for each, five projects in two environments each, and 60 pipelines in a project. The measured project and environment have 30 runs in 100.
- **The queries are scoot's own,** sent through the `state` package. Each is timed 11 times after one turn that is not counted, with SQL Server's saved plans thrown away before each, because scoot sends most of them once in a command. The indexes are then dropped and all of it is done again.
- **The migration is timed three times,** in `FULL` recovery, with nothing of the database in memory and a small log each time. The first two are rolled back.
- **A figure is the middle one,** with the least and the most in brackets. Pages are the 8 KB pages SQL Server read, from memory or disk, its own work tables included. They do not depend on what else the machine does.
- **Use the figures to compare,** not as a promise. They are from a development machine that also ran other services, on a SQL Server held to 3 GB of memory.

## The figures

100,000 runs and 491,441 pipeline runs, on 24 December 2026:

| | With the indexes | Pages | Without | Pages |
|---|---|---|---|---|
| marking dead runs | 36 ms (25 to 59) | 54 | 588 ms (538 to 613) | 29,626 |
| the run key's check | 13 ms (12 to 22) | 12 | 133 ms (120 to 169) | 3,533 |
| `status` | 673 ms (645 to 882) | 11,611 | 1,276 ms (1,228 to 1,326) | 56,321 |
| `status --run` | 19 ms (14 to 22) | 14 | 16 ms (12 to 21) | 14 |
| `status --runs` | 8 ms (6 to 27) | 87 | 163 ms (160 to 178) | 3,525 |
| `status --history` | 77 ms (70 to 88) | 9,935 | 340 ms (322 to 374) | 38,325 |
| finding what to prune | 1,118 ms (966 to 1,606) | 685,257 | 1,421 ms (1,057 to 2,449) | 658,164 |
| pruning one batch | 228 ms (203 to 302) | 16,537 | 180 ms (159 to 276) | 9,116 |
| what a run of 20 pipelines writes | 503 ms (421 to 647) | 435 | 481 ms (367 to 638) | 203 |

300,000 runs and 1,469,841 pipeline runs:

| | With the indexes | Pages | Without | Pages |
|---|---|---|---|---|
| marking dead runs | 28 ms (18 to 41) | 61 | 2,719 ms (2,543 to 4,519) | 89,014 |
| the run key's check | 16 ms (13 to 20) | 12 | 149 ms (103 to 391) | 11,338 |
| `status` | 1,814 ms (1,717 to 2,031) | 33,064 | 7,116 ms (5,368 to 14,715) | 168,470 |
| `status --run` | 19 ms (16 to 73) | 16 | 20 ms (14 to 39) | 16 |
| `status --runs` | 8 ms (6 to 13) | 116 | 526 ms (495 to 644) | 10,570 |
| `status --history` | 117 ms (111 to 139) | 1,934 | 2,035 ms (1,675 to 12,037) | 89,210 |
| finding what to prune | 9,800 ms (5,892 to 36,518) | 42,502 | 8,817 ms (4,701 to 14,307) | 91,171 |
| pruning one batch | 247 ms (181 to 379) | 16,767 | 192 ms (161 to 326) | 14,399 |
| what a run of 20 pipelines writes | 572 ms (461 to 706) | 533 | 548 ms (394 to 1,266) | 206 |

What the tables say:

- **The start of a run no longer slows down as the record grows.** The marking of dead runs and the run key's check read about the same few pages at both sizes.
- **`status` still grows with the record,** because it looks at every pipeline run of the project. It reads the index and not the table.
- **Pruning's search gains nothing that can be told from the spread.** Its time goes into putting the pipeline runs in order.
- **The write side:** a run's own writes cost no more time than the spread. Deleting a batch of 1,000 rows costs about 50 milliseconds, a quarter, more. The indexes add about 45% to the size of the two tables.

### Two queries changed with the indexes

- **Plain `status`** read every column of every pipeline run of the project, twice. It now finds each pipeline's latest pipeline run and success from the index's columns and then reads only those rows. At 100,000 runs the old query took about 4.0 seconds without an index and about 4.4 with the draft's two. The new one takes about 1.3 without.
- **The run key's check** compared the key only byte for byte, for which SQL Server cannot use an index. It now also compares it by the database's collation, which finds the same rows.

### What was tried and left out

At 100,000 runs, five to seven turns of each:

| Tried | Why it was not taken |
|---|---|
| The draft's index on `pipeline_runs` by `pipeline` and `started_at`, without the two included columns | `status` 1.1 seconds, where the included columns bring it to about 0.7. It made the marking of dead runs slower, 0.87 seconds instead of 0.63 without any index |
| No index for the running rows | The marking of dead runs then reads the whole index by pipeline: 0.26 seconds instead of 0.04, at the start of every run, and more as the record grows |
| One index on `runs` by `started_at` with the run key included, in place of two | The run key's check reads all of the project's part of it: 536 pages instead of 3, and more as the record grows. It is made again before every pipeline run |

## Reading the run record beside a live run

A pipeline run's final update takes its row of the table and then that row in the indexes. A query that reads an index and holds its row while it goes to the table for the rest takes them the other way round, and the two deadlock. SQL Server would end the query, not the pipeline run. The first way `status` was written did this.

So a query that finds rows in an index with `outcome` or `finished_at` in it finishes finding before it reads the table. `TestReadingTheRunRecordNeverDeadlocksWithAPipelineRunThatRecordsItsOutcome` holds this, and `TestMarkingDeadRunsDoesNotWaitForARowALiveRunIsWriting` holds that the marking of dead runs passes over such a row.

The marking of dead runs is an update, and met the same thing between two of its own (issue 360). One marking read the pipeline runs to mark in `ix_scoot_pipeline_runs_pipeline`, which holds every column the statement reads, held that index's row (a U lock) and waited for the table's row: `READPAST` did not spare it that wait. The other had found the same row in the table and held it, and then waited for the index's row to write it. SQL Server chose between the two ways from one start to the next, on a small run record. So each statement of the marking names its table twice: once to find the rows still running, in whichever index, and once to update them, read in the table itself by their key (`READPAST, FORCESEEK, INDEX(1)`). It then holds a table's row before any index's row, as every other update does, and passes over a row that is held. `TestMarkingDeadRunsDoesNotWaitForARowAnotherMarkingHasFound` holds this.

An index with a `WHERE` has one more cost: SQL Server refuses to change its table from a session with `QUOTED_IDENTIFIER` off. Scoot's sessions have it on, and so had v0.1.0's. `sqlcmd` has it off unless it is given `-I`.

## How long the migration takes

It is nearly all index building. While it goes on, other runs that start wait for it, for at most one minute, and then fail.

| Runs | Pipeline runs | The whole migration |
|---|---|---|
| 100,000 | 491,441 | 8.5 seconds (8.4 to 10.7) |
| 300,000 | 1,469,841 | 31.6 seconds (31.3 to 39.6) |
| 600,000 | 2,937,500 | 69.4 seconds (66.8 to 69.6) |

With 10,000 runs it took about a second, measured before the indexes were built on one processor.

- **It passes one minute at about 550,000 runs, or 2,700,000 pipeline runs.** That point is extrapolated: a straight line through the figures for 100,000 and 300,000 runs reaches 60 seconds there. The figure for 600,000 agrees with it.
- **The indexes are built with `MAXDOP = 1`.** In parallel, 1,000,000 runs could not be migrated at all on this server: twice, after nearly three and after five minutes, SQL Server ran out of memory for the last index (error 802), and answered nobody meanwhile. On one processor the five indexes were built there in 99 and in 103 seconds. The whole migration was not timed at that size. With 300,000 runs building that index in parallel took about 17 seconds and on one processor about 22.
- **A migration that fails or is stopped changes nothing,** and the next run tries again.
- **A slower disk, or a server with other work, takes longer.** So may a record with longer names.

To see how large an environment's record is:

```sql
SELECT (SELECT COUNT_BIG(*) FROM _scoot.runs) AS runs, (SELECT COUNT_BIG(*) FROM _scoot.pipeline_runs) AS pipeline_runs;
```

## For the release notes

The first release with migration 2 says in its notes that its first run builds indexes and how long that may take. The text is in [Releasing scoot](releasing.md#what-the-release-notes-say-of-a-migration), with the figures above: change them there too.
