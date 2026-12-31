# scoot validate

For the person who writes a project's files: every flag of `scoot validate`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--project-dir DIR` | The working directory | The project's directory, the one that holds `scoot_project.yaml` |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot validate` checks the project's files and connects to nothing. [Previewing and checking](validate-plan-and-run.md) says what it reads beside `plan` and `run`.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- It takes no argument: `scoot validate extra` is a usage error.
- It needs no variable of the project to be set, and does not read the [env file](variables.md#the-env-file). It names those the project refers to, in the text form on a line "Environment variables referenced:".
- The text form prints one line for each problem, as `path:line: message`, then a count of problems and files; or one line that says the project is valid.

## Exit codes

| Code | When |
|---|---|
| 0 | The project is valid |
| 1 | A problem was found. Each is printed, and with `--format json` the document is whole |
| 2 | A usage error, no `scoot_project.yaml` in the project's directory (`no_project`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

| Member | Holds |
|---|---|
| `valid` | `true` when no problem was found |
| `files` | The files checked, as paths from the project's directory: the project file, then the source files, then the pipeline files |
| `env_vars` | The names of the variables the project refers to |
| `problems` | One object for each problem: `path`, `line`, `column` and `message`. Empty when the project is valid |

A project with one problem:

```json
{
  "valid": false,
  "files": ["scoot_project.yaml", "sources/drop.yaml", "sources/erp.yaml", "pipelines/orders.yaml", "pipelines/regions.yaml", "pipelines/sales_orders.yaml"],
  "env_vars": ["DOCS_SQL_HOST", "DOCS_SQL_PASSWORD"],
  "problems": [
    {
      "path": "pipelines/orders.yaml",
      "line": 7,
      "column": 10,
      "message": "overlap: \"1h\" is not an overlap: write a whole number of minutes, hours or days, such as 2 hours, or a whole number alone where the watermark is a number, each from 1 to 999,999"
    }
  ]
}
```
