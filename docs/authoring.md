# Authoring pipelines

For the person who writes a project's files. Words in **bold** are defined in the [glossary](../GLOSSARY.md). Run `scoot validate` as you go: it needs no connection, reports every problem in a file at once with its line, and lists the variables the project refers to.

## The three file kinds

```
scoot_project.yaml         the project file
sources/<name>.yaml        one file per source; flat
pipelines/**/<name>.yaml   one file per pipeline; subdirectories are only for your own order
queries/                   .sql files that pipelines refer to
```

A pipeline's or source's name is its file's base name, matching `[a-z][a-z0-9_]*` and at most 64 characters. There is no `name:` key, and pipeline names are unique across the project whatever the directory. Files end in `.yaml`; a `.yml` file is an error. YAML is plain: no anchors, aliases, merge keys, custom tags or second document. An unknown key, a duplicate key or a wrong type is an error. A value is read as the field's type says, so `no`, `012` and `2024-01-01` stay as written in a string field. JSON Schemas for each file kind are in [`schemas/`](../schemas/).

### The project file

```yaml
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
- Any connection value may be `{env: NAME}`, and a `password` must be: a literal password is refused. A variable that is set but empty counts as unset. There are no secret files and no `${VAR}` interpolation.
- Logins are SQL logins. SQL Server connections are encrypted by default: [Encrypting a SQL Server connection](#encrypting-a-sql-server-connection) has the keys, the same on an environment and on a SQL Server source.
- On an `engine` mismatch every command except `validate` and `doctor` refuses to run.
- `retention_days` is the environment's retention period: [How long runs are kept](#how-long-runs-are-kept).

#### How long runs are kept

Scoot records every run and pipeline run in the environment, and keeps them for ever unless the environment sets `retention_days`: a whole number of days, at least 7. Each run that succeeded or failed then ends by pruning what the project recorded in that environment of runs that **started** longer ago than that.

These always stay, whatever their age, also for a pipeline you have deleted:

- each pipeline's latest pipeline run and its latest success;
- its first failure after that success, so that `scoot status --history` can still say whether the declaration changed when it began to fail;
- anything still running;
- the run each of these belongs to.

**Pruning forgets run keys.** A run key lasts only as long as the rows of the runs that carried it. **A retry that comes after they are pruned loads an `append` pipeline again: its rows are in the target twice, and scoot cannot detect it.** Set a period longer than the oldest work anyone would still retry or clear in the orchestrator.

- **What a target holds is never touched,** nor what scoot needs to load it: the strategy and grouping of each managed target and its definition history stay whole. Only the run key's skip depends on what is pruned.
- **`status` shows less.** A run stays while one of its pipeline runs does, so `scoot status --run` may show an old run with only some of its pipelines.
- **There is no way to get pruned runs back,** and no command that prunes: `plan`, `status` and `doctor` never do.

### A source file

`type` is `oracle`, `sqlserver`, `ssas` (see [SSAS](#ssas) below), or `local`, `sftp`, `ftp` or `s3`, a place where data files live (see [Files](#files) below); a source has one connection, the same in every environment.

```yaml
# sources/oracle_prod.yaml
type: oracle
host: {env: ORACLE_PROD_HOST}
service_name: PRODPDB
user: {env: ORACLE_PROD_USER}
password: {env: ORACLE_PROD_PASSWORD}
```

Oracle takes `host`, `port` (default 1521), `service_name`, `user`, `password` and the encryption keys below. SQL Server takes `host`, `port` (default 1433), `database`, `user`, `password` and [its own encryption keys](#encrypting-a-sql-server-connection). There are no Oracle TNS aliases or SIDs.

#### Encrypting a SQL Server connection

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
- When a refusal turns on what an `{env: NAME}` holds, it comes when the value is read. The ending of such a path, and whether a file is there at all, are found when scoot connects. `scoot doctor` connects without a run.

[Connecting with TLS](operations.md#connecting-with-tls) says what each refusal at connect means and what was tested.

#### Encrypting an Oracle connection

Five optional keys. A source that sets none connects over plain TCP, with native encryption and integrity as the server asks.

| Key | Values | Rule |
|---|---|---|
| `tcps` | `true`, `false` (default) | Connects over TCPS. `port` must then be the listener's TCPS port |
| `trust_server_certificate` | `true`, `false` (default) | `true` skips the check of the TCPS certificate |
| `wallet` | a directory | Holds an auto-login `cwallet.sso`, used only to trust a TCPS certificate. Its certificates replace the system's CAs. It is never the login, and a wallet that needs a password is not supported |
| `native_encryption` | `accepted` (default), `rejected`, `requested`, `required` | Oracle's native network encryption |
| `data_integrity` | the same four | Oracle's native checksums |

```yaml
# over TCPS, trusting the CA in a wallet
port: 2484
tcps: true
wallet: /certs/oracle-wallet
```

- `validate` refuses `trust_server_certificate` (at either value) or `wallet` without `tcps: true`, and `wallet` with `trust_server_certificate: true`. When it turns on what an `{env: NAME}` holds, the refusal comes when the value is read.
- The two native keys are independent of each other and of `tcps`, and no pairing of them is refused.
- `validate` does not look for the wallet: a directory that is not there, a certificate that is not trusted and a level the server refuses are all found when scoot connects. `scoot doctor` connects without a run.

[Connecting to Oracle with TLS](operations.md#connecting-to-oracle-with-tls) says how to supply a CA and what was tested.

### A pipeline file

| Key | Rule |
|---|---|
| `source` | Required; must match a file in `sources/` |
| `table`, `query`, `query_file`, `files` | Exactly one. `table` is the source object; `query` is inline SQL; `query_file` is a path under `queries/` ending `.sql`; `files` is the data file a pipeline reads from a file source, and no other source takes it. See [Files](#files) |
| `format` | Required with `files`, an error otherwise: `csv`, `parquet` or `excel` |
| `except` | Optional, needs `files`: a list of patterns of data files to leave out. [Picking files by a pattern](#picking-files-by-a-pattern) |
| `no_files` | Optional, needs `files`: `ok` has a pipeline run succeed when no file matches. Left out, the pipeline run fails |
| `settled_for` | Optional, needs `files`: how long a file must have gone unmodified before it is read, such as `15m`. [A file still being written](#a-file-still-being-written) |
| `csv` | Optional, `format: csv` only: how the files are written. [The csv block](#the-csv-block) |
| `excel` | Required with `format: excel`, an error otherwise: which sheet is read and which of its rows are data. [How a workbook is read](#how-a-workbook-is-read) |
| `target` | Required: `schema.table`, or `database.schema.table` used as written in every environment. A two-part name uses the environment's default database |
| `strategy` | Required, no default: `full`, `append`, `group_replace` or `merge` |
| `group_by` | Required for group replace, an error otherwise |
| `key` | Required for merge, an error otherwise: the list of columns that identify one row |
| `watermark` | Optional, merge only: the column each extract reads on from. Not on an `ssas` source |
| `overlap` | Optional, needs `watermark`: how far below the watermark each extract starts. `2 hours`, or a plain number such as `100` where the watermark is a number. [Catch late rows](#catch-late-rows-with-an-overlap) |
| `duplicate_keys` | Optional, merge only: `fail`, the default, or `newest`, which needs `watermark`. [What to do with two rows of one key](#keep-the-newest-row-of-a-key) |
| `tags` | Optional list |
| `protected` | Optional, default false |
| `allow_empty` | Optional, default false; full only |
| `clustered_index` | Optional ordered list of extract columns |
| `columns` | Optional [column overrides](#column-overrides). For a pipeline that reads `files` it is the list of every column loaded, and required: [Parquet files](#parquet-files) alone may leave it out |

Each part of a target name is a letter or underscore followed by letters, digits and underscores. A table name starting `scoot_load_` is refused, and no two pipelines may share a target, ignoring case, in any environment.

A `query` is sent to the source exactly as written, with two exceptions. A query whose pipeline declares a [watermark](#a-query-past-a-watermark) is sent wrapped in a `SELECT` of scoot's. So is, on Oracle, a query whose result has a `CLOB`, `NCLOB`, `BLOB`, `ROWID`, `UROWID`, `JSON` or `TIMESTAMP WITH LOCAL TIME ZONE` column: that `SELECT` adds a hidden column for each LOB so scoot can tell NULL from empty, and reads a local-time-zone column at UTC, through `SYS_EXTRACT_UTC`. Every other query is still sent as written. A `table` is read through a `SELECT` scoot generates that names every column.

## Strategies

Each strategy is all or nothing per pipeline run.

| Strategy | After a successful pipeline run | Empty extract |
|---|---|---|
| `full` | The target is exactly the extract | Fails, target untouched, unless `allow_empty: true` |
| `append` | Every extracted row is added; no de-duplication | Succeeds; nothing changes |
| `group_replace` | Each group in the extract replaces that group's rows; absent groups are left alone | Succeeds; nothing changes, but for the rows of [a data file that holds none now](#groups-of-files) |
| `merge` | Each row of the extract replaces the target's row with the same key, or is added if there is none; the target's other rows are left alone | Succeeds; nothing changes |

A **group** is the rows sharing one combination of values in `group_by`; a NULL is a value like any other and matches itself.

**A load that must be safe to re-run uses group replace or merge.** A second successful append of the same extract loads the rows twice, and scoot does not detect it.

### Group by float and real

`float` and `real` grouping columns are allowed and matched **exactly as stored**: two values that print alike but differ in the last bit are different groups. A grouping column that is missing from the extract, or lands as `varchar(max)`, `nvarchar(max)` or `varbinary(max)`, is refused, with the column named.

### Merge by key

```yaml
strategy: merge
key: [order_id, line]
```

The **key** is the columns that identify one row. Each is a column of the extract, matched ignoring case, and does not land as a `max` type. Without a [watermark](#read-on-from-a-watermark) a merge reads all that the source or the query returns, so it suits a source that keeps only its recent rows, or a query that limits itself. It works for a `table`, a `query` and a `query_file` of every source kind. [When it is worth it over `full`, and which indexes to have](#when-merge-is-worth-it-and-which-indexes-to-have).

Each of these fails the pipeline run with the target untouched, on a first run too:

- **A NULL in a key column.** It is found before any row is sent.
- **One key on two rows of the extract.** Scoot never picks one of them for you, unless you ask for [the newest](#keep-the-newest-row-of-a-key). It is found on the server, because the target decides which keys are equal: `a1` and `A1` are one key in a database whose collation ignores case, and so are two that differ only by spaces at the end. The error shows up to five of the keys.

**A key that is equal only by the target's collation stops the run too.** The target holds a row with the key `a1`, and the extract brings `A1`. In a database whose collation ignores case these are one key, so the merge would replace the first row by the second, although they may be two different rows. Scoot changes nothing instead, and the error shows up to five of the keys, each beside the one it would replace.

- **Any difference counts:** case, accents, width, and spaces at the end, which SQL Server ignores under every collation. The two values are compared exactly as the target's column stores them. For the same reason a `varbinary` key that differs only by zero bytes at the end stops the run, and so does a `float` or `real` key that is zero with another sign.
- **Where the source holds both keys,** they are two rows. Tell them apart in the query, or add a column to the key that does.
- **Where the source only writes the key in another way now,** for instance because it began to pad its codes with spaces, run once with [`--reread`](operations.md#reading-every-row-again). It reads every row of the source, so if the source holds both keys the run fails on them. If it does not fail, the row the target holds is replaced, with a warning that shows up to five such keys. It works on a `protected` pipeline and on a merge with no watermark.
- **The risk of that reread:** a source that has purged `a1` and now holds another row `A1` looks the same as one that writes `a1` in another way. Then `a1` is lost. The same holds for a query that leaves `a1` out. Look at the keys the error shows before you run it.
- **No other run replaces such a key,** not even one that reads every row for a reason of its own, such as a new column.
- **Where the target's collation tells the keys apart,** they are two rows in the target, and nothing stops. A `table` pipeline carries the collation of a `char` or `varchar` source column to the target; every other text column has the database's default.

**Leave the collation of a key or grouping column as scoot made it.** SQL Server does not compare two columns with different collations. If an `nchar` or `nvarchar` key column of the target, or a grouping column of `group_replace`, no longer has the default collation of its database, `plan` and `run` stop with `collation_changed` before a row is read. The message [says how to put it right](#a-collation-changed-by-hand). `--full-refresh` is no way out here, because it normally keeps the table.

What a merge does not do:

- **A row deleted at the source stays** in the target, and so **the old row of a key changed at the source stays** beside the new one. Only a full refresh takes them out, and it also takes out every row the source no longer has. A run with [`--sweep`](#find-what-the-overlap-missed-with-a-sweep) counts them.
- **The same key on two rows in two different extracts is not seen:** the later row wins, and nothing says so. A key that does not really identify one row at the source loses rows in this way.
- **A key column that arrives coarser than it is at the source** can make one key of two. An override does that (`datetime2(0)` over a time with fractions of a second), and so can the read itself (a `TIMESTAMP(9)` is cut to microseconds). In one extract the run fails; in two, the later row wins.

#### Read on from a watermark

```yaml
strategy: merge
key: [order_id, line]
watermark: changed_at
```

The **watermark** is the greatest value of one column among the rows a run extracted. Name a column that rises whenever a row changes. The first run reads every row and records the value; each later run reads the rows from that value on, itself included, so nearly every run reads at least one row again. That loads nothing twice, because the row has a key.

| The column | SQL Server | Oracle |
|---|---|---|
| A number | `tinyint` to `bigint`, `decimal`, `numeric`, `money`, `smallmoney` | `NUMBER` |
| A date, or a date and time | `date`, `smalldatetime`, `datetime`, `datetime2` | `DATE`, `TIMESTAMP` |
| A row version | `rowversion` | |

`plan` and `run` refuse any other type: a string, a float, a time of day, a date with a time zone. In the result of an Oracle query, a `NUMBER` of more than 38 digits counts as a string. An index on the column at the source helps [only where a run reads few of the rows](#when-merge-is-worth-it-and-which-indexes-to-have).

- **Rows that are read on every run:** those with a NULL in the column, and those dated more than a day ahead. No watermark is ever past them, so one date typed as 2062 hides nothing. The run's closing line says how many there are, so that you can correct them at the source. Under [`duplicate_keys: newest`](#keep-the-newest-row-of-a-key) either one fails the run instead.
- **A column override does not change the watermark.** It is the source's value, taken before the override rounds it.
- **It belongs to the target.** A renamed pipeline goes on from it, and a new target starts from nothing. Only a run that succeeds moves it. A full refresh and a [reread](operations.md#reading-every-row-again) read every row and write it anew.
- **You can add, move or drop it at any time.** When none is recorded, or the one recorded is of another column, the run warns, reads every row once and records one. `plan` says so first. A merge that no longer declares it reads every row on every run.
- **A new column in the extract is filled for old rows too.** The run that adds it to the target warns and reads every row once. Rows the source no longer has keep NULL there.
- **The column may change type at the source** within the same line of the table above, from `datetime` to `datetime2` for instance, and the next run reads on. The target's own column must not change with it: pin its type under `columns`. If the new type is too narrow for the recorded value, the run warns and reads every row once.
- **When the source, the table or the query is another than the watermark was recorded from,** the run warns once and reads on from the watermark. A row the change brings in below it, for instance because a query's `WHERE` was widened, is not loaded until it changes at the source, or until you run once with [`--reread`](operations.md#reading-every-row-again) or with [`--sweep`](#find-what-the-overlap-missed-with-a-sweep), which looks for such rows and whose warning says so. Any edit to a query counts, a comment included; other line endings do not.
- **An `ssas` source takes none.** Scoot would have to add a filter to the statement, and it never rewrites one. To read only recent periods there, use `group_replace` with `chunks`.

#### A query past a watermark

Scoot limits a `query` or `query_file` by sending it inside a `SELECT` of its own, with the filter outside:

```sql
SELECT [order_id], [line], [changed_at] FROM (
<your query>
) AS [scoot_query] WHERE [changed_at] >= ...
```

It does so on every run, the first included, so that a query that cannot be sent this way is refused at once, by `plan` too.

- **On SQL Server the query must be one plain `SELECT`.** Write a `WITH` as a subquery, or put it in a view. Take out an `ORDER BY` at the end, which means nothing to the target; one that belongs to a `TOP` or an `OFFSET` can stay. An `OPTION`, a semicolon at the end and a second statement are refused too.
- **On Oracle** a `WITH` and an `ORDER BY` are fine.
- **A limit inside the query comes first.** A query with a `TOP` or a `FETCH FIRST` picks its rows and only then are those below the watermark left out.
- **The watermark column has to be in the query's result,** under the name `watermark` gives.

#### What a watermark loses in silence

- **A late row.** One that appears at the source with a value below the watermark is not read by an ordinary run, for instance because its transaction was long open. An [overlap](#catch-late-rows-with-an-overlap) catches those that are not later than it, and a [sweep](#find-what-the-overlap-missed-with-a-sweep) the others.
- **A change that does not move the column.** Scoot never sees it.
- **With a `rowversion`, any row that commits late.** SQL Server gives the value when the row is written and not when it is committed, so a row committed after a later one was read is behind the watermark. A `rowversion` takes no overlap, but a [sweep](#find-what-the-overlap-missed-with-a-sweep) finds such a row.
- **With a number, every row below one that is far too large.** A date far ahead is passed over; a number cannot be told from a good one. A single row numbered 999999999 becomes the watermark and hides every later row below it. The closing line and `plan` show the value. To repair it, correct the row at the source and then run once with `--reread`.

#### Catch late rows with an overlap

```yaml
strategy: merge
key: [order_id, line]
watermark: changed_at
overlap: 2 hours
```

A **late row** arrives with a value below the watermark: a transaction that was open while a run read the source commits a row stamped an hour ago. With an **overlap** each extract starts that far below the watermark, so the next run finds the row. The rest of the overlap is read again, which loads nothing twice.

| The watermark | The overlap | Example |
|---|---|---|
| A date, or a date and time | A whole number of minutes, hours or days | `90 minutes`, `2 hours`, `1 day` |
| A number | A whole number alone | `1000` |
| A `rowversion` | None can be given | |

The number is from 1 to 999,999. `validate` checks how it is written; `plan` and `run` check that it fits the column, and refuse one that does not.

- **It counts back from the watermark, not from now,** and in the watermark's own unit: `100` is 100 values and not 100 rows.
- **On a `date` column of SQL Server** the read starts at the beginning of a day: with `2 hours` it takes in the whole day before.
- **`plan` says how the start was worked out:** `reads changed_at from 2026-12-20 08:00 on (the watermark 2026-12-20 10:00 less 2 hours)`.
- **You can change it at any time.** It is not recorded, so to add, widen, narrow or remove it stops nothing and warns of nothing. Widening it for one run is a cheap repair when you know that rows came later than it.

**Each run says how late its rows were.** Its closing line has it, when there were any: `2 rows arrived below the watermark, the furthest by 20h0m`. Set the overlap from that. `scoot status --history <pipeline>` shows both for each past run.

- **Late is a new or changed row below the recorded watermark.** A row that the overlap merely reads again is not: the target holds it already, with the same key and the same watermark value.
- **A warning comes when the furthest was over three quarters of the overlap.** Others may have been later still, so run once with [`--sweep`](#find-what-the-overlap-missed-with-a-sweep), which looks for them, and give a wider overlap.
- **A sweep counts every late row it loads,** with an overlap or with none, however far below the watermark it was. A row the target had lost counts too, and so does one that a changed source brought in. A sweep gives no such warning, since it has looked already.
- **With no overlap an ordinary run counts nothing,** because it reads nothing below the watermark. Nor does a run that reads every row.
- **An override that rounds the watermark column hides some late changes.** The furthest is measured from the source's value, but whether the target holds a row already is told by its rounded one. A changed row whose old and new values round to the same is not counted. It is loaded all the same.

**A row later than the overlap is lost in silence, until a sweep.** No ordinary run reads it, unless you widen the overlap or the row changes again, and nothing says so. A run with [`--sweep`](#find-what-the-overlap-missed-with-a-sweep) finds and loads it without reading every row, so run one [on a schedule](#when-a-sweep-is-worth-it-and-which-index-serves-it), such as weekly, and after an outage at the source. Give an overlap longer than the longest transaction that writes to the source, with room to spare: the price is only the rows read again. A change that does not move the watermark column is not caught by any overlap. A run with [`--reread`](operations.md#reading-every-row-again) loads the rows that were missed, and one with [`--reread-from`](operations.md#reading-again-from-a-value) those from a value on.

#### Find what the overlap missed with a sweep

`scoot run --sweep` is an option of the command line, with no key in any file. For a merge that declares a `watermark`, whether it reads a `table`, a `query` or a `query_file`, the run first reads the key columns and the watermark column of every source row, and compares them with the target. Then it reads again the rows below the start of its ordinary read that the comparison found, with the ordinary read, in one statement.

| A source row is | When |
|---|---|
| **Missing** | The target has no row with its key |
| **Different** | The target's row with its key has another value in the watermark column, or none. A watermark that moved back counts too |
| Not compared | Its watermark value is at or past the start of the ordinary read, or it has none. Every run reads those anyway |

- **It finds what arrived later than the overlap reaches,** a new row as well as a changed one, without a read of every column of every row. The closing line says what it found: `the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range`.
- **It cannot see a change that does not move the watermark column.** Only the key and the watermark column are compared, so two rows that agree in both are taken for the same row, whatever their other columns hold. Such a change is not loaded, not even when its row is read again. **Have the source move the watermark column on every change of a row.** Where it does not, only [`--reread`](operations.md#reading-every-row-again) loads the change.
- **What was found is read again in ranges of the watermark column,** each with both ends included, never by a list of keys. Rows found next to each other, with no other row between them, make one range. A run reads at most 200 ranges, in the one statement of its extract. Rows that share a watermark value with a found row are read with it, once; those the target already holds are left out before the merge, which the closing line counts.
- **Scattered rows are a sweep's weak case.** Rows missing together, as after an outage, are a few ranges, and the run reads little more than what it found. Rows missing in more than 200 places far apart are not: places are then joined, two into one range, until 200 are left, and every row between two joined places is read as well. The places joined are those with the fewest rows between them, so the widest gaps stay unread, but with rows missing evenly all over a table the run reads most of the table. It still merges only what it found, so the target is locked no longer than for those rows. Where that happens every time, a [`--reread`](operations.md#reading-every-row-again) costs about as much at the source, and a full refresh was quicker every time it was measured: [what scattered rows cost](#when-a-sweep-is-worth-it-and-which-index-serves-it). The run [says so](operations.md#finding-what-a-merge-missed) before it reads the ranges, where they hold more than half of the rows it compared.
- **It counts the rows the source no longer has, and keeps them.** A row of the target whose key no source row has was deleted or purged at the source, or its key was changed there, and a sweep cannot tell which. It says how many there are in a warning, and the run succeeds. **Only a [full refresh](#full-refresh) removes such rows.** A row whose key was changed is loaded under its new key and stays under the old one too. [What the warning does not prove](operations.md#rows-the-source-no-longer-has).
- **Values are compared in the target's types.** Under a column override that rounds the key or the watermark column, both sides are rounded alike, and a sweep of an unchanged source finds nothing.
- **A sweep can fail where the ordinary runs succeed.** It reads the key of every row, and the ordinary runs test only the rows they read. A NULL in the key of an old row, one key on two rows that were never in one extract, or two such keys that only the target's collation calls equal each fail it with `check_failed`, with the target and the watermark as they were. The error says that the runs before may never have seen the rows. The key was never one row for each key: correct the source, or name a key that is.
- **The watermark afterwards is the one an ordinary run would record.** It is taken from the ordinary read, never from the key read or a range.
- **For a query, the source may do all the work of the query for the key read.** The key read is a SELECT of the key columns and the watermark column with your query as its source, which is how a query with a watermark is always sent: nothing of its text is rewritten, and the columns are read by the names the query gives them, renamed or computed. A source that can answer it from an index does; one that has to join, group or sort to return any row does that once for the key read and again for the extract. A query the source does not take as the source of a SELECT is refused before a sweep as [before any run](#a-query-past-a-watermark), in the same words.
- **After a query is changed, a sweep repairs some of it.** The comparison is with what the query returns now. The rows a widened query brings in below the watermark are missing from the target, so the sweep finds and loads them, and the warning of a changed query says that the sweep looks for them. The rows a narrowed query now leaves out are counted as rows the source no longer has, and stay. **A change to what the query computes in any other column is not repaired:** every row has the key and the watermark value the target holds, so nothing is found. Only [`--reread`](operations.md#reading-every-row-again) loads that. The watermark's record says afterwards what was read, as after any run, so the warning is given once.
- **The key read goes through a second connection to the source,** and its rows are written to a table beside the load table, in the target's database, for the length of the pipeline run: the key and watermark columns of the whole source, once.

It has no effect on any other pipeline, and none is refused or blocked because of it. `plan --sweep` and the run's log say which pipelines are compared, and of each other one that the sweep has no effect and why:

| The pipeline | Why the sweep has no effect |
|---|---|
| `full`, `append`, `group_replace` | A full pipeline reads every row on every run, and the other two have no key and no watermark to compare rows by |
| A merge with no `watermark`, and so every merge of an SSAS source | Each of its runs reads every row already |
| A merge on a run that reads every row anyway: a first run, no watermark recorded, another watermark column, an added column | There is nothing below the read to compare |

A run with `--sweep` beside `--full-refresh`, `--reread` or `--reread-from` is [refused as a whole](operations.md#finding-what-a-merge-missed), with nothing run: give one of them. A `protected: true` pipeline is swept like any other, because a sweep discards nothing.

#### Keep the newest row of a key

```yaml
strategy: merge
key: [order_id, line]
watermark: changed_at
duplicate_keys: newest
```

For a source that keeps every version of a row. Where one extract holds a key more than once, the row with the greatest watermark is loaded and the older ones are left out. `duplicate_keys: fail` is the default. You can change from one to the other at any time, with no full refresh.

- **A tie fails the run,** with the target untouched: two rows of a key that share the greatest value. Scoot does not pick one, because the result would depend on the order of the rows. A tie between older versions does not matter.
- **A NULL in the watermark column fails the run too,** before any row is sent, and the error says how many rows have one. Such a row has no age, and it is read on every run: read alone, it would replace a newer row. Under `fail` it is loaded.
- **A key written in two ways fails the run too,** with the target untouched: one extract holds `a1` and `A1`, and the target's collation calls them equal. Scoot does not take them for versions of one row, because they may be two rows and the older one would be lost. It is [the rule above](#merge-by-key) within one extract, so any difference counts, and it holds whichever of the two is newer and whichever the target holds, on a first run, a full refresh and a reread as on any other. The error shows up to five of the keys, each in both ways. Where the target's collation tells them apart, they are two keys and nothing stops.
- **A source whose history holds a key in two ways,** for instance because its codes were once typed in lower case, needs a query that writes it in one, such as `UPPER(order_code) AS order_code`. Where they really are two rows, add a column to the key that tells them apart. A plain `--reread` is no way out: it reads both again.
- **The source's value counts,** and not an override of the column. A read cuts a date and time to microseconds, so two versions closer than that tie.
- **The run extracts more rows than it inserts.** The change summary has both counts, and the closing line says how many rows were left out.
- **A date more than a day ahead fails the run too,** by scoot's clock in UTC, the same limit as above. Such a row would be the newest of its key on every run, and the real changes to that key would be left out. The run fails, with the target untouched, until the row is corrected at the source, so **one such row stops the pipeline**. The error says how many rows there are and shows up to five of their dates. A number or a `rowversion` has no such limit, and under `fail` the row is loaded.

**Under a [sweep](#find-what-the-overlap-missed-with-a-sweep)** the rules are the same, held for every version the source has and not for one extract:

- **Only the newest row of each key is compared with the target.** An older version at the source is no difference, so a sweep of a source that keeps every version finds nothing where the target holds the newest of each. The closing line counts the rows compared, which is one for each key.
- **No older version is loaded.** A range that is read again may hold an old version of a key whose newest row lies outside it. That version is left out before the merge, so it never replaces the newer row the target holds. The closing line counts it with the rows left out because the target already holds them.
- **The newest is told by the source's value** there too: under an override that rounds two versions to one value, the later one is still the newest, and no tie.
- **A sweep can fail where every ordinary run succeeds,** because it sees all the versions at once. Two rows that tie for the newest of a key, both older than any ordinary run reads again, fail it, and so does a key that the source's history holds in two ways, `a1` years ago and `A1` since. Each fails with `check_failed`, with the target and the watermark as they were, and the error says that the runs before may never have seen the rows together. The next ordinary run loads on. The way out is the one above: tell the rows apart in the query or with one more key column, or write the key in one way.
- **A NULL or a date far ahead in the watermark column fails a sweep as it fails any run.** Every run reads such a row, so the pipeline was failing already.
- **Where the key holds the watermark column,** each version is a row of its own in the target, and a sweep finds a version the target lacks as it finds any missing row.

#### When merge is worth it, and which indexes to have

This rests on one target of ten million rows, about 1.5 GB, on one machine that also did other work. Take it as a guide and time your own. [All the figures, and what was not measured](maintainers/merge-on-a-large-target.md).

| Rows changed | Merge, the whole run | Merge, the target locked | `full`, the whole run | `full`, the target locked |
|---|---|---|---|---|
| 0.1% | 3 to 5 seconds | 1 to 3 seconds | 44 to 65 seconds | Under 0.1 seconds |
| 1% | 7 to 34 seconds | 5 to 25 seconds | The same | The same |
| 10% | 49 to 102 seconds | 37 to 76 seconds | The same | The same |

Each range is of the middle times on three targets, with changes all over the table: a heap, a clustered index on the key, and one that starts with a date.

- **Use merge with a watermark where a run changes about 1% of the rows or less.** It was quicker there than `full` on every target.
- **At 10%, use `full`** unless the source no longer has every row. Merge gained no time that could be told from the spread, and `full` also takes out the rows deleted at the source. Between 1% and 10%, time both.
- **Merge keeps readers out for longer.** It locks the whole target while it replaces rows, and `full` only while it swaps the table. Where readers cannot wait some seconds, run it when they are away, or use `full`.
- **Use a key of whole numbers if the row has one.** Scoot must look for [keys that are equal only by the collation](#merge-by-key) where the key is text. At 10%, with an index on the key, that was nearly half of a run of 104 seconds. At 1% and less it took a second or two.

**At the target,** declare `clustered_index` on the key, or none:

- **An index on the key** let SQL Server go straight to the changed rows at 0.1%. At 1% and 10% it read the whole target, as it does without an index, and neither was surely quicker.
- **Never start it with another column for the merge's sake.** The merge cannot find its rows by it, and took 34 seconds at 1% where the others took 7 and 11. Declare such an index only where the queries on the target need it.
- **A target without one grew** by a tenth over twelve merges that replaced rows and added none. A full refresh makes it anew.

**At the source,** an index on the watermark column is used only where a run reads few rows:

- **At one row in a thousand** SQL Server and Oracle both used it. On Oracle the read took 0.4 seconds with it and 1.4 without. On SQL Server it was no sure gain where the changed rows lay all over the table.
- **At 1% and 10%** both read the whole table all the same, except Oracle where the rows read were the last ones added. So ask for an index only if the extract is what takes the time.
- **On Oracle, a column that can be NULL needs one more thing.** Scoot also asks for the rows with a NULL, and an index on that column alone does not hold them, so it was never used. An index on `(changed_at, 0)` was. On SQL Server a plain index serves both.

#### When a sweep is worth it, and which index serves it

**In short:** a sweep is quicker than `full` where the source is across a network and its rows are wide. With narrow rows it takes about as long, and with rows missing all over the table it takes longer. What it always does is keep the rows the source no longer has, which a full refresh does not, and lock the target only briefly, which a reread does not.

**With the source on another server.** Each run is of a heap with a key of whole numbers, with scoot on a third machine about 15 ms from both, so that every row crossed the network twice. [All the figures](maintainers/merge-on-a-large-target.md#a-sweep-across-servers).

| The whole run | SQL Server, 10 million rows of 170 bytes | SQL Server, 5 million of 1,100 | Oracle, 10 million of 170 | Oracle, 5 million of 1,100 |
|---|---|---|---|---|
| `full` | 47 to 52 seconds | 4.3 minutes | 4.3 minutes | 5.5 minutes |
| An ordinary run | 15 to 21 seconds | 38 seconds | 17 seconds | 1.4 minutes |
| A sweep, nothing missing | 37 to 43 seconds | 47 seconds | 3.4 minutes | 3 minutes |
| A sweep, 1% missing together | 45 to 50 seconds | 1.2 minutes | 3.4 minutes | 4.2 minutes |
| A sweep, 1% missing all over the table | 2 to 2.2 minutes | 6.7 minutes | 9 minutes | 12.7 minutes |
| A reread from the first missing row, for the 1% together | 56 to 69 seconds | 3.6 minutes | 2.8 minutes | 6.4 minutes |
| **The target locked** by that sweep, and by that reread | 0.6 and 32 seconds | 0.7 and 105 seconds | 0.6 and 47 seconds | 1.5 and 237 seconds |

The first column is from three rounds and the others from one each. Oracle's were made on Oracle Free, with 2 threads and 2 GB of memory.

**With source and target on one SQL Server,** on two targets of the same ten million rows of 170 bytes, a heap with a key of whole numbers and a clustered index on a key of text. [All the figures](maintainers/merge-on-a-large-target.md#a-sweep-of-ten-million-rows).

| The run | The whole run | The target locked |
|---|---|---|
| An ordinary run | 4 to 8 seconds | 0.5 to 2 seconds |
| A sweep, nothing missing | 36 to 110 seconds | 0.5 to 2 seconds |
| A sweep, 1% of the rows missing together, as after an outage | 34 to 128 seconds | 2 to 14 seconds |
| A sweep, 200 rows missing in 200 places | 44 to 67 seconds | About 1 second |
| A sweep, 0.1% or 1% missing all over the table | 4 to 6.5 minutes | 1 to 21 seconds |
| `full`, which loads as a full refresh does | 48 to 92 seconds | About 0.1 seconds at most |

Each range is from the least to the most of all rounds. Take both tables as a guide and time your own.

- **Sweep where rows can come later than the overlap** and the target must keep what the source no longer has, or the source should not be read in full. A sweep reads two or three columns of every row and the whole of only the rows it needs.
- **Weekly is a good start, and once after an outage.** It took up to twenty times as long as an ordinary run, so give it to every nightly run only where a minute or two more does not matter. Put it at a quiet hour: for some statements it takes as much of the target server's memory as [SQL Server gives one](operations.md#what-a-sweep-costs-the-targets-server).
- **Rows missing all over the table are the case to avoid.** A full refresh was quicker every time it was measured. On one server 0.1% missing cost as much as 1%, because either way the 200 ranges take in nearly the whole source, and the rows the target already holds are deleted again before the merge:

  | 1% missing all over the table | The sweep | `full` | The delete alone | Log the sweep wrote, under `SIMPLE` |
  |---|---|---|---|---|
  | One SQL Server, 10 million rows of 170 bytes | 3.7 to 5.7 minutes | 48 to 92 seconds | 79 to 156 seconds | 2.5 GB |
  | From another SQL Server, 10 million of 170 | 2 to 2.2 minutes | 47 to 52 seconds | 27 to 45 seconds | 2.5 GB |
  | From another SQL Server, 5 million of 1,100 | 6.7 minutes | 4.3 minutes | 92 seconds | 5.9 GB |
  | From Oracle, 10 million of 170 | 9 minutes | 4.3 minutes | 62 seconds | 3.4 GB |
  | From Oracle, 5 million of 1,100 | 12.7 minutes | 5.5 minutes | 4.8 minutes | 11 GB |

  A sweep whose ranges hold more than half of the rows it compared [says so before it reads them](operations.md#finding-what-a-merge-missed), and names the full refresh. It goes on all the same.
- **Use a [full refresh](#full-refresh) where the source still has every row you need,** and rows are missing all over the table, or rows deleted at the source must go. It was one and a half to four times as quick as a sweep of scattered rows, and it hardly locks the target. It reads everything, so wide rows across a network speak for the sweep: there it took four to five times as long as a sweep of rows missing together or of none, from SQL Server, and up to twice as long from Oracle.
- **Use a [`--reread`](operations.md#reading-every-row-again) where a change did not move the watermark column** and a full refresh would lose rows. No sweep finds such a change. A reread replaces every row it reads, so it locks the target for far longer than a sweep does: half to four minutes for half the table, against 0.5 to 1.5 seconds. Where you know when the trouble began, `--reread-from` reads only from there on.
- **After an outage, sweep and do not reread.** The rows missing are together. The sweep was also the quicker run as a whole, but for narrow rows from Oracle.
- **An Oracle far from scoot gains least.** These runs had its rows come 1,000 to a round trip, whatever their width, so the key read of ten million rows took 2.7 minutes, of which Oracle worked 2 seconds. Scoot now has 25,000 come at a time, which made [a key read twelve times as fast](maintainers/oracle-rows-a-fetch.md). Whole sweeps were not measured again.

**At the source,** an index on the watermark column is worth more to a sweep than to an ordinary run, because it serves the ranges that are read again:

| 200 ranges beside the ordinary read | Without an index | With one on the watermark column |
|---|---|---|
| SQL Server | 9 to 18 seconds | 1 to 2 seconds |
| Oracle | 75 to 82 seconds | 3 to 21 seconds |

- **For the key read, an index must hold the watermark column and every key column.** On SQL Server the clustered index's columns are in every other index, so where they are the key, an index on the watermark column alone is enough. It saved SQL Server 1 to 2 of 6 to 9 seconds and Oracle nothing, so do not add key columns to an index for a sweep's sake alone.
- **A query that filters on a column outside the index** made both read the whole table for the key read. It then took 11 to 18 seconds on SQL Server and 13 to 26 on Oracle.
- **On Oracle, many ranges cost time before the read begins.** With 200 ranges most of it went into making the plan.

**What was not measured:** scoot on the target's own server or beside it, which spares `full` one of its two crossings, a table larger than these, a target whose index starts with another column, and a watermark column on Oracle that can be NULL.

### Full refresh

`--full-refresh` discards each selected target's rows and loads the current extract, whatever the strategy. It changes nothing for a `full` pipeline and nothing for a first run. A `protected: true` pipeline is skipped under it. An empty extract fails under it as under full.

**A self-scoping query and a full refresh do not mix.** A query that reads only recent periods (`WHERE load_date >= SYSDATE - 7`) leaves only those periods in the target after a full refresh, because the rows it discards are not read again. Give a query that must survive a full refresh the whole history, or mark its pipeline `protected`.

### Reread

`--reread` reads every row again and discards nothing. Under merge it passes over the recorded watermark, which is how to load rows that a watermark missed. Under `full` and `group_replace` every run of a table or a query reads every row already, and it changes nothing there. A `merge` or a `group_replace` over [data files](#files) reads every matching file under it, those already loaded too ([what to know](operations.md#reading-data-files-again)). A run that selects an `append` pipeline is refused as a whole, because its rows would be loaded twice, and so is `--reread` with `--full-refresh`. A `protected: true` pipeline is reread like any other. Under a merge with a watermark, [`--reread-from <value>`](operations.md#reading-again-from-a-value) reads again only from that value on, for one pipeline. [When to use it, and what to know](operations.md#reading-every-row-again).

### Sweep

`--sweep` has a merge that reads a table or a query past a watermark compare the key and the watermark column of every source row with its target first, and read again what is missing or different below its ordinary read. It is how to find rows that arrived later than the overlap, without reading every row. It has no effect on any other pipeline. [What it finds, and what it cannot see](#find-what-the-overlap-missed-with-a-sweep); [when to run one](operations.md#finding-what-a-merge-missed).

### First runs, guards and definition changes

- A first run creates the target and loads the extract, under every strategy. From then on the target is a **managed target**. Scoot writes only to managed targets, and fails a pipeline run that finds an existing table it did not create; it cannot adopt one.
- A pipeline run fails and asks for `--full-refresh` when its strategy, grouping columns or key differ from its last successful pipeline run. Grouping columns and keys are compared as sets, ignoring case and order. The message for a changed key names both: the rows the target holds were matched by the old one.
- An append, group replace or merge pipeline run also fails when scoot's record of how the target was loaded [cannot be read](operations.md#scoots-records).
- When the pipeline now derives a different **target definition**, `plan` shows each change. Under `full` it is applied by replacing the table. Under append, group replace and merge an added column is added as nullable at the end (existing rows hold NULL until they are loaded again, which a merge does at once for every row the source still has); a removed column, or a changed type, length, precision, nullability or `char`/`varchar` collation, fails and asks for `--full-refresh`. A changed clustered index is rebuilt in place.
- Scoot never creates a database. It creates a missing schema when the environment's `create_schemas` is true.

### A collation changed by hand

Scoot makes every `nchar` and `nvarchar` column of a target with the default collation of its database. A `full` run, and a `--full-refresh` of any other pipeline, keeps the table and switches the new rows into it, and SQL Server takes one collation on both sides of a switch. If any such column of the target has another collation, `plan` and `run` stop with `collation_changed` before a row is read. An ordinary run of `append`, `group_replace` or `merge` stops only for a [key or grouping column](#merge-by-key).

- **The way out** is the `ALTER COLUMN` that the message gives. Scoot does not replace the table to put it right, because the grants made on the table would be lost.
- **If the column is in the clustered index,** drop that index first. For a `full` run or a full refresh, create it again before you run: without it the table has another definition and is replaced. An ordinary run of the others builds it again.
- **A run that replaces the table** for another change does not stop, and makes the column anew.
- **Where the database's own default was changed,** every text column made before the change differs. The message names five, counts the rest and writes one statement. This query, run in the target's database with your table's name, writes one for each:

  ```sql
  SELECT 'ALTER TABLE ' + QUOTENAME(SCHEMA_NAME(t.schema_id)) + '.' + QUOTENAME(t.name)
       + ' ALTER COLUMN ' + QUOTENAME(c.name) + ' ' + TYPE_NAME(c.system_type_id)
       + '(' + CASE c.max_length WHEN -1 THEN 'max' ELSE CAST(c.max_length / 2 AS varchar(4)) END + ')'
       + ' COLLATE ' + CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS varchar(128))
       + CASE c.is_nullable WHEN 1 THEN ' NULL;' ELSE ' NOT NULL;' END
  FROM sys.columns c JOIN sys.tables t ON t.object_id = c.object_id
  WHERE t.object_id = OBJECT_ID('stg.orders')
    AND TYPE_NAME(c.system_type_id) IN ('nchar', 'nvarchar')
    AND c.collation_name <> CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS varchar(128));
  ```

## What the target looks like

Target columns take the extract's names and order exactly, and every column is nullable unless an override says otherwise: `NOT NULL` is never copied from the source. Two extract columns that differ only by case, or a name over 128 characters, is an error. A column named in `columns`, `group_by`, `key` or `clustered_index` matches the extract's column ignoring case.

### Column overrides

```yaml
columns:
  ACCOUNT_ID: {type: int, nullable: false}
  NOTES:      {type: nvarchar(max)}
