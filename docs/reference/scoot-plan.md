# scoot plan

For the person who writes a project's files or runs scoot: every flag of `scoot plan`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--environment NAME`, `-e NAME` | `SCOOT_ENVIRONMENT`, then the project's `default_environment` | The [environment](project-file.md) the command connects to |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--select SELECTOR...` | Every pipeline | The pipelines to plan: exact names, or `tag:TAG`. [Selectors and tags](selectors.md) |
| `--exclude SELECTOR...` | None | Pipelines to leave out of the selection, written the same |
| `--full-refresh` | Off | Plans a [full refresh](strategies.md#full-refresh): each target that holds rows shows as `DISCARD AND RELOAD`, with the number of rows that would be discarded |
| `--reread` | Off | Plans [a reread](reread.md) |
| `--reread-from VALUE` | None | Plans a reread from `VALUE` of the watermark column on, for one selected merge with a watermark. [Reading again from a value](reread.md#reading-again-from-a-value) |
| `--sweep` | Off | Plans [a sweep](sweep.md): the plan says which merges would compare their rows first, and on which pipelines the sweep has no effect and why |
| `--run-key KEY` | None | Plans a run under this key: a pipeline that already succeeded under it shows as skipped, with the run it succeeded in. Up to 200 characters |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot plan` shows what a run with the same flags would do to each target. It reads metadata and no source row, with the exceptions that [Previewing and checking](validate-plan-and-run.md) names: the values statement of a chunked SSAS pipeline, and the data files it must hash or compare, each fetched whole from a remote source. The same page says what a plan shows.

The second line of the text says what the plan read:

- `Metadata only: no source rows were read.` when it read no values statement to its end. It says so too when a values statement failed, which may have read rows before it did, and when scoot refused one on seeing its columns, with no row read.
- `Metadata only, but for the values statement of sales: it was run to its end, and no other source row was read.` when it read the values statement of the pipeline `sales` to its last row. More than one are named together: `the values statements of forecast and sales: each was run to its end`.
- For a plan with a pipeline that reads data files the line goes on `no row of a data file was read into a table, and nothing was written.`
- For a plan with an SSAS pipeline it ends `A clean plan does not prove the account may read the rows.`

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- A flag written with `...` takes one or more values, up to the next flag, and may be given more than once: `--select a b` and `--select a --select b` are the same.
- It takes no argument.
- **It takes the flags of `scoot run`, and `--format` beside them,** so a plan previews the run with the same flags.
- **Flags that `run` refuses before anything runs are refused the same way,** with the same code and exit 2: two of `--full-refresh`, `--reread`, `--reread-from` and `--sweep` together, `--reread` over an append pipeline, and `--reread-from` over anything but one merge of a table or a query that declares a watermark.
- A value of `--reread-from` that a run would fail on blocks the pipeline in the plan (`reread_refused`, exit 1): one the watermark column cannot hold, one past where the run would start without it, or any value where the run would read every row without it, as a first run does.
- The result goes to stdout. The text form is a header, a table with a row for each pipeline, the details of each pipeline marked `!` or `x`, and a closing line that counts those that would run, are blocked and are skipped, and the warnings.
- `x` marks a pipeline that is blocked. `!` marks a pipeline with something to review: its first run, a schema to create, a definition change, a warning, a skip, grants that are lost, or a table that is replaced or whose rows are discarded and loaded again. A pipeline with no mark would run with nothing to review.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

## Exit codes

