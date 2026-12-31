# scoot run

For the operator, and for whoever calls scoot from a scheduler: every flag of `scoot run`, its exit codes and what it prints.

| Flag | Default | Meaning |
|---|---|---|
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--environment NAME`, `-e NAME` | `SCOOT_ENVIRONMENT`, then the project's `default_environment` | The [environment](project-file.md) the command connects to |
| `--select SELECTOR...` | Every pipeline | The pipelines to run: exact names, or `tag:TAG`. [Selectors and tags](selectors.md) |
| `--exclude SELECTOR...` | None | Pipelines to leave out of the selection, written the same |
| `--full-refresh` | Off | Discards the rows of each selected target and loads the current extract, whatever the pipeline's strategy. [Full refresh](strategies.md#full-refresh) |
| `--reread` | Off | Reads every row again and discards none. [A reread](reread.md) |
| `--reread-from VALUE` | None | Reads again from `VALUE` of the watermark column on, for one selected merge with a watermark. [Reading again from a value](reread.md#reading-again-from-a-value) |
| `--sweep` | Off | Has each selected merge that reads past a watermark compare the key and the watermark column of every source row with its target first, and read again what is missing or different. [A sweep](sweep.md) |
| `--run-key KEY` | None | Skips every pipeline that already succeeded in an earlier run under the same key. Up to 200 characters |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot run` runs the selected pipelines against one environment, one at a time. [Previewing and checking](validate-plan-and-run.md) says what it reads beside `validate` and `plan`, and [Strategies](strategies.md) what each pipeline leaves in its target.

- A value follows its flag after a space or after `=`: `--log-format json` and `--log-format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- A flag written with `...` takes one or more values, up to the next flag, and may be given more than once: `--select a b` and `--select a --select b` are the same.
- It takes no argument, and no `--format`: it has no result document.
- **Everything it prints is a log line on stderr.** Stdout stays empty. The first line names the run's id, after the one line that names the [env file](variables.md#the-env-file) where one was read, and the last line names it again with the run's outcome and how many pipelines succeeded, failed, were skipped or were interrupted.
- **A failed pipeline run does not stop the rest.** The pipelines after it still run, and the run's outcome is `failed`.
- **`--full-refresh`, `--reread`, `--reread-from` and `--sweep` do not go together.** Any two of them are refused before anything runs (`reread_refused` or `sweep_refused`, exit 2).
- **`--reread` is refused, with nothing run, when an append pipeline is selected** (`reread_refused`, exit 2). The message names the pipeline to leave out with `--exclude`.
- **`--reread-from` is refused, with nothing run, unless one pipeline is selected and it is a merge of a table or a query that declares a watermark** (`reread_refused`, exit 2). A merge that reads data files and a merge that declares no watermark are refused the same way.
- A value of `--reread-from` that the watermark column cannot hold, or one past where the run would start without it, fails that pipeline run (`reread_refused`, exit 1). So does any value where the run would read every row without it, as a first run does.
- **`--reread` and `--sweep` have no effect on a pipeline whose every run reads every row.** It runs as on any run, and one log line says so.
- **A pipeline skipped under `--run-key` is logged as skipped,** with the run it succeeded in. A run in which every pipeline is skipped succeeds.
- **A run that finds the state schema migrated by a newer engine, or cannot write its records, is stopped before its end** (`state_schema_newer`, `state_unwritable`). The pipeline runs before the stop stand, the closing line counts the pipelines that were not started, and the exit code is 2.
- **SIGINT and SIGTERM stop a run.** One `WARN` line names the signal, the pipeline run in flight is recorded as interrupted with its target as it was, and the closing line says `interrupted`. [Recover from a failed or interrupted run](../how-to/recover-from-a-failed-run.md) says what to do next.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

```sh
scoot run --select tag:nightly --run-key nightly-2026-12-29
```

## The lines of a failed pipeline run

A pipeline run that fails says so twice: on its own outcome line when it ends, and again in a recap just before the closing line, so that what failed is at the bottom of a long log. The recap is one line for each failed pipeline, in the order they ran, and its message begins `failed in this run:`. A run with no failure has none. A run of one pipeline, `regions`, whose table is not on its source ends:

```text
2026-12-30T09:17:29Z ERROR regions failed: source_metadata_failed: the columns of dbo.regions could not be read from the source erp: [dbo].[regions] does not exist on the source, or the login cannot see it
2026-12-30T09:17:29Z ERROR regions failed in this run: source_metadata_failed: the columns of dbo.regions could not be read from the source erp: [dbo].[regions] does not exist on the source, or the login cannot see it
2026-12-30T09:17:29Z ERROR - run 01a2c63d-4a61-7959-bb6b-9f123c47ed0e failed in 10.7 s: 0 succeeded, 1 failed
```

In the JSON log the first of the two is the `pipeline_finished` event, with `outcome`, and the recap is a `log` event. Both carry `pipeline` and `error`.

## The run key

- **`--run-key <string>`** makes a retry redo only what did not succeed: a pipeline that already succeeded under the same project, environment and run key is skipped, and failed, interrupted and never-started pipelines run.
- A constant key skips every pipeline after its first success.
- Without a run key every selected pipeline runs every time.
- [How a run works](../explanation/how-a-run-works.md#why-scoot-doesnt-try-again-by-itself) has why a retry needs one.

## Exit codes

| Code | When |
|---|---|
| 0 | Every selected pipeline succeeded or was skipped |
| 1 | The run ran to its end, and at least one pipeline run failed |
| 2 | The run did not start, or it was stopped before its end. It does not start, and nothing is run, for a usage error, an env file that cannot be read, a project that is not valid (`invalid_project`), no project (`no_project`), a variable that is not set (`missing_env_var`), an environment the project lacks (`unknown_environment`) or that cannot be connected to (`environment_unreachable`), a selector that matches nothing (`selector_matches_nothing`), an exclusion that leaves nothing (`empty_selection`), flags refused as above (`reread_refused`, `sweep_refused`), or a state schema newer than this engine (`state_schema_newer`). It is stopped where a newer engine migrates the state schema while it is going (`state_schema_newer`) or scoot's records cannot be written (`state_unwritable`): the pipelines before the stop have run, and their targets are loaded. [When a run and a migration meet](state-schema.md#when-a-run-and-a-migration-meet) has both. Or any other error: [the codes](codes.md) has each |
| 130 | Ended by SIGINT |
| 143 | Ended by SIGTERM |

[What you may rely on](what-you-may-rely-on.md) says which of these a caller may depend on.
