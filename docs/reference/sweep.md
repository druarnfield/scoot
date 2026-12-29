# A sweep

For the person who writes a project's files or runs scoot: what `scoot run --sweep` compares, what it reads again and what it cannot see. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

`scoot run --sweep` is an option of the command line, with no key in any file. For a merge that declares a `watermark`, whether it reads a `table`, a `query` or a `query_file`, the run first reads the key columns and the watermark column of every source row, and compares them with the target. Then it reads again the rows below the start of its ordinary read that the comparison found, with the ordinary read, in one statement.

| A source row is | When |
|---|---|
| **Missing** | The target has no row with its key |
| **Different** | The target's row with its key has another value in the watermark column, or none. A watermark that moved back counts too |
| Not compared | Its watermark value is at or past the start of the ordinary read, or it has none. Every run reads those anyway |

- **It finds what arrived later than the overlap reaches,** a new row as well as a changed one, without a read of every column of every row. The closing line says what it found: `the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range`.
- **It cannot see a change that does not move the watermark column.** Only the key and the watermark column are compared, so two rows that agree in both are taken for the same row, whatever their other columns hold. Such a change is not loaded, not even when its row is read again. **Have the source move the watermark column on every change of a row.** Where it does not, only [`--reread`](reread.md) loads the change.
- **What was found is read again in ranges of the watermark column,** each with both ends included, never by a list of keys. Rows found next to each other, with no other row between them, make one range.
- A run reads at most 200 ranges, in the one statement of its extract.
- Rows that share a watermark value with a found row are read with it, once; those the target already holds are left out before the merge, which the closing line counts.
- **Scattered rows are a sweep's weak case.** Rows missing together, as after an outage, are a few ranges, and the run reads little more than what it found. Rows missing in more than 200 places far apart are not: places are then joined, two into one range, until 200 are left, and every row between two joined places is read as well. The places joined are those with the fewest rows between them, so the widest gaps stay unread, but with rows missing evenly all over a table the run reads most of the table. It still merges only what it found, so the target is locked no longer than for those rows. Where that happens every time, a [`--reread`](reread.md) costs about as much at the source, and a full refresh was quicker every time it was measured: [what scattered rows cost](../explanation/choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it). The run [says so](../how-to/find-and-load-the-rows-a-merge-missed.md#finding-what-a-merge-missed) before it reads the ranges, where they hold more than half of the rows it compared.
- **It counts the rows the source no longer has, and keeps them.** A row of the target whose key no source row has was deleted or purged at the source, or its key was changed there, and a sweep cannot tell which. It says how many there are in a warning, and the run succeeds. **Only a [full refresh](strategies.md#full-refresh) removes such rows.** A row whose key was changed is loaded under its new key and stays under the old one too. [What the warning does not prove](#rows-the-source-no-longer-has).
- **Values are compared in the target's types.** Under a column override that rounds the key or the watermark column, both sides are rounded alike, and a sweep of an unchanged source finds nothing.
- **A sweep can fail where the ordinary runs succeed.** It reads the key of every row, and the ordinary runs test only the rows they read. A NULL in the key of an old row, one key on two rows that were never in one extract, or two such keys that only the target's collation calls equal each fail it with `check_failed`, with the target and the watermark as they were. The error says that the runs before may never have seen the rows. The key was never one row for each key: correct the source, or name a key that is.
- **The watermark afterwards is the one an ordinary run would record.** It is taken from the ordinary read, never from the key read or a range.
- **For a query, the source may do all the work of the query for the key read.** The key read is a SELECT of the key columns and the watermark column with your query as its source, which is how a query with a watermark is always sent: nothing of its text is rewritten, and the columns are read by the names the query gives them, renamed or computed. A source that can answer it from an index does; one that has to join, group or sort to return any row does that once for the key read and again for the extract. A query the source does not take as the source of a SELECT is refused before a sweep as [before any run](watermark.md#a-query-past-a-watermark), in the same words.
- **After a query is changed, a sweep repairs some of it.** The comparison is with what the query returns now. The rows a widened query brings in below the watermark are missing from the target, so the sweep finds and loads them, and the warning of a changed query says that the sweep looks for them. The rows a narrowed query now leaves out are counted as rows the source no longer has, and stay. **A change to what the query computes in any other column is not repaired:** every row has the key and the watermark value the target holds, so nothing is found. Only [`--reread`](reread.md) loads that. The watermark's record says afterwards what was read, as after any run, so the warning is given once.
- **The key read goes through a second connection to the source,** and its rows are written to a table beside the load table, in the target's database, for the length of the pipeline run: the key and watermark columns of the whole source, once.

It has no effect on any other pipeline, and none is refused or blocked because of it. `plan --sweep` and the run's log say which pipelines are compared, and of each other one that the sweep has no effect and why:

| The pipeline | Why the sweep has no effect |
|---|---|
| `full`, `append`, `group_replace` | A full pipeline reads every row on every run, and the other two have no key and no watermark to compare rows by |
| A merge with no `watermark`, and so every merge of an SSAS source | Each of its runs reads every row already |
| A merge on a run that reads every row anyway: a first run, no watermark recorded, another watermark column, an added column | There is nothing below the read to compare |

A run with `--sweep` beside `--full-refresh`, `--reread` or `--reread-from` is [refused as a whole](#what-to-know-of-a-sweep), with nothing run: give one of them. A `protected: true` pipeline is swept like any other, because a sweep discards nothing.

## What to know of a sweep

- **Every other selected pipeline runs as on any run.** No pipeline is refused or blocked because of `--sweep`. `plan` and the log say of each pipeline the sweep has no effect on that it has none, and why: a `full`, `append` or `group_replace` pipeline, a pipeline that reads data files (`plan` and the log name `--reread` there), a merge with no watermark, which every merge of an SSAS source is, and a run that reads every row anyway, such as a first run.
- **It is refused beside `--full-refresh`, `--reread` and `--reread-from`,** whatever is selected: nothing is run, no run is recorded and the exit code is 2 (`sweep_refused`). `plan` refuses the same. A full refresh discards rows and a sweep discards none; a reread reads the rows again without comparing them first. Give one of them.
- **It can take the place of that night's run.** A sweep does all that an ordinary run does, for every selected pipeline, and then more. Give `--sweep` to the usual selection and leave out the ordinary run.
- **Under a run key it skips what already succeeded** under that key, as any run does. So under the key of that night's run, once that has succeeded, it sweeps nothing. Give a sweep a key of its own ([in Airflow](../how-to/call-scoot-from-airflow.md#notes)), and then select only merges: every other selected pipeline runs again too, and an `append` pipeline that reads a table or a query would load its rows a second time.
- **A `protected` pipeline is swept** like any other, since nothing is discarded.
- **A damaged record stops it** as it stops an ordinary run (`load_state_damaged`), with the target as it was. A sweep passes over nothing: run once with [`--reread`](reread.md), which reads every row, so nothing is left for a sweep to load.
- **It costs the source** a read of the key and watermark columns of every row, on a second connection. Where an index holds those columns the source need not touch the table. For a query, the source may still do all the work of the query, once for the key read and once for the extract.
- **After a query was changed,** the warning of a changed query says that the sweep looks for the rows the change brings in below the watermark. It loads them, and the next run does not warn.
- A change to what the query computes in another column still needs a [`--reread`](reread.md).
- **It costs the target's instance** a table of those columns beside the load table, `scoot_load_<target table>$keys`, written and logged in the target's database and dropped when the pipeline run ends. What a killed run leaves of it, the pipeline's next run drops, and `doctor` lists one that no pipeline owns. [How much space, log and memory that is](../explanation/choosing-a-strategy.md#what-a-sweep-costs-the-targets-server).
- **It can fail where the ordinary runs succeed,** with `check_failed` and the target and the watermark as they were: a NULL in the key of an old row, or one key on two rows that no extract ever held together. The error says so. The key does not name one row: [correct it](merge.md#merge-by-key), and until then run without `--sweep`.
- **What it found is merged as any extract is.** A row whose key only compares as equal to the target's still stops the run and names `--reread`.
- **The watermark it records** is the one an ordinary run would record, and the next ordinary run goes on from it.
- **The rows it loads from below the recorded watermark count as late rows,** with an overlap or with none: how many, and how far below the furthest was, on the closing line and in `status`. A row the target had lost counts too. It gives no warning of them, because the advice of that warning is to sweep.
- **What was found is read again in up to 200 ranges of the watermark column.** Rows found far apart are read in a range each, and the rows between them are not read.
- Where rows are found in more than 200 places, the places with the fewest rows between them are joined and those rows read too; the rows the target already holds are then left out before the merge, and the closing line counts them.
- Rows missing evenly all over a large table make the run read most of it.
- **The run result has the numbers:** for each pipeline run `sweep`, with `compared`, `missing`, `different`, `not_at_source`, `ranges` and `ms`, absent where nothing was compared. A pipeline run that succeeded records them, and [`status --run` and `status --history` show them](run-record.md#what-one-run-recorded).

## Rows the source no longer has

A sweep reads the key of every source row, so it can also count the target's rows whose key is not among them, whatever their watermark value. Keys are compared as the target compares them: one that the source now writes in another case is not counted where the target's collation ignores case. The rows are counted and kept. After a sweep the target holds the source's rows and those counted, unless the source changed while the run was reading it.

**The warning does not prove that a row was deleted.** Each of these looks the same to a sweep:

- The row was deleted at the source.
- The source purged it, as one that keeps only recent years does. The target may be the only place that still has it.
- Its key was changed at the source. The row is loaded under its new key, and the old one stays beside it.
- The source table was emptied, restored or replaced, or the pipeline now names another one.
- The pipeline's query was narrowed. Every row it now leaves out is counted: the count is of what the query returns now.
- Someone else wrote the row to the target.

What to do about it:

- **Nothing, where the source purges its history.** The count then grows with every purge.
- **Look at the source where the count jumps,** before anything else: a table that is half empty by mistake shows here first.
- **Run a [full refresh](strategies.md#full-refresh) where the rows must go.** Nothing else removes them: no sweep, no reread and no ordinary run does. It discards every row the source no longer has, purged ones too, and they cannot be read again.

The warning changes neither the run's outcome nor its exit code, and nothing acts on the count. A pipeline that the sweep did not compare has no count.
