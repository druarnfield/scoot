# The project file

For the person who writes a project's files: every key of the project file, `scoot_project.yaml`, and of its environments. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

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
- SQL Server connections are encrypted by default: [Encrypting a SQL Server connection](#encrypting-a-sql-server-connection) has the keys, the same on an environment and on a SQL Server source.
- On an `engine` mismatch every command except `validate` and `doctor` refuses to run.
- `retention_days` is the environment's retention period: [How long runs are kept](#how-long-runs-are-kept).

## Encrypting a SQL Server connection

Six optional keys, on an environment and on a SQL Server source alike. With none of them the whole session is encrypted and the server's certificate is checked: a CA the system trusts must have signed it, and it must name `host`.

| Key | Values | Rule |
|---|---|---|
| `encrypt` | `mandatory` (default), `optional`, `disable`, `strict` | `mandatory`: the whole session is encrypted, or the connection fails. `optional`: only the login is, unless the server forces more; the certificate is still checked. `disable`: no TLS, so the login crosses the network unencrypted. `strict`: TDS 8, for SQL Server 2022 or later; the certificate is always checked. SQL Server 2022 as first released (16.0.1000.6) connects under it and then fails every run: it needs a security update or a cumulative update. `strict` is tested against SQL Server 2022 on Windows only: SQL Server 2017, 2019 and 2022 on Linux refuse it |
| `trust_server_certificate` | `true`, `false` (default) | `true` accepts any certificate |
| `host_name_in_certificate` | a name | The name the certificate must have, when it is not `host` |
| `certificate` | a path | A CA file, `.pem` or `.der`, that the certificate is checked against. For this connection it replaces the system's CAs and `SSL_CERT_FILE` |
| `server_certificate` | a path | The one certificate the server must present, `.pem` or `.der`, compared byte for byte. Its CA, expiry and names are not checked, so it also serves a certificate with no names |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | The lowest TLS version. Unset is 1.2 |

```yaml
# part of an environment
# checked against a private CA, reached by an address
host: 10.0.4.17
certificate: /certs/corp-ca.pem
host_name_in_certificate: sql01.example.internal
```

- `validate` refuses a key that can have no effect:
  - `certificate` or `host_name_in_certificate` with `server_certificate`;
  - `trust_server_certificate: true` with `host_name_in_certificate`, `certificate`, `server_certificate` or `encrypt: strict`;
  - any of the other five keys, whatever its value, with `encrypt: disable`.
- `validate` refuses a `certificate` or `server_certificate` whose name does not end in `.pem` or `.der`: no other ending can be read.
- When a refusal turns on what an `{env: NAME}` holds, it comes when the value is read.
- The ending of such a path, and whether a file is there at all, are found when scoot connects.
- `scoot doctor` connects without a run.

[Connecting with TLS](../operations.md#connecting-with-tls) says what each refusal at connect means and what was tested.

## How long runs are kept

Scoot records every run and pipeline run in the environment, and keeps them for ever unless the environment sets `retention_days`: a whole number of days, at least 7. Each run that succeeded or failed then ends by pruning what the project recorded in that environment of runs that **started** longer ago than that.

These always stay, whatever their age, also for a pipeline you have deleted:

- each pipeline's latest pipeline run and its latest success;
- its first failure after that success, so that `scoot status --history` can still say whether the declaration changed when it began to fail;
- anything still running;
- the run each of these belongs to.

**Pruning forgets run keys.** A run key lasts only as long as the rows of the runs that carried it. **A retry that comes after they are pruned loads an `append` pipeline again: its rows are in the target twice, and scoot cannot detect it.** Set a period longer than the oldest work anyone would still retry or clear in the orchestrator.

- **What a target holds is never touched,** nor what scoot needs to load it: the strategy and grouping of each managed target and its definition history stay whole.
- Only the run key's skip depends on what is pruned.
- **`status` shows less.** A run stays while one of its pipeline runs does, so `scoot status --run` may show an old run with only some of its pipelines.
- **There is no way to get pruned runs back,** and no command that prunes: `plan`, `status` and `doctor` never do.
