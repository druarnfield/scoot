# The project file

For the person who writes a project's files: every key of the project file, `scoot_project.yaml`, and of its environments.

| Key | Described |
|---|---|
| `name` | [The project's name](#the-projects-name) |
| `engine`, `default_environment`, `environments` | [The file](#the-file) |
| `host`, `port`, `database`, `user`, `password`, `create_schemas`, `lock_wait_seconds`, `load_connections` | [The file](#the-file) |
| `authentication` | [How scoot logs in](#how-scoot-logs-in) |
| `encrypt`, `trust_server_certificate`, `host_name_in_certificate`, `certificate`, `server_certificate`, `tls_min` | [Encrypting a SQL Server connection](sqlserver-encryption.md) |
| `retention_days` | [How long runs are kept](#how-long-runs-are-kept) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## The file

```yaml
# scoot_project.yaml
name: finance_dw
engine: 0.3.1                   # must equal the engine's version exactly
default_environment: dev
environments:
  dev:
    host: {env: SCOOT_DEV_HOST}
    port: 1433                        # optional, default 1433
    database: analytics_dev           # the default database
    authentication: password          # optional, default password
    user: {env: SCOOT_DEV_USER}
    password: {env: SCOOT_DEV_PASSWORD}
    trust_server_certificate: false   # optional, default false
    host_name_in_certificate: sql01.example.internal   # optional
    create_schemas: true              # optional, default true
    lock_wait_seconds: 60             # optional, default 60
    load_connections: 8               # optional, default 8
    retention_days: 90                # optional, at least 7; unset keeps every run
```

- An **environment** is chosen by `--environment` (`-e`), else `SCOOT_ENVIRONMENT`, else `default_environment`.
- **An environment's name has at most 128 characters,** as SQL Server counts them: a character outside Unicode's basic plane, such as an emoji, counts as two. It is the environment's name in scoot's records. `validate` refuses a longer name, and every command that loads the project stops with `invalid_project`.
- Any connection value may be `{env: NAME}`, and a `password` must be: a literal password is refused.
- A variable that is set but empty counts as unset.
- A project file names no secret file and has no `${VAR}` interpolation; an [env file](variables.md#the-env-file) can set the variables it refers to.
- The login is a SQL login, given by `user` and `password`, or a Windows account given the same way, unless `authentication` says `windows`: [How scoot logs in](#how-scoot-logs-in).
- SQL Server connections are encrypted by default: [Encrypting a SQL Server connection](sqlserver-encryption.md) has the keys, the same on an environment and on a SQL Server source.
- On an `engine` mismatch every command except `validate` and `doctor` refuses to run.
- `retention_days` is the environment's retention period: [How long runs are kept](#how-long-runs-are-kept).

## How scoot logs in

`authentication` says how scoot logs in to the environment's SQL Server. A SQL Server source has the same key, with the same rules.

| Value | The login | `user` and `password` |
|---|---|---|
| `password`, the default | A SQL login or, where `user` holds a backslash, the Windows account it names | Required |
| `windows` | The Windows account scoot is running as: **Windows authentication** | Refused |
| `{env: NAME}` | Whichever of the two the variable holds | Required in the file; their variables are read only when the variable holds `password` |

```yaml
# part of an environment
host: sql01.example.internal
database: analytics
authentication: windows
```

- **Only the Windows binary logs in so.** `validate` accepts the key on every platform. The Linux binary and the image fail when they connect, with `Windows authentication needs the Windows binary, scoot.exe; this binary is for linux`.
- **A `user` with a backslash, `DOMAIN\name`, is a Windows account,** and `password` is its password. `scoot.exe` logs in so, and Windows chooses between Kerberos and NTLM. The Linux binary and the image send the same login, always over NTLM: nobody has made it from a Linux machine yet, nor with a real domain account ([what is tested](what-is-tested.md#a-windows-account-given-with-its-password)). A domain with NTLM switched off refuses the login from Linux. It is not Windows authentication, which takes no user and no password. The backslash alone decides, and there is no key for it: `name@domain` is a SQL login. `validate` says nothing of such a user.
- **Scoot never falls back,** to the account when a password is refused or missing, or to a password when the account is refused.
- **The account is the one the process runs as:** a person's own, or the one a scheduled task or a service is set to run as. Under `windows` there is no key that names another.
- `validate` refuses `user` or `password` beside the literal `windows` with `it cannot be combined with authentication: windows`, a missing `user` or `password` beside anything else with `missing required key`, and any other value with `is not one of password, windows`.
- **A reference has no default.** Where its variable is unset, or set to nothing, every command that connects stops with `missing_env_var`, which names it, but `doctor`, which reports it as a failed `env_var_set` and goes on. Where it holds anything but `password` or `windows`, in lower case, they stop with `invalid_project`, and `doctor` reports a failed `environment_connects` or `source_connects`.
- **No variable keeps two environments apart under `windows`.** What guards the environment is what that account may do on the server, which is managed there.
- `doctor` names the account, as the server gives it after the login: `connected to sql01.example.internal:1433 with Windows authentication as CORP\svc_scoot, database analytics` for the environment, and `connected and answered a query; Windows authentication as CORP\svc_scoot` for a source. Under a reference that holds `windows`, `env_var_set` leaves out the variables of `user` and `password`. A password that is set all the same, and is shorter than 6 characters, is still warned of (`short_password`).
- A login that fails under `windows` names the account Windows reports for the process: `refused the login of the Windows account CORP\svc_scoot`.
- For a Windows account given as `user`, `doctor` says what it says of a SQL login: `connected to sql01.example.internal:1433 as CORP\svc_scoot, database analytics` for the environment, and `connected and answered a query` for a source, with no account. A login that fails has the server's message, which does not always name the account: [The environment's connections](environment-connections.md).
- A key for the server's SPN and Kerberos from Linux are not offered, and neither is tested. An SSAS source logs in its own way: [An SSAS source](ssas-source.md).

[Log in to SQL Server with Windows authentication](../how-to/log-in-to-sql-server-with-windows-authentication.md) sets it up. [What is tested](what-is-tested.md#windows-authentication) says what was tested.

## The project's name

`name` is the name of the project. `validate` refuses a project file without it, an empty one, and one that has no value or is a list or a mapping.

- **It is the project in scoot's records,** which are in the [state schema](state-schema.md) of the environment's default database. Scoot tells the records of the projects that use one database apart by this name, so give each project its own. A name that differs only by case or trailing spaces is the same name in most databases, since the database compares it.
- **It has at most 128 characters,** as SQL Server counts them: a character outside Unicode's basic plane, such as an emoji, counts as two. `validate` refuses a longer name, and every command that loads the project stops with `invalid_project`.
- **A changed name starts with no records.** Scoot reads nothing it recorded under the old name: its runs and run keys, watermarks and lists of loaded files. A pipeline whose target the old name created fails with `target_not_managed`.
- `run` names the project in its first log line, `plan`, `status` and `files list` print it in their first line, and in JSON it is `project`.

## How long runs are kept

Scoot records every run and pipeline run in the environment, and keeps them for ever unless the environment sets `retention_days`: a whole number of days, at least 7. Each run that succeeded or failed then ends by pruning what the project recorded in that environment of runs that **started** longer ago than that.

These always stay, whatever their age, also for a pipeline you have deleted:

- each pipeline's latest pipeline run and its latest success;
- its first failure after that success, so that `scoot status --history` can still say whether the declaration changed when it began to fail;
- anything still running;
- the run each of these belongs to.

**Pruning forgets run keys.** A run key lasts only as long as the rows of the runs that carried it. **A retry that comes after they are pruned loads an `append` pipeline that reads a table or a query again: its rows are in the target twice, and scoot cannot detect it.** Set a period longer than the oldest work anyone would still retry or clear in the orchestrator.

- **What a target holds is never touched,** nor what scoot needs to load it: the strategy and grouping of each managed target and its definition history stay whole.
- Only the run key's skip depends on what is pruned.
- **`status` shows less.** A run stays while one of its pipeline runs does, so `scoot status --run` may show an old run with only some of its pipelines.
- **There is no way to get pruned runs back,** and no command that prunes: `plan`, `status` and `doctor` never do.
