# The variables scoot reads

For the operator: the environment variables that scoot itself reads, the env file that can set them and a project's own, and what scoot's working data needs.

| Variable | Described |
|---|---|
| `SCOOT_TEMP_DIR`, `SCOOT_MEMORY_LIMIT` | [Working data](#working-data) |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | [Supply a CA bundle](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md#supply-a-ca-bundle) |
| `SCOOT_XMLA_TRACE` | [Operating an SSAS source](operating-an-ssas-source.md) |
| `SCOOT_LOG_FORMAT` | [What you may rely on](what-you-may-rely-on.md) |
| `SCOOT_ENVIRONMENT`, `NO_COLOR` | [The environment and the colour of the log](#the-environment-and-the-colour-of-the-log) |

## Working data

DuckDB runs in memory with no database file; it spills to disk under pressure. What it spills is the rows of the pipeline being run, unencrypted, so `SCOOT_TEMP_DIR` wants the care the data does. The one exception is a pipeline that declares [`excel.password`](workbooks.md#an-encrypted-workbook): it runs on a DuckDB of its own that spills nothing, says so in an INFO line, and fails for want of memory where another pipeline would have spilled. A copy of its workbook fetched from a remote source is still put there, encrypted as the source has it.

| Variable | Default | Sets |
|---|---|---|
| `SCOOT_TEMP_DIR` | `/tmp/scoot`; on Windows `scoot` under the user's temp directory | Where DuckDB spills, and where the fetched copies of the data files of an `sftp`, `ftp` or `s3` source go. Give a large, writable mount for large extracts. `doctor`'s `temp_dir` check reports its free space |
| `SCOOT_MEMORY_LIMIT` | 80% of the machine's memory, or of the memory limit of the container or cgroup scoot runs in; on Windows about 78% | DuckDB's memory limit, written as DuckDB writes one (for example `8GB`). `doctor`'s `memory_limit` check reports the one in effect |

So a binary on a shared server takes up to 80% of the whole machine's memory before it spills, whatever else runs there: set `SCOOT_MEMORY_LIMIT` on such a server. On Linux a hard limit on scoot's own cgroup counts (`docker run --memory`, or `MemoryMax=` on the systemd service that runs it); a limit set only on a parent, such as a slice, does not, and neither does `MemoryHigh=`. On Windows it comes to about 78% of the installed memory (12.5 GiB of 16), and whether a job object's limit counts was not tested.

## The environment and the colour of the log

| Variable | Default | Sets |
|---|---|---|
| `SCOOT_ENVIRONMENT` | Not set: the project's `default_environment` | The environment that `plan`, `run`, `status`, `files` and `doctor` connect to where `--environment` is not given. The flag wins over it. A name the project lacks ends the command with `unknown_environment` and exit 2, and a variable set to nothing counts as not set |
| `NO_COLOR` | Not set | Set, to any value or to nothing, it takes the colour off the level of each text log line. Scoot colours only that word, only where stderr is a terminal, and never a JSON log line or a result on stdout |

## The env file

An **env file** is a file of `NAME=value` lines that gives scoot the variables the shell has not set: those a project refers to, and those of this page. It is meant for a developer's own machine, where the binary is run by hand. The scoot in the image reads the variables Docker gives it, and then a `scoot.env` in the mounted project for what they lack.

The image sets `SSL_CERT_FILE` itself, so that variable has no effect in a `scoot.env` that the image reads: give it with `docker run` ([Supply a CA bundle](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md#supply-a-ca-bundle)).

| The file read | When |
|---|---|
| The one `--env-file PATH` names | The flag is given. A relative `PATH` starts at the working directory. A file that does not exist is an error, and `scoot.env` is then not read |
| `scoot.env` in the project's directory, the one that holds `scoot_project.yaml` | The flag is not given and the file is there. Where it is not, scoot says nothing. One that is there and may not be read is an error |

`run`, `plan`, `status`, `files`, `doctor`, `preview` and `suggest` read it. `validate` reads no variable, does not read the file and does not take the flag. Nor does [`init`](scoot-init.md), which writes a `scoot.env` to fill in. A usage error is reported before the file is read.

The format follows that of Docker's `--env-file`, so that one file serves the image and the binary. One difference is known: a line of a `NAME` alone, which Docker fills from the shell, is an error here. The two readers have not been compared beyond that, and the rules below are scoot's.

```sh
# dev.env: a comment
WAREHOUSE_USER=loader
WAREHOUSE_PASSWORD=not-a-real-one
```

- A line is `NAME=value`, a comment that starts with `#`, or blank. Spaces before a name are passed over.
- **A value is everything after the first `=`, as it stands.** Quotes, a `#`, `${...}` and a space at the end are part of it: `NAME="x"` gives a value of three characters.
- There is no `export`, no quoting and no `${...}` expansion.
- A name given twice has the value of its last line.
- **It is an error to have a line that cannot be read** (exit 2). The message gives the line's number and not what it holds. A line cannot be read when it has no `=`, no name before it or a space in the name, or is not UTF-8, as in a file that Windows PowerShell 5.1 wrote with `>`. A line of a `NAME` alone has no `=` and is refused with the rest: scoot finds the shell's variables without it.
- **A value of several lines does not fit in it.** Set such a variable, for example the `private_key` of an [SFTP source](sftp-source.md), in the shell.
- **The shell's value wins** over the file's. An empty value counts as unset, in the shell and in the file, so a variable the shell sets to nothing takes the file's value. `NO_COLOR` set to nothing in the shell still counts, and in the file it does not.

Each command that reads the file logs one line at `info`, with the number of variables it took: those with a value that the shell had not set.

```text
2026-12-31T09:14:02Z INFO - took 2 variables from the env file scoot.env
```

A message about a variable that is missing then says that it is set in neither the shell nor the env file, and names the file.

Scoot does not look at what the file holds. A production password in it lets a command write to production, as one set in the shell does. The value of a secret is replaced with `***` in what scoot prints, wherever it was set: [What you may rely on](what-you-may-rely-on.md). Keep the file out of the project's repository.

Make a file that you name with `--env-file` readable by you alone. The same does not hold for a `scoot.env` that the image reads too: the image runs as user 65532, a user of its own, and stops at a `scoot.env` it cannot read.

## A dev environment with its addresses written in

Only a secret has to be a reference to a variable. A `dev` environment can have its host, database and user written in the project file, and only its password as a reference, so that the one variable each developer sets, in the shell or in the env file, is the password:

```yaml
# scoot_project.yaml
name: adventure_works
engine: 0.3.1
default_environment: dev
environments:
  dev:
    host: sql01.example.internal
    database: landing_zone_dev
    user: scoot_dev
    password: {env: WAREHOUSE_PASSWORD}
```

A source's file can be written the same way. It is the same source in every environment, so an address that differs between them stays a reference.
