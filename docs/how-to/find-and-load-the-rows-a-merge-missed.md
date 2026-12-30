# Find and load the rows a merge missed

For the operator whose merge past a watermark has missed rows: a wider overlap for one run, a sweep that finds and loads them, and a reread of every row or from a value.

You'll need a merge that declares a `watermark` and has run at least once, and the variables of its project's environment and source. The examples use this pipeline, which reads the sales orders of Adventure Works from an Oracle source. They are the same orders as on [Load only changed rows](load-only-changed-rows.md), which reads them from SQL Server, where they are dated eleven years earlier.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

```yaml
# pipelines/orders.yaml
source: aw_oracle
table: ADVENTUREWORKS.SALES_ORDER_HEADER
target: stg.orders
strategy: merge
key: [SALES_ORDER_ID]
watermark: MODIFIED_DATE
overlap: 1 day
```

Not run for this page: a reread for a record that cannot be read, or for a key the source writes in another way. [What is tested](../reference/what-is-tested.md#the-how-to-pages) has its row.

Pick by what you know:

| You know | Use |
|---|---|
| Rows came later than the overlap, and roughly how much later | [A wider overlap for one run](#widen-the-overlap-for-one-run) |
| Nothing, or only that rows may be missing | [A sweep](#find-what-a-merge-missed) |
| A row changed and its watermark column stayed where it was | [A reread](#read-every-row-again) |
| How far back the damage goes | [A reread from a value](#read-again-from-a-value) |

## Widen the overlap for one run

1. Give the pipeline a wider `overlap`, such as `30 days` for the `1 day` above. It isn't recorded, so changing it stops nothing and warns of nothing.

2. Look at where the read now starts, then run.

   ```sh
   scoot plan --select orders
   scoot run --select orders
   ```

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SALES_ORDER_ID; reads MODIFIED_DATE from 2025-06-06 00:00 on (the watermark 2025-07-06 00:00 less 30 days)
   ```

3. Read the pipeline's closing line. It counts the rows that were late, and here the one row was 370 hours below the watermark.

   ```
   2026-12-29T10:33:41Z INFO orders succeeded: merged 977 rows into landing_zone.stg.orders: replaced 977 rows, added 0 in 1.2 s; the watermark on MODIFIED_DATE is 2025-07-06 00:00; 1 row arrived below the watermark, the furthest by 370h0m
   ```

4. Put the overlap back, or keep a wider one if rows are often that late.

## Find what a merge missed

`scoot run --sweep` finds the rows a merge past a watermark has missed, without reading every row. It compares the key and the watermark column of every source row with the target, and reads again the rows that are missing or different. [What it finds, and what it cannot see](../reference/sweep.md).

1. Look first. `plan --sweep` reads no source row, so it says which pipelines will be compared and not what a sweep would find.

   ```sh
   scoot plan --sweep --select orders
   ```

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SALES_ORDER_ID; reads MODIFIED_DATE from 2025-07-05 00:00 on (the watermark 2025-07-06 00:00 less 1 day); sweeps: compares the key and MODIFIED_DATE of every row, and reads those below that are missing or differ
   ```

2. Run the sweep.

   ```sh
   scoot run --sweep --select orders
   ```

3. Read what it found, on the closing line of the pipeline run. Here one order had changed at the source with a date four months below the watermark.

   ```
   2026-12-29T10:33:59Z INFO orders succeeded: merged 64 rows into landing_zone.stg.orders: replaced 64 rows, added 0 in 2.6 s; the sweep compared 31,463 rows in 954 ms: 0 missing, 1 different, read again in 1 range; the watermark on MODIFIED_DATE is 2025-07-06 00:00; 1 row arrived below the watermark, the furthest by 2797h45m
   ```

If the target holds rows whose key the source no longer has, the run says so in a warning, and the rows stay:

```
2026-12-29T10:33:58Z WARN orders landing_zone.stg.orders holds 2 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay
```

[What that warning proves, and what it does not](../reference/sweep.md#rows-the-source-no-longer-has).

If the sweep would read more than half of the rows it compared, it says that too, before it reads them. This one came after half of the target's rows had been deleted by hand:

```
2026-12-29T10:34:07Z INFO orders the sweep reads most of the source again: 31,394 of the 31,463 rows of ADVENTUREWORKS.SALES_ORDER_HEADER it compared; a full refresh (--full-refresh) would probably be quicker, and discards the rows the source no longer has
```

That is a line of the ordinary output and not a warning: the run goes on with the sweep, and its outcome and exit code are what they would have been. It comes of rows missing all over the table, and [a full refresh was quicker every time that was measured](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).

You can stop the run there, which leaves the target as it was. Then run that pipeline alone with `--select` and `--full-refresh` instead, unless the target must keep rows the source has purged. For a `protected` pipeline the line says that a full refresh skips it.

When to run one:

- **On a schedule of its own,** such as weekly, beside the ordinary runs: it catches the row that arrived later than the overlap, which nothing else reports. [What it costs in time, and when a full refresh or a reread is better](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).
- **After a source was restored or corrected in place,** when rows changed far below the watermark and you do not want to read the whole table again.
- **Not for a change that leaves the watermark column where it was.** A sweep compares the key and the watermark column and nothing else. Use [`--reread`](../reference/reread.md) for that.

[What to know of a sweep](../reference/sweep.md#what-to-know-of-a-sweep) has every rule of a run with `--sweep`.

## Read every row again

1. Select the pipelines you mean, and look first.

   ```sh
   scoot plan --reread --select orders
   ```

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SALES_ORDER_ID; reads every row, then keeps a watermark on MODIFIED_DATE
   ```

2. Run it. Every row is read and replaces itself by its key, and nothing is discarded.

   ```sh
   scoot run --reread --select orders
   ```

   ```
   2026-12-29T10:34:13Z INFO orders succeeded: merged 31,463 rows into landing_zone.stg.orders: replaced 31,463 rows, added 0 in 2.5 s; the watermark on MODIFIED_DATE is 2025-07-06 00:00
   ```

**When to use it:**

- **Rows were missed** below the watermark: they came later than the overlap, a query was widened, or [a number far too large](../explanation/what-a-watermark-loses-in-silence.md) became the watermark. Correct such a number at the source first. For rows that came late, [`--sweep`](#find-what-a-merge-missed) finds and loads them without reading every row.
- **A record cannot be read,** under merge and group replace: `load_state_damaged`. See [scoot's records](../reference/state-schema.md).
- **A merge stopped on a key that the source writes in another way now,** `A1` for the `a1` the target holds. [Read the risk first](../reference/merge.md#merge-by-key): if the source has purged `a1` and `A1` is another row, `a1` is lost.
- **A reread is no way out where one extract holds both `a1` and `A1`.** Under [`duplicate_keys: newest`](../reference/merge.md#keep-the-newest-row-of-a-key) every run that reads both fails, and the query has to write the key in one way or the key needs one more column.

## Read again from a value

When you know how far back the damage goes, give the value to read from, and the years before it are left alone. Say the merge missed rows from 1 June 2025 on.

1. Look first. `plan` shows the value beside the watermark.

   ```sh
   scoot plan --reread-from 2025-06-01 --select orders
   ```

   ```
     orders    merge     landing_zone.stg.orders  merge   unchanged   one row for each SALES_ORDER_ID; reads MODIFIED_DATE from 2025-06-01 00:00 on (a reread; the watermark is 2025-07-06 00:00)
   ```

2. Run it.

   ```sh
   scoot run --reread-from 2025-06-01 --select orders
   ```

   ```
   2026-12-29T10:34:16Z INFO orders succeeded: merged 1,337 rows into landing_zone.stg.orders: replaced 1,337 rows, added 0 in 1.3 s; the watermark on MODIFIED_DATE is 2025-07-06 00:00
   ```

[A reread](../reference/reread.md) has every rule of `--reread` and `--reread-from`.
