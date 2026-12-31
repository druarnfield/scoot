# scoot status

For the operator: every flag of `scoot status`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--environment NAME`, `-e NAME` | `SCOOT_ENVIRONMENT`, then the project's `default_environment` | The [environment](project-file.md) the command connects to |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--select SELECTOR...` | Every pipeline | The pipelines to show: exact names, or `tag:TAG`. [Selectors and tags](selectors.md) |
| `--exclude SELECTOR...` | None | Pipelines to leave out of the selection, written the same |
| `--run RUN_ID` | None | Shows one run and its pipeline runs, in place of each pipeline's latest. [What one run recorded](run-record.md#what-one-run-recorded) |
| `--runs` | Off | Lists the project's recent runs in the environment, newest first |
| `--history PIPELINE` | None | Shows one pipeline's pipeline runs, newest first, with its target's load state and definition history. [One pipeline's history](run-record.md#one-pipelines-history) |
| `--limit N` | 20 | How many runs `--runs` lists, or pipeline runs `--history` shows: a whole number from 1 |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot status` shows, from scoot's records, how each pipeline's last run ended. [The run record as `status` shows it](run-record.md) describes each view line by line and field by field.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- A flag written with `...` takes one or more values, up to the next flag, and may be given more than once: `--select a b` and `--select a --select b` are the same.
- It takes no argument.
- **There are four views:** each pipeline's latest pipeline run (no flag), one run (`--run`), the recent runs (`--runs`) and one pipeline's history (`--history`).
- `--select` and `--exclude` go with the first two views, where they pick the pipelines shown.
- **`--runs` does not go with `--run`, `--select`, `--exclude` or `--history`,** nor `--history` with `--run`, `--select` or `--exclude`. Each is a usage error.
- **`--limit` goes only with `--runs` or `--history`.** Without one of them it is a usage error.
- A pipeline that has never run shows as `never run`. Where no state schema was found, a line says that it does not exist and that no pipeline has run in the environment: none has, or this login may not see it.
- The result goes to stdout.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

## Exit codes

| Code | When |
|---|---|
| 0 | The records were read, whatever outcomes they show: a failed or an interrupted pipeline run is shown, and the exit code is still 0 |
| 2 | Nothing was shown: a usage error, an env file that cannot be read, a project that is not valid (`invalid_project`), no project (`no_project`), a variable of the environment that is not set (`missing_env_var`), an environment the project lacks (`unknown_environment`) or that cannot be connected to (`environment_unreachable`), a run that is not recorded (`unknown_run`), a pipeline that neither the project nor the records have (`unknown_pipeline`), a selector that matches nothing (`selector_matches_nothing`), an exclusion that leaves nothing (`empty_selection`), a state schema that is newer than this engine knows (`state_schema_newer`) or older than it needs (`state_schema_older`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

Every view prints the same document, with the members of the other views empty.

| Member | Holds |
|---|---|
| `project`, `environment` | The project's name and the environment read |
| `state_schema_exists` | `false` where no state schema was found: no run has been made in the environment, or this login may not see it |
| `run` | Under `--run`, the run: `run_id`, `outcome`, `run_key`, `select`, `exclude`, `started_at`, `finished_at`, `engine_version`, `full_refresh`, `reread`, `sweep` and `invoked_by`. Else `null` |
| `pipelines` | With no flag, each pipeline's latest pipeline run; under `--run`, that run's. Else `[]` |
| `runs` | Under `--runs`, each run: `run_id`, `outcome`, `run_key`, `started_at` and `duration_ms`. Else `[]` |
| `history` | Under `--history`, an object: `pipeline`, `target`, `in_project`, `failure`, `definition_history`, `load_state`, `loaded_files` and `pipeline_runs`, whose entries are as those of `pipelines`. Else `null` |

- Times are in UTC, as `2026-12-29T06:48:56.183Z`.
- A pipeline that has never run has `null` for its outcome and for every other member but `pipeline`, `target`, `group_by` and `not_recorded`.
- A failed pipeline run has an `error` object with `code`, `message` and `sql_error_number`.
- [What one run recorded](run-record.md#what-one-run-recorded) says which line of the text form each member of a pipeline run stands for.

One pipeline's latest pipeline run, from `scoot status --select orders --format json`:

```json
{
  "project": "sales",
  "environment": "dev",
  "state_schema_exists": true,
  "run": null,
  "pipelines": [
    {
      "pipeline": "orders",
      "target": "warehouse.stg.orders",
      "outcome": "succeeded",
      "run_id": "01a2c08f-22e1-7f80-9c0a-9769594f3ae4",
      "started_at": "2026-12-29T06:48:56.183Z",
      "duration_ms": 400,
      "rows_extracted": 61,
      "rows_inserted": 61,
      "rows_deleted": 61,
      "groups_replaced": null,
      "error": null,
      "last_success_at": "2026-12-29T06:48:56.583Z",
      "strategy": "merge",
      "group_by": [],
      "discarded": false,
      "extract_ms": 18,
      "check_ms": 9,
      "load_ms": 157,
      "apply_ms": 18,
      "skip_reason": null,
      "definition_change": null,
      "declaration_fingerprint": "9e5b8c31ff8d7998b1a98f9831af2a5afe9b50c9053499e530d2314110cb0010",
      "source": "erp",
      "source_kind": "sqlserver",
      "source_object": "erp.orders",
      "file_pattern": null,
      "files_listed": null,
      "files_matched": null,
      "files_read": null,
      "files_changed": null,
      "files_group_read_again": null,
      "files_reread": null,
      "files_left_out": null,
      "files_settling": null,
      "rows_dropped": null,
      "total_rows": 1001,
      "read_from": "2026-12-01 15:40:00.000000",
      "read_to": "2026-12-01 16:40:00.000000",
      "read_reason": "record",
      "late_rows": 0,
      "furthest_late": null,
      "sweep": null,
      "not_recorded": []
    }
  ],
  "runs": [],
  "history": null
}
```
