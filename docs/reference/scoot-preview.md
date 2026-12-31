# scoot preview

For the person who writes a pipeline that reads data files: every flag of `scoot preview`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--file NAME` | The newest matching file | The one data file to preview, named as scoot lists it under the source's root |
| `--records N` | 20 | How many records of a CSV file, or rows of data of a workbook, are shown with their values: a whole number from 1 |
| `--all-records` | Off | Shows every record, or every row of data, with its values |
| `--table` | Off | For a workbook: shows the table its sheet gives, and the rows not read by reason, in place of the sheet row by row |
| `--all-files` | Off | For Parquet files: compares the columns of every matching file |
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot preview PIPELINE` shows what a pipeline would read from one of its data files, against what it declares, and loads nothing. [Previewing a data file](previewing-a-data-file.md) shows a preview of a workbook and of a CSV file and how to read each.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- **The pipeline comes right after `preview`,** before any flag, and there is one. A command with no pipeline is a usage error.
- **It takes no `--environment`:** it reads the pipeline's source and no environment.
- A pipeline that reads no data files is refused (`preview_refused`, exit 2).
- A `--file` that is no matching file of the pipeline is refused (`preview_refused`, exit 2), with the name of one that matches.
- **`--records` and `--all-records` are not given together.** That is a usage error.
- **`--table` is for a workbook.** For a pipeline that reads CSV or Parquet files it is a usage error.
- **`--all-files` is for Parquet files.** For a pipeline that reads CSV files or workbooks it is refused (`preview_refused`, exit 2).
- For a Parquet file the preview shows the file's columns and types, and no record.
- For a workbook whose pipeline declares no columns, the preview shows the cells of its sheets as the workbook stores them, and names [`scoot suggest`](scoot-suggest.md).
- A preview that shows what a run would fail on ends with the lines "A run would fail:" and each problem.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

## Exit codes

| Code | When |
|---|---|
| 0 | The preview was made and shows nothing a run would fail on |
| 1 | The preview was made and shows what a run would fail on, such as a value that does not fit its column; or `--all-files` found that the files' columns differ. With `--format json` the document is whole |
| 2 | No preview was made: a usage error, an env file that cannot be read, no project (`no_project`), a problem in the project file, in the pipeline's own file or in its source's (`invalid_project`), a pipeline the project lacks (`unknown_pipeline`), a variable of the pipeline or its source that is not set (`missing_env_var`), a refusal as above (`preview_refused`), which includes a pipeline with no matching file, or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

This document is not among the stable ones that [What you may rely on](what-you-may-rely-on.md) names: its members may change.

| Member | Holds |
|---|---|
| `pipeline`, `source`, `format` | The pipeline, its source and its format: `csv`, `excel` or `parquet` |
| `file`, `matched` | The file previewed, and how many data files match |
| `columns` | One object for each column the pipeline would load: `column`, `declared`, `in_file`, `position`, `file_type` (Parquet), `lands_as` and `note`, with `from`, `optional` and `value` |
| `not_loaded` | The file's columns that the pipeline leaves out: `name`, `position` and `type` |
| `records` | For a CSV file: `count`, and `shown`, each record with its `number` and its `values`. A value has `column`, `in_file`, `became`, `rounded`, `time_dropped` and `misfit`, which says why a value does not fit. Else `null` |
| `sheets` | For a workbook, one object for each sheet read, with its header, its columns, its rows and what was dropped. Else `[]` |
| `undeclared` | `true` for a workbook whose pipeline declares no columns |
| `compared` | Under `--all-files`: `files`, `bytes`, and `differ`, which names the column and the two files whose types differ. Else `null` |
| `problems` | What a run would fail on, one text each. Empty at exit 0 |

From `scoot preview currencies --records 1 --format json`, of a file with three columns of which the pipeline declares two:

```json
{
  "pipeline": "currencies",
  "source": "drop",
  "format": "csv",
  "matched": 1,
  "file": "in/currencies-2026-12.csv",
  "columns": [
    {
      "column": "code",
      "from": null,
      "declared": "nchar(3)",
      "optional": false,
      "in_file": "code",
      "position": 1,
      "file_type": null,
      "lands_as": "nchar(3)",
      "value": null,
      "note": ""
    },
    {
      "column": "rate",
      "from": null,
      "declared": "decimal(9,4)",
      "optional": false,
      "in_file": "rate",
      "position": 2,
      "file_type": null,
      "lands_as": "decimal(9,4)",
      "value": null,
      "note": ""
    }
  ],
  "not_loaded": [{"name": "name", "position": 3, "type": ""}],
  "records": {
    "count": 2,
    "shown": [
      {
        "number": 1,
        "values": [
          {
            "column": "code",
            "in_file": "NZD",
            "became": "NZD",
            "rounded": false,
            "time_dropped": false,
            "misfit": ""
          },
          {
            "column": "rate",
            "in_file": "1.0000",
            "became": "1.0000",
            "rounded": false,
            "time_dropped": false,
            "misfit": ""
          }
        ]
      }
    ]
  },
  "sheets": [],
  "undeclared": false,
  "compared": null,
  "problems": []
}
```
