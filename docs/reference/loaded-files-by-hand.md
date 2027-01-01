# Loaded files by hand

For the operator: what `scoot files list`, `forget` and `accept` show and change of a target's list of loaded files.

| Command | Does |
|---|---|
| `scoot files list <pipeline>` | Shows the loaded files, or with `--file` some of them. It reads scoot's records only, and needs neither the source nor its variables |
| `scoot files forget <pipeline> --file <name>` | Takes files out of the list, so that the next run treats them as new. It reads and writes scoot's records only |
| `scoot files accept <pipeline> --file <name>` | Records matching files as loaded without loading them, with who did it and when. It connects to the source and reads each file once, to hash it. A file whose name the list cannot hold (over 450 characters, ending in a space, or not valid UTF-8) is refused before any is read, as a run refuses it |

`scoot files` shows a target's list of loaded files and changes it by hand. Each command is for one pipeline, named right after it, in one environment, and takes `--environment` and `--project-dir` as `run` does.

- **`--file` takes exact names or file patterns,** one or more.
- A name is written as the list shows it, from the source's root.
- Put a pattern in quotes, or the shell may expand it: `--file 'in/2026-11-*.csv'`.
- A value that is the exact name of a file is that file, whatever characters it holds.
- A pattern given here also takes a name that starts with `.` or `~$`.
- **`forget` and `accept` need `--file`,** and never ask for confirmation. `--dry-run` prints what they would change and writes nothing; `accept --dry-run` still reads the files to hash them.
- **A value that picks no file refuses the whole command** (`files_refused`, exit 2) with nothing changed. For `forget` it must pick a file of the list. For `accept` it must pick a matching file as the source is now, by the pipeline's `files` and `except`. `list` shows nothing for it and exits 0.
- **Neither touches the target.** `forget` leaves the rows a file gave where they are, and `accept` loads none. A file forgotten with its rows left in the target is new at every later arrival under `append`, also when it first comes back with no rows and then with rows: it then loads beside the old rows.
- **They take the target's lock,** as a pipeline run does, and do not wait for it: while a run is loading the target they stop with `target_lock_held` and exit 2, and a run that starts while they write fails with the same code.
- `list` and `--dry-run` take no lock.
- **They migrate nothing.** In an environment with no state schema `accept` stops with `state_schema_older`, and with an older one so do `list` and `forget`: the next run creates or migrates it.
- **A commit that gives no answer** stops with `state_unwritable`, and the message says that the change may have landed: `scoot files list` shows whether it did.
- **`list --format json`** has `project`, `environment`, `pipeline`, `target`, `state_schema_exists`, `list_exists` (`false` where the target has no list, which is not a list with no file in it), `damaged` (why the load state cannot be read, else `null`) and `files`. Each file has the columns of `_scoot.loaded_files` under their own names, with times in UTC, and `null` where the column is NULL.

## What a run does with an accepted file

- **The accepted file is left out as a loaded file is, and a later change to it is noticed.** When its supplier sends it again under the same name it is a changed file, and stops an `append` pipeline with `changed_file`. Where it has no rows recorded, the message gives the command to forget it, for the case that the target holds no rows of it.
- **An acceptance doesn't survive a run that reads every matching file:** any run of a `full` pipeline, and `--full-refresh` or `--reread` of any other. Such a run reads the accepted files too, and one that still can't be read fails it with the target untouched.
- `plan` and the run warn first with their number (`accepted_files_read`). After a success the files it read are loaded files like any other.
- **Under `group_replace` an accepted file is read when its group is read again,** with the same warning and the same end. Until another file of its group is new or changed it is left out.

## What a run does with a forgotten file

- **Under `append` the rows of a forgotten file stay in the target, and the next run loads the file beside them.**
- **Under `group_replace`** forgetting one file of a group is enough to have the whole group read again and replaced by the next run, with no row there twice.
- A file that no longer matches the pipeline's `files` can't be loaded again: forgetting it only takes its row out of the list.

## Related

[Get past a broken or changed data file](../how-to/get-past-a-broken-or-changed-data-file.md#a-broken-file) has the commands for each case.
