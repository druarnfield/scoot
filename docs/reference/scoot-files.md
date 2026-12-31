# scoot files

For the operator: every flag of `scoot files list`, `forget` and `accept`, their exit codes and the JSON document of `list`.

| Flag | Taken by | Default | Meaning |
|---|---|---|---|
| `--file NAME...` | `list`, `forget`, `accept` | For `list`, every loaded file | The data files the command is about: exact names as the list shows them, or file patterns in quotes. `forget` and `accept` need it |
| `--dry-run` | `forget`, `accept` | Off | Prints what the command would change, and writes nothing |
| `--format text\|json` | `list` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--project-dir DIR` | `list`, `forget`, `accept` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--environment NAME`, `-e NAME` | `list`, `forget`, `accept` | `SCOOT_ENVIRONMENT`, then the project's `default_environment` | The [environment](project-file.md) whose records are read or changed |
| `--env-file PATH` | `list`, `forget`, `accept` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `list`, `forget`, `accept` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr |
| `--log-level debug\|info\|warn\|error` | `list`, `forget`, `accept` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot files list PIPELINE`, `scoot files forget PIPELINE` and `scoot files accept PIPELINE` show and change the list of data files recorded as loaded into one pipeline's target. [Loaded files by hand](loaded-files-by-hand.md) says what each reads and writes, what `--file` takes and what each refuses.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- A flag written with `...` takes one or more values, up to the next flag, and may be given more than once: `--file a b` and `--file a --file b` are the same.
- **The subcommand comes first and the pipeline right after it,** before any flag. `scoot files` alone, a word that is no subcommand, and a subcommand with no pipeline after it are usage errors.
- `forget` and `accept` have no `--format`, and `list` has no `--dry-run`.
- **`forget` and `accept` without `--file` are usage errors.**
- The result goes to stdout: for `list` a header and a row for each loaded file, and for `forget` and `accept` a line for each file and a closing count. Under `--dry-run` the last line says that nothing was written.
- `accept` of a file that is loaded already, with the bytes it has now, says there is nothing to record.
- [Get past a broken or changed data file](../how-to/get-past-a-broken-or-changed-data-file.md) has the commands for each case.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

```sh
scoot files forget sales_orders --file 'in/sales-orders-2026-11*.csv' --dry-run
```

## Exit codes

| Code | When |
|---|---|
| 0 | The list was shown, or the change was made, or `--dry-run` printed it. `list` with a `--file` that picks no loaded file shows none and exits 0 |
| 2 | Nothing was shown or changed: a usage error, an env file that cannot be read, a project that is not valid (`invalid_project`), no project (`no_project`), a variable that is not set (`missing_env_var`), an environment the project lacks (`unknown_environment`) or that cannot be connected to (`environment_unreachable`), a pipeline the project lacks (`unknown_pipeline`), a request that is refused as a whole, such as a pipeline that reads no data files or a `--file` of `forget` or `accept` that picks no file (`files_refused`), a target whose lock a run holds when `forget` or `accept` asks for it (`target_lock_held`), a source that `accept` cannot reach (`source_unreachable`), a state schema that is newer than this engine knows (`state_schema_newer`), or older than it needs or, for `accept`, not there yet (`state_schema_older`), a change that could not be written (`state_unwritable`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

Of `scoot files list` only.

| Member | Holds |
|---|---|
| `project`, `environment`, `pipeline`, `target` | What the list is of |
| `state_schema_exists` | `false` where no state schema was found: no run has been made in the environment, or this login may not see it |
| `list_exists` | `false` where the target has no list |
| `damaged` | `null` where the load state can be read |
| `files` | One object for each loaded file shown, with the columns of `_scoot.loaded_files` under their own names |

From `scoot files list sales_orders --file in/sales-orders-2026-12.csv --format json`:

```json
{
  "project": "sales",
  "environment": "dev",
  "pipeline": "sales_orders",
  "target": "warehouse.stg.sales_orders",
  "state_schema_exists": true,
  "list_exists": true,
  "damaged": null,
  "files": [
    {
      "project": "sales",
      "target": "warehouse.stg.sales_orders",
      "file_name": "in/sales-orders-2026-12.csv",
      "size_bytes": 1422,
      "modified_at": "2026-12-29T06:47:30.2152371Z",
      "etag": null,
      "sha256": "360b2d6c755cc0fe1a847acbcaf57f9bf25a56f4992ab2032e230e7a85b928b9",
      "rows_loaded": 4,
      "loaded_at": "2026-12-29T06:48:26.304Z",
      "run_id": "01a2c08e-a95d-7666-9cb1-9f6710184df7",
      "pipeline": "sales_orders",
      "accepted": false,
      "accepted_by": null
    }
  ]
}
```
