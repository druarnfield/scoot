# Strategies

For the person who writes a project's files: what each strategy leaves in the target, and what a first run, a full refresh, a reread, a sweep and a changed definition do.

| Key | Described |
|---|---|
| `strategy`, `allow_empty` | [The four strategies](#the-four-strategies) |
| `group_by` | [Group by float and real](#group-by-float-and-real) |
| `key`, `duplicate_keys` | [Merge](merge.md) |
| `watermark`, `overlap` | [A watermark and its overlap](watermark.md) |
| `protected` | [Full refresh](#full-refresh) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## The four strategies

| Strategy | After a successful pipeline run | Empty extract |
|---|---|---|
| `full` | The target is exactly the extract | Fails, target untouched, unless `allow_empty: true` |
| `append` | Every extracted row is added; no de-duplication | Succeeds; nothing changes |
| `group_replace` | Each group in the extract replaces that group's rows; absent groups are left alone | Succeeds; nothing changes, but for the rows of [a data file that holds none now](loaded-files.md#groups-of-files) |
| `merge` | Each row of the extract replaces the target's row with the same key, or is added if there is none; the target's other rows are left alone | Succeeds; nothing changes |

Each strategy is all or nothing per pipeline run: [How a run works](../explanation/how-a-run-works.md) has why.

A **group** is the rows sharing one combination of values in `group_by`; a NULL is a value like any other and matches itself.

**A load that must be safe to re-run uses group replace or merge.** A second successful append of the same extract, by a pipeline that reads a table or a query, loads the rows twice, and scoot does not detect it.

## Group by float and real

`float` and `real` grouping columns are allowed and matched **exactly as stored**: two values that print alike but differ in the last bit are different groups. A grouping column that is missing from the extract, or lands as `varchar(max)`, `nvarchar(max)` or `varbinary(max)`, is refused, with the column named.

## Full refresh

`--full-refresh` discards each selected target's rows and loads the current extract, whatever the strategy. It changes nothing for a `full` pipeline and nothing for a first run. A `protected: true` pipeline is skipped under it. An empty extract fails under it as under full.

**A self-scoping query and a full refresh do not mix.** A query that reads only recent periods (`WHERE load_date >= SYSDATE - 7`) leaves only those periods in the target after a full refresh, because the rows it discards are not read again. Give a query that must survive a full refresh the whole history, or mark its pipeline `protected`.

## Reread

`--reread` reads every row again and discards nothing. Under merge it passes over the recorded watermark, which is how to load rows that a watermark missed. Under `full` and `group_replace` every run of a table or a query reads every row already, and it changes nothing there. A `merge` or a `group_replace` over [data files](data-files.md) reads every matching file under it, those already loaded too ([what to know](reread.md#reading-data-files-again)). A run that selects an `append` pipeline is refused as a whole, because its rows would be loaded twice, and so is `--reread` with `--full-refresh`. A `protected: true` pipeline is reread like any other. Under a merge with a watermark, [`--reread-from <value>`](reread.md#reading-again-from-a-value) reads again only from that value on, for one pipeline. [What to know](reread.md); [when to use it](../how-to/find-and-load-the-rows-a-merge-missed.md#read-every-row-again).

## Sweep

`--sweep` has a merge that reads a table or a query past a watermark compare the key and the watermark column of every source row with its target first, and read again what is missing or different below its ordinary read. It is how to find rows that arrived later than the overlap, without reading every row. It has no effect on any other pipeline. [What it finds, and what it cannot see](sweep.md); [when to run one](../how-to/find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed).

## First runs, guards and definition changes

- A first run creates the target and loads the extract, under every strategy. From then on the target is a **managed target**.
- Scoot writes only to managed targets, and fails a pipeline run that finds an existing table it did not create; it cannot adopt one.
- A pipeline run fails and asks for `--full-refresh` when its strategy, grouping columns or key differ from its last successful pipeline run.
- Grouping columns and keys are compared as sets, ignoring case and order.
- The message for a changed key names both: the rows the target holds were matched by the old one.
- An append, group replace or merge pipeline run also fails when scoot's record of how the target was loaded [cannot be read](state-schema.md).
- When the pipeline now derives a different **target definition**, `plan` shows each change.
- Under `full` it is applied by replacing the table.
- Under append, group replace and merge an added column is added as nullable at the end (existing rows hold NULL until they are loaded again, which a merge does at once for every row the source still has); a removed column, or a changed type, length, precision, nullability or `char`/`varchar` collation, fails and asks for `--full-refresh`.
- A changed clustered index is rebuilt in place.
- Scoot never creates a database.
- It creates a missing schema when the environment's `create_schemas` is true.

## A collation changed by hand

Scoot makes every `nchar` and `nvarchar` column of a target with the default collation of its database. A `full` run, and a `--full-refresh` of any other pipeline, keeps the table and switches the new rows into it, and SQL Server takes one collation on both sides of a switch. If any such column of the target has another collation, `plan` and `run` stop with `collation_changed` before a row is read. An ordinary run of `append`, `group_replace` or `merge` stops only for a [key or grouping column](merge.md#merge-by-key).

[Repair a collation changed by hand](../how-to/repair-a-collation-changed-by-hand.md) has the way out.
