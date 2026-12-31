# scoot init

For the person who writes a project's files: every flag of `scoot init`, what it writes, its exit codes and its JSON document.

| Flag | Default | Meaning |
|---|---|---|
| `--name NAME` | Made of the directory's name | [The project's name](project-file.md#the-projects-name), which is also the `database` of its environment. It is taken as written |
| `--windows-auth` | Off | The environment logs in with [Windows authentication](project-file.md#how-scoot-logs-in): `authentication: windows`, with no `user`, no `password` and no `scoot.env` |
| `--format text\|json` | `text` | The form of the result on stdout. `json` prints [the JSON document](#the-json-document) |
| `--log-format text\|json` | `SCOOT_LOG_FORMAT`, then `text` | The form of the log lines on stderr. [What you may rely on](what-you-may-rely-on.md) names the fields of a JSON line |
| `--log-level debug\|info\|warn\|error` | `info` | The lowest level logged |

`scoot init` writes a **starter project** into the working directory, and `scoot init DIR` into `DIR`, which it creates if it is missing. A starter project is a project file with one environment, and no source or pipeline. `scoot validate` accepts it as written.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

- It asks nothing, connects to nothing, and never runs git.
- It writes the same project on Windows and on Linux.
- It reads no [env file](variables.md#the-env-file) and has no `--env-file`.
- `DIR` may stand before the flags or after them. A second one is a usage error.
- A value follows its flag after a space or after `=`: `--format json` and `--format=json` are the same.
- A flag given a value it does not take, a flag the command does not have and a flag with its value missing are usage errors: one `ERROR` line on stderr that ends "see scoot --help for usage", nothing on stdout, and exit 2.

## What it writes

| Path | Holds |
|---|---|
| `scoot_project.yaml` | [The project file](project-file.md), below |
| `sources/`, `pipelines/`, `queries/` | Nothing: [the files of a project](project-layout.md) says what goes in each |
| `.gitignore` | Two lines, `scoot.env` and `dev.env`, whether or not the directory is in a git repository |
| `scoot.env` | `SCOOT_DEV_USER=` and `SCOOT_DEV_PASSWORD=`, for you to fill in. Not written with `--windows-auth` |

The project file of a directory `adventure_works`:

```yaml
# scoot_project.yaml
# Every key of this file: https://github.com/druarnfield/scoot/blob/v0.3.1/docs/reference/project-file.md
name: adventure_works
engine: 0.3.1
default_environment: dev
# To add an environment, write its name and its keys beside dev, and choose it with --environment.
environments:
  dev:
    host: localhost
    database: adventure_works
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
```

With `--windows-auth`, the environment `dev` holds:

```yaml
# part of an environment
host: localhost
database: adventure_works
authentication: windows
```

- **`engine`** is the version of the scoot that ran `init`.
- **The name made of a directory's name** is in lower case, with `_` for every character but the letters `a` to `z`, the digits and `_`: `Sales DW` gives `sales_dw`. Where no letter or digit is left, or the name is longer than 128 characters, `init` writes nothing and asks for `--name`.
- **A directory that holds a `scoot_project.yaml` is refused** (`project_exists`, exit 2), and nothing is written.
- **Any other file that is there is left as it is,** a `scoot.env` included, with one exception: a `.gitignore` gains whichever of its two lines it lacks, at its end. A line counts as lacking where git would not heed it: where it ends in a tab, or a later line that starts with `!` takes the file back in.
- `scoot.env` has ordinary permissions, so other accounts of the machine may be able to read it. The image runs as a user of its own and stops at a `scoot.env` it cannot read.
- The project file is written last. An `init` that could not write a file leaves what it had written, and can be run again.

The text form prints a line for each path, `created`, `changed` or `kept`, and then what to do next:

```text
Started the project adventure_works in adventure_works:
  created  sources/
  created  pipelines/
  created  queries/
  created  .gitignore
  created  scoot.env
  created  scoot_project.yaml
Next:
  scoot validate --project-dir adventure_works
  fill in SCOOT_DEV_USER, SCOOT_DEV_PASSWORD in adventure_works/scoot.env
  scoot doctor --project-dir adventure_works
```

`doctor` connects to `localhost`: change `host` and `database` first where your server or its database is another.

Through the image, `init` needs two flags more: [Start a project](../how-to/install-scoot.md#start-a-project) has the command.

## Exit codes

| Code | When |
|---|---|
| 0 | The starter project was written |
| 2 | A usage error, a directory's name that gives no project name, a project that is there already (`project_exists`), a file or directory that could not be written, or any other error: [the codes](codes.md) has each. Stdout is empty |

## The JSON document

| Member | Holds |
|---|---|
| `project` | The project's name |
| `project_dir` | The project's directory, as the command was given it: `.` for the working directory |
| `created` | The files and directories written, as paths from the project's directory. A directory's ends in `/` |
| `changed` | The files that were there and gained lines: `.gitignore` or none |
| `kept` | What `init` would have written and found there, left as it was |
| `env_vars` | The names of the variables to fill in, in `scoot.env`. Empty with `--windows-auth` |
| `next_commands` | The commands to run next, in order |

A project started in a directory that had a `.gitignore` of its own:

```json
{
  "project": "adventure_works",
  "project_dir": "adventure_works",
  "created": ["sources/", "pipelines/", "queries/", "scoot.env", "scoot_project.yaml"],
  "changed": [".gitignore"],
  "kept": [],
  "env_vars": ["SCOOT_DEV_USER", "SCOOT_DEV_PASSWORD"],
  "next_commands": ["scoot validate --project-dir adventure_works", "scoot doctor --project-dir adventure_works"]
}
```
