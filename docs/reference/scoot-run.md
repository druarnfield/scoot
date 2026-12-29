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
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot run` runs the selected pipelines against one environment, one at a time. [Previewing and checking](previewing-and-checking.md) says what it reads beside `validate` and `plan`, and [Strategies](strategies.md) what each pipeline leaves in its target.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- A flag written with `...` takes one or more values, up to the next flag, and may be given more than once: `--select a b` and `--select a --select b` are the same.
- It takes no argument, and no `--format`: it has no result document.
- **Everything it prints is a log line on stderr.** Stdout stays empty. The first line names the run's id, and the last line names it again with the run's outcome and how many pipelines succeeded, failed, were skipped or were interrupted.
- **A failed pipeline run does not stop the rest.** The pipelines after it still run, and the run's outcome is `failed`.
- **`--full-refresh`, `--reread`, `--reread-from` and `--sweep` do not go together.** Any two of them are refused before anything runs (`reread_refused` or `sweep_refused`, exit 2).
- **`--reread` is refused, with nothing run, when an append pipeline is selected** (`reread_refused`, exit 2). The message names the pipeline to leave out with `--exclude`.
- **`--reread-from` is refused, with nothing run, unless one pipeline is selected and it is a merge** (`reread_refused`, exit 2).
- A value of `--reread-from` that the watermark column cannot hold, or one past where the run would start without it, fails that pipeline run (`reread_refused`, exit 1).
- **`--reread` and `--sweep` have no effect on a pipeline whose every run reads every row.** It runs as on any run, and one log line says so.
- **A pipeline skipped under `--run-key` is logged as skipped,** with the run it succeeded in. A run in which every pipeline is skipped succeeds.
- **SIGINT and SIGTERM stop a run.** One `WARN` line names the signal, the pipeline run in flight is recorded as interrupted with its target as it was, and the closing line says `interrupted`. [Recover from a failed or interrupted run](../how-to/recover-from-a-failed-run.md) says what to do next.

```sh
scoot run --select tag:nightly --run-key nightly-2026-12-29
```

## Exit codes

| Code | When |
|---|---|
| 0 | Every selected pipeline succeeded or was skipped |
| 1 | The run was made and at least one pipeline run failed |
| 2 | Nothing was run: a usage error, a project that is not valid (`invalid_project`), no project (`no_project`), a variable that is not set (`missing_env_var`), an environment the project lacks (`unknown_environment`) or that cannot be connected to (`environment_unreachable`), a selector that matches nothing (`selector_matches_nothing`), an exclusion that leaves nothing (`empty_selection`), or flags refused as above |
| 130 | Ended by SIGINT |
| 143 | Ended by SIGTERM |

[What you may rely on](what-you-may-rely-on.md) says which of these a caller may depend on.