```

A **column override** gives a type, a nullability, or both. List only the columns you change. The type is a SQL Server type written as in T-SQL, from a fixed list of the types scoot can write; `validate` refuses others. `datetimeoffset`, `datetime2(7)` and bare `datetime2` are not on it (use `datetime2(6)`); `time(7)` is. Scoot converts the extract to the declared type, and a narrower scale or precision rounds. `columns` does not rename, and naming a column the extract lacks is an error.

An overridden `char` or `varchar` takes the target database's default collation, and an override cannot state a collation. To keep a source column's collation, leave it un-overridden on a `table` pipeline. Where the database's default code page is multi-byte (932, 936, 949, 950 or 65001), a `char`/`varchar` override is refused: declare `nchar`/`nvarchar`.

### The clustered index

Nothing is inferred from the source: **a target is a heap unless the pipeline declares `clustered_index`**. It is an ordered list of extract columns, ascending, non-unique, rowstore. There are no primary keys, nonclustered indexes or columnstore. It is refused when a listed column is missing from the extract, is a `max` type, or the key would exceed 900 bytes. Under `full` the index is built on the load table before the swap; under append, group replace and merge the rows are inserted into the existing index. An index added to a managed target by hand does not survive a rebuild. [Which one suits a merge](#when-merge-is-worth-it-and-which-indexes-to-have).

## Selectors and tags

`--select` takes one or more selectors, each an exact pipeline name or `tag:<tag>`; several are a union. `--exclude` takes the same and is subtracted after. With no `--select` every pipeline is selected. There are no wildcards or graph operators. A selector that matches nothing, a project with no pipelines, and an exclusion that removes everything are errors (exit 2).

```sh
scoot run --select tag:nightly --exclude fact_activity
```

`plan` and `run` take the same flags, so a plan previews exactly the matching run. `status` takes them to filter. Selected pipelines run one at a time in ascending name order, but that order is not a contract: pipelines are independent, and a failed pipeline run never stops the others. For staged ordering, run twice with different selectors.

## Writing the extract query

### SQL Server

Types map to themselves, with these exceptions: `datetime2(7)` and `time(7)` become `(6)`, `rowversion` becomes `binary(8)`, and `text`, `ntext`, `image` and `xml` become `varchar(max)` (in the source collation), `nvarchar(max)`, `varbinary(max)` and `nvarchar(max)`.

**`datetimeoffset` is refused**, and a column override does not lift it. Cast it in the query:

```sql
CAST(col AS datetime2(n))                   -- the local wall clock
CAST(col AT TIME ZONE 'UTC' AS datetime2(n)) -- the instant, in UTC
DATEPART(tz, col)                           -- the offset, in minutes, as a second column
```

`sql_variant`, `hierarchyid`, `geography` and `geometry` are refused too: cast or drop them.

A `table` pipeline reads every `char`, `varchar` and `text` column through a cast to `nchar`/`nvarchar` (`CAST(col AS nvarchar(n))` for `varchar(n)`, `CAST(col AS nchar(n))` for `char(n)`, `CAST(col AS nvarchar(max))` for longer ones) whatever its collation, and the target keeps the source type and collation. A `query` is sent as written.

In a `query` or `query_file`, a `char`, `varchar` or `text` column in a collation that is not `_UTF8` is refused, with a message naming each column and the cast to write. The cast makes the column `nvarchar(n)`; a column override is the way back to `varchar(n)`.

### Oracle

A `table` pipeline reads each column's declared type; a `query` is typed from what the driver reports for each column (type name, precision and scale), with no string lengths and no timestamp digits. Strings are always Unicode on the target (`nvarchar`, `nchar`), `NUMBER(p,0)` with p ≤ 18 is `bigint`, other `NUMBER` is `decimal`, `DATE` is `datetime2(0)`, and `TIMESTAMP(n)` is `datetime2(n)` up to 6 (7 to 9 give `datetime2(6)`, cut and not rounded). `plan` lists every mapping and warning for your pipeline.

In a `query` or `query_file`, scoot applies no read expression, so write the ones you need:

| Column | Write | Why |
|---|---|---|
| `FLOAT`, `FLOAT(p)` | `TO_BINARY_DOUBLE(col)`, or declare `{type: float}` | Scoot reads it as exact text, since a binary float cannot hold every `FLOAT`, so it lands as `nvarchar(4000)` with the warning `unknown_string_length` |
| `TIMESTAMP WITH TIME ZONE` | Convert it in the query to a type that is not text, to the zone you want stored | It is also read as text and lands as `nvarchar(4000)` with the same warning. A value with a region name instead of an offset fails the read. In a `table` pipeline it is refused |
| `TIMESTAMP WITH LOCAL TIME ZONE` | Nothing is needed | Scoot reads it through `SYS_EXTRACT_UTC(col)` for you. Selected as it is, it lands at `+00:00` as `datetimeoffset(6)`, cut to microseconds, and is checked like any other date: see Oracle dates below. |
| `TIMESTAMP(7–9)` | Nothing is needed | Selected as it is, it loads at any date, cut to microseconds |
| `XMLTYPE` | `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)` | Otherwise `plan` and `run` refuse the query when it is opened, before any row is read (`source_metadata_failed`, naming the column) |
| `INTERVAL YEAR TO MONTH`, `INTERVAL DAY TO SECOND` | Cast it, or leave it out | Selected as it is, it is refused in the same place, as `refused_type` |

A `table` pipeline gets these expressions without you writing them.

Other behaviour to know:

- A string with no known length lands as `nvarchar(4000)` and `plan` warns (`unknown_string_length`). Declare the length with an override to silence it.
- An Oracle `NUMBER` without precision, and every `SUM`, `COUNT` or arithmetic result in a query, is `decimal(38,10)` with the warning `unconstrained_number`. Past 10 decimal places a value rounds half up, and a value with 29 or more integer digits fails the read, with an error that names the column and not the value. Override the column to silence the warning.
- A `table` pipeline cannot derive a type for a `NUMBER` that can need more than 38 digits, one with a negative scale such as `NUMBER(38,-5)` or `NUMBER(*,-2)`: no decimal holds it, so `plan` and `run` refuse the column (`refused_type`) before reading a row. Declare its type under `columns`: `decimal(38,0)` where every value has at most 38 digits (a run fails, naming the column, on one that has more), or `nvarchar(n)`, with the n the message gives, to take any. In a `query` such a column is read as text and lands as `nvarchar(4000)`, like any other string.
- A `CHAR(n BYTE)` holding multi-byte text gains trailing spaces up to n characters.
- Scoot checks the extract before it writes anything: string and binary lengths (`nvarchar` counted in UTF-16 code units), NULLs in `nullable: false` columns, every conversion, every date against its target type's range, every `money` and `smallmoney` against its type's range, and every character of an overridden `char`/`varchar` against the code page. A violation fails the pipeline run with the target untouched. Loss of precision is not a violation. The check fails before any row is sent to the target and names the column, the bound it breaks, how many rows break it and some of their values; SQL Server's own refusal of such a value, such as error 2628, names less and comes during the load.

#### Oracle dates

Oracle labels days before 1582-10-15 with the Julian calendar; DuckDB and SQL Server use the Gregorian. Scoot reads every Oracle date and timestamp under the label Oracle gives it, so that **the target shows the date Oracle prints**. This holds for every date and timestamp column of every Oracle pipeline, `table` or `query`, with no setting to turn it off, and scoot says nothing about it. `0001-01-01` therefore lands as `0001-01-01`.

- A target date before 1582-10-15 is not the same day as Oracle's by day count, so date arithmetic across that boundary differs from Oracle's by up to 10 days.
- A date filter you write into Oracle SQL compares against Oracle's own value, which is the printed date.
- Twelve Oracle dates have no Gregorian label: 29 February of 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400 and 1500. A pipeline run that reads one fails in the check, before anything is written (`check_failed`), naming the column and printing the value as Oracle does (for example `-0044-03-15 12:34:56`, with ` +00:00` after a local-time-zone column).
- A BC date, or one outside the target type's range (before 1753-01-01 into `datetime`, outside 1900-01-01 to 2079-06-06 into `smalldatetime`), fails the check in the same way. Scoot has no sentinel and no clamp: handle placeholder dates in the query.
- A `TIMESTAMP(7–9)` column of a `table` pipeline is read as the text Oracle printed, parsed and cut (not rounded) to microseconds. One that a `query` selects as it is is read like any other timestamp and cut in the same way. Either way a BC value or a Julian-only 29 February fails the check, printed as Oracle prints it.
- A `TIMESTAMP WITH LOCAL TIME ZONE` column that a `query` or `query_file` selects as it is is checked like any other: each of those twelve dates fails the pipeline run in the check. The target holds the UTC wall clock, put at `+00:00` as `datetimeoffset(6)` as for any such column.
- None of this applies to a SQL Server source.

## SSAS

An SSAS source reads a DAX or MDX statement from SQL Server Analysis Services, Tabular or Multidimensional, over the native TCP binding with NTLM login. Every strategy works, chunked or not. It was tested against SSAS 2022 only.

```yaml
# sources/sales_cube.yaml
type: ssas
host: {env: SSAS_HOST}
instance: FINANCE            # or port: 2383; neither means 2383
database: Sales
user: {env: SSAS_USER}       # DOMAIN\user or user@domain
password: {env: SSAS_PASSWORD}
chunk_connections: 4         # optional, default 4
time_limit_minutes: 30       # optional, default 30
```

| Key | Rule |
|---|---|
| `host`, `database` | Required |
| `port`, `instance` | Optional, never both. With neither, the port is 2383 |
| `user` | One value, `DOMAIN\user` or `user@domain`. There is no `domain` key |
| `password` | Must be `{env: NAME}` |
| `chunk_connections` | How many chunks are read at once. Default 4 |
| `time_limit_minutes` | The time limit for one statement. Default 30, minimum 1, no off value |

### The account

Use a read-only account that is not an SSAS administrator. The minimum grant is, on **Tabular**, a role with model permission `read` on the database; on **Multidimensional**, a role with database `Read` and `Read` on each cube queried. A plain read role on Multidimensional cannot run `DRILLTHROUGH` (`0xC118002A`) or query a dimension as a cube (`FROM [$Dimension]`, `0xC10A0004`). A login that succeeds says nothing about the database: an account with no role anywhere logs in and every statement fails with `0xC1180001`, the code the server also gives for a database that does not exist. `scoot doctor` runs a statement to find out.

**The read-only guard is no substitute for a read-only account.** `validate` refuses a statement that changes something, or a batch of more than one, reading the text as written. That catches a mistake, not an attacker or a clever statement. With a read-only account the server itself refused every lasting change tried; with an administrator account the guard is the only protection.

### The pipeline

A pipeline on an SSAS source takes step 1's keys with these differences. `table` is an error: an SSAS source has no source objects. `query` or `query_file` (exactly one) is sent as written; a `query_file` ends `.dax` or `.mdx`. `language` is `dax` or `mdx`: with a `query_file` and no `language` it is the file's extension, with both they must agree, and with an inline `query` it is required. `rename` maps a server column name to a target name. `time_limit_minutes` overrides the source's.

**A sweep has nothing to do on an SSAS source.** No pipeline there can declare a `watermark`, so each run reads all that its statement returns and no row is later than an overlap. Under `--sweep` such a pipeline runs as on any run, and `plan` and the log say that the sweep has no effect on it. To read only recent periods there, use `group_replace` with [`chunks`](#chunks).

```yaml
# pipelines/finance/fact_sales.yaml
source: sales_cube
query_file: finance/fact_sales.dax     # contains <<chunk>>
chunks:
  type: date
  values: [2026-01-01, 2026-02-01]
