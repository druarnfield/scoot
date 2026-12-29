# Find and load the rows a merge missed

For the operator whose merge past a watermark has missed rows: a sweep that finds and loads them, and a reread of every row or from a value. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## Finding what a merge missed

`scoot run --sweep` finds the rows a merge past a watermark has missed, without reading every row. For each selected merge that declares a `watermark`, of a table or of a query, the run reads the key columns and the watermark column of every source row, compares them with the target on the target's instance, and reads again, with its ordinary read, the rows below that read that are missing or different. [What it finds, and what it cannot see](../reference/sweep.md). Look first:

```sh
scoot plan --sweep --select orders
scoot run --sweep --select orders
```

`plan --sweep` reads no source row, so it says which pipelines will be compared and not what a sweep would find:

```
reads changed_at from 2026-12-19 09:00 on (the watermark 2026-12-20 09:00 less 1 day); sweeps: compares the key and changed_at of every row, and reads those below that are missing or differ
```

The run says at the start of the pipeline run that it sweeps, then what it found and which ranges of the watermark column it reads as well, and on its closing line:

```
the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range
```

Where the target holds rows whose key the source no longer has, it also says so, as a warning:

```
dw.stg.orders holds 2 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay
```

[What that warning proves, and what it does not](../reference/sweep.md#rows-the-source-no-longer-has).

Where the ranges hold more than half of the rows it compared, it says that too, before it reads them:

```
the sweep reads most of the source again: 149,250 of the 150,000 rows of sales.orders it compared; a full refresh (--full-refresh) would probably be quicker, and discards the rows the source no longer has
```

That is a line of the ordinary output and not a warning. The run goes on with the sweep, and its outcome and exit code are what they would have been. It comes of rows missing all over the table, and [a full refresh was quicker every time that was measured](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it). You can stop the run there, which leaves the target as it was, and run that pipeline alone with `--select` and `--full-refresh` instead, unless the target must keep rows the source has purged. For a `protected` pipeline the line says that a full refresh skips it.

When to run one:

- **On a schedule of its own,** such as weekly, beside the ordinary runs: it catches the row that arrived later than the overlap, which nothing else reports. [What it costs in time, and when a full refresh or a reread is better](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it).
- **After a source was restored or corrected in place,** when rows changed far below the watermark and you do not want to read the whole table again.
- **Not for a change that leaves the watermark column where it was.** A sweep compares the key and the watermark column and nothing else. Use [`--reread`](../reference/reread.md) for that.

[What to know of a sweep](../reference/sweep.md#what-to-know-of-a-sweep) has every rule of a run with `--sweep`.

## Reading every row again

Select the pipelines you mean, and look first:

```sh
scoot plan --reread --select orders
scoot run --reread --select orders
```

**When to use it:**

- **Rows were missed** below the watermark: they came later than the overlap, a query was widened, or [a number far too large](../explanation/what-a-watermark-loses-in-silence.md) became the watermark. Correct such a number at the source first. For rows that came late, [`--sweep`](#finding-what-a-merge-missed) finds and loads them without reading every row.
- **A record cannot be read,** under merge and group replace: `load_state_damaged`. See [scoot's records](../reference/scoots-records.md).
- **A merge stopped on a key that the source writes in another way now,** `A1` for the `a1` the target holds. [Read the risk first](../reference/merge.md#merge-by-key): if the source has purged `a1` and `A1` is another row, `a1` is lost. A reread is no way out where one extract holds both `a1` and `A1`: under [`duplicate_keys: newest`](../reference/merge.md#keep-the-newest-row-of-a-key) every run that reads both fails, and the query has to write the key in one way or the key needs one more column.

## Reading again from a value

When you know how far back the damage goes, give the value to read from, and the years before it are left alone. Say a merge on `changed_at` missed rows in the week from 13 December 2026:

```sh
scoot plan --reread-from 2026-12-13 --select orders
scoot run --reread-from 2026-12-13 --select orders
```

[A reread](../reference/reread.md) has every rule of `--reread` and `--reread-from`.
