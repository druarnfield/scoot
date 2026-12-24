# PROTOTYPE: a key sweep under merge (#257)

Throwaway. It answers: how can a watermark pipeline find rows that arrive days late, when nobody knows to ask for them? Nothing here is to be merged. It is built on the merge prototype (#258).

The case it is for: a source that is itself a mirror. Rows usually reach it less than a day late, which an overlap covers. After an outage they can be days late, which it does not.

`make prototype-sweep` runs 30 scenarios against the compose databases and rewrites `transcript/`. Start with `01-an-outage.md`. `make prototype-sweep-speed` takes the timings.

## What was built

`scoot run --sweep`, for a merge with a watermark. No new declaration, and nothing new recorded in load state.

1. Read the key and the watermark column of **every** source row, and nothing else.
2. Load them into a table beside the load table, and compare them with the target there, in the target's types and collation. A row is found when its key is missing, or its watermark **differs** (not only when it is later).
3. Turn what was found into at most 200 ranges of the watermark, and read those with the ordinary extract, in one statement. No list of keys is sent to the source.
4. Drop from the load table the rows a range brought in that the target already holds, then merge and commit as usual.

Every merge past a watermark, swept or not, also says how many rows arrived below the watermark and how far below the furthest was. When that is over three quarters of the overlap it warns and suggests a sweep.

## What it found

| Case | Result |
|---|---|
| A row or a change days older than the overlap | Found, and loaded once; a second sweep finds nothing (01) |
| A change that does not move the watermark column | **Missed in silence** (02) |
| A watermark that moved back | Found (02) |
| Rows deleted at the source, or whose key changed there | Counted in a warning; they stay (03) |
| `duplicate_keys: newest` | An old version in a range does not replace the newer row (04) |
| A key the source has twice, far apart in time | The sweep stops. Ordinary runs let the later one win and never notice (05) |
| Two keys equal only by the target's collation | The sweep stops. In #258 this lost a row in silence (06) |
| `append`, no watermark, a full refresh | Refused (07) |
| A first run, or one that reads everything anyway | Runs with no sweep (07) |
| A failure before the commit | Target unchanged, no table left behind (08) |
| A widened query | The old rows it brings in are loaded (11) |
| Column types | Nine of SQL Server and four of Oracle, tables and queries (20, 21) |

## Speed

150,000 rows of about 600 bytes, source and target on the same local SQL Server, the watermark indexed. Two rounds on a shared, busy machine, in milliseconds. Apply is the stage that locks the target.

| | Rows read in full | Apply | Whole run |
|---|---|---|---|
| Ordinary merge, overlap of 3,600 rows | 3,601 | 122 to 158 | 1087 to 1255 |
| Sweep, nothing missing | 3,601 | 117 to 126 | 2629 to 3270 |
| Sweep, 1% missing, together (an outage) | 5,101 | 249 to 335 | 2876 to 3788 |
| Sweep, 1% missing, scattered evenly | 149,902 | 298 to 529 | 5813 to 8839 |
| Merge that reads everything | 150,000 | 4658 to 5578 | 6692 to 7835 |

- Here a sweep costs 1.5 to 2 s more than an ordinary run, and locks the target about as briefly.
- **Scattered rows are its weak case:** the ranges join into one, and nearly the whole table is read. It then takes about as long as reading everything, but holds the lock for far less.
- Before step 4 dropped the unchanged rows, apply took 4402 to 6600 ms in the scattered case.
- With no network between source and target, reading is cheap here, so this understates what a sweep saves. Larger tables, Oracle timings and a source with no index were not measured. A 500,000-row run was stopped at two minutes and gave no figures.

## Where a real version would have more to do

- **Which watermark column to choose.** A sweep is only as good as a column that moves on every change.
- Ranges are widened in steps of four; keeping the widest gaps apart would read fewer rows. Fetching by key would suit scattered rows.
- Removing rows the source no longer has. The sweep knows them, but a source that purges looks the same.
- A rowversion gets no lateness.
- The refusal is per pipeline. #251 refuses a whole run for `--reread`.
- When the query has changed, a sweep still prints the warning that old rows are not loaded, though it loads them.
- `plan --sweep` says a sweep will happen, not what it would find.
- The run record would hold what the sweep found, so that `status` can show the last one.

## Checks

The 30 scenarios pass, and so do the #258 scenarios and the packages pipelinerun, cli, plan and extract. The #252 scenarios and the packages source and definition passed before step 4 was added and were not run again. The project package fails one check, the list of strategies, as it does on #258's branch. The full suite was not run.
