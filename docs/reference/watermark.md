# A watermark and its overlap

For the person who writes a project's files: how a merge reads on from a watermark, how a query is sent past one, and how an overlap catches late rows.

| Key | Described |
|---|---|
| `watermark` | [Read on from a watermark](#read-on-from-a-watermark) |
| `overlap` | [Catch late rows with an overlap](#catch-late-rows-with-an-overlap) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## Read on from a watermark

```yaml
# part of a pipeline file
strategy: merge
key: [order_id, line]
watermark: changed_at
```

The **watermark** is the greatest value of one column among the rows a run extracted. Name a column that rises whenever a row changes. The first run reads every row and records the value; each later run reads the rows from that value on, itself included, so nearly every run reads at least one row again. That loads nothing twice, because the row has a key.

| The column | SQL Server | Oracle |
|---|---|---|
| A number | `tinyint` to `bigint`, `decimal`, `numeric`, `money`, `smallmoney` | `NUMBER` |
| A date, or a date and time | `date`, `smalldatetime`, `datetime`, `datetime2` | `DATE`, `TIMESTAMP` |
| A row version | `rowversion` | |

`plan` and `run` refuse any other type: a string, a float, a time of day, a date with a time zone. In the result of an Oracle query, a `NUMBER` of more than 38 digits counts as a string. An index on the column at the source helps [only where a run reads few of the rows](../explanation/choosing-a-strategy.md#when-merge-is-worth-it-and-which-indexes-to-have).

- **Rows that are read on every run:** those with a NULL in the column, and those dated more than a day ahead. No watermark is ever past them, so one date typed as 2062 hides nothing. The run's closing line says how many there are, so that you can correct them at the source. Under [`duplicate_keys: newest`](merge.md#keep-the-newest-row-of-a-key) either one fails the run instead.
- **A column override does not change the watermark.** It is the source's value, taken before the override rounds it.
- **It belongs to the target.** A renamed pipeline goes on from it, and a new target starts from nothing.
- Only a run that succeeds moves it.
- A full refresh and a [reread](reread.md) read every row and write it anew.
- **You can add, move or drop it at any time.** When none is recorded, or the one recorded is of another column, the run warns, reads every row once and records one. `plan` says so first.
- A merge that no longer declares it reads every row on every run.
- **A new column in the extract is filled for old rows too.** The run that adds it to the target warns and reads every row once. Rows the source no longer has keep NULL there.
- **The column may change type at the source** within the same line of the table above, from `datetime` to `datetime2` for instance, and the next run reads on.
- The target's own column must not change with it: pin its type under `columns`.
- If the new type is too narrow for the recorded value, the run warns and reads every row once.
- **When the source, the table or the query is another than the watermark was recorded from,** the run warns once and reads on from the watermark. A row the change brings in below it, for instance because a query's `WHERE` was widened, is not loaded until it changes at the source, or until you run once with [`--reread`](reread.md) or with [`--sweep`](sweep.md), which looks for such rows and whose warning says so.
- Any edit to a query counts, a comment included; other line endings do not.
- **An `ssas` source takes none.** Scoot would have to add a filter to the statement, and it never rewrites one. To read only recent periods there, use `group_replace` with `chunks`.

## A query past a watermark

Scoot limits a `query` or `query_file` by sending it inside a `SELECT` of its own, with the filter outside:

```sql
SELECT [order_id], [line], [changed_at] FROM (
<your query>
) AS [scoot_query] WHERE [changed_at] >= ...
```

It does so on every run, the first included, so that a query that cannot be sent this way is refused at once, by `plan` too.

- **On SQL Server the query must be one plain `SELECT`.** Write a `WITH` as a subquery, or put it in a view.
- Take out an `ORDER BY` at the end, which means nothing to the target; one that belongs to a `TOP` or an `OFFSET` can stay.
- An `OPTION`, a semicolon at the end and a second statement are refused too.
- **On Oracle** a `WITH` and an `ORDER BY` are fine.
- **A limit inside the query comes first.** A query with a `TOP` or a `FETCH FIRST` picks its rows and only then are those below the watermark left out.
- **The watermark column has to be in the query's result,** under the name `watermark` gives.

## Catch late rows with an overlap

```yaml
# part of a pipeline file
strategy: merge
key: [order_id, line]
watermark: changed_at
overlap: 2 hours
```

A **late row** arrives with a value below the watermark: a transaction that was open while a run read the source commits a row stamped an hour ago. With an **overlap** each extract starts that far below the watermark, so the next run finds the row. The rest of the overlap is read again, which loads nothing twice.

| The watermark | The overlap | Example |
|---|---|---|
| A date, or a date and time | A whole number of minutes, hours or days | `90 minutes`, `2 hours`, `1 day` |
| A number | A whole number alone | `1000` |
| A `rowversion` | None can be given | |

The number is from 1 to 999,999. `validate` checks how it is written; `plan` and `run` check that it fits the column, and refuse one that does not.

- **It counts back from the watermark, not from now,** and in the watermark's own unit: `100` is 100 values and not 100 rows.
- **On a `date` column of SQL Server** the read starts at the beginning of a day: with `2 hours` it takes in the whole day before.
- **`plan` says how the start was worked out:** `reads changed_at from 2026-12-20 08:00 on (the watermark 2026-12-20 10:00 less 2 hours)`.
- **You can change it at any time.** It is not recorded, so to add, widen, narrow or remove it stops nothing and warns of nothing.
- Widening it for one run is a cheap repair when you know that rows came later than it.

**Each run says how late its rows were.** Its closing line has it, when there were any: `2 rows arrived below the watermark, the furthest by 20h0m`. Set the overlap from that. `scoot status --history <pipeline>` shows both for each past run that counted them.

- **Late is a new or changed row below the recorded watermark.** A row that the overlap merely reads again is not: the target holds it already, with the same key and the same watermark value.
- **A warning comes when the furthest was over three quarters of the overlap.** Others may have been later still, so run once with [`--sweep`](sweep.md), which looks for them, and give a wider overlap.
- **A sweep counts every late row it loads,** with an overlap or with none, however far below the watermark it was. A row the target had lost counts too, and so does one that a changed source brought in.
- A sweep gives no such warning, since it has looked already.
- **With no overlap an ordinary run counts nothing,** because it reads nothing below the watermark. Nor does a run that reads every row.
- **An override that rounds the watermark column hides some late changes.** The furthest is measured from the source's value, but whether the target holds a row already is told by its rounded one. A changed row whose old and new values round to the same is not counted. It is loaded all the same.

**A row later than the overlap is lost in silence, until a sweep.** No ordinary run reads it, unless you widen the overlap or the row changes again, and nothing says so. A run with [`--sweep`](sweep.md) finds and loads it without reading every row. [What a watermark loses in silence](../explanation/what-a-watermark-loses-in-silence.md) has how long an overlap to give and when to sweep. A change that does not move the watermark column is not caught by any overlap. A run with [`--reread`](reread.md) loads the rows that were missed, and one with [`--reread-from`](reread.md#reading-again-from-a-value) those from a value on.

[Load only changed rows](../how-to/load-only-changed-rows.md) has the steps of a first merge past a watermark, and [Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md) those of a wider overlap, a sweep and a reread.
