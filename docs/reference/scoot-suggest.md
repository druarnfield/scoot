# scoot suggest

For the person who writes a pipeline that reads workbooks: every flag of `scoot suggest`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--sheet NAME` | The sheet scoot picks | The sheet to draft from, by its name |
| `--range CELLS` | The whole sheet | The cells to look for the table in, as `B:J` |
| `--header ROW\|FIRST:LAST` | The row scoot finds | The header's row, as `3`, or its first and last rows, as `3:4`: at most 10 rows |
| `--password-env NAME` | None | For a workbook given by its path: the environment variable that holds the password of an encrypted workbook |
| `--records N` | 10, and the last 5 | How many rows of data the preview shows with their values, from the first: a whole number from 1 |
| `--all-records` | Off | Shows every row of data with its values |
| `--table` | Off | Shows the table the draft gives, and the rows not read by reason, in place of the sheet row by row |
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot suggest PIPELINE` or `scoot suggest FILE` drafts a pipeline file for a workbook's sheet table, and then previews what the draft reads. It writes no file. [Drafting a pipeline for a workbook](drafting-a-workbook.md) says what it drafts and what it most often gets wrong.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- **The pipeline or the file comes right after `suggest`,** before any flag. A command with neither is a usage error.
- **A pipeline is one with a source, `files` and `format: excel`.** Its newest matching workbook is drafted from. A pipeline of another format is refused (`suggest_refused`, exit 2).
- **A file is the path of an `.xlsx` or `.xlsm` workbook,** and needs no project.
- **`--password-env` goes with a file, not with a pipeline,** whose own `excel.password` is used: with a pipeline it is refused (`suggest_refused`, exit 2). The draft of an encrypted workbook given by its path has an `excel.password` that names the variable.
- An encrypted workbook with no password given, or one the password does not open, is refused (`suggest_refused`, exit 2).
- A `--sheet` the workbook lacks is refused with the names of its sheets, and a sheet or `--range` in which no row looks like a header is refused with the form of `--header` (`suggest_refused`, exit 2).
- **`--records` and `--all-records` are not given together.** That is a usage error.
- The draft is YAML on stdout, with `source`, `target` and `strategy` left blank, and the preview follows it. `--records`, `--all-records` and `--table` change the preview as they change that of [`scoot preview`](scoot-preview.md).
- A draft that does not read back as a pipeline file has no preview: the lines after it say why, and the exit code is 1.
- A code in brackets is the code of the error, or of the block or failure of a pipeline: [The codes](codes.md) has what each means and the way out.

```sh
scoot suggest branch-sales-11.xlsx --sheet Sales --header 5
```

## Exit codes

| Code | When |
|---|---|
| 0 | The draft was made, and its preview shows nothing a run would fail on |
| 1 | The draft was made, and its preview shows what a run would fail on, or the draft does not read back as a pipeline file and has no preview. With `--format json` the document is whole |
| 2 | No draft was made: a usage error, an env file that cannot be read, a refusal as above (`suggest_refused`), which includes a file that is not there, and for a pipeline no project (`no_project`), a problem in the project file or in the pipeline's source's (`invalid_project`), a pipeline the project lacks (`unknown_pipeline`) or a variable of the pipeline or its source that is not set (`missing_env_var`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

This document is not among the stable ones that [What you may rely on](what-you-may-rely-on.md) names: its members may change.

| Member | Holds |
|---|---|
| `workbook` | The workbook drafted from |
| `sheet` | The sheet drafted from |
| `draft` | The draft, as one text of YAML |
| `preview` | What the draft reads: [the document of `scoot preview`](scoot-preview.md#the-json-document). `null` where the draft does not read back as a pipeline file |
| `unread` | Why the draft does not read back as a pipeline file, one text for each problem; `[]` for a draft that does |
