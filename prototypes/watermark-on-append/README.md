# PROTOTYPE: a watermark on `append` (#252)

Throwaway. It answers: how does the simplest incremental strategy behave against the model of load state (#248)? Nothing here is to be merged.

`make prototype-watermark` runs 31 scenarios against the compose databases (about a minute) and rewrites `transcript/`, one file each. Start with `01-ordinary-life.md`. The checks hold what happens, losses included; a passing check of a loss does not say the loss is right.

## What was built

```yaml
strategy: append
watermark: order_id
```

| Part | What the prototype does |
|---|---|
| The value | The greatest value among the rows extracted, taken from the staged extract before any column override rounds it. Never the source's `MAX`, a clock, or the target's rows |
| The next extract | Scoot adds `WHERE order_id > <value>`, the value cast to the column's own type. A query is wrapped: `SELECT * FROM (<query>) WHERE ...` |
| Column types | Whole and exact numbers, dates, dates with times, `rowversion`. Strings, floats and Oracle's local time zone timestamps are refused |
| The record | One `_scoot.load_state` row for each project, target and kind: a format number and a JSON document. The shape is a placeholder for #249 |
| First run, full refresh | Reads everything, records a new watermark |
| Empty extract | Keeps the watermark. A first run that finds nothing records one with no value |
| Failed run | Rolled back with the rows; the watermark is as it was |
| Missing, unreadable, or of another column or type family | Stops before touching the target and asks for `--full-refresh` |
| Changed source or query | Warns in `plan` and `run`, and goes on |
| NULL in the column | Read on every run (`OR order_id IS NULL`) so that the run can fail and say so |

## What held

- The model of #248 needed no change to carry this: the key, the lock, the one commit, replacement and removal all fit (01, 02, 04, 06).
- A retry with no run key loads nothing twice, also after a commit whose answer was lost (01).
- A run key beside a watermark only does harm in one way: it skips new rows until the next key (15).

## Where it strains

1. **Dropping `watermark:` from a declaration doubles the target** (03). #248 lets the run go on, as a plain append, over the whole source.
2. **Rows that become visible late are lost in silence.** A transaction open during the extract, with a lower value than one already committed, is never loaded: Oracle (08), and SQL Server with `READ_COMMITTED_SNAPSHOT` on. With it off, a scan waited for the open transaction and read both rows. The SQL Server half was run by hand and has no transcript.
3. **Ties are lost** (07): a row that arrives with the watermark's own value. A `date` column loses the rest of its newest day.
4. **One date in the future stops loading for good, and every run succeeds** (09).
5. **A window that reads back does not fit `append`**: it loads the overlap twice. What fits is holding back: leave the newest rows for the next run. Not built.
6. **An update is a second row** (10). A watermark on a change time makes `append` a history of versions.
7. **SQL Server queries with a `WITH` or an `ORDER BY` cannot be wrapped** (12). They are refused on the first run. Oracle takes both (13).
8. **Adding a watermark to an existing append target needs a full refresh** (03), though its rows could often say what the watermark is. That is an operator command's work (#251).
9. **Precision.** SQL Server says a `datetime` of .003 is greater than a `datetime2(3)` of .003, so an uncast comparison would load the newest row on every run. Scoot's read cuts `datetime2(7)` to six digits, so there the next extract starts at the next microsecond (20).

Not looked at: speed, and whether the added predicate uses an index at the source (`OR ... IS NULL`, and an Oracle query on a `DATE`, are the ones to check).

## What it breaks

Every other test run on it passed: the append, run key, full refresh, status and crash-safety tests, and the packages plan, project, cli, definition and source. Four checks fail and were left: the state schema test that wants exactly four tables, the import rules (twice) and the glossary check on the name `Filter`. The full suite was not run.
