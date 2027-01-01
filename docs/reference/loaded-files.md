# Loaded files

For the person who writes a project's files: which data files a run reads under each strategy: each file once, a merge over them, and whole groups of them.

| Key | Described |
|---|---|
| `strategy` | [Each file loads once](#each-file-loads-once) |
| `key`, `watermark`, `duplicate_keys` | [A merge over data files](#a-merge-over-data-files) |
| `group_by` | [Groups of files](#groups-of-files) |

## Each file loads once

A folder that gains a file a day needs nothing declared: under `strategy: append` a pipeline run reads the matching files it has not loaded, and leaves the rest out. Scoot keeps a list of the loaded files of each target, with the SHA-256 of each file's bytes: [How scoot knows a data file](../explanation/how-scoot-knows-a-data-file.md) has why it goes by both.

- **The name says which file it is, and the bytes whether it changed.** The name is the path under the root, compared exactly, case included. A matching file whose name is in the list, with the size and modified time it had when it was read, is a loaded file and is not opened.
- **A file whose size or modified time has moved is read once more, to hash it.** With the same bytes it is still a loaded file: nothing of it is loaded, and the list takes its new size and time. A file copied over itself or touched does not load twice.
- **A changed file stops an `append` pipeline** (`changed_file`) before its target is touched, and blocks `plan`: the rows of the old bytes are in the target, and an append cannot take them back. Nothing else of that run's files loads. Put back the bytes that were loaded, or run with `--full-refresh`. For an accepted file with no rows recorded the message says so, and not that its rows are in the target: where the target holds no rows of it, `scoot files forget` has the next run load it as new.
- **A file that was loaded with no rows, and comes again with other bytes, is loaded as new** by an `append` pipeline, and stops nothing: scoot's record of it, 0 rows and not accepted, says that the target got nothing from it. `plan` and the closing line count it as a new file, and its row in the list becomes that of the new read.
- **A broken file need not stop the pipeline for ever.** `scoot files accept <pipeline> --file <name>` records it as loaded without loading it, and `scoot files forget` has a file loaded again. A run that reads every matching file reads an accepted one too. [Both, and what they leave in the target](loaded-files-by-hand.md).
- **A new name is a new file,** also when its bytes are those of a loaded file. It is loaded, and the run warns with both names (`same_content_loaded`), unless the file has no rows.
- Two new files of one run with the same bytes are both loaded and warned of in the same way.
- **A loaded file that is gone from the source changes nothing.** Its rows and its place in the list stay, so a file put back does not load twice.
- **`full` reads every matching file on every run** and makes them the whole list. So does `--full-refresh` of an `append` or a `merge` pipeline: the target then holds the rows of the files that match now.
- **A run with nothing new succeeds, changes nothing and creates no target.** Its closing line says that the matching files are loaded already, or how many are [still settling](file-patterns.md#a-file-still-being-written).
- `no_files: ok` is only for the case where nothing matches at all.
- **A new column does not read loaded files again.** It is added to the target, and their rows stay NULL there: `plan` and the run warn (`loaded_files_lack_column`). `--reread` fills them under `merge` and `group_replace`, and `--full-refresh` under `append`.
- **Another `format`, block or `columns` counts for the files read from then on.** Loaded files keep the rows they were read with, and the next run warns once (`reading_changed`).
- Another `files` pattern, or another name for the source, changes nothing of what is loaded.
- **The files may move.** After the source's kind, host or root changes the next run warns (`root_moved`) and hashes every matching file once: under the same names they are still loaded files. Under `append` a loaded file that has another name after the move stops the run (`loaded_file_renamed`). [What to do then](operating-file-sources.md).
- **A full refresh loses the rows of files that are gone.** `plan` and the run warn first, with the files and their rows (`loaded_files_gone`).
- **The list is never cut short.** It has no age limit and no size limit, and the retention period of the run record does not touch it.
- **A file that changes while scoot reads it fails the pipeline run** with the target untouched: its size and modified time must be the same after the read as before the hash. Run again once the file is whole.

[Load a folder of CSV files, each once](../how-to/load-a-folder-of-csv-files-each-once.md) has the steps.

## A merge over data files

`strategy: merge` with a `key` reads the matching files that are not loaded files, as `append` does, and it reads a changed file again, whole. Each row replaces the target's row of its key, so a corrected file corrects its rows.

**If two files may hold the same key, declare `duplicate_keys: newest` and a `watermark` from the start.** Without them one key in two files of one run fails the run. A pipeline that gets one file a day never meets that, and then a first load of a backlog, a run after some days without one, or a `--reread` reads many files at once and fails, though every daily run succeeds. The example declares both, with the day in the file's name as the watermark.

```yaml
# part of a pipeline file
source: sales_share
files: 'in/customers-{day}.csv'
format: csv
target: stg.customers
strategy: merge
key: [customer_no]
watermark: day
duplicate_keys: newest
columns:
  customer_no: nvarchar(20)
  name: nvarchar(200)
  day: {type: date, format: yyyy-MM-dd}
```

- **A changed file is read again whole,** with the new files of the run. The closing line counts changed files apart from new ones.
- A row the file no longer has stays in the target, with no warning: a merge deletes nothing but the rows it replaces.
- **Without `duplicate_keys: newest` the later read wins.** A changed file read again, or an old file that arrives late, puts its values over newer ones. `plan` and the run warn when a changed file is read again (`changed_file_read_again`), and the closing line says so too. And one key on two rows of one run's files fails the run, as for any merge: the message names the files the rows came from.
- **`watermark` says how old a row is, and nothing else.** It is a column of the data, or a name part that is a date or a whole number; it holds a whole or exact number, a date, or a date and time without a time zone. Loaded files already limit what is read, so it starts no read: no value of it is recorded, `status` shows none, `overlap` is refused, and `--sweep` has no effect.
- **Under `duplicate_keys: newest` a row from a data file never replaces a newer one.** Of the rows of one key in a run's files the one with the greatest watermark is loaded; two that tie for it fail the run. A row is left out when the target's row of its key has a greater value, and a row with an equal value replaces it, so a corrected file still corrects its own rows. The closing line counts the rows left out, those the target has a newer row of apart from the others.
- A row with no watermark value, or a date more than a day ahead of scoot's clock, fails the check, as for any merge that keeps the newest row. A date that comes from the file's name or the sheet's is the exception: a file named for a day still to come, a forecast or a period's end, loads, and its rows are the newest of their keys until a file of an equal or a later date has them. So a year mistyped in a file's name, `2062` say, keeps its rows as the newest of their keys until then.
- **Parquet files merge as CSV files do.** A watermark that is a column of a Parquet file needs no entry under `columns`: its type is the file's, and it must land as one of the types above.
- **One customer in each of 36 monthly files is ordinary.** With the month in the file's name as the watermark, the files may arrive in any order and the target ends with the newest row of each customer.

## Groups of files

Under `strategy: group_replace` a pipeline run reads whole groups of files ([why](../explanation/how-scoot-knows-a-data-file.md#what-a-changed-file-does-depends-on-the-strategy)):

```yaml
# part of a pipeline file
files: sales-{month}_*.csv
format: csv
strategy: group_replace
group_by: [month]
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
```

- **When one file of a group is new or changed, every matching file of that group is read again,** and the group's rows in the target are replaced.
- Loaded files of other groups are left out and not opened.
- A run with nothing new and nothing changed reads nothing.
- **The grouping columns that come from the file's name say which group a file is in:** a name part of `files`, or an entry with `from: file_name`. The type counts, so under `int` the files of `7` and `007` are one group, and text is compared as the target's database compares it: where case does not count there, `North` and `north` are one group.
- **With no such column in `group_by`, every matching file is one group.** All of them are read when one is new or changed. Scoot cannot know what a column of the data, a sheet's name or a row's number holds before it reads the file, so those never decide what is read. For a folder that keeps years of files, put the period in the pattern and group by it.
- **Group by the file's name to have a corrected file replace its own rows and no others:** `source_file: {from: file_name}` and `group_by: [source_file]`.
- **With every grouping column from the file's name, a group becomes exactly what its files hold.** A file corrected to hold no row, only its header, takes its old rows out of the target: its name says which group they are in. The same commit records the file as loaded with 0 rows. An empty file delivered by mistake does that too, and the closing line counts the rows deleted. A CSV file with no byte in it fails the pipeline run instead, unless the pipeline declares that its files have no header.
- **With any other column in `group_by`,** a column of the data or the sheet's name, what is replaced is each group present in what was read, as for [any group replace](strategies.md). The rows of a value the files no longer hold stay, with no warning. A loaded file that gave rows and holds none now brings no group, and scoot cannot know which groups its old rows are in: they stay, and `plan` and the run warn with the file's name (`loaded_files_empty`). `--full-refresh` takes them out, unless no matching file holds a row: it fails on an empty extract.
- **A loaded file gone from the source leaves its group when the group is read again.** Until then its rows stay. When another file of the group is new or changed, the group becomes the files that match now, and the gone file leaves the list of loaded files in the same commit. `plan` and the run warn first (`loaded_files_gone`), with the number of files and of the rows they gave. So a supplier's folder that is emptied after each delivery does not suit a group that arrives in parts.
- **An accepted file is read when its group is read again,** because it may stand for rows the target holds. `plan` and the run warn first (`accepted_files_read`). One that still cannot be read fails the pipeline run with the target untouched.
- **After a change of the file pattern,** a loaded file whose name the new pattern does not read is in no group scoot can tell when a name part is in `group_by`. Its record stays in the list and there is no warning, also when a file under the new pattern replaces its rows. [`scoot files forget`](loaded-files-by-hand.md) takes it out.