| Code | When |
|---|---|
| 0 | No selected pipeline is blocked. A skipped pipeline is not a block |
| 1 | The plan was made and at least one pipeline is blocked. With `--format json` the document is whole |
| 2 | No plan was made: a usage error, an env file that cannot be read, a project that is not valid (`invalid_project`), no project (`no_project`), a variable that is not set (`missing_env_var`), an environment the project lacks (`unknown_environment`) or that cannot be connected to (`environment_unreachable`), a selector that matches nothing (`selector_matches_nothing`), an exclusion that leaves nothing (`empty_selection`), flags refused as above (`reread_refused`, `sweep_refused`), a state schema that is newer than this engine knows (`state_schema_newer`) or older than it needs (`state_schema_older`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

| Member | Holds |
|---|---|
| `project`, `environment` | The project's name and the environment planned against |
| `full_refresh`, `reread`, `sweep` | `true` where the flag was given |
| `reread_from`, `run_key` | The flag's value as given, or `null` |
| `state_schema_exists` | `false` where no state schema was found: no run has been made in the environment, or this login may not see it |
| `summary` | The counts of the closing line: `selected`, `would_run`, `blocked`, `skipped` and `warnings` |
| `pipelines` | One object for each selected pipeline |

Each pipeline has:

| Member | Holds |
|---|---|
| `pipeline`, `source`, `source_type`, `target`, `strategy`, `group_by`, `key`, `clustered_index` | What the pipeline declares, with the target's name in full |
| `outcome` | `would_run`, `blocked` or `skipped` |
| `action` | What a run would do to the target, one of `create_table`, `insert`, `merge`, `replace_groups`, `replace_table`, `truncate_and_switch` and `discard_and_reload`; `null` for a blocked or skipped pipeline |
| `first_run`, `creates_schema`, `grants_lost` | `true` or `false` |
| `target_rows` | The rows the target holds, or `null` on a first run |
| `definition` | On a first run, the columns the target would be created with, each with `column`, `type` and `nullable` |
| `definition_changes`, `warnings` | Lists, empty where there is none |
| `block`, `skip` | For a blocked or a skipped pipeline, an object with `code` and `message`; else `null` |
| `watermark` | For a merge with a watermark: `column`, `recorded`, `overlap`, `reads_from` and `reason`. `recorded` and `reads_from` are `null` on a first run |
| `sweep` | Under `--sweep`, an object: `compares`, `true` where the pipeline would compare its rows first, and `no_effect`, which says why where the sweep has no effect on it. Else `null` |
| `files` | For a pipeline that reads data files: the counts `listed`, `matched`, `hidden`, `settling` and `loaded`, what was `fetched`, and `file_set`, the files a run would read, each with `name`, `reason` and `name_parts`; else `null` |
| `values_statement_ran` | `true` where this plan read the pipeline's values statement to its last row, whether the pipeline would run or is blocked, and also where the values it returned cannot be used. `false` for a pipeline with none, one whose chunk values are a list, a skipped pipeline, a source that could not be reached, a values statement that failed, and one that scoot refused on seeing its columns, with no row read. One that failed may have read rows before it failed, and `block` reports the failure |

The plan of one merge, from `scoot plan --select orders --format json`:

```json
{
  "project": "sales",
  "environment": "dev",
  "full_refresh": false,
  "reread": false,
  "reread_from": null,
  "sweep": false,
  "run_key": null,
  "state_schema_exists": true,
  "summary": {"selected": 1, "would_run": 1, "blocked": 0, "skipped": 0, "warnings": 0},
  "pipelines": [
    {
      "pipeline": "orders",
      "source": "erp",
      "source_type": "sqlserver",
      "target": "warehouse.stg.orders",
      "strategy": "merge",
      "group_by": [],
      "key": ["order_id"],
      "clustered_index": null,
      "outcome": "would_run",
      "action": "merge",
      "first_run": false,
      "grants_lost": false,
      "creates_schema": false,
      "target_rows": 1001,
      "definition": null,
      "definition_changes": [],
      "warnings": [],
      "block": null,
      "skip": null,
      "watermark": {
        "column": "updated_at",
        "recorded": "2026-12-01 16:40:00.000000",
        "overlap": "1 hour",
        "reads_from": "2026-12-01 15:40:00.000000",
        "reason": "record"
      },
      "sweep": null,
      "files": null,
      "values_statement_ran": false
    }
  ]
}
```
