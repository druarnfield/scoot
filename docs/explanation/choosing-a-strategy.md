# Choosing a strategy

For the person who chooses between a merge, a sweep, a reread and a full refresh: what each took on measured targets, and which indexes serve them.

A strategy is the rule for how an extract changes its target, and you declare one for each pipeline. This page is about the choice that costs or saves the most time: how to keep a large target up to date. It gives the reasons first and then the figures they rest on. Every figure was measured, and each section says where.

## What you are choosing between

`full` is the plain one: the target becomes exactly the extract. It reads every row on every run, so its cost grows with the table and not with what changed. In return it takes out the rows deleted at the source, which a merge keeps, and it locks the target only for the moment of its swap.

`merge` with a watermark reads only the rows that changed. That is far quicker where little changes, and it has two costs. It keeps what the source has deleted, and it can miss rows: [What a watermark loses in silence](what-a-watermark-loses-in-silence.md) says which. A sweep and a reread are the two repairs, run now and then beside the ordinary runs, and a full refresh is the third, which starts the target again from what the source has now.

`append` and `group_replace` answer other questions. An append adds every row it reads and takes nothing back, so it suits rows that are never corrected, and a second successful append of the same rows from a table or a query loads them twice. That is why a load that must be safe to run again uses group replace or merge: both replace what they load, so loading it twice changes nothing.

One trap is worth knowing before you pick. A query that reads only recent periods and a full refresh don't mix. The full refresh discards every row of the target and loads what the query returns now, so the older periods are gone and nothing reads them again. Give such a query the whole history, or mark its pipeline `protected`, which a full refresh skips.

The rest of this page is the evidence for choosing between a merge, a sweep, a reread and a full refresh.

## When merge is worth it, and which indexes to have

This rests on one target of ten million rows, about 1.5 GB, on one machine that also did other work. Take it as a guide and time your own. [All the figures, and what was not measured](../maintainers/merge-on-a-large-target.md).

| Rows changed | Merge, the whole run | Merge, the target locked | `full`, the whole run | `full`, the target locked |
|---|---|---|---|---|
| 0.1% | 3 to 5 seconds | 1 to 3 seconds | 44 to 65 seconds | Under 0.1 seconds |
| 1% | 7 to 34 seconds | 5 to 25 seconds | The same | The same |
| 10% | 49 to 102 seconds | 37 to 76 seconds | The same | The same |

Each range is of the middle times on three targets, with changes all over the table: a heap, a clustered index on the key, and one that starts with a date.

