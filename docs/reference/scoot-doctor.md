# scoot doctor

For the operator: every flag of `scoot doctor`, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--project-dir DIR` | The working directory, if it holds a project | The project's directory, the one that holds `scoot_project.yaml` |
| `--environment NAME`, `-e NAME` | `SCOOT_ENVIRONMENT`, then the project's `default_environment` | The [environment](project-file.md) the command connects to |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--env-file PATH` | `scoot.env` in the project's directory, when it is there | The [env file](variables.md#the-env-file) that gives the variables the shell has not set. A `PATH` that does not exist is an error |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged. SQL statements are logged at `debug` |

`scoot doctor` checks that this machine or container can run the project. [The checks before a first run](doctor-checks.md) says what it checks and what it does for each source kind.

- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.
- It takes no argument.
- **With no `--project-dir` and no project in the working directory, only the checks that need no project run:** the engine's version, the temp directory and the memory limit, and the CA bundle, once for each of `SSL_CERT_FILE` and `SSL_CERT_DIR` that is set.
- A `--project-dir` that holds no project is an error (`no_project`, exit 2).
- **Every check runs even after another fails.** A variable that is not set fails its own check, and the checks that need it are left out.
- **`create_schema_right` reports only on the databases it asked, and a pass names them.** A database that needs the right and that does not exist, or whose existence could not be read, is not asked: its `database_exists` fails and says so. With no database left to ask, `create_schema_right` is left out.
- The text form prints one line for each check, `ok` or `FAILED`, with the check's code, its subject and a message; then one line for each warning; then a count of checks, failures and warnings.
- [The codes](codes.md) has what each check, each warning and each error code means, and the way out.

## Exit codes

| Code | When |
|---|---|
| 0 | No check failed. A warning does not change the exit code |
| 1 | At least one check failed. Every line is printed, and with `--format json` the document is whole |
| 2 | No check was made: a usage error, an env file that cannot be read, a project that is not valid (`invalid_project`), a `--project-dir` with no project (`no_project`), an environment the project lacks (`unknown_environment`), or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

| Member | Holds |
|---|---|
| `checks` | One object for each check made: `check`, its code; `subject`, what it was made of, such as a variable, an environment or a source; `ok`; and `message` |
| `warnings` | One object for each warning: `code`, `subject`, `message` and `statement`. Empty where there is none |
| `summary` | The counts of the last line: `checks`, `failed` and `warnings` |

From a directory with no project:

```json
{
  "checks": [
    {
      "check": "engine_version",
      "subject": "engine",
      "ok": true,
      "message": "engine 0.3.1, DuckDB v2.0.1"
    },
    {"check": "temp_dir", "subject": "/tmp/scoot", "ok": true, "message": "writable; 932.1 GiB free"},
    {
      "check": "memory_limit",
      "subject": "engine",
      "ok": true,
      "message": "the DuckDB memory limit is 50.2 GiB (DuckDB's default, about 80% of the machine's memory, or of the limit of its container or cgroup)"
    }
  ],
  "warnings": [],
  "summary": {"checks": 3, "failed": 0, "warnings": 0}
}
```
