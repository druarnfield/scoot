# The run record as `status` shows it

For the operator: what `scoot status` shows of the last runs, of one run and of one pipeline's history, line by line and field by field.

- **`scoot status`** shows each pipeline's last outcome and, for a failed or interrupted one, its error. Beside the four outcomes a run records (`succeeded`, `failed`, `skipped`, `interrupted`) it shows `running` for a run, or a pipeline run, that has started and not finished while its process is still alive; only `status` shows it. It needs the environment's variables, and neither a source's variables nor a connection to one. `--run <id>` shows one run instead (see [What one run recorded](#what-one-run-recorded)). It takes `--select` and `--exclude` to filter, never writes, and shows a run whose process died as interrupted. It exits 0 whatever outcomes it shows, and 2 (with nothing on stdout) when it cannot read them. Where no state schema was found it says that `_scoot` does not exist: no run has been made in the environment, or this login may not see it.
- **`scoot status --runs`** lists the project's recent runs in the environment, newest first, each with its id, outcome, run key, start (UTC) and duration: use it to find last night's run, then `scoot status --run <id>` to see its pipelines. It shows the newest 20, and `--limit <n>` another number.
- A run still going shows as `running` and one whose process died as `interrupted`, both without a duration; once a later run has recorded it as `interrupted`, its duration runs to that moment and not to when the process died.
- With `--format json` the list is the `runs` field of the same document, where `pipelines` is then `[]`; in every other view `runs` is `[]`.
- `--run`, `--select` and `--exclude` do not go with `--runs`, nor `--limit` with any view but this and `--history`: each is a usage error. Like the rest of `status` it writes nothing and exits 0 whatever outcomes it shows.

## What one run recorded

`scoot status --run <id>` shows one run and its pipeline runs. The run's id is in the first and last lines of its log.

The header gives the run's outcome, start and finish, its run key and selectors, the engine version that made it, whether it was a full refresh, a [reread](reread.md) or a [sweep](../how-to/find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed), and who invoked it: the SQL Server login and the host scoot ran on, as `login@host` (in a container, the container's host name).

Each pipeline run has its row and, when it failed or was interrupted, its error. For a failed check before writing, for a merge that failed over its keys and for a [data file that is not as declared](operating-file-sources.md), the error here is shorter than the run's own: it keeps the columns and the counts and none of the values it shows, and says that they are in the run's log. Beneath are the values it recorded, each only where it applies:

| Line | JSON field | Shown for |
|---|---|---|
| `skip reason` | `skip_reason` | A skipped pipeline run |
| `source` | `source`, `source_kind`, `source_object`, `file_pattern` | Every pipeline run: the source's name, its source kind, and the source object as the pipeline declares it. For a pipeline that reads a query it is `a query`: scoot does not look inside one for its tables. A pipeline that reads data files has no source object: `source_object` is empty, and the line ends with `files` and what the pipeline's `files` declares |
| `files` | `files_listed`, `files_matched`, `files_read`, `files_changed`, `files_group_read_again`, `files_reread`, `files_left_out`, `files_settling`, `rows_dropped` | A pipeline run that reads data files and got as far as listing them: how many matched, how many it read and how many it left out, and after them the rows its rules dropped, when there are any: `files: 36 matched, 3 read (1 new, 1 changed, 1 read again with its group), 33 left out; 14 rows dropped`. In brackets are the files read, counted apart: new ones, changed ones, and, when there are some, loaded files read again with their group. An accepted file read with its group is one of the last, where the run's closing line counts it as `accepted`. A run that reads every matching file, as a `full` pipeline's and a full refresh do, counts each as new, as its closing line does. `files_changed`, `files_group_read_again` and `files_reread` are the three counts in JSON, and the new files are `files_read` less all three. `files_read`, those three and `rows_dropped` are there once the pipeline run succeeded. A [reread](reread.md#reading-data-files-again) counts the loaded files it read apart, accepted ones among them, as in `3 read (1 new, 0 changed, 2 read for the reread)`: such a file is neither new nor known to have changed, and its log line counts it as `reread`. Of the files left out, those still within the settling time, or waiting for one that is, follow in brackets when there are some, as in `33 left out (2 still settling)`; `files_settling` is their count in JSON, and the others were loaded files. A record made without `files_changed` and `files_group_read_again` shows `2 read` alone and names them in `not_recorded`. The JSON has also how many names the source listed, and `rows_dropped` when it is 0 |
| `strategy` | `strategy`, `group_by` | Every pipeline run. Under group replace the grouping columns follow it |
| `stages` | `extract_ms`, `check_ms`, `load_ms`, `apply_ms` | Each stage that finished. A failed pipeline run shows the stages before the one it failed in; one whose process died shows none |
| `rows discarded` | `discarded` | A pipeline run that succeeded: `yes` when a later full run or a full refresh discarded what the target held. A first run, an append, a group replace and a merge discard nothing |
| `read from` | `read_from` | A merge that got as far as its read: the value it started from, or `every row`, which is `null` in JSON |
| `reason for the read` | `read_reason` | The same. See below |
| `watermark recorded` | `read_to` | A merge with a watermark that succeeded and has a value: what the next run starts from |
| `late rows` | `late_rows`, `furthest_late` | A merge that started an overlap below the recorded watermark, or swept, and succeeded: how many rows arrived below the watermark, and how far below it the furthest was. See below |
| `sweep`, `rows the source no longer has` | `sweep` | A pipeline run of a sweep that compared its source with its target and succeeded: what it compared and found. See below |
| `total rows` | `total_rows` | A pipeline run that succeeded: how many rows its target held afterwards. See below |
| `definition change` | `definition_change` | A pipeline run that changed its target's definition |
| `fingerprint of the declaration` | `declaration_fingerprint` | Every pipeline run. See below |

**Did the declaration change?** Compare the fingerprint of the declaration of two pipeline runs, say the first that failed and the last that succeeded. It is a hash of the text of the pipeline file, of its query file and of its values statement's query file. The same fingerprint of the declaration means the same declaration: look at the source or the data instead. An edited comment changes it. A Windows and a Linux checkout, another value of an environment variable, and an engine upgrade do not. Nor does an edit to the source's file or the project file.

**How far to trust the total rows.** Scoot works them out: the rows the target held before, less those the pipeline run deleted, plus those it inserted. For a full pipeline, a first run and a full refresh they are the rows inserted. The rows before come from SQL Server's own table metadata, a count it documents as approximate, read before the extract. So a total that does not follow from the one before it can only hint that something other than scoot changed the table: count the rows to be sure.

**Why is a row missing?** Under merge, look at what each past run read. A run that failed or was interrupted has where it started and why, and no watermark recorded, so the next run started where it did. A skipped one read nothing. The reasons:

| Reason | The read |
|---|---|
| `record` | From the recorded watermark |
| `first_run` | Every row: the run created the target |
| `full_refresh` | Every row: the target's rows were discarded |
| `reread` | From the value `--reread-from` was given. With no value, every row: the run was asked for a reread, and passed over the recorded watermark or a damaged one |
| `watermark_missing` | Every row: no watermark was recorded |
| `watermark_changed` | Every row: the one recorded was of another column or type family, or a value the column's type can no longer hold |
| `column_added` | Every row: the run added a column to the target, and old rows get its value only by being read again |
| `no_value_recorded` | Every row: no row until then had a value that could be the watermark |
| `no_watermark` | Every row: the pipeline reads a table or a query and declares no watermark |
| `new_files` | A merge over data files: the files that were new or changed since its list of loaded files was written, and none where there was none. Such a merge records `first_run`, `full_refresh`, `reread` or `loaded_files_missing` when that is why it read every matching file |
| `loaded_files_missing` | A merge over data files: every matching file, if any, as there was no list of loaded files, whether the target had rows or not. A merge with `no_files: ok` that has never loaded and finds no file records this too, on each run until a file arrives |

A run that was asked for a reread and would have read every row without it keeps the reason it would have had. A later engine may add a reason. These values only inform: changing them changes nothing about what a run reads.

**Is the overlap long enough?** Compare it with the late rows of the past weeks, in `scoot status --history <pipeline>`. `late rows: 2, the furthest by 20h0m` means that two new or changed rows had a value below the recorded watermark; an overlap under 20 hours would have missed at least one of them. `late rows: 0` means that none was late. No line, and `null` in JSON, means that they were not counted: the run read every row, had no overlap and did not sweep, or did not succeed. A run with [`--sweep`](../how-to/find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed) counts every one it loads, with or without an overlap, so its furthest can be far more than the overlap: that is what the overlap missed. An ordinary run warns when the furthest was over three quarters of the overlap, and names `--sweep`: others may have been later still. In JSON `furthest_late` is in seconds where `read_from` is a date and time, and otherwise the difference of the two numbers; it is `null` where no row was late, and for a `rowversion`, whose values tell no distance.

**What did a sweep find?** A pipeline run that a sweep compared has two lines, which say what the closing line of its log and its warning said:

```
sweep: compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range
rows the source no longer has: 2
```

In JSON that is `sweep`, with `compared`, `missing`, `different`, `not_at_source`, `ranges` and `ms`, as in the run result. The time is that of the key read and the comparison, and is part of the extract stage's. Under `duplicate_keys: newest` the rows compared are one for each key, the newest. No line, and `null` in JSON, means that nothing is recorded of a comparison: the run was no sweep, the sweep had [no effect on the pipeline](sweep.md#what-to-know-of-a-sweep), or the pipeline run did not succeed, and then what it found is in its log only. Whether the run was a sweep is in the header, and in JSON the run's `sweep`, which is `false` for every run made before a sweep could be asked for. Neither is ever "not recorded". No range and no key is kept, and these values only inform: `scoot status --history <pipeline>` shows the same for each pipeline run, so what the sweeps of the past weeks found can be read there.

**"Not recorded"** is what the source, the total rows and the fingerprint of the declaration show for a pipeline run made by an engine too old to record them, v0.1.0. In JSON such a field is `null` and its name is in the pipeline run's `not_recorded` list, which is `[]` otherwise.

The JSON of plain `status` has the same fields for each pipeline's latest pipeline run; its text does not show them. In JSON a value that does not apply is `null` and is not in `not_recorded`, and `group_by` is `[]` where there is no grouping.

## One pipeline's history

`scoot status --history <pipeline>` shows the pipeline runs of one pipeline of the project in the environment, newest first. Each has its start, outcome, duration, rows in and run id, and beneath them what `--run` shows of it (see [What one run recorded](#what-one-run-recorded)). A pipeline run that loaded another target than the newest one did has a line `target` too. It shows the newest 20, and `--limit <n>` another number.

[Find out why a pipeline began to fail](../how-to/find-out-why-a-pipeline-began-to-fail.md) has what the lines above the list say.

**How the target's definition changed** is the list `Target definition`, newest first: when each definition was recorded, by which run, and what changed since the one before. A line is an added, removed or changed column, a changed clustered index, or a changed source type, which can change while the target's own type stays the same.

- **The oldest entry is where the record begins,** and is no change. For a target made by v0.1.0 that is its first successful pipeline run on a newer engine.
- **All of it is shown,** whatever `--limit` says, and nothing prunes it.
- An entry may name a run that is no longer recorded.
- **It is the target's, not the pipeline's.** A renamed pipeline, a full refresh and a target dropped by hand leave it. A pipeline given another target shows that target's.
- **An entry is what the target had after the run.** An empty extract under append, group replace or merge leaves a definition change waiting, and the change is recorded by the run that makes it.
- **It only informs.** `plan` and `run` compare with the table itself.
- A last entry that cannot be read, because it was edited by hand, is a warning in the log: the run goes on and records a new entry, which is not shown as a change.

**How the target's rows were loaded** is the block `Load state of the target`: what is recorded that the next run goes on from.

| Line | What it says |
|---|---|
| `key` | The merge key of the last successful pipeline run into the target |
| `watermark column`, `watermark` | The column a merge reads past, and the recorded value: the next run reads from it, less any overlap. `plan` says from where |
| `watermark: no value yet` | A merge has found no value to record, so the next run reads every row |
| `written` | When the record was written, and by which run. That run may have been pruned from the run record |
| `no watermark is recorded` | A merge with a key and no watermark recorded |
| `damaged` | The record cannot be read, and why. See [Scoot's records](state-schema.md) for what it stops and the way out. `status` still exits 0 and shows everything else |
| `a run is writing it now` | A run holds the record and has not committed it. `status` does not wait for it: ask again |

- **There is no block where nothing is recorded:** a target loaded by another strategy with no damaged record, or one no pipeline run has loaded yet.
- **It is the target's,** as the target definition is: a renamed pipeline shows it, and a pipeline given another target shows that one's from its first pipeline run into it. Until then the view still names the old target.
- **It is true only while scoot is the target's only writer.** Changing it by hand is tolerated, not supported: see [Scoot's records](state-schema.md).
- **Plain `status` does not show it,** and nor do `--runs` and `--run`.
- **A target with loaded files** has no watermark, and none is said to be missing: the block is there for a merge key or a damaged record.

**Which data files the target's rows came from** is the block `Loaded files of the target`, for a target that has a [list of loaded files](operating-file-sources.md):

```
Loaded files of the target
    36 loaded files, 1 of them accepted
    newest loaded: 2026/sales-12.csv, 2026-12-02 02:00:09 by run 0190a2b4-0000-7000-8000-000000000002
```

| Line | What it says |
|---|---|
| The count | How many files the list holds, and how many of them an operator [accepted](loaded-files-by-hand.md), which scoot did not load. `no loaded file` is a list with every file forgotten |
| `newest loaded` | The file scoot loaded last, and by which run, which may have been pruned from the run record. Of files loaded at the same moment it is the last by name. An accepted file is never it, and there is no line when every file listed is accepted |

There is no block for a target with no list, nor where the load state is damaged or a run is writing it, which the block `Load state of the target` then says. [`scoot files list`](loaded-files-by-hand.md) shows every file.

**A pipeline that has left the project** is shown from its records, and the text says so. A name that has neither a file in the project nor a record in the environment is the error `unknown_pipeline`, with exit code 2. After a pipeline is renamed, each name has its own pipeline runs, and both show the definitions of the one target.

With `--format json` the view is the `history` object of the same document, where `pipelines` and `runs` are then `[]`; in every other view `history` is `null`. Its `pipeline_runs` have the fields of a pipeline in plain `status`, with `last_success_at` always `null`. Its `failure` is `null` when the pipeline has not failed since it last succeeded. In it `declaration_changed` is `true` or `false`, or `null` where it cannot be told: `not_recorded` then names it when an older engine is why.

Its `definition_history` has every column of each definition, where the text has only what changed: `columns`, each with its `type`, `nullable` and `source_type`, and `clustered_index`, `null` for a heap. `changes` is what changed since the entry that `compared_with` numbers. That is `null`, and `changes` is `[]`, for the first entry, for one that cannot be read, which says why in `unreadable`, and for the one after it.

Its `load_state` is `null` where the text has no block, and otherwise has `key` (`[]` for none), `watermark`, `damaged` and `being_written`. `watermark` is `null` or has `column`, `value` (`null` for no value yet), `run_id` and `written_at`; `damaged` is `null` or says why. The stored document is never in it. In a database with `READ_COMMITTED_SNAPSHOT` on, a record that a run holds is shown as it was before that run, and `being_written` is `false`.

Its `loaded_files` is `null` where the text has no block for them, and otherwise has `files`, `accepted` and `newest`. `newest` is `null` or has `file_name`, `loaded_at` and `run_id` (`null` where the list names no run).

`--runs`, `--run`, `--select` and `--exclude` do not go with `--history`: each is a usage error. It writes nothing and exits 0 whatever outcomes it shows, and a pipeline run whose process died shows as `interrupted`.