target: stg.fact_sales
strategy: group_replace
group_by: [Month]
```

### Chunks

`chunks` is one mapping holding either `values` (a list, with a required `type` of `text`, `integer` or `date`) or a **values statement**, `query` or `query_file`, where `type` is forbidden and comes from the statement's one column. A values statement is always in the pipeline's language, its `query_file` carries the matching extension, and it is tried once, with no retry. The placeholder must be in the statement exactly when `chunks` is. A list holding none, a duplicate or a null fails `validate`; a values statement that returns none, a duplicate or a null fails the pipeline run with `invalid_chunk_values`.

There is one statement per chunk value and no chunk size. Scoot substitutes at the placeholder and rewrites nothing else.

| Placeholder | Type | DAX | MDX |
|---|---|---|---|
| `<<chunk>>` | text | `"..."`, `"` doubled | the same |
| `<<chunk>>` | integer | its digits | the same |
| `<<chunk>>` | date | `DATE(y,m,d)` | `CDate("yyyy-mm-dd")` |
| `<<chunk:raw>>` | any | the value's text, `]` doubled, for use inside a member key `&[...]` | the same |

Both date forms were tried against SSAS 2022, in both server modes, and each selected its one date. Write `<<chunk:raw>>` only inside a member key `&[...]`: the one character it doubles is `]`, so anywhere else a value can end the literal around it, and with a values statement the values are whatever the server returns.

