# The project file

For the person who writes a project's files: every key of the project file, `scoot_project.yaml`, and of its environments.

| Key | Described |
|---|---|
| `name` | [The project's name](#the-projects-name) |
| `engine`, `default_environment`, `environments` | [The file](#the-file) |
| `host`, `port`, `database`, `user`, `password`, `create_schemas`, `lock_wait_seconds`, `load_connections` | [The file](#the-file) |
| `encrypt`, `trust_server_certificate`, `host_name_in_certificate`, `certificate`, `server_certificate`, `tls_min` | [Encrypting a SQL Server connection](sqlserver-encryption.md) |
| `retention_days` | [How long runs are kept](#how-long-runs-are-kept) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## The file

```yaml
# scoot_project.yaml
name: finance_dw
engine: 0.3.0                   # must equal the engine's version exactly
default_environment: dev
environments:
  dev:
    host: {env: SCOOT_DEV_HOST}
    port: 1433                        # optional, default 1433
    database: analytics_dev           # the default database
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
- Any connection value may be `{env: NAME}`, and a `password` must be: a literal password is refused.
- A variable that is set but empty counts as unset.
- There are no secret files and no `${VAR}` interpolation.
- Logins are SQL logins.
- SQL Server connections are encrypted by default: [Encrypting a SQL Server connection](sqlserver-encryption.md) has the keys, the same on an environment and on a SQL Server source.
- On an `engine` mismatch every command except `validate` and `doctor` refuses to run.
- `retention_days` is the environment's retention period: [How long runs are kept](#how-long-runs-are-kept).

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
