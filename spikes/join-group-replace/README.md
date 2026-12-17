# Spike: join-based group replace on SQL Server

The SQL Server half of README spike S1. Hashing and combining methods are not covered here.

**Question.** How does "replace a set of groups" perform when the changed group keys are loaded into a small table and the delete is a join to it, on a heap and on a clustered index aligned with the grouping? Should a full refresh share that path?

**Verdict: works with caveats.** Join-based replace is correct and its cost does not depend on how many keys are in the key table. Its cost is the rows it deletes, and every deleted row is fully logged. That makes it the wrong path for a full refresh, which should take its own.

## Recommendations

1. **Full refresh takes its own path.** Replacing every group of a 10,000-group table through the join path took about 110 s on a heap and 244 to 289 s on a clustered index, and wrote 1.5 to 1.8 GB of log for a 0.7 GB table. Truncate-and-load or load-then-swap took 11 to 14 s (heap) and 64 to 74 s (clustered), and wrote 2 MB of log.
2. **Match keys with `INTERSECT`.** `ON EXISTS (SELECT t.g1, t.g2, t.g3 INTERSECT SELECT k.g1, k.g2, k.g3)` is null-safe, and it seeks a clustered index.
3. **Take `TABLOCK` on both the delete and the insert.** Without it the insert is fully logged as well.
4. **Leave the key table as a plain heap.** A unique clustered index on it bought nothing.
5. **Budget log by rows deleted:** about 155 bytes per row on the heap and 185 on the clustered index, roughly twice the size of the data removed.

## What was run

- SQL Server 2019 (CU32, Developer edition) in Docker, 6 GB memory limit, 16 cores, database in `SIMPLE` recovery, default parallelism.
- A 10,000,000-row, 8-column target of about 75 bytes a row (720 MB as a heap, 790 MB clustered).
- Three grouping columns: `g1 int NOT NULL, g2 int NULL, g3 varchar(8) NULL`. NULL stands in for one real value in each nullable column.
- The table is cut into 100, 10,000 or 1,000,000 groups (100,000, 1,000 or 10 rows each), and 1%, 10% or 100% of the groups are replaced. Key tables therefore run from 1 key to 1,000,000 keys.
- Storage is a heap, or a non-unique clustered index on `(g1, g2, g3)`.
- Each case rebuilds the target, then in one transaction deletes by join to the key table and inserts the replacement rows from a staging heap already on the server.
- Every case checks that the row count is unchanged and that `SUM(amount)` moved by exactly the staged rows.
- Log figures are the transaction's own log bytes from `sys.dm_tran_database_transactions`.

`sql/01_setup.sql` and `sql/02_case.sql` hold the objects, `run.sh` drives them, and `results/results.csv` has every run. Connection details come from the environment and are not in the repository.

## Results

Two passes were run. Times are seconds, shown as the two passes. Log is the same in both passes to the megabyte.

### Group replace by join (`INTERSECT`, `TABLOCK`)

| Groups in table | Share replaced | Keys | Rows replaced | Heap: delete | Heap: insert | Heap: log MB | Clustered: delete | Clustered: insert | Clustered: log MB |
|---|---|---|---|---|---|---|---|---|---|
| 100 | 1% | 1 | 100,000 | 11.8 / 2.4 | 5.0 / 1.3 | 13 | 6.1 / 3.5 | 1.0 / 1.1 | 15 |
| 100 | 10% | 10 | 1,000,000 | 36.1 / 16.0 | 4.2 / 3.2 | 142 | 12.0 / 14.7 | 10.6 / 11.2 | 178 |
| 100 | 100% | 100 | 10,000,000 | 152 / 151 | 32.3 / 13.3 | 1,490 | 188 / 348 | 127 / 137 | 1,840 |
| 10,000 | 1% | 100 | 100,000 | 7.3 / 10.4 | 1.3 / 1.3 | 14 | 3.1 / 2.1 | 6.3 / 2.5 | 19 |
| 10,000 | 10% | 1,000 | 1,000,000 | 18.4 / 15.5 | 2.1 / 1.9 | 146 | 11.1 / 11.4 | 16.9 / 26.8 | 308 |
| 10,000 | 100% | 10,000 | 10,000,000 | 97.7 / 99.4 | 11.2 / 11.3 | 1,490 | 71.7 / 60.9 | 217 / 183 | 1,840 |
| 1,000,000 | 1% | 10,000 | 100,000 | 14.2 / 11.8 | 1.1 / 0.9 | 14 | 3.5 / 2.9 | 4.3 / 4.0 | 41 |
| 1,000,000 | 10% | 100,000 | 1,000,000 | 28.9 / 18.6 | 2.3 / 2.2 | 146 | 16.0 / 14.5 | 25.7 / 27.0 | 361 |
| 1,000,000 | 100% | 1,000,000 | 10,000,000 | 151 / 107 | 16.9 / 11.9 | 1,490 | 138 / 107 | 195 / 139 | 1,834 |

Log MB is delete plus insert. Commit took under 0.2 s in every case.

What the table shows:

- **Key count does not matter.** One key or a million, the delete costs about the same for the same number of rows. The join is a hash semi-join on the heap and a seek per key on the clustered index.
- **Deletes run at roughly 50,000 to 150,000 rows a second** on either storage, and are fully logged whatever the hints.
- **The heap pays a fixed scan.** Deleting 1% still reads all 10 million rows (2 to 14 s). The clustered index seeks instead (2 to 6 s).
- **The clustered index gives the time back on the insert.** Staged rows must be sorted into the index: 10 to 27 s per million rows against 2 to 4 s on the heap. From 10% upward the heap was faster end to end.
- **Heap inserts under `TABLOCK` are minimally logged** (0 to 2 MB). Clustered inserts into a table that still has rows are not (up to 209 MB per million rows).

### Full refresh: every group replaced

10,000 groups, 10,000,000 rows.

| Method | Heap: seconds | Heap: log MB | Clustered: seconds | Clustered: log MB |
|---|---|---|---|---|
| Group replace by join, all keys | 109 / 111 | 1,490 | 289 / 244 | 1,840 |
| `TRUNCATE` then insert, one transaction | 16.3 / 14.0 | 2 | 69.8 / 81.9 | 2 |
| Load a new table, swap by `sp_rename` | 11.3 / 19.7 | 2 | 108 / 63.5 | 2 |
| Load a new table, `TRUNCATE` target and `SWITCH` in | 14.3 / 12.6 | 2 | 101 / 74.0 | 2 |

- The three dedicated methods are indistinguishable at this noise level. The load is the whole cost; the swap itself took 10 to 140 ms.
- The database log file grew from 1.7 GB to 10.6 GB during the first two full-table deletes, in 64 MB steps. One full refresh through the join path can need several times the table's size in log.
- Not measured, but known behaviour: truncate-and-load holds a schema lock on the target for the whole load, while the two swap methods leave the old rows readable until the swap.

On the heap, replacing 10% of the rows by join (17 to 21 s in the 10,000-group case) already cost more than reloading the whole table from staging (11 to 14 s). That counts SQL Server work only, not extracting or bulk-loading the extra rows, so it is not S1's crossover figure. It does mean the crossover is nearer 10% than 50%.

### Null-safe matching

10% of groups replaced, single pass. About 2% of the replaced groups have a NULL in a grouping column.

| Predicate | Correct | Clustered index plan |
|---|---|---|
| `EXISTS (SELECT t.g1, t.g2, t.g3 INTERSECT SELECT k.g1, k.g2, k.g3)` | Yes | Seek per key |
| `t.g2 = k.g2 OR (t.g2 IS NULL AND k.g2 IS NULL)` per column | Yes | Seek per key (the same plan) |
| `ISNULL(t.g2, sentinel) = ISNULL(k.g2, sentinel)` per column | Yes | Full scan and hash join |
| Plain `=` | **No** | |

- Plain equality skipped every NULL group and left 22,000 and 19,930 stale rows in the two cases, beside their replacements. Nothing errors; the table just holds duplicates.
- SQL Server 2019 has no `IS NOT DISTINCT FROM`. The optimiser turns both the `INTERSECT` and the `OR` form into the same null-aware comparison.
- `INTERSECT` is preferred because it is one fixed shape for any column list and needs no knowledge of which columns are nullable. `ISNULL` needs a sentinel that can never occur in the data and gives up the seek.
- Timings for the three correct forms were within noise of each other.

### Other variants

Single pass each.

- **Unique clustered index on the key table** (100,000 keys): 49 s heap and 43 s clustered, against 21 to 31 s and 42 s without. No benefit.
- **No `TABLOCK`:** the delete is unchanged. The heap insert becomes fully logged (150 MB per million rows; 1,547 MB for the full table). The clustered insert into the emptied table went from 82 MB to 1,754 MB of log. One heap case took 102 s to insert a million rows that took 2 s with the hint; it was not repeated.
- **Heap growth:** with `TABLOCK`, a 10% replace grew the heap from 720 to 792 MB. The deleted rows' space was not reused, because the groups here are scattered across every page and no page empties. A 100% replace returned to 720 MB. The clustered index grew by up to 77 MB for the same 10% replace.

## Caveats

- **The server was shared.** Other spikes were bulk-loading into the same instance, and the host load average was about 17 on 16 cores. Single cells differ by up to 5 times between passes. Treat times as indicative and the log figures as exact.
- **`SIMPLE` recovery.** The 2 MB log figures depend on minimal logging. Under `FULL` recovery every insert is fully logged, and the gap between the join path and a dedicated full refresh narrows on log, though the delete is still avoided. The production recovery model was not checked.
- **Same host, no network.** Staged rows were already in SQL Server. Getting them there is spike S2's subject.
- **Groups are scattered through the heap,** the worst case for space reuse. Real loads that arrive group by group should fare better; this was not measured.
- **No nonclustered indexes, no concurrent readers,** and a narrow 8-column row. Each extra index adds to delete and insert cost and log.
- **The clustered index is non-unique** on exactly the grouping columns. A unique key that begins with the grouping columns was not tried.