The first chunk value's schema block fixes the extract table's columns, and `plan` reads the same chunk's. A later chunk may declare another type for a column only if it holds no value in it (SSAS types an all-blank column `xsd:long`); any other disagreement fails the extract, naming the column and both types. A first chunk that is blank in a column types it `bigint`, and a later chunk with values in it fails: override the column, or start with a chunk value that has data. A retry of the pipeline run reads every chunk again.

**A chunk with no row is an empty chunk**, such as a month with no sales, and the other chunks load. In DAX its schema block has every column. In MDX it lacks columns ([An MDX statement with no row](#an-mdx-statement-with-no-row)), so an MDX chunk with no row does not fix the extract table's columns. The first chunk value with a row does, in `plan` as in a run, and the chunks before it are read first, one after another. An MDX chunk with no row that has only some of the other chunks' measures, or others, fails the extract, naming the chunk value: write the axes so that their columns are the same for every chunk value.

### Column names and `rename`

Names come from the server's and are shortened by a fixed rule: `[alias]` becomes `alias`, `Table[Column]` becomes `Column`, `[Measures].[Name]` becomes `Name`, `[Dim].[Hier].[Level].[MEMBER_CAPTION]` becomes `Level`, `[Dim].[Hier].[Level].[OTHER_PROPERTY]` becomes `Level OTHER_PROPERTY`, and anything else keeps the server's name. The short name is the one `columns`, `group_by` and `clustered_index` use. Two columns that shorten to the same name block the plan with `column_name_collision`, naming both: a DAX author aliases, an MDX author uses `rename`. A `rename` key that matches no column blocks with `rename_column_missing`.

### Types, undeclared measures and overrides

| Server type | Target |
|---|---|
| `xsd:long` and narrower integers | `bigint` |
| `xsd:double`, `xsd:float` | `float` |
| `xsd:decimal` | `decimal(19,4)`; a value with more than four decimal places fails the read, never rounded |
| `xsd:string` | `nvarchar(4000)`, with `unknown_string_length` |
| `xsd:dateTime` | `datetime2(6)` |
| `xsd:boolean` | `bit` |
| anything else | refused (`refused_type`) |

An MDX measure has no declared type. With no override it lands as `float` with the plan warning `undeclared_type`, naming the column; a currency measure then passes through a double, and an override to `decimal(19,4)` reads it exactly, from the printed text, never through a double. A string, date or boolean cell in an undeclared column with no override fails the read, naming the column, the row and the cell's type.

A column override (`columns:`) names the target column. On a declared column the reader still parses by the server's type and DuckDB casts to the override. A text month key keeps its leading zeros unless overridden to a number. Overridden columns are skipped when chunks' schemas are compared.

On an undeclared column the override picks what is read from each cell:

| Override | What is read |
|---|---|
| `decimal(p,s)`, `numeric`, `money`, `smallmoney`, and the integer types | A decimal or integer cell, exactly, from its printed text and never through a double |
| `float`, `real` | Any numeric cell, as a double |
| `nvarchar(n)` and any other type not listed here | Each cell as the server printed it |
| `datetime2`, `datetime`, `smalldatetime`, `date` | Date cells only |

A cell that does not fit fails the read, naming the column, the row and the cell's type.

Where an overridden declared column is converted depends on `chunks`, and so does the failure of a value that does not convert. A chunked pipeline converts it in each chunk's statement, and the pipeline run fails with `extract_failed`, naming the column. A pipeline with no `chunks` converts it in the check stage, and the pipeline run fails with `check_failed`.

### What an MDX author meets

Member columns and member properties are always `xsd:string`, whatever the key's type. A user hierarchy on rows gives one caption column per level; upper-level rows leave deeper columns null, and the All member's row has no caption. With no row axis the result is one row of measures. On Multidimensional, an MDX cell that raises an error reads as null, with nothing in the response to say so. On Tabular the same cell fails the statement. A DAX statement against a Multidimensional database works and is typed. One refusal was met there, on the Adventure Works sample: `CALCULATETABLE` with a filter on `'Date'[Date.Value]` is refused with `0xC13A009C`, because the attribute has a composite key, while `FILTER('Date', ...)` on the same column works.

### An MDX statement with no row

Analysis Services names the columns of an axis only when it has a member. An MDX result with no row therefore lacks the columns of its row axis, those of its column axis, or both, by where the statement has `NON EMPTY`. Tried in both server modes.

- An MDX statement with no row, or every chunk of which has none, is an empty extract, and each strategy treats it as in the table under [Strategies](#strategies). The columns it lacks are taken from the target, which keeps its definition: `full` with `allow_empty: true` empties the target and keeps every column of it. A column taken out of the statement goes with the next extract that has a row.
- On a first run there is no target to take columns from. `group_replace` and `merge` are refused until there is a row, and so is a `columns` or `rename` entry for a column the result lacks. `append`, and `full` with `allow_empty: true`, create the target with the columns there are, and the next run with rows brings the others. When the result has no column at all, no target is made, and the pipeline is blocked with `source_metadata_failed`.
- `NON EMPTY` on the row axis is safe. On the column axis it is safe with one measure. With several it leaves out a measure that has no value in the whole result, though others have: such a chunk has rows and other columns than the rest, and fails the extract, and without `chunks` the measure is gone from the target's definition. Leave it off the column axis there.

### Row order

The extract table promises no row order. An `ORDER BY` in a DAX or MDX statement means nothing to the target.

## Files

A file source is a place where data files live, and a pipeline that reads one loads a file's rows as it would a table's. This much is built: a `local` source, an [`sftp` source](#an-sftp-source), an [`ftp` source](#an-ftp-source) and an [`s3` source](#an-s3-source), the CSV or [Parquet](#parquet-files) files or the workbooks a pattern picks, under any of the four [strategies](#strategies).

```yaml
# sources/sales_share.yaml
type: local
root: /mnt/sales_share
```

**`root` is the folder the files are under,** and its one key. It is an absolute path on the machine scoot runs on, or of a share mounted there, and may be a reference to a variable. A source of type `local` takes no other key and has no secret. In the image the folder has to be mounted into the container.

```yaml
# pipelines/sales/orders.yaml
source: sales_share
files: 2026/orders.csv
format: csv
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  units: int
  net: {type: "decimal(18,2)", nullable: false}
  ordered_on: date
```

- **`files` is the file's name under the root,** or a pattern that picks several ([below](#picking-files-by-a-pattern)), with `/` between folders on every machine, and its case counts. A listed name that fits only when case is ignored is not read, and `plan` and the run warn of it (`file_name_case`). A backslash is a character of a name and no folder's end, on Windows too: `in\orders-*.csv` matches nothing under a folder `in`, and where files would fit the pattern with each backslash read as `/`, `plan` and the run warn (`file_pattern_backslash`), counting them and giving the pattern as it should be written. It never starts with `/` and never holds `..`. Each run reads every matching file whole, and under `full` what they hold is what the target holds afterwards.
- **`format` is compulsory** and is never taken from the file's ending.
- **`columns` is every column the pipeline loads,** in the order the target has them. Each entry gives a type from [the list a column override takes](#column-overrides), as the type alone or as `{type: ..., nullable: false}`. A column is nullable unless it says otherwise. `binary` and `varbinary` are refused. An entry may also say how the column's values are written ([below](#how-a-columns-values-are-written)). [File columns](#file-columns), which come from a file's name or a row's place, stand after them.
- **A column is found by its header's name,** so a file whose columns move still loads. A name matches its header whatever the case, with a space, a line break, `-` and `/` in either read as `_`: `order_no` finds `Order No` and `ORDER-NO`. A column of the file that is not listed is not loaded. A listed column the file lacks fails the pipeline run, naming the data file, and so does a listed name that two of the file's columns have. [Finding a column](#finding-a-column-in-a-csv-file) has the keys for a file these rules do not suit.

### An sftp source

```yaml
# sources/supplier_drop.yaml
type: sftp
host: sftp.supplier.example
user: {env: SUPPLIER_DROP_USER}
root: /outgoing/orders
private_key: {env: SUPPLIER_DROP_KEY}
host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheGuideAndNoServersKeyAtAll00000
```

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 22 |
| `user` | a login | Compulsory |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `password` | `{env: NAME}` | The login's password. A secret |
| `private_key` | `{env: NAME}` | The text of a private key, in the OpenSSH or a PEM form, with its line breaks. Never a path. A secret |
| `private_key_passphrase` | `{env: NAME}` | The passphrase of an encrypted `private_key`. A secret |
| `host_key` | one line, or a list of them | The server's public key as `known_hosts` and `ssh-keyscan` write it without the host: its type, then the key. A list is for a server with several keys, or one whose key is about to change |
| `known_hosts` | a path | A `known_hosts` file on scoot's machine that names the host |
| `trust_host_key` | `true` | The server's key is not checked: anyone who can stand between scoot and the server can read the login and the files |

- **One login.** `validate` refuses a source with both `password` and `private_key`, one with neither, and `private_key_passphrase` without `private_key`. Each of the three is a reference to a variable: a secret written in the file is refused.
- **One check of the host key.** `validate` refuses a source with none of `host_key`, `known_hosts` and `trust_host_key: true`, and one with more than one of them. `trust_host_key: false` says nothing, and is refused where it stands alone.
- **The variable holds the key itself,** every line of it. A key that reached the variable on one line, as some secret stores and `.env` files leave it, is refused at login with a message that says so, and so is an encrypted key with no `private_key_passphrase`.
- **Scoot asks the server for a key of the types you gave,** so a server with an RSA key and an Ed25519 key presents the one `host_key` or `known_hosts` holds. When the key it presents is not one of them, the message shows the key it presented and its type; compare it with what the server's owner gives you before you write it into the source.
- **Each data file is fetched whole before any is read,** to a copy on scoot's machine that is deleted when the extract ends: [File sources](operations.md#file-sources) says where and how much room it takes.
- **A link on the server** to a file is listed as that file. A link to a folder is not followed.

`scoot doctor` connects, logs in and lists the root without a run.

### An ftp source

```yaml
# sources/carrier_ftp.yaml
type: ftp
host: ftp.carrier.example
user: {env: CARRIER_FTP_USER}
password: {env: CARRIER_FTP_PASSWORD}
root: /outgoing/orders
```

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 21, or 990 under `encrypt: implicit` |
| `user` | a login | Compulsory. A server that takes anyone is `user: anonymous`, with any password |
| `password` | `{env: NAME}` | Compulsory. A secret |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `encrypt` | `explicit`, `implicit`, `disable` | Default `explicit`: scoot asks for TLS with `AUTH TLS`, and the connection fails if the server has none. `implicit` is TLS from the first byte. `disable` is plain FTP: anyone on the way can read the password and the files |
| `trust_server_certificate` | `true`, `false` | Default `false`. `true` encrypts and does not check the certificate |
| `host_name_in_certificate` | a host name | Checks the certificate against this name instead of `host` |
| `certificate` | a path ending `.pem` or `.der` | A CA file to check the certificate against, in place of the machine's own CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | The oldest version of TLS to take. Default 1.2 |

- **The files are encrypted whenever the login is.** Under `explicit` and `implicit` alike each listing and each file comes over TLS, and each of those connections resumes the TLS session of the login, which some servers demand.
- **The last four keys need TLS.** `validate` refuses each of them under `encrypt: disable`. It also refuses `certificate` or `host_name_in_certificate` beside `trust_server_certificate: true`, which checks the certificate against nothing.
- **Passive mode only.** The server opens a port for each listing and each file, and scoot connects to it, on the address it reached the server at. A firewall must let scoot through to the server's passive ports as well as to `port`: where it does not, the login works, and listing the root fails with a message that names the port.
- **A server without `MLSD` gives no time an age can be counted from.** `MLSD` is the listing whose times are to the second and in UTC. Without it scoot reads the older `LIST`, whose times are to the minute, or to the day once a file is about six months old, in a time zone the server does not state. Scoot records the time as if it were UTC, so `modified_at` in the list of loaded files is then the server's own clock and may be hours off. Loading works all the same: a file whose listed time moves is fetched once and compared by its bytes. [`settled_for`](#a-file-still-being-written) does not: `plan` blocks the pipeline and a run fails with `settling_time_unknown`. `scoot doctor` says whether the server offers `MLSD`.
- **Only files are listed.** A link is passed over, to a file or to a folder, because a listing does not say what it leads to: write the pattern for the file itself. A line of a listing that scoot cannot read fails the pipeline run and is shown in the message, since a data file may be behind it.
- **A name that starts with `.` may not be listed at all.** Many servers leave such names out unless they are set up to give them.
- **Each data file is fetched whole before any is read,** as from an `sftp` source: [File sources](operations.md#file-sources) says where and how much room it takes.

`scoot doctor` connects, logs in and lists the root without a run.

### An s3 source

A bucket, or a folder in one, on S3 or on a store that speaks its protocol.

```yaml
# sources/archive.yaml
type: s3
bucket: example-archive
root: exports/daily
region: eu-west-2
access_key_id: {env: ARCHIVE_KEY_ID}
secret_access_key: {env: ARCHIVE_SECRET}
```

**This first form is not tested.** With `endpoint` left out it asks Amazon's S3 for the bucket in the host name. That form has never read a file, and nor has Amazon's S3 itself: every `s3` test that reads a file runs against Versity Gateway in a container, with `endpoint` set and `path_style: true`, as in the example below. Try yours with `scoot doctor` and `scoot preview` before you rely on it. [What is tested](operations.md#what-is-tested-of-file-sources).

```yaml
# sources/store.yaml: a store of your own, by its URL
type: s3
bucket: example-archive
region: us-east-1
endpoint: https://store.example:7070
path_style: true
access_key_id: {env: STORE_KEY_ID}
secret_access_key: {env: STORE_SECRET}
certificate: /etc/scoot/store-ca.pem
```

| Key | Values | Rule |
|---|---|---|
| `bucket` | a bucket's name | Compulsory. The name alone, with no folder |
| `root` | a folder in the bucket | Optional: without it the root is the bucket. Written from the bucket, with no `/` first: `exports/daily` |
| `region` | a region's name | Compulsory, always: scoot picks none. A store of your own has one too, often `us-east-1`, and may refuse another |
| `endpoint` | a URL | The address of a store that is not S3 itself: `https://` or `http://`, the host and, where it has one, the port, and nothing after them. The scheme says whether the connection is encrypted |
| `path_style` | `true`, `false` | Default `false`: the bucket is asked for at a host name of its own, `example-archive.store.example`, as S3 serves it. `true` asks for it in the URL's path, which most stores of your own need. Scoot never guesses it from `endpoint` |
| `access_key_id` | a key's id | Compulsory. Treated as a `user` is: a literal or a reference, and it may be printed |
| `secret_access_key` | `{env: NAME}` | Compulsory. A secret |
| `session_token` | `{env: NAME}` | For a temporary key. A secret |
| `trust_server_certificate` | `true`, `false` | Over HTTPS. `true` encrypts and checks no certificate |
| `host_name_in_certificate` | a name | Over HTTPS. The name the certificate must hold, where it is not the endpoint's host |
| `certificate` | a path ending `.pem` or `.der` | Over HTTPS. A CA file on scoot's machine, which replaces the system's CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | Over HTTPS. The lowest TLS version taken. Default 1.2 |

- **The keys in the source file are the only credential.** Scoot reads no AWS profile, no `AWS_…` variable, no single sign-on and no role of the machine it runs on, and no proxy from the environment. A source file with a wrong secret fails on a machine whose own profile would have worked.
- **Each of the two secrets is a reference to a variable.** `validate` refuses one written in the file. It also refuses a source without `region`, an `endpoint` that is not such a URL, a `bucket` with a `/` in it and a `root` that starts with one.
- **The four certificate keys mean what they mean for a SQL Server source** ([Encrypting a SQL Server connection](#encrypting-a-sql-server-connection)). `validate` refuses each of them under an `http://` endpoint, which has no certificate, and `trust_server_certificate: true` beside `host_name_in_certificate` or `certificate`. Without `endpoint` the connection is to S3 over HTTPS, and they apply.
- **`path_style: false` against a store that wants `true` fails,** and the message says so: the store's name for the bucket does not resolve, its certificate does not hold that name, or it answers with something that is not the bucket's listing.
- **A folder is only a part of a name.** A bucket has no folders, so a `root` that holds nothing and a `root` that was mistyped look the same: `doctor` passes on both, and a run finds no matching file. An object whose name ends in `/` stands for a folder and is no data file.
- **Each data file is fetched whole before any is read,** as for an `sftp` source. The fetch asks the store for the object by the ETag its listing gave, so an object replaced between the listing and the fetch fails the pipeline run as a file that changed while it was fetched. The ETag is kept with the loaded file, and an object whose ETag differs from the one kept is fetched and hashed like one whose size or time differs.
- **Scoot checks the bytes that arrive against the checksum the store holds** for the object, where it holds one of the whole object. An object uploaded in parts has none of its whole, and is not checked this way.
- **[`settled_for`](#a-file-still-being-written) only delays the load.** A bucket lists an object once its upload is whole, so there is no half-written file to wait out. `plan` and the run warn (`settled_for_no_effect`).

`scoot doctor` lists the root with the keys, without a run, and names the step that failed.

### Picking files by a pattern

```yaml
files: drop/**/{region}/sales-{month}.csv
except: ["**/sales-old*.csv"]
no_files: ok
```

The pattern is matched against the whole name under the root.

| Written | Matches |
|---|---|
| `*` | Any run of characters within one folder's or file's name, none included |
| `?` | One character, never a `/` |
| `**` | Any number of whole folders, none included. It stands between slashes or first, and a file's name follows it: `drop/**/*.csv` |
| `{month}` | A name part: as `*`, but at least one character. The text it matches is a value |
| `~` before `*`, `?`, `~`, `{` or `}` | That character itself. Before anything else a `~` is a `~` |

There is nothing else: no character classes, no list of alternatives and no regular expressions. In YAML, put a pattern in quotes when it starts with `*` or `{`.

- **A name part is a column of that name,** with no further line. It holds the text exactly as matched, as `nvarchar(450)`, and may be NULL by its definition. An entry under its name in `columns` gives it a type: see [File columns](#file-columns).
- **A name the list of loaded files cannot hold fails the pipeline run** before anything is read, and blocks `plan` (`invalid_file_name`): a matching file whose name under the root is over 450 characters, ends in a space, or is not valid UTF-8. Rename the file, or leave it out with `except`.
- **A name that fits in more than one way fails the pipeline run** and blocks `plan` (`ambiguous_file_name`), when the ways give a name part different texts. `sales-2026-10-north.csv` fits `sales-{month}-{region}.csv` as month `2026` and as month `2026-10`, and scoot picks neither. Write a tighter pattern, put the value in a folder's name, or leave the file out with `except`.
- **`except` is a list of patterns without name parts.** A file that fits one is not a matching file. So under `group_replace` a loaded file that `except` now leaves out leaves its group: its rows go from the target when the group is next read, and `plan` and the run warn first (`loaded_files_gone`).
- **A wildcard or a name part never matches a name or folder that starts with `.` or `~$`,** such as the lock file Excel leaves beside an open workbook. A pattern that writes those characters out picks one: `.archive/*.csv`.
- **No matching file fails the pipeline run** and blocks `plan` (`no_matching_file`): a mistyped pattern and a moved folder look the same as a quiet month. Where an empty folder is right, write `no_files: ok`, its one value. The pipeline run then succeeds, changes nothing and creates no target, whatever `allow_empty` says. A root or a folder that cannot be listed fails all the same, and so does a folder the pattern names before its first wildcard or name part that is not there (`source_metadata_failed`): `in/sales-*.csv` needs the folder `in`. An `s3` source cannot tell such a folder from an empty one, since a bucket has only names, and there it is `no_matching_file`, or a success under `no_files: ok`.
- **Files are read in the order of their names,** byte by byte, so a capital letter comes before a small one.
- **`validate` refuses** a pattern that starts with `/`, ends in `/` or holds a folder `..`, two name parts of one name whatever the case, two name parts with nothing between them, `**` beside other characters, and a name part in `except`.

### A file still being written

A supplier's upload can stall half way, and a file that is half there looks like a whole one. `settled_for` has a run leave a file until nothing has written to it for that long:

```yaml
files: in/orders-*.csv
format: csv
settled_for: 15m
```

- **A matching file is left for a later run until it has gone unmodified for the settling time,** under every strategy. Its age is counted from its modified time to the clock of the machine the run is on, taken once as the run starts. So a file dated ahead of that clock is left as well, until the clock has passed its date by the settling time.
- **It is written as whole numbers with their units,** `d`, `h`, `m` and `s`, the larger first: `90s`, `15m`, `1h30m`, `2d`. `validate` refuses anything else.
- **Where every matching file is too young the pipeline run succeeds and changes nothing.** That is not "no matching file", so it needs no `no_files: ok`.
- **A loaded file that is being written again is left too.** It is not compared with what was loaded, and stops no `append` pipeline, until it has settled.
- **Under `full`, and in a full refresh, the target is without the rows of a new file still settling** until a later run reads it.
- **A loaded file that is being written again holds what a run would replace.** Under `full`, and in a full refresh, that is the whole target: the run reads nothing and succeeds, since reading the others would replace every row without the rows that file gave. Under `group_replace` it is the file's group: no file of the group is read, its new files wait with it, and the other groups are read as ever. `plan` and the run warn with `held_while_settling`, naming the files that hold and counting those that wait, and a run reads the group, or every matching file, once they have gone unmodified for the settling time. A target that was dropped is held by nothing.
- **Under `group_replace` a new file still settling is no reason to read its group,** and a group that is read for another file is read without it, and again once it settles.
- **A file modified after the run listed it, and so not settled when it is read, fails the pipeline run** with the target untouched.
- **Without `settled_for` a run reads whatever is there.** It notices a file that changes while it reads it, and not one whose upload has stalled. A supplier who uploads under another name and then renames the file needs no settling time.
- **An [`ftp` source](#an-ftp-source) takes `settled_for` only where its server offers `MLSD`.** Any other server's listing does not say how old a file is, so `plan` blocks the pipeline and a run fails, with `settling_time_unknown`, before any file is fetched.

### File columns

What a file's name says, and which row of which file a row came from, are not in the rows. A file column holds it. Scoot adds none that you do not declare, and puts no load time and no run on a target's rows.

```yaml
files: "{region}/sales-{month}.csv"
format: csv
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
  source_file: {from: file_name}
  source_row: {from: row_number}
```

| File column | Declared by | Type |
|---|---|---|
| A name part | `{month}` in `files` | `nvarchar(450)`, exactly as matched, unless `columns` has an entry under its name |
| The file's name | An entry with `from: file_name` | `nvarchar(450)`, or any text type. The whole name under the root, with `/` between folders, as the list of loaded files has it |
| The row's number | An entry with `from: row_number` | `int`, or `bigint`. The record's place in its file from 1, the header not counted. Each file is numbered on its own |

`from: sheet_name` is for `format: excel`, and `validate` refuses it for any other format. It holds the name of the sheet the row was on, exactly as the workbook has it, as `nvarchar(31)` where its entry gives no type. In a workbook `from: row_number` is the row's own number on its sheet, as Excel shows it down the side: a title above the table and a row that was dropped are counted, so the numbers have gaps.

- **The entry of a name part takes `type`, `format` and `nullable`,** and no other key. The type is a text type; a whole number (`tinyint`, `smallint`, `int` or `bigint`), of digits alone, where `007` is 7; or `date`.
- **A `date` needs `format`,** one way the date is written in the name, in [the letters of `formats`](#how-a-columns-values-are-written) without a time. It may leave out the day, which is then the first of the month, or the day and the month, which is then 1 January: under `yyyy-MM`, `2026-11` is 2026-11-01. It is taken only as written there: ISO text beside it is not.
- **A name whose text does not fit fails the pipeline run** before anything is read, and blocks `plan` (`invalid_name_part`), naming the data file and the text. Every matching file is held to it, those already loaded included. Correct the name, or leave the file out with `except`.
- **An entry with `from` takes `type` and `nullable`,** and no other key. A file's name longer than its column fails the check before writing.
- **In the target** the data's columns come first, as listed, then the name parts in the pattern's order, and then the entries with `from`, as listed. Where an entry stands among the others changes nothing else. A file column may be NULL unless its entry says `nullable: false`.
- **The name must not be that of a column of the data.** `validate` refuses it where the pipeline lists both, and a file with a header of that name, listed or not, fails the pipeline run. Give the file column another name.
- **At least one column of the data is needed** beside them.
- **`clustered_index` may name any file column, and so may the `key` of a merge.** Of the file columns a `watermark` may name only a name part that is a date or a whole number. `group_by` may name any but the row's number, and a name part or the file's name there also [decides which files are read](#groups-of-files). `validate` refuses the rest.
- **`key: [source_file, source_row]`,** the file's name and the row's number, is a key for files that have none of their own. A changed file then replaces its rows by position: its third row takes the place of the third row it had, whatever order it is in. **The rows it no longer has stay in the target:** a file that comes again two rows shorter leaves its last two rows there. Where a corrected file must replace exactly its own rows, [`group_replace` by the file's name](#groups-of-files) is the strategy.
- **A file column added to an `append` pipeline later is NULL on the rows of loaded files,** and a changed pattern or `format` changes the value only for the files read from then on.

### Each file loads once

A folder that gains a file a day needs nothing declared: under `strategy: append` a pipeline run reads the matching files it has not loaded, and leaves the rest out. Scoot keeps a list of the loaded files of each target, with the SHA-256 of each file's bytes.

- **The name says which file it is, and the bytes whether it changed.** The name is the path under the root, compared exactly, case included. A matching file whose name is in the list, with the size and modified time it had when it was read, is a loaded file and is not opened.
- **A file whose size or modified time has moved is read once more, to hash it.** With the same bytes it is still a loaded file: nothing of it is loaded, and the list takes its new size and time. A file copied over itself or touched does not load twice.
- **A changed file stops an `append` pipeline** (`changed_file`) before its target is touched, and blocks `plan`: the rows of the old bytes are in the target, and an append cannot take them back. Nothing else of that run's files loads. Put back the bytes that were loaded, or run with `--full-refresh`.
- **A broken file need not stop the pipeline for ever.** `scoot files accept <pipeline> --file <name>` records it as loaded without loading it, and `scoot files forget` has a file loaded again. A run that reads every matching file reads an accepted one too. [Both, and what they leave in the target](operations.md#loaded-files-by-hand).
- **A new name is a new file,** also when its bytes are those of a loaded file. It is loaded, and the run warns with both names (`same_content_loaded`), unless the file has no rows. Two new files of one run with the same bytes are both loaded and warned of in the same way.
- **A loaded file that is gone from the source changes nothing.** Its rows and its place in the list stay, so a file put back does not load twice.
- **`full` reads every matching file on every run** and makes them the whole list. So does `--full-refresh` of an `append` or a `merge` pipeline: the target then holds the rows of the files that match now.
- **A run with nothing new succeeds, changes nothing and creates no target.** Its closing line says that the matching files are loaded already, or how many are [still settling](#a-file-still-being-written). `no_files: ok` is only for the case where nothing matches at all.
- **A new column does not read loaded files again.** It is added to the target, and their rows stay NULL there: `plan` and the run warn (`loaded_files_lack_column`). `--reread` fills them under `merge` and `group_replace`, and `--full-refresh` under `append`.
- **Another `format`, block or `columns` counts for the files read from then on.** Loaded files keep the rows they were read with, and the next run warns once (`reading_changed`). Another `files` pattern, or another name for the source, changes nothing of what is loaded.
- **The files may move.** After the source's kind, host or root changes the next run warns (`root_moved`) and hashes every matching file once: under the same names they are still loaded files. Under `append` a loaded file that has another name after the move stops the run (`loaded_file_renamed`). [What to do then](operations.md#file-sources).
- **A full refresh loses the rows of files that are gone.** `plan` and the run warn first, with the files and their rows (`loaded_files_gone`).
- **The list is never cut short.** It has no age limit and no size limit, and the retention period of the run record does not touch it.
- **A file that changes while scoot reads it fails the pipeline run** with the target untouched: its size and modified time must be the same after the read as before the hash. Run again once the file is whole.

### A merge over data files

`strategy: merge` with a `key` reads the matching files that are not loaded files, as `append` does, and it reads a changed file again, whole. Each row replaces the target's row of its key, so a corrected file corrects its rows.

**If two files may hold the same key, declare `duplicate_keys: newest` and a `watermark` from the start.** Without them one key in two files of one run fails the run. A pipeline that gets one file a day never meets that, and then a first load of a backlog, a run after some days without one, or a `--reread` reads many files at once and fails, though every daily run succeeds. The example declares both, with the day in the file's name as the watermark.

```yaml
source: sales_share
files: 'in/customers-{day}.csv'
format: csv
target: stg.customers
strategy: merge
key: [customer_no]
watermark: day
duplicate_keys: newest
columns:
  customer_no: nvarchar(20)
  name: nvarchar(200)
  day: {type: date, format: yyyy-MM-dd}
```

- **A changed file is read again whole,** with the new files of the run. The closing line counts changed files apart from new ones. A row the file no longer has stays in the target, with no warning: a merge deletes nothing but the rows it replaces.
- **Without `duplicate_keys: newest` the later read wins.** A changed file read again, or an old file that arrives late, puts its values over newer ones. `plan` and the run warn when a changed file is read again (`changed_file_read_again`), and the closing line says so too. And one key on two rows of one run's files fails the run, as for any merge: the message names the files the rows came from.
- **`watermark` says how old a row is, and nothing else.** It is a column of the data, or a name part that is a date or a whole number; it holds a whole or exact number, a date, or a date and time without a time zone. Loaded files already limit what is read, so it starts no read: no value of it is recorded, `status` shows none, `overlap` is refused, and `--sweep` has no effect.
- **Under `duplicate_keys: newest` a row from a data file never replaces a newer one.** Of the rows of one key in a run's files the one with the greatest watermark is loaded; two that tie for it fail the run. A row is left out when the target's row of its key has a greater value, and a row with an equal value replaces it, so a corrected file still corrects its own rows. The closing line counts the rows left out, those the target has a newer row of apart from the others. A row with no watermark value, or a date more than a day ahead of scoot's clock, fails the check, as for any merge that keeps the newest row. A date that comes from the file's name or the sheet's is the exception: a file named for a day still to come, a forecast or a period's end, loads, and its rows are the newest of their keys until a file of an equal or a later date has them. So a year mistyped in a file's name, `2062` say, keeps its rows as the newest of their keys until then.
- **Parquet files merge as CSV files do.** A watermark that is a column of a Parquet file needs no entry under `columns`: its type is the file's, and it must land as one of the types above.
- **One customer in each of 36 monthly files is ordinary.** With the month in the file's name as the watermark, the files may arrive in any order and the target ends with the newest row of each customer.

### Groups of files

January comes as two files, the second a day after the first. A run that read only the second would replace January with half of itself. So under `strategy: group_replace` a pipeline run reads whole groups of files:

```yaml
files: sales-{month}_*.csv
format: csv
strategy: group_replace
group_by: [month]
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
```

- **When one file of a group is new or changed, every matching file of that group is read again,** and the group's rows in the target are replaced. Loaded files of other groups are left out and not opened. A run with nothing new and nothing changed reads nothing.
- **The grouping columns that come from the file's name say which group a file is in:** a name part of `files`, or an entry with `from: file_name`. The type counts, so under `int` the files of `7` and `007` are one group, and text is compared as the target's database compares it: where case does not count there, `North` and `north` are one group.
- **With no such column in `group_by`, every matching file is one group.** All of them are read when one is new or changed. Scoot cannot know what a column of the data, a sheet's name or a row's number holds before it reads the file, so those never decide what is read. For a folder that keeps years of files, put the period in the pattern and group by it.
- **Group by the file's name to have a corrected file replace its own rows and no others:** `source_file: {from: file_name}` and `group_by: [source_file]`.
- **With every grouping column from the file's name, a group becomes exactly what its files hold.** A file corrected to hold no row, only its header, takes its old rows out of the target: its name says which group they are in. The same commit records the file as loaded with 0 rows. An empty file delivered by mistake does that too, and the closing line counts the rows deleted. A CSV file with no byte in it fails the pipeline run instead, unless the pipeline declares that its files have no header.
- **With any other column in `group_by`,** a column of the data or the sheet's name, what is replaced is each group present in what was read, as for [any group replace](#strategies). The rows of a value the files no longer hold stay, with no warning. A loaded file that gave rows and holds none now brings no group, and scoot cannot know which groups its old rows are in: they stay, and `plan` and the run warn with the file's name (`loaded_files_empty`). `--full-refresh` takes them out, unless no matching file holds a row: it fails on an empty extract.
- **A loaded file gone from the source leaves its group when the group is read again.** Until then its rows stay. When another file of the group is new or changed, the group becomes the files that match now, and the gone file leaves the list of loaded files in the same commit. `plan` and the run warn first (`loaded_files_gone`), with the number of files and of the rows they gave. So a supplier's folder that is emptied after each delivery does not suit a group that arrives in parts.
- **An accepted file is read when its group is read again,** because it may stand for rows the target holds. `plan` and the run warn first (`accepted_files_read`). One that still cannot be read fails the pipeline run with the target untouched.
- **After a change of the file pattern,** a loaded file whose name the new pattern does not read is in no group scoot can tell when a name part is in `group_by`. Its record stays in the list and there is no warning, also when a file under the new pattern replaces its rows. [`scoot files forget`](operations.md#loaded-files-by-hand) takes it out.

### How a CSV file is read

Nothing is guessed from the file. How it is split into records and fields is what [the csv block](#the-csv-block) says, or that block's defaults; every field is then read as text, and scoot converts each to its column's type by the rules below. This is what a column takes with nothing more declared; anything else needs a key ([below](#how-a-columns-values-are-written)).

| A column of type | Takes |
|---|---|
| `char`, `varchar`, `nchar`, `nvarchar` | The text as written, spaces kept. One longer than the type fails |
| `tinyint`, `smallint`, `int`, `bigint`, `decimal`, `numeric`, `money`, `smallmoney`, `float`, `real` | Digits, a `-` or `+` before them, one `.` as the decimal mark, and an exponent: `-1204.5`, `.5`, `1.5E-7`. A space may follow the sign. Nothing else without a key: no thousands mark, no currency sign, no brackets, no `%` |
| `date`, `datetime2(n)`, `datetime`, `smalldatetime`, `time(n)` | ISO text: `2026-12-27`, `2026-12-27 14:05:00`, with a `T` in place of the space if you like, and `14:05`. A closing `Z` is allowed and changes nothing. A time zone offset is refused |
| `bit` | `true`, `false`, `yes`, `no`, `y`, `n`, `1` or `0`, in any case |
| `uniqueidentifier` | Text in the form `8-4-4-4-12`, in either case and without braces: `0f8fad5b-d9cb-469f-a165-70867728950e` |

- **An empty value with no quotes is NULL.** A quoted empty value, or one of spaces only, is empty text in a text column and NULL in any other.
- **A number, a date and a yes or no ignore the spaces around them.** Text does not.
- **A decimal with more places than its column rounds half away from zero.** A whole-number column takes only a whole value: `1.0` and `1E3` fit, `1.6` does not. A value out of the type's range fails.
- **A `date` column drops a time,** a `time` column refuses a date, and a fraction of a second is read to seven digits and kept to six.
- **A value that does not fit fails the pipeline run,** and the target is left untouched ([below](#the-report-of-values-that-do-not-fit)).

### The csv block

```yaml
source: sales_share
files: exports/orders-*.csv.gz
format: csv
csv:
  delimiter: ";"
  skip_rows: 2
  encoding: latin-1
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", header: ["Net*", "Total ?"]}
  memo: {type: nvarchar(200), column: 7}
  discount: {type: int, optional: true}
```

These keys say how a file is split into records and fields. Each has a fixed default, so one left out is not a guess. The block also takes the keys of how values are written that hold for every column, and `null_words` ([below](#how-a-columns-values-are-written)).

| Key | Default | Rule |
|---|---|---|
| `delimiter` | `,` | One character, or the word `tab` |
| `quote` | `"` | One ASCII character, or the word `none` where a quote is a character like any other |
| `escape` | the quote, doubled | What stands before a quote that is part of a quoted value: one ASCII character, such as `"\\"` |
| `header_rows` | `1` | `1`, or `0` for a file with no header. A header is never several rows |
| `skip_rows` | `0` | How many lines stand above the header. A blank one counts, and a quote in one means nothing |
| `encoding` | `utf-8` | `utf-8`, `utf-16`, `latin-1` or `windows-1252`, which is what Excel on Windows saves a CSV file in. Any other is refused |

There is no key for comments, for the longest line or for trimming. A file whose name ends in `.gz` or `.zst`, in any case, is decompressed as it is read.

#### Finding a column in a CSV file

| Key of an entry | Rule |
|---|---|
| `header` | What the column's header reads, where that is not its name: a text, a pattern, or a list of either. `*` is any run of characters, `?` is one, and `~` before `*`, `?` or `~` makes it that character. Case, spaces, line breaks, `-` and `/` count for as little as they do in a name |
| `column` | The column's place in the file, from 1. Beside a header, both must hold |
| `optional` | `true`: a file may lack the column, which is then NULL |

- **`column` says which of two columns of one name is meant,** and reads a column that has no header. Where the column at that place has another header, the pipeline run fails.
- **With `header_rows: 0` every entry of a column of the data needs `column`,** and none may give `header`.
- **`optional` covers a column that is not there,** not one that has moved: a header found at another place than `column` says fails all the same.

#### Files that are odd, and files that fail

These are read:

- a byte-order mark, which is dropped;
- lines that end in LF or in CRLF, and any line break, delimiter or doubled quote inside quotes;
- blank lines, which are passed over and not counted as records. In a file of one column a line with no value is a blank line; write `""` for an empty text;
- empty fields past the last header, which are passed over;
- spaces around a quoted value, however many, which are not part of it. Spaces in a value with no quotes are;
- a header and no rows, which is a good file of no rows. So is a file of no bytes under `header_rows: 0`.

These fail the pipeline run with the target untouched. The error names the data file and, where the fault is in one, the record, counted from 1 below the header:

- a record with more or fewer fields than the header, or than the first record where there is no header;
- a quote that is never closed, and text after a closing quote;
- a byte that is not in the declared encoding, also in a column you do not load. Latin-1 has nothing at `0x80` to `0x9f`, so under `encoding: latin-1` a file in Windows-1252 fails at its first euro sign or curly quote, and the message names `encoding: windows-1252`, which reads those bytes. Windows-1252 itself gives no character to five bytes, `0x81`, `0x8d`, `0x8f`, `0x90` and `0x9d`, and a file that holds one fails;
- a file that mixes LF and CRLF outside quotes;
- a UTF-16 file with the high byte of each character first (big-endian) and no byte-order mark. With the mark it is read;
- a file of no bytes that should have a header, and one with fewer lines than `skip_rows`;
- a compressed file that is damaged or cut short;
- a record of more than 2,000,000 bytes, its line break counted. A quote that is never closed makes the rest of the file one record, and fails so in a large file.

No key drops, pads or sets aside such a record. A CSV file with no compression that was cut short at the end of a line cannot be told from a whole one.

### How a column's values are written

A file that writes `1.204,50`, `(9.00)`, `03/04/2026` or `J` says so in the pipeline, on the column or once for every column in the `csv` block. Scoot never takes such a value unasked: `1,200` is 1.2 in half of Europe.

```yaml
csv:
  decimal_mark: ","
  thousands_mark: "."
  formats: [d/M/yyyy, "d/M/yyyy H:mm"]
  null_words: ["-", n/a]
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", negative: [brackets], symbols: ["£"]}
  discount: {type: "decimal(9,4)", percent: true}
  ordered_on: date
  paid: {type: bit, yes: [J, ja], no: [N, nein]}
  worked: {type: "decimal(9,2)", duration: hours}
```

| Key | On a column of | Meaning |
|---|---|---|
| `decimal_mark` | a number | The one character before the fraction, in place of `.` |
| `thousands_mark` | a number | The one character between groups of three digits. It is taken only between groups of three, and grouped digits do not start with a `0`: `1,20` and `0,123` fail. `" "` is also the no-break and the narrow no-break space |
| `negative` | a number | A list of `brackets`, for `(9.00)`, and `trailing_minus`, for `9.00-`. A leading `-` is always taken |
| `symbols` | a number | A list of texts, such as `"£"` or `USD`, one of which is removed from either end, inside or outside the sign or the brackets: `-£5.00`, `£-5.00`, `(£5.00)` and `5.00 USD`. One that is not listed is never removed |
| `percent: true` | a number | `15%` is 0.15, and `0.15` is still 0.15 |
| `duration` | a number | `hours`, `minutes`, `seconds` or `days`. The text is read as `h:mm` or `h:mm:ss`, with a leading `-` and a fraction of a second allowed, and lands in that unit: `36:30` is 36.5 hours. A whole-number column takes only a whole number of the unit. Such a column takes no plain number and none of the keys above |
| `formats` | a date or a time | A list of the ways the value is written besides ISO text, in the letters of T-SQL's `FORMAT()` (below) |
| `yes`, `no` | `bit` | The words for each, in any case. Given together, they replace the whole set, `1` and `0` included, and share no word |
| `null_words` | the `csv` or `excel` block only | Texts that are NULL in every column, matched before anything else, with the spaces around them ignored and in any case. Not empty text, which is NULL already |

- **`decimal_mark`, `thousands_mark`, `negative`, `symbols` and `formats` may be given in the `csv` block, or in the `excel` block of a pipeline that reads workbooks,** for every column whose type takes them. A column's own key replaces the block's and does not add to it: `symbols: []` on a column takes none. A format with no date is passed over by a date column, and one with a date by a `time` column.
- **In a number a space may stand between any two of its pieces** (sign, bracket, symbol, percent sign, digits) and never inside the digits: `£ 124.00`, `15 %` and `( 5.00 )` fit where their keys are declared.
- **The letters of a format** are `d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt` and `f` to `fffffff`. `d`, `M`, `H`, `h`, `m` and `s` take one digit or two, and the doubled letters exactly two. `yy` is 20xx from 00 to 49 and 19xx from 50 to 99. `MMM`, `MMMM`, `ddd`, `dddd` and `tt` are English and ignore case; `MMM` is the three letters only, so `Sept` fails, and a weekday's name must agree with the date. `h` goes with `tt`, and `H` is the hour of 24. Any other text stands for itself, and letters go in quotes or after a backslash: `yyyy-MM-dd'T'HH:mm`.
- **A value that fits two formats with different results fails.** The order of the list never decides: under `[d/M/yyyy, M/d/yyyy]`, `27/12/2026` loads and `03/04/2026` fails. ISO text is always taken beside the formats, and counts as one of them.
- **`validate` refuses** a key on a column whose type cannot take it; a mark of more or less than one character; a `thousands_mark` equal to the decimal mark; `symbols: ["%"]`, for which there is `percent: true`; `yes` without `no`, or a word in both; an empty null word; and a format with a letter that is not known, with a time zone offset (`z`, `K`), with two runs of digits and nothing between them where the first may be one digit or two (`Hmm`, `dMyyyy`), or with part of a date and not its day, month and year (`MMM yyyy`): scoot invents no day.

### How a workbook is read

`format: excel` reads a sheet table from each `.xlsx` or `.xlsm` workbook: a header and the rows of data below it, wherever on the sheet they start. The `excel` block says which sheet or sheets, where on them to look, how deep the header is, and which rows are data. A workbook is laid out for a person, so scoot takes nothing for a row of data unasked.

```yaml
source: sales_share
files: branch-sales-*.xlsx
format: excel
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["-", "#N/A"]
columns:
  order_no: nvarchar(20)
  order_date: date
  channel: {type: nvarchar(20), optional: true}
  units: int
  net_sales: "decimal(18,2)"
target: staging.branch_sales
strategy: append
```

| Key of `excel` | Meaning |
|---|---|
| `sheet` | A sheet's name, or a pattern that exactly one sheet fits. Without it the sheet read is the one sheet of cells that is not hidden; hidden sheets are not counted, as a pattern does not count them. A workbook whose only sheet of cells is hidden reads that one. Two or more in sight, or none in sight and two or more hidden, fail the read: name the sheet |
| `sheets` | A pattern: every sheet that fits it is read, each as a sheet table of the same columns, and their rows are one file's. It may hold name parts, as `Budget - {department}`. Not with `sheet` |
| `excel_table` | The name of an Excel table (one made with Insert, Table): its cells are where scoot looks. The name is one in its whole workbook, so it says the sheet too, and `sheet` and `sheets` are not given with it |
| `named_range` | A defined name of the workbook: the cells it refers to are where scoot looks. It must refer to one block of one sheet's cells |
| `range` | Where on the sheet scoot looks: columns, as `B:J`, rows, as `4:20`, or cells, as `B4:J20`. At most one of `excel_table`, `named_range` and `range` is given |
| `password` | The password of an encrypted workbook, only ever as `{env: NAME}`. See [an encrypted workbook](#an-encrypted-workbook) |
| `header_rows` | How many rows the header is: 1 unless given, up to 10. `0` says the sheet table has no header, and every column is found by `column:` |
| `every_row_has` | Compulsory: a list of columns that every row of data holds. A row below the header with one of them blank fails the pipeline run, by its row number and the column, unless `drop_rows` drops it. An optional column cannot be listed |
| `drop_rows` | A list of texts. A row with a cell that reads like one is dropped, whichever column the cell is in, listed or not |
| `ends_at` | A text. The first row below the header with a cell that reads like it ends the table: that row and all below are not read. A sheet that never holds it fails the pipeline run |
| `ends_at_blank_row: true` | The table ends at the first blank row below a row of data. Not with `ends_at`. With neither, the table runs to the sheet's last row |
| `null_words`, `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `formats` | As in the `csv` block ([above](#how-a-columns-values-are-written)) |
| `short_date` | How a text column shows a cell under Excel's short date, written in the letters of `formats` with a day, a month and a year and no time: `dd/MM/yyyy`. See [the number as shown](#the-number-as-shown) |

| Key of a column | Meaning |
|---|---|
| `header` | The column's header where it is not the column's name: a text, a pattern in Excel's wildcards, or a list of them for a header that changes from file to file |
| `column` | The column's letter on the sheet, as Excel names it: `H`, `AB`. With `header`, or the column's name, both must hold, which tells two columns of one header apart. On a column whose header cell is empty, or under `header_rows: 0`, the letter alone finds it |
| `optional: true` | A workbook whose header lacks the column still loads, and the column is NULL for its rows |
| `fill_down: true` | A blank cell takes the value of the nearest row of data above it that has one, as a sheet that writes a group's name once is read. A new value in a column clears those filled down to its right on the sheet: where a row starts a new region and its depot is blank, the depot is NULL and not the last region's |
| `heading_in` | The column is no cell of its row: it is the heading above the row's block. A heading is a row whose only filled cell, among the listed columns, is in the column named here. With `like`, only a text that fits that pattern is a heading. Without it every such row is one, a row of data that lost its other cells too: it is counted as a heading and `every_row_has` is never asked of it, so give `like` wherever the headings have a shape |
| `right_of` | The column is no cell of its row: it is the first filled cell to the right of the cell that reads like this text, in a row above the header. Every row of the sheet takes it |
| `serials: false` | On a date or a time: no stored number of the column is a date serial, so a number is read only as digits under `formats`, or fails |
| `short_date` | On a text column: the same as the block's, which it replaces for this column |

- **A text of `sheet`, `drop_rows` and `ends_at` is written in Excel's wildcards:** `*` is any run of characters, `?` is one, and `~` before either makes it that character. It must fit the whole of a cell's text or a sheet's name. Case does not count, nor the spaces around the text, and a run of spaces inside it is one space. So `Total` drops a row with a cell that reads `Total` and keeps an item called `Total Clean degreaser`, which `Total *` would drop.
- **A sheet named exactly is read even when hidden.** A pattern passes over hidden sheets, chart sheets and macro sheets, and must fit exactly one of the rest: none or two fails the pipeline run, listing the workbook's sheets. Naming a chart sheet or a macro sheet fails as not a sheet a pipeline can read.
- **The header is the first row that holds every listed column that is not optional,** each found by its header's name as [a CSV column is](#files). Rows above it, titles and notes, are passed over. Where no row holds them all, the pipeline run fails, naming the columns that are lost and the row nearest to a header. A header cell that holds a number, as a year or a date over its column does, is read as the cell shows it ([the number as shown](#the-number-as-shown)): `2026`, `Nov-26`, `Mon`. A cell scoot does not show, an error and a boolean are no header. Where every column is found by its letter alone no row can be told to be the header, and `validate` asks for a header on one of them or for `header_rows: 0`.
- **A header over several rows is read as one text for each column,** its rows joined top to bottom with ` / ` between them: `Year to date / Actual / £000`. A merged cell counts for every column it covers, once, and an empty cell adds nothing, so a column whose header is one cell merged down three rows is found by that cell's text alone. Write the joined text in `header`, with wildcards for what changes: `"* 20?? / Actual / £000"`. The header is `header_rows` rows together that hold every listed column, and where rows just below would do as well the lowest such rows are taken, so a title that repeats the header's top row is not mistaken for it. Scoot reads the sheet's merged cells in a pass of its own before the rows, only when `header_rows` is above 1.
- **`excel_table`, `named_range` and `range` narrow where scoot looks.** The header is still found, rows are still dropped by `drop_rows` and the table still ends by `ends_at`, inside those cells; a cell outside them is not there. One row is left out unasked: the totals row of an Excel table read by `excel_table`, which the workbook itself marks and Excel does not treat as data. It is counted as a dropped row under the rule `totals_row`. The same cells read by `range` or `named_range` have no totals row, since nothing says which row is one: drop it there by name. A `column:` letter is the sheet's own, not counted from the range's first column, and one outside the range fails. A named range that is local to a sheet is found when `sheet` names that sheet, or when the workbook holds one name of it.
- **Several tables on one sheet load as several pipelines,** each with its own `range`, Excel table or named range, and its own target.
- **Every workbook must satisfy the sheet rule on its own.** A workbook with no sheet that `sheets` fits fails the pipeline run by name, listing its sheets, as one does where `sheet` fits none or two. `sheets` passes over hidden sheets, chart sheets and macro sheets, and a sheet it fits must hold the table: each needs its header.
- **A name part of `sheets` is a column,** declared as [a name part of `files`](#file-columns) is: `nvarchar(450)` unless its entry gives a `type`, a `format` for a date and `nullable`. It stands in the target after the name parts of `files`. It is a row's, not a file's, so it never decides which files a `group_replace` reads. One name is used in `files` or in `sheets`, not both, and `sheet` takes no name part. A sheet's name that fits the pattern two ways fails, naming both readings.
- **A heading row is dropped unasked** and counted under `heading`. The heading above the first block may stand above the header. Rows take the heading nearest above them, and rows above the first heading take NULL. `fill_down` takes its value only from a row of data, never from a row that was dropped.
- **A rule about a sheet's rows looks at their cells,** so `every_row_has` and `heading_in` name columns found in the row: no file column, no name part, and no column of `heading_in` or `right_of`. `validate` says which it was. A `right_of` label that no row above the header holds fails the pipeline run.
- **Blank rows are dropped unasked, and so is the header where it is repeated,** as a sheet laid out for printing repeats it. A row is blank when every listed column is blank in it, and a cell is blank when it is not there or holds empty text or only spaces. A note beside the table does not make a blank row a row of data.
- **A row can take the name of its sheet and its own row number on it,** as [file columns](#file-columns): an entry with `from: sheet_name` or `from: row_number`. A header of the sheet that is the name of a file column of the pipeline fails the pipeline run.
- **A hidden row, a row a filter has hidden and a hidden column are loaded.** How a sheet is shown is not what it holds. [`scoot preview`](#preview-a-workbook) says which were.
- **The rows dropped are counted** on each file's log line, in all and for each rule: `blank`, `repeated_header`, `heading` where a column has `heading_in`, `drop_rows: <text>` for each text, and `totals_row` where an Excel table has a totals row. Rows above the header and below the table's end are not counted, and the counts of a workbook's sheets are added together.

A cell holds a stored value of a kind, and scoot converts that, not what the cell shows:

| A cell that holds | Loads as |
|---|---|
| Text | The text, converted as a CSV field of the same text is, by the same keys. In a text column the spaces around it are dropped |
| A number, in a number column | The number, as Excel would show it in full: its first 15 significant digits. A whole-number or `decimal` column refuses a number of 16 digits or more, which Excel itself cannot hold |
| A number, in a date or time column | A date serial, counted in the workbook's own date system, 1900 or 1904. Day 0 and day 60 of the 1900 system, which are no dates, fail. `serials: false` turns this off. A number of digits that fits one of the column's `formats`, such as `20261227` under `yyyyMMdd`, is read that way, and a number that is both a serial and such digits, with different results, fails |
| A number, in a column with `duration` | The stored fraction of a day in the column's unit, where the cell has a time format such as `[h]:mm`. Any other number fails |
| A number, in a `bit` column | 1 or 0, nothing else |
| A number, in a text column | [The number as shown](#the-number-as-shown): the text the number makes under its cell's number format, such as `0010442` for 10442 under `0000000` |
| TRUE or FALSE | A `bit`, or the text `TRUE` or `FALSE` in a text column. It fails in any other |
| A date written as ISO text by a strict workbook | A date or a time. In a text column, the date as its cell's number format shows it |
| An error, such as `#N/A` | A failure, unless the error is one of `null_words`, where it is NULL |
| A formula | The value Excel saved with it, as any other cell. A formula with no saved value fails: open the workbook in Excel and save it |
| Nothing | NULL |

- **A null word is matched against a number as its plain digits,** so `null_words: ["0"]` makes a stored 0 NULL in every column. It is never matched against the number as shown: a 0 that an accounting format shows as `-` loads as the text `-` in a text column, and is not NULL where `-` is a null word. The words are the whole block's, and no column has null words of its own.
- **A file that is no workbook fails the pipeline run,** and so does one that is cut short and an `.xls` or `.xlsb` file, each by name. The target is untouched.

#### An encrypted workbook

A workbook that asks for a password when it is opened is encrypted. Give the password in the `excel` block, as a reference to an environment variable:

```yaml
# pipelines/people/payroll.yaml
source: people_share
files: payroll-{month}-protected.xlsx
format: excel
excel:
  password: {env: PAYROLL_WORKBOOK_PASSWORD}
  every_row_has: [emp_no]
  drop_rows: [Total]
```

```
export PAYROLL_WORKBOOK_PASSWORD='Harbour-Lane-26'
```

- **The password is a secret, like a source's.** A literal is refused. `scoot validate` lists the variable with the project's others, `scoot doctor` checks that it is set (`env_var_set`), and its value is replaced with `***` in everything scoot prints. It is never written to scoot's records.
- **The value is used to the byte.** A space or a line break at its end is part of the password, and the workbook then does not open. A secret read from a mounted file often ends in a line break: take it off where the variable is set.
- **A run refuses the variable unset or empty before it reads anything,** as it does a source's: `the environment variable PAYROLL_WORKBOOK_PASSWORD must be set and not empty`. Only a selected pipeline's variable is needed.
- **One password opens every workbook of the file set.** A workbook it does not open fails the pipeline run.
- **A workbook that is not encrypted is read as it is,** with a password declared or without.
- **With no `password`, scoot tries the fixed password Excel itself uses** for a workbook that is encrypted and opens without a prompt, which is what protecting a workbook's structure can leave. Such a workbook needs no key. A declared password that does not open a workbook is followed by that fixed password before the run fails, so a file set under one `password` may hold such a workbook too.
- **Both of Excel's schemes are read:** the one Excel 2007 writes and the one every later Excel writes, Excel for Mac included. The workbook is decrypted in memory and never written to disk, so an encrypted workbook takes about twice its size in memory. One over 1 GiB is refused. **Its rows are not written to disk either:** a pipeline that declares `excel.password` is run, previewed and drafted with nothing spilled to `SCOOT_TEMP_DIR`, so its rows must fit in memory with the load, and a pipeline run they do not fit in fails with `extract_failed`, or at the stage that ran out, with a message that says to raise `SCOOT_MEMORY_LIMIT`. What the operating system writes to its swap is outside scoot. A pipeline that declares no `password` and whose workbook opens with Excel's fixed one is run as any other: its rows may be spilled.
- **Protecting a sheet or a workbook's structure is not encryption** where the workbook still opens without a password: it is read like any other.

A workbook that does not open fails the pipeline run with `extract_failed`, and the target is untouched. There are four ways, each with its own sentence after the data file's name:

| What is wrong | The failure says |
|---|---|
| The pipeline declares no password | `the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}` |
| The password is not the workbook's, or the variable's value ends in a line break or a space, as a secret mounted from a file often does | `the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it` |
| The workbook is encrypted some way scoot does not read, such as rights management or the RC4 of old Office versions | `the workbook is encrypted by a scheme scoot does not read:` and the scheme's name |
| The file is damaged or cut short | `the encrypted workbook is damaged, in` the place, and what was found there |

`scoot preview` reports each of the four in the same words, and opens a workbook with the same password, also where the pipeline declares no columns yet.

#### The number as shown

A text column loads, from a cell that holds a number, the text the number makes under the cell's number format. Excel has no single answer for what a cell shows: the same workbook shows `12/27/2026` on one machine and `27/12/2026` on another. Scoot renders the number itself, one fixed way, so a pipeline run loads the same text wherever it runs, and it fails where the workbook leaves the reading to the machine that opens it.

| The cell's number format | A text column loads |
|---|---|
| A format with a code, such as `0000000`, `#,##0.00` or `d mmm yyyy` | The number as the code is written, with `.` and `,` as the code has them and month and weekday names in English: `0010442`, `1,200.50`, `2 Nov 2026` |
| General, or none | The stored number in plain digits, at its first 15 significant digits, whatever the column's width: `9312350001234`, where a narrow cell shows `9.31235E+12`. An exponent appears only for a number of more than 20 digits before or after the point |
| Excel's short date, the built-in formats 14 and 22 | A failure that names the cell, until `short_date` says how the date is written. Format 14 is then shown as `short_date`, and format 22 as that date, a space and the time as `H:mm` |
| Excel's long date or time, a format with the tag `[$-F800]` or `[$-F400]` | A failure that names the cell, with `short_date` or without |
| A format scoot cannot show exactly | A failure that names the cell and the format: a fraction (`# ?/?`), a `[DBNum]` format, an era year, a month or weekday name under a tag of a language other than English, and a built-in format that Excel shows by the viewer's language or currency (ids 5 to 8, 27 to 36, 42, 44 and 50 to 58) |

```yaml
excel:
  every_row_has: [order_no]
  short_date: dd/MM/yyyy
columns:
  order_no: nvarchar(10)                               # 10442 under 0000000 loads as 0010442
  raised: nvarchar(10)                                 # a short date loads as 02/11/2026
  logged: {type: nvarchar(20), short_date: d.M.yyyy}   # this column's own: 2.11.2026 12:00
  despatched: date                                     # a date column takes the cell whatever its format
```

- **A date column takes the cell whatever its format,** and a number column the stored number. `short_date` is for a column you want as text. Only a text column takes it, and `validate` refuses it on any other, on a CSV column, and where it holds a time or lacks a day, a month or a year.
- **A format the workbook defines itself is shown as its code is written,** even when the code is the one a built-in format has: a custom `mm-dd-yy` loads `11-02-26`. Only the built-in formats 14 and 22 are the short date of whoever opens the workbook.
- **Padding and fill show nothing, and the text is trimmed.** The `_` and `*` of an accounting format add no character, so a cell that shows ` $1 ` loads `$1`.
- **A format that hides the value loads empty text,** not NULL: a zero under `0;;;@`.
- **A negative number that rounds to zero keeps its sign,** `-0.00`, and serial 60 of the 1900 date system shows `29/02/1900` under a date format. A negative number under a date format fails, where Excel shows `########`.
- **None of this has been compared with Excel itself yet:** the texts scoot is held to are Excel's as the authors of another library recorded them, and cases worked out by hand from the rules. [What is tested](operations.md#what-is-tested-of-file-sources). Look at a column of an unusual format with `scoot preview` before you rely on it.
- **Only a number is shown through its format.** A cell of text loads its text, and TRUE or FALSE loads as that word.
- **The texts of `drop_rows`, `ends_at`, `like` and `right_of` are matched against a cell of text, and against a boolean and an error as shown** (`TRUE`, `#N/A`), as a null word is, so `drop_rows: ["#N/A"]` drops a row that holds that error. They are not matched against a number or a date, which is not read as its cell shows it.
- **[`scoot preview`](#preview-a-workbook) shows each number as a run would load it,** and marks a cell under Excel's short date, long date or time.

### The report of values that do not fit

A pipeline run converts every column of every file of the file set before it fails, so one run tells you all of it. For each column it gives how many values did not fit and the first five in the order of the files, each by its data file, its record, the value and the reason. Records are counted from 1 below each file's header, or from the file's first record under `header_rows: 0`.

```
3 values of the 2 data files read do not fit the types their columns declare. net: 2 values do not fit decimal(18,2). sales-11.csv, record 42: "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ",". sales-12.csv, record 7: "(9.00)" is in brackets; declare negative: [brackets]. ordered_on: 1 value does not fit date. sales-11.csv, record 3: "03/04/2026" is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are; declare formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"].
```

- **Where a key would have made the value fit, the message names it,** after `declare`. Scoot finds it by reading the value again with the key, so a key is named only when it works. Where two would, both are named with `or` between them, and which is right is yours to say: `03/04/2026` is a day in March or in April.
- **A value longer than its column, or outside its type's range, is reported here** with the rest, and so is a NULL in a column declared `nullable: false`: an empty value, a null word, a value of spaces, or every record of a file that lacks the column where it is `optional`. The check before writing cannot name a record, so these are found while the file is read.

A value of a workbook is named by its data file, its sheet and its cell: `branch-sales-11.xlsx, sheet "Sales Nov-26", H42: "five" is not a number`. A row without a column of `every_row_has` is named by its row number and the column only, the first five of them, since such a row is often a total.

The error holds values from the file, so do not paste it into a tracker when the file's data is not yours to share.

### Preview a workbook

`scoot preview <pipeline>` goes through a workbook's sheets row by row and says what became of each row, before you load anything. It reads the newest matching workbook, or the one `--file` names as scoot lists it under the root, from its fetched copy where the source is remote. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview branch_sales
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

  COLUMN      DECLARED       LANDS AS
  region      nvarchar(20)   nvarchar(20)
  order_no    nvarchar(20)   nvarchar(20)
  order_date  date           date
  units       int            int
  net_sales   decimal(18,2)  decimal(18,2)
  source_row  -              int            from the file: the row's number on its sheet

Sheet "Sales Nov-26": 3 rows of data read. The header is row 3. The table ends after row 10, at the text of ends_at.
Rows dropped, by rule: blank 1, heading 2, drop_rows: Total * 1.

  Where its columns are:
    region      -  -             the heading above, in order_no
    order_no    A  "Order No"
    order_date  B  "Order Date"
    units       C  "Units"
    net_sales   D  "Net Sales"
  Headed and not loaded: "Buyer's note" (E).
  Hidden in the workbook, and loaded as any other: row 6.

  Row by row, each value as the sheet stores it and as it becomes:
    row 1: above the header
    row 3: the header
    row 4: a heading, "North", for region
    row 5: read
        region      A4  "North"             North
        order_no    A5  "S-0001"            S-0001
        order_date  B5  46328 (dd/mm/yyyy)  2026-11-02
        units       C5  12                  12
        net_sales   D5  54.505000000000003  54.51       rounded
    row 6 (hidden): read
        region      A4  "North"                      North
        order_no    A6  "S-0002"                     S-0002
        order_date  B6  46329.75 (dd/mm/yyyy hh:mm)  2026-11-03    its time was dropped
        units       C6  "three"                      does not fit  "three" is not a number written as digits, with a sign before them, one point and an exponent at most
        net_sales   D6  18.989999999999998           18.99
    row 7: dropped by drop_rows: Total *:  A7 "Total North"  C7 15  D7 73.495000000000005
    row 8: blank
    row 9: a heading, "South", for region
    row 10: read
        region      A9   "South"             South
        order_no    A10  "S-0003"            S-0003
        order_date  B10  46330 (dd/mm/yyyy)  2026-11-04
        units       C10  46330 (dd/mm/yyyy)  46330       the cell is formatted as a date, and its stored number landed
        net_sales   D10  7                   7.00
    row 11: the end, by ends_at:  A11 "All shops"  C11 16  D11 80.495000000000005
    row 12: below the end

A run would fail:
  1 value of the data file branch-sales-11.xlsx does not fit the types its columns declare. units: ...
```

- **The pipeline's columns come first,** each with its type, and the [file columns](#file-columns) marked `from the file`. Then each sheet the pipeline reads, in the workbook's order.
- **Each sheet says where it found every column:** its letter and its header, joined ` / ` over a header more than one row deep, or that it takes the heading above, the cell beside a label, or is not on the sheet. The headed columns you do not load are named, and so are the hidden rows and hidden columns that were loaded: they load as any other.
- **Every row is said, in the sheet's order:** above the header, the header, read, dropped and by which rule, a heading and the column that takes it, blank, a row without a column of `every_row_has`, the end and why, below the end. Rows next to each other that became the same are one line. A row that is neither data nor blank shows its cells as the workbook stores them, so you can see what a `drop_rows` text matched. Rows above the header are not counted among the rows dropped.
- **Each value of a row of data is shown as the sheet stores it and as it becomes,** by its cell: text in quotes, a number as stored with its number format beside it. In a text column what it becomes is [the number as shown](#the-number-as-shown), as a run loads it: `A5  10442 (0000000)  0010442`. A number in a row that is not data, and in the stored cells of a workbook with no columns declared, has what its cell shows beside its format, `46328 (mmm-yy, shown as "Nov-26")`, and none where scoot does not show it. A value filled down, a heading and the cell beside a label show the cell they came from, on a row above.
- **Four marks:** `rounded`, `its time was dropped`, a cell formatted as a date whose stored number landed in a number column, and a cell whose format shows by the viewer's settings (Excel's short date, formats 14 and 22, and the long date and time of `[$-F800]` and `[$-F400]`).
- **A value that does not fit is worded as a run words it,** and what a run would fail on is given last in the run's own words: a lost column, a table whose end is not found, values that do not fit, and a workbook that is damaged or over a limit, with the sheet's name beside the part's, or [encrypted and not opened](#an-encrypted-workbook). The rows are shown as far as the read got.
- **The values of the first 20 rows of data are shown,** counted over the workbook. `--records 100` shows those of the first 100, and `--all-records` of every one. Every other row is still said, whatever is shown: above the header, the header, dropped, a heading, blank, the end and below it, with rows next to each other that became the same as one line. The rows of data without their values are said as `read, and not among the rows shown`, the preview ends by saying how many are shown, and the whole workbook is still read and converted. Every value shown is held in memory, so `--all-records` of a long sheet takes time and memory.
- **`--table` shows the table instead:** a line for each row of data with what its values became, what there is to say of any of them, and then the rows not read, by reason, with their row numbers. `--format json` holds both in one document, with or without it.

```
$ scoot preview branch_sales --table
...
  The table:
    ROW  region  order_no  order_date  units         net_sales
    5    North   S-0001    2026-11-02  12            54.51
    6    North   S-0002    2026-11-03  does not fit  18.99
    10   South   S-0003    2026-11-04  46330         7.00

  Of its values:
    net_sales, row 5 (D5): rounded
    order_date, row 6 (B6): its time was dropped
    units, row 6 (C6): "three" is not a number written as digits, with a sign before them, one point and an exponent at most
    units, row 10 (C10): the cell is formatted as a date, and its stored number landed

  Rows not read, by reason:
    above the header               row 1
    a heading, for region          rows 4, 9  A4 "North"
    dropped by drop_rows: Total *  row 7      A7 "Total North"  C7 15  D7 73.495000000000005
    blank                          row 8
    the end, by ends_at            row 11     A11 "All shops"  C11 16  D11 80.495000000000005
    below the end                  row 12
```

**With no `columns` in the pipeline file, preview shows the cells as the workbook stores them:** every sheet, or the ones an `excel` block with `sheet`, `sheets`, `excel_table`, `named_range` or `range` picks, each row with its cells. That is where to look before you write the declaration, and the preview ends by naming [`scoot suggest`](#draft-a-workbooks-declaration), which drafts it from those cells. `validate` still refuses such a pipeline and no run reads it; only preview lets it through, and only for a workbook.

```
$ scoot preview branch_sales --records 4
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

The pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.

Sheet "Sales Nov-26": 10 rows hold a cell.
    row 1:  B1 "Branch sales, November 2026"
    row 3:  A3 "Order No"  B3 "Order Date"  C3 "Units"  D3 "Net Sales"  E3 "Buyer's note"
    row 4:  A4 "North"
    row 5:  A5 "S-0001"  B5 46328 (dd/mm/yyyy)  C5 12  D5 54.505000000000003  E5 "x"

The first 4 rows that hold a cell are shown, of 10. --records N shows the first N, and --all-records every one.

scoot suggest branch_sales drafts the pipeline's excel block and columns from these cells, for you to check.
```

### Draft a workbook's declaration

`scoot suggest` reads a workbook and prints a draft of its pipeline file, and under it the preview of what a pipeline run would read through that draft. It writes no file: copy the draft from the terminal, or send it to a file yourself.

```
$ scoot suggest branch-sales-11.xlsx --table
# A draft by scoot suggest from branch-sales-11.xlsx, sheet "Sales".
# Every line is a guess, made once: check it against the preview below.
source:
files: branch-sales-11.xlsx
format: excel
excel:
  every_row_has: [customer]  # filled on every row of data in this file
  drop_rows: [Total]
columns:
  order_no: nvarchar(10)
  customer: nvarchar(30)
  units: int
  net_sales: float
  ordered: date
target:
strategy:

What a pipeline run would read through this draft, once its source, target and strategy are filled in:

Preview of draft: the excel file branch-sales-11.xlsx on the source folder.

  COLUMN     DECLARED      LANDS AS
  order_no   nvarchar(10)  nvarchar(10)
  customer   nvarchar(30)  nvarchar(30)
  units      int           int
  net_sales  float         float
  ordered    date          date

Sheet "Sales": 2 rows of data read. The header is row 3. The table ends at row 6, where the sheet ends.
Rows dropped, by rule: drop_rows: Total 1.

  Where its columns are:
    order_no   A  "Order No"
    customer   B  "Customer"
    units      C  "Units"
    net_sales  D  "Net Sales"
    ordered    E  "Ordered"

  The table:
    ROW  order_no  customer         units  net_sales  ordered
    4    A-1001    Quill & Sons     40     212        2026-11-02
    5    A-1002    Larkfield Mills  15     79.5       2026-11-03

  Rows not read, by reason:
    above the header             row 1
    dropped by drop_rows: Total  row 6  A6 "Total"  C6 55  D6 291.5 (#,##0.00, shown as "291.50")
```

**The draft is a guess, and the only one scoot makes.** A run never guesses: it reads what the pipeline file declares. So check the draft against its preview before you keep it, and correct it by hand. On the generated workbooks scoot is tested with, about half the drafts of a table read it wrongly. What it most often gets wrong:

- **A summary row that does not say "Total"** is read as a row of data: a row of counts, a subtotal with a name of its own, a last row for all of something. So is a row that does say "Total" where it fills every column of the table, since a row of data can begin with that word. Add its text to `drop_rows`, or end the table there with `ends_at`.
- **Rows below the table**, such as a note or a sign-off, with no end guessed. The preview then says a run would fail on a row that lacks the `every_row_has` column: add `ends_at_blank_row: true` or `ends_at`.
- **Numbers with a decimal comma** are not guessed: declare `decimal_mark` and `thousands_mark`.
- **A column that is whole numbers in this file** is drafted as `int` though next month's file may hold a fraction, a number with decimals is drafted as `float` where you may want `decimal`, and a text column is as wide as this file's longest value, rounded up.
- **What other files hold.** The draft is of one workbook. A column that only other months' files have, a header that is spelled another way there, and a sheet name that changes are yours to add, with `optional`, a list under `header`, and a wildcard in `sheet`.

The comments in the draft say where a guess is weak: a column with no header, two columns of one header, a date that could be day first or month first, a value that does not fit its column, another table on the sheet. The names of the columns come from the headers; rename them freely, and add `header:` with the sheet's text when you do.

**What to give it.** `scoot suggest FILE` takes the path of an `.xlsx` or `.xlsm` file and needs no project. `scoot suggest PIPELINE` takes a pipeline that has a `source`, `files` and `format: excel` and need have no more: it drafts from the newest matching workbook, as preview reads it, and keeps the pipeline's `files` and its `except`, so a workbook the pipeline leaves out is not drafted from. An argument with a file extension or a folder in it is a path; any other is a pipeline's name, which holds no dot and no slash. The draft of a file given by its path is of that file and no other: a `*`, `?`, `~`, `{` or `}` in its name is written with `~` before it in the draft's `files`, so that it stands for itself, and a file whose name is not UTF-8, which no pipeline file can spell, is refused. An encrypted workbook is drafted from through a pipeline with its [`excel.password`](#an-encrypted-workbook) declared, or by its path with `--password-env NAME`, the name of the environment variable that holds its password: either way the variable must be set, the password itself is never given on the command line, and the draft declares the key.

**Where the table is,** when the guess looks in the wrong place:

| Flag | What it says |
|---|---|
| `--sheet NAME` | The sheet to draft from. Without it, the first sheet that seems to hold a table; the draft's comments name the others. |
| `--range CELLS` | The cells to look in, as `B:J` or `B15:D28`, for a sheet with several tables. The draft declares it as `range`. |
| `--header ROW` or `--header FIRST:LAST` | The header's row on the sheet, as `3`, or its first and last rows, as `3:4`, when the guess takes a title or a row of data for the header. |

The preview under the draft shows the values of the first 10 rows of data and of the last 5 of each sheet, so that a summary row at the foot of a long table is in sight: the draft drops a row only where it is told apart from data, and the foot is where a total that was not stands. `--records N` shows the first N in place of 10, `--all-records` every row, and `--table` shows the table, as on `scoot preview`. The guess is made from the first 1,000 rows of each sheet that hold a cell; the preview reads the whole workbook.

**The draft's `source`, `target` and `strategy` are blank,** so `validate` refuses it as it stands, with one problem for each. Fill them in, and the draft is a pipeline file.

### Preview a CSV file

`scoot preview <pipeline>` shows what scoot would read from a CSV file before you load anything. It reads the newest matching file, or the one `--file` names as scoot lists it under the root. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview orders
Preview of orders: the csv file exports/orders-2026-11.csv on the source share.

  COLUMN      IN THE FILE      POSITION  DECLARED      LANDS AS
  order_no    Order No         1         nvarchar(20)  nvarchar(20)
  net         Net              2         decimal(9,2)  decimal(9,2)
  ordered_on  Ordered On       3         date          date
  month       (from the file)  -         date          date          its name gives 2026-11-01
  source_row  (from the file)  -         -             int           the record's number

Not loaded, as the pipeline's columns leave it out: Comment (the 4th).

Its 2 records, each value as the file has it and as it becomes:

  record 1
    order_no    "A-0001"               A-0001
    net         "12.505"               12.51       rounded
    ordered_on  "2026-11-02 14:05:00"  2026-11-02  its time was dropped

  record 2
    order_no    "A-0002"      A-0002
    net         "1,204.50"    does not fit  "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ","
    ordered_on  "2026-11-03"  2026-11-03

A run would fail:
  1 value of the data file exports/orders-2026-11.csv does not fit the types its columns declare. net: ...
```

- **The columns come first:** each one you list, with the header and the position it was found at, then the [file columns](#file-columns), marked `(from the file)`. A listed column the file lacks says so, and the columns not loaded are named under the table, so a renamed header is seen at once.
- **Each value is shown as the file has it, in quotes, and as it becomes.** `-` is a value that is not there, and `NULL` what becomes of it. A value over 60 characters is cut; `--format json` has it whole.
- **`rounded` marks a value with more digits than its type holds,** and `its time was dropped` a `date` whose text has a time other than midnight.
- **A value that does not fit is worded as a run words it,** with the key to declare where one would have made it fit. A malformed record is reported as a run reports it, and no record is then shown.
- **The first 20 records are shown.** `--records 100` shows the first 100, and `--all-records` every one. The whole file is still read, and what a run would fail on is still reported for all of it. Every record shown is held in memory, so `--all-records` of a large file takes time and memory.

### Parquet files

```yaml
# pipelines/sales/events.yaml
source: sales_share
files: events/{month}/*.parquet
format: parquet
target: staging.events
strategy: append
```

A Parquet file states its columns and their types, so the pipeline need not. **With no `columns`, every column of the files loads,** in the order the first file has them, each under the type its file states:

| The file states | The target column is |
|---|---|
| BOOLEAN | `bit` |
| INT8, INT16 | `smallint` |
| INT32 | `int` |
| INT64 | `bigint` |
| UINT8 | `tinyint` |
| UINT16 | `int` |
| UINT32 | `bigint` |
| UINT64 | `decimal(20,0)` |
| FLOAT16, FLOAT | `real` |
| DOUBLE | `float` |
| DECIMAL(p,s) of at most 38 digits | `decimal(p,s)` |
| DATE | `date` |
| TIME | `time(6)`, or `time(7)` from nanoseconds |
| TIMESTAMP | `datetime2(3)`, `(6)` or `(7)` by its unit; an INT96 timestamp as `(6)` |
| TIMESTAMP adjusted to UTC | `datetimeoffset` of the same precision, at `+00:00` |
| STRING, ENUM, JSON | `nvarchar(4000)`, with the warning `unknown_string_length` |
| BYTE_ARRAY with no other type | `varbinary(8000)`, with the same warning |
| FIXED_LEN_BYTE_ARRAY(n) | `binary(n)`, or `varbinary(max)` past 8,000 bytes |
| UUID | `uniqueidentifier` |

```yaml
columns:
  id: {nullable: false}
  net: "decimal(18,2)"
  note: {type: nvarchar(200), optional: true}
  region: {optional: true}
  placed_at:
```

- **Where `columns` is given it is the whole table,** as for any data file: a column of the files that is not listed is not loaded, and the target has the listed columns in the listed order. An entry may leave its type off, as `placed_at:` does, and the column then lands under the type its file states.
- **A `type` is a [column override](#column-overrides).** The file's value is converted to it as a database pipeline's is, not as CSV text is: a `DOUBLE` under `decimal(18,2)` is rounded, and a timestamp under `date` drops its time. A value that does not convert fails the pipeline run, naming the data file, the record counted from 1 and the value. A value too long for a declared `nvarchar(200)` fails the check before writing.
- **Every column may be NULL,** unless its entry says `nullable: false`. Whether the file marks a column REQUIRED is ignored: the next file may not.
- **`optional: true` lets a file lack the column,** which is then NULL for that file's rows. Without it a listed column a file lacks fails the pipeline run. An optional column listed with no type must be in at least one file of the run, or nothing says what type it is.
- **[File columns](#file-columns) are declared as for any data file,** and stand after the file's own. A name part needs no `columns`. An entry with `from` needs it, and `columns` is then the whole table: list the columns of the data too, each by its name alone where its file's type will do. The row's number is the record's place in its file, from 1.
- **`header`, `column` and the keys of how a value is written are refused:** they are for a file that states no types.
- **A column is found by its name whatever the case.** Any name may be loaded, `file_row_number` included. Two columns of one file whose names differ only by case fail the pipeline run if the name would be loaded; leave it out of `columns` and it is in nobody's way.
- **The files of one run must agree.** Before any row is read scoot compares the footers of the run's files by column name. A column that some files lack, or whose type differs between two files, fails the pipeline run and blocks `plan` (`files_differ`), naming the column and two files. Scoot widens nothing: an `INT32` in one file and an `INT64` in the next differ. List the column as `optional` where files lack it, give it a `type` where the files state different ones, or leave it out of `columns`. A column with a `type` is not compared.
- **A type with no SQL Server type is refused** by `plan` and `run` (`refused_type`), naming the column: a list, a struct, a map, an interval, a time adjusted to UTC, a decimal of more than 38 digits and any type not in the table. Giving it a `type` does not help. Write `columns` and leave it out. **A file with a BSON column cannot be read at all,** whatever `columns` lists, and the failure names the file.
- **Text and bytes have no length in a Parquet file.** They land as `nvarchar(4000)` and `varbinary(8000)` with the warning `unknown_string_length`, and a longer value fails the check before writing. Declare a `type` to give the column its own length, or `nvarchar(max)`.
- **A timestamp adjusted to UTC lands as `datetimeoffset` at `+00:00`.** Scoot reads the file with its DuckDB's time zone set to UTC, so the machine's zone changes nothing. Under a declared `datetime2` it lands as the UTC time. A timestamp not adjusted to UTC is a `datetime2` with the digits the file has.
- **A nanosecond value finer than 100 ns is cut to 100 ns,** since `datetime2(7)` and `time(7)` hold no more: `05:06:07.123456789` lands as `05:06:07.1234567`, as a fraction is cut in every other read. A coarser `type` that is declared is converted to, and rounds.
- **`plan` reads the footers and no row.** When every listed column has a `type`, it reads no file at all, and then only a run meets a file that lacks a column. Otherwise it reads the footers of every file a run would read, and its header says how many files and bytes it read.
- **`scoot preview <pipeline>` shows one file's columns and types beside what the pipeline declares:** the newest matching file, or the one `--file` names. [File columns](#file-columns) are marked as from the file, with what its name gives them. With `--all-files` it compares the footers of every matching file. It needs only the source: no environment is connected to, and nothing is written.

Not tested: a file written by Spark, and a Parquet file loaded by `scoot.exe`. Files written by DuckDB are read in the tests, on Windows too, and files written by pyarrow and pandas were loaded once, by hand. [What is tested of file sources](operations.md#what-is-tested-of-file-sources).

## Previewing and checking

- `scoot validate`: files only. `scoot plan`: connects to the environment and each selected source, reads metadata only (no source row), and never writes. For an SSAS source the metadata is the schema block at the head of the statement's response, so `plan` sends the pipeline's statement, reads that block and closes the connection; it waits as long as the server takes to start answering. A clean plan of an SSAS pipeline does not prove the account may read the rows: a permission error can arrive after the schema block and is met only by a run, and the header of such a plan says so. When chunk values come from a values statement, `plan` runs that statement to its end to get the first chunk value: its rows are the only source rows `plan` reads, though its header still says no source rows were read. It shows each pipeline's action, definition changes, warnings, and any block with what to do. A column added in place, or a clustered index changed in place, under append or group replace is made by a run that extracts rows: an empty extract leaves the target as it is and the change waits. A pipeline is blocked in `plan` for the same reasons it would fail in `run`. For a pipeline that reads data files `plan` lists the files and opens none, but for a loaded file it must hash and, under some group replaces, [look into for a first row](#groups-of-files): it shows which file a run would read and blocks when none matches (`no_matching_file`), and it cannot show a header that lacks a column or a value that does not fit: [`scoot preview`](#preview-a-csv-file) does, for one file. Of [Parquet files](#parquet-files) it reads the footers, unless every column is listed with a type.
- `scoot run` validates first and uses the same decision function as `plan`, so what `plan` showed is what `run` decides.