- **Use merge with a watermark where a run changes about 1% of the rows or less.** It was quicker there than `full` on every target.
- **At 10%, use `full`** unless the source no longer has every row. Merge gained no time that could be told from the spread, and `full` also takes out the rows deleted at the source. Between 1% and 10%, time both.
- **Merge keeps readers out for longer.** It locks the whole target while it replaces rows, and `full` only while it swaps the table. Where readers cannot wait some seconds, run it when they are away, or use `full`.
- **Use a key of whole numbers if the row has one.** Scoot must look for [keys that are equal only by the collation](../reference/merge.md#merge-by-key) where the key is text. At 10%, with an index on the key, that was nearly half of a run of 104 seconds. At 1% and less it took a second or two.

**At the target,** declare `clustered_index` on the key, or none:

- **An index on the key** let SQL Server go straight to the changed rows at 0.1%. At 1% and 10% it read the whole target, as it does without an index, and neither was surely quicker.
- **Never start it with another column for the merge's sake.** The merge cannot find its rows by it, and took 34 seconds at 1% where the others took 7 and 11. Declare such an index only where the queries on the target need it.
- **A target without one grew** by a tenth over twelve merges that replaced rows and added none. A full refresh makes it anew.

**At the source,** an index on the watermark column is used only where a run reads few rows:

- **At one row in a thousand** SQL Server and Oracle both used it. On Oracle the read took 0.4 seconds with it and 1.4 without. On SQL Server it was no sure gain where the changed rows lay all over the table.
- **At 1% and 10%** both read the whole table all the same, except Oracle where the rows read were the last ones added. So ask for an index only if the extract is what takes the time.
- **On Oracle, a column that can be NULL needs one more thing.** Scoot also asks for the rows with a NULL, and an index on that column alone does not hold them, so it was never used. An index on `(changed_at, 0)` was. On SQL Server a plain index serves both.

## When a sweep is worth it, and which index serves it

**In short:** a sweep is quicker than `full` where the source is across a network and its rows are wide. With narrow rows it takes about as long, and with rows missing all over the table it takes longer. What it always does is keep the rows the source no longer has, which a full refresh does not, and lock the target only briefly, which a reread does not.

**With the source on another server.** Each run is of a heap with a key of whole numbers, with scoot on a third machine about 15 ms from both, so that every row crossed the network twice. [All the figures](../maintainers/merge-on-a-large-target.md#a-sweep-across-servers).

| The whole run | SQL Server, 10 million rows of 170 bytes | SQL Server, 5 million of 1,100 | Oracle, 10 million of 170 | Oracle, 5 million of 1,100 |
|---|---|---|---|---|
| `full` | 47 to 52 seconds | 4.3 minutes | 4.3 minutes | 5.5 minutes |
| An ordinary run | 15 to 21 seconds | 38 seconds | 17 seconds | 1.4 minutes |
| A sweep, nothing missing | 37 to 43 seconds | 47 seconds | 3.4 minutes | 3 minutes |
| A sweep, 1% missing together | 45 to 50 seconds | 1.2 minutes | 3.4 minutes | 4.2 minutes |
| A sweep, 1% missing all over the table | 2 to 2.2 minutes | 6.7 minutes | 9 minutes | 12.7 minutes |
| A reread from the first missing row, for the 1% together | 56 to 69 seconds | 3.6 minutes | 2.8 minutes | 6.4 minutes |
| **The target locked** by that sweep, and by that reread | 0.6 and 32 seconds | 0.7 and 105 seconds | 0.6 and 47 seconds | 1.5 and 237 seconds |

The first column is from three rounds and the others from one each. Oracle's were made on Oracle Free, with 2 threads and 2 GB of memory.

**With source and target on one SQL Server,** on two targets of the same ten million rows of 170 bytes, a heap with a key of whole numbers and a clustered index on a key of text. [All the figures](../maintainers/merge-on-a-large-target.md#a-sweep-of-ten-million-rows).

| The run | The whole run | The target locked |
|---|---|---|
| An ordinary run | 4 to 8 seconds | 0.5 to 2 seconds |
| A sweep, nothing missing | 36 to 110 seconds | 0.5 to 2 seconds |
| A sweep, 1% of the rows missing together, as after an outage | 34 to 128 seconds | 2 to 14 seconds |
| A sweep, 200 rows missing in 200 places | 44 to 67 seconds | About 1 second |
| A sweep, 0.1% or 1% missing all over the table | 4 to 6.5 minutes | 1 to 21 seconds |
| `full`, which loads as a full refresh does | 48 to 92 seconds | About 0.1 seconds at most |

Each range is from the least to the most of all rounds. Take both tables as a guide and time your own.

- **Sweep where rows can come later than the overlap** and the target must keep what the source no longer has, or the source should not be read in full. A sweep reads two or three columns of every row and the whole of only the rows it needs.
- **Weekly is a good start, and once after an outage.** It took up to twenty times as long as an ordinary run, so give it to every nightly run only where a minute or two more does not matter. Put it at a quiet hour: for some statements it takes as much of the target server's memory as [SQL Server gives one](#what-a-sweep-costs-the-targets-server).
- **Rows missing all over the table are the case to avoid.** A full refresh was quicker every time it was measured. On one server 0.1% missing cost as much as 1%, because either way the 200 ranges take in nearly the whole source, and the rows the target already holds are deleted again before the merge:

  | 1% missing all over the table | The sweep | `full` | The delete alone | Log the sweep wrote, under `SIMPLE` |
  |---|---|---|---|---|
  | One SQL Server, 10 million rows of 170 bytes | 3.7 to 5.7 minutes | 48 to 92 seconds | 79 to 156 seconds | 2.5 GB |
  | From another SQL Server, 10 million of 170 | 2 to 2.2 minutes | 47 to 52 seconds | 27 to 45 seconds | 2.5 GB |
  | From another SQL Server, 5 million of 1,100 | 6.7 minutes | 4.3 minutes | 92 seconds | 5.9 GB |
  | From Oracle, 10 million of 170 | 9 minutes | 4.3 minutes | 62 seconds | 3.4 GB |
  | From Oracle, 5 million of 1,100 | 12.7 minutes | 5.5 minutes | 4.8 minutes | 11 GB |

  A sweep whose ranges hold more than half of the rows it compared [says so before it reads them](../how-to/find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed), and names the full refresh. It goes on all the same.
- **Use a [full refresh](../reference/strategies.md#full-refresh) where the source still has every row you need,** and rows are missing all over the table, or rows deleted at the source must go. It was one and a half to four times as quick as a sweep of scattered rows, and it hardly locks the target. It reads everything, so wide rows across a network speak for the sweep: there it took four to five times as long as a sweep of rows missing together or of none, from SQL Server, and up to twice as long from Oracle.
- **Use a [`--reread`](../reference/reread.md) where a change did not move the watermark column** and a full refresh would lose rows. No sweep finds such a change. A reread replaces every row it reads, so it locks the target for far longer than a sweep does: half to four minutes for half the table, against 0.5 to 1.5 seconds. Where you know when the trouble began, `--reread-from` reads only from there on.
- **After an outage, sweep and do not reread.** The rows missing are together. The sweep was also the quicker run as a whole, but for narrow rows from Oracle.
- **An Oracle far from scoot gains least.** These runs had its rows come 1,000 to a round trip, whatever their width, so the key read of ten million rows took 2.7 minutes, of which Oracle worked 2 seconds. Scoot now has 25,000 come at a time, which made [a key read twelve times as fast](../maintainers/oracle-rows-a-fetch.md). Whole sweeps were not measured again.

**At the source,** an index on the watermark column is worth more to a sweep than to an ordinary run, because it serves the ranges that are read again:

| 200 ranges beside the ordinary read | Without an index | With one on the watermark column |
|---|---|---|
| SQL Server | 9 to 18 seconds | 1 to 2 seconds |
| Oracle | 75 to 82 seconds | 3 to 21 seconds |

- **For the key read, an index must hold the watermark column and every key column.** On SQL Server the clustered index's columns are in every other index, so where they are the key, an index on the watermark column alone is enough. It saved SQL Server 1 to 2 of 6 to 9 seconds and Oracle nothing, so do not add key columns to an index for a sweep's sake alone.
- **A query that filters on a column outside the index** made both read the whole table for the key read. It then took 11 to 18 seconds on SQL Server and 13 to 26 on Oracle.
- **On Oracle, many ranges cost time before the read begins.** With 200 ranges most of it went into making the plan.

**What was not measured:** scoot on the target's own server or beside it, which spares `full` one of its two crossings, a table larger than these, a target whose index starts with another column, and a watermark column on Oracle that can be NULL.

## What a sweep costs the target's server

Measured on targets of ten million rows, 1.5 GB each, on a SQL Server 2019 with 16 GB. [The figures](../maintainers/merge-on-a-large-target.md#the-key-table-and-the-log).

| | A key of whole numbers | A key of text, 20 characters at most |
|---|---|---|
| The key table, in the target's database until the pipeline run ends | 309 MB | 425 MB |
| Log written to fill it, under the `SIMPLE` recovery model | 4 MB | 5 MB |
| Log written to fill it, under `FULL` | 331 MB | 455 MB |

- **Reckon with 31 to 43 MB of data for each million source rows,** and more for a longer key. Under `FULL` recovery reckon with a little more than that in the log too, on every sweep, whatever it finds.
- **Rows missing all over the table cost far more:** nearly the whole source is loaded beside the target, and the rows the target already holds are deleted there again. That needs space for nearly a second copy of the rows, and wrote 2.5 to 3.4 GB of log under `SIMPLE`. With rows of 1,100 bytes, five million of them, it wrote [6 to 11 GB](../maintainers/merge-on-a-large-target.md#where-the-time-goes-across-servers). Under `FULL` it was not measured: allow for more. Every other sweep wrote at most 58 MB under `SIMPLE`.
- **That delete alone took 27 seconds to 4.8 minutes,** and on one server 0.1% missing cost as much as 1%. **A full refresh was quicker every time it was measured,** at 0.8 to 5.5 minutes against 2 to 12.7 for the sweep, and `full` across servers wrote at most 0.16 GB of log. Prefer it for such a table, unless the target must keep rows the source has purged. The run [says when a sweep reads most of its source](../how-to/find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed), before it does. [Time and log, case by case](#when-a-sweep-is-worth-it-and-which-index-serves-it).
- **It takes memory from whatever else runs there.** The comparison took all that SQL Server gives one statement, 2.6 GB of the 16, and wrote up to 656 MB to tempdb. On a SQL Server with 28 GB it took 4.7 for the same rows, and wrote as much. Two of its other statements took about 2 GB each. So run one large sweep at a time, at a quiet hour.

## Related

- [Strategies](../reference/strategies.md): what each strategy leaves in the target, and what a first run, a full refresh, a reread and a sweep do.
- [Merge](../reference/merge.md), [A watermark and its overlap](../reference/watermark.md), [A sweep](../reference/sweep.md) and [A reread](../reference/reread.md): the rules of each.
- [Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md): the commands for a wider overlap, a sweep and a reread.
- [Full takes its own write path](../adr/0001-full-takes-its-own-write-path.md) and [Every strategy fills a load table first](../adr/0004-every-strategy-fills-a-load-table-first.md): the decision records behind the locks and the times here.
- [How to measure a merge again](../maintainers/merge-on-a-large-target.md) and [an Oracle fetch](../maintainers/oracle-rows-a-fetch.md), for a maintainer.

