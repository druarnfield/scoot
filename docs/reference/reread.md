# A reread

For the operator: what `scoot run --reread` and `--reread-from` read, what they refuse, and what a reread does over data files. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

`scoot run --reread` reads every row of each selected pipeline again and discards nothing. A merge passes over its recorded watermark, replaces each row by its key and records a new watermark in the commit that changes the target. Rows the source has purged stay.

[Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md#reading-every-row-again) has when to use one.

- **If it fails or is cancelled,** the target and the old watermark are as they were, and the next ordinary run goes on from there.
- **An `append` pipeline is refused,** because its rows would be loaded twice. If one is selected nothing is run, no run is recorded and the exit code is 2 (`reread_refused`): leave it out with `--exclude`. So is `--reread` together with `--full-refresh`. `plan` refuses the same.
- **A `protected` pipeline is reread** like any other, since nothing is discarded.
- **Over data files it reads every matching file,** under `merge` and `group_replace` ([Reading data files again](#reading-data-files-again)). The rest of this list is of tables and queries as well as of files.
- **It has no effect where every run reads every row already:** under `full`, on a first run, and for a table or a query under `group_replace` and on a merge with no watermark declared or recorded. The log says so for each. Two things it does all the same: it gets a group replace past a damaged record, and it lets a merge with no watermark replace a key the source writes in another way now.
- **It does not clear a changed key,** strategy or definition: those need `--full-refresh`.
- **Under a run key it skips what already succeeded** under that key, as any run does. Give a reread a key of its own, or none.
- **A query that limits itself** is read again only as far as it goes.

- **`--reread-from` is refused for a pipeline that reads data files** (`reread_refused`), as a whole, with exit code 2 and nothing run: a watermark there is only the age of a row, and no read starts from it. A merge that declares no watermark is refused the same way.

`status --run` says that a run was a reread, and for each pipeline run why its read started where it did.

## Reading again from a value

The run reads the rows from that value on, itself included, and those with no value there, and merges them. It records the greatest value it read, and the next ordinary run goes on from it. Rows below the value are not read and stay as they are. `status --run` shows a reread and the value it started from.

- **Write the value as `plan` and `status` show a watermark:** `"2026-12-13 08:30"` (in quotes, for the space), `1200`, or a rowversion's 16 hexadecimal digits.
- A date alone is its midnight.
- The value must be one the column can hold: `1200.5` is refused for a whole number, and the error shows the form expected.
- **No overlap is taken off.** The value is used as it is.
- **It takes one pipeline,** a merge that declares a `watermark`. For any other selection, and beside `--full-refresh` or `--reread`, nothing is run, no run is recorded and the exit code is 2 (`reread_refused`).
- **If no row is found from the value on,** the recorded watermark stays. To repair a number that was far too large, use a plain `--reread`.

Some refusals show only once the target is looked at. `plan` then shows the pipeline as blocked and `run` fails it, both with exit code 1, and nothing is read or changed:

| When | Do this |
|---|---|
| The value is past where the run would have started, the overlap taken off: the rows between would be skipped (`reread_refused`) | Give the value the error names, or one before it |
| The run would read every row anyway: a first run, no watermark or no value recorded, another watermark column or type family, an added column (`reread_refused`) | Run without the option. A partial read would record a new watermark and hide that older rows were never read |
| The record is damaged (`load_state_damaged`) | Run a plain `--reread` |
| The source writes a key in another way than the target holds it (`check_failed`, once the rows are read) | [Read the risk](merge.md#merge-by-key), then run a plain `--reread`: only that sees every key |

## Reading data files again

`scoot run --reread` reads every matching file of each selected `merge` and `group_replace` pipeline, whether it is loaded or not, and discards nothing. Use it after a column was added, after `format`, its block or `columns` changed, or when the target's rows were changed by hand.

- **It reads accepted files too,** which end as loaded files or fail the run. `plan` and the run warn first (`accepted_files_read`).
- **A file still settling is left,** as by any run.
- **Under `merge` a file that is gone keeps its rows and its place in the list.** Under `group_replace` it leaves the group with its rows when another file of the group is read, and the run warns first (`loaded_files_gone`).
- **All matching files are one extract.** Under a `merge` one key in two of them fails the run with `check_failed`, though each file loaded on a day of its own: a pipeline whose files repeat keys needs [`duplicate_keys: newest`](loaded-files.md#a-merge-over-data-files) before it can be reread.
- **The closing line** counts them apart: `1 new data file, 35 reread, 0 left out as loaded`.
- **An `append` pipeline is refused.** `--full-refresh` is what loads its files again, and only those that are still there.
