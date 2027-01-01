# Step 1 spec: the engine and CLI in the image, for Oracle and SQL Server sources

Assembled from the closed decisions indexed in [the map](https://github.com/druarnfield/scoot/issues/1). It states the final rule only: where a later ticket amended an earlier one, the amended rule is the one written here. Words in the glossary (`GLOSSARY.md`) are used as defined there. Anything marked **not run** or **not established** was carried from the ticket that said so. The gaps found while assembling were each settled by a ticket of their own and are written in here; none is open.

## Problem Statement

A small data team feeds a SQL Server warehouse from Oracle and other SQL Server instances through linked servers, which are unreliable and unpleasant to work with. Airflow schedules the loads, and the team can see and fix a failed run, but writing a DAG for each load is the part they struggle with. There is no tool that lets them declare "this source object into this table, loaded this way" in a reviewable file, preview what a run would do to a table, run it safely from Airflow, and see afterwards what happened.

## Solution

Scoot step 1: an engine and its commands, released as one image, that loads Oracle and SQL Server sources into tables on one SQL Server instance.

- A git-tracked **project** of YAML files declares **sources**, **environments** and **pipelines**. Adding a load is adding a file, never editing a DAG.
- Each **pipeline** names one source object or query, one **target**, and one **strategy**: **full**, **append** or **group replace**. *(**Merge** added by #286.)*
- Scoot derives the **target definition** from the source, creates the target, and writes only to targets it created.
- `scoot plan` shows what a run would do to each target without reading a source row. `scoot run` does it. `scoot status` reads the history. `scoot validate` checks a project offline. `scoot doctor` reports whether this container can reach what the project needs.
- Every pipeline run is all or nothing. The target changes in one transaction together with scoot's record of the run, so a failed, killed or interrupted run leaves the target as it was.
- Airflow runs the image through the docker socket with one thin DAG per project. A **run key** makes an Airflow retry redo only what did not succeed.

## User Stories

1. As a pipeline author, I want to declare a load as one small YAML file, so that adding a table never means editing a DAG.
2. As a pipeline author, I want to name a source table and have scoot work out the target's columns and types, so that I do not hand-write DDL.
3. As a pipeline author, I want to give a query, inline or in a file, instead of a table, so that I can rename, cast, filter or join at the source.
4. As a pipeline author, I want to override the type or nullability of single columns, so that a target column is what downstream models need.
5. As a pipeline author, I want to declare a clustered index on a target, so that joins and range reads on it are fast.
6. As a pipeline author, I want the full strategy to make the target exactly the extract, so that deleted source rows disappear.
7. As a pipeline author, I want the append strategy to add every extracted row and touch nothing else, so that I can build history tables.
8. As a pipeline author, I want the group replace strategy to replace only the groups present in the extract, so that a restated period is reloaded without touching the others and a re-run is safe.
9. As a pipeline author, I want a NULL in a grouping column to be a group that matches itself, so that such rows are replaced and not duplicated.
10. As a pipeline author, I want a full load with an empty extract to fail unless I allow it, so that a broken source does not empty my table.
11. As a pipeline author, I want to mark a pipeline protected, so that a full refresh can never discard a history I cannot rebuild.
12. As a pipeline author, I want tags on pipelines and selectors on the command line, so that one command runs the nightly set.
13. As a pipeline author, I want `validate` to report every problem in every file with its line, without connecting to anything, so that I can fix a project offline and in one pass.
14. As a pipeline author, I want a published JSON Schema for each file kind, so that my editor completes and checks keys.
15. As a pipeline author, I want an unknown key, a duplicate key or a wrong type to be an error, so that a typo is not silently ignored.
16. As a pipeline author, I want a value that does not fit its target column to fail the pipeline run before anything is written, naming the column, the bound and an offending value, so that nothing is truncated or replaced silently.
17. As a pipeline author, I want Oracle dates to land as the date Oracle prints, so that `0001-01-01` loads as `0001-01-01`.
18. As a pipeline author, I want a type scoot cannot carry faithfully to be refused with the cast to write, so that I never get a column that silently means something else.
19. As a pipeline author, I want a new source column to be added to an append or group replace target in place, so that adding a column does not force a reload.
20. As a pipeline author, I want any other definition change to stop and ask for `--full-refresh`, so that an existing table is never reshaped by surprise.
21. As a pipeline author, I want scoot to refuse a table it did not create, so that it never overwrites someone else's table.
22. As a reviewer, I want `plan` in CI to show every definition change, table replacement, lost grant, schema creation and warning, so that I can approve a pull request knowing what it does to the warehouse.
23. As a reviewer, I want `plan` to exit 1 when a selected pipeline would fail, so that CI blocks the merge.
24. As a reviewer, I want `plan --full-refresh` to show how many rows each pipeline would discard, so that a full refresh is a deliberate act.
25. As a CI author, I want `plan --format json` with stable field names and codes, so that a job can fail on a table replacement or a warning without parsing text.
26. As a DAG author, I want one image that needs nothing from the network at run time except its databases, so that a run does not depend on a download.
27. As a DAG author, I want credentials to come only from environment variables named in the project, so that Airflow Connections can supply them through templated `environment`.
28. As a DAG author, I want exit code 0 to mean success and any other code to mean failed, so that the operator needs no special handling.
29. As a DAG author, I want `run` to write to one stream only, with the closing line last, so that Airflow's log is intact and its XCom holds the summary.
30. As a DAG author, I want `--run-key` to skip pipelines that already succeeded under the same key, so that a task retry does not append rows twice.
31. As a DAG author, I want one failed pipeline not to stop the others, so that one broken source does not hold back the whole nightly load.
32. As a DAG author, I want scoot to stop cleanly within about 5 seconds of SIGTERM, so that a task timeout or a kill from the UI leaves nothing half done.
33. As a DAG author, I want a second run that meets a target another run holds to fail that pipeline at once, so that two schedules cannot interleave on one table.
34. As an on-call engineer, I want JSON log lines with fixed fields and event names, so that I can search and alert on them.
35. As an on-call engineer, I want one line per finished stage with rows and duration, and a progress line each minute in a long stage, so that I can see where a run is.
36. As an on-call engineer, I want each failed pipeline recapped with its error just before the closing line, so that the reason is at the bottom of the log.
37. As an on-call engineer, I want `status` to show each pipeline's latest outcome, error and last success, so that I can see the state of the warehouse without opening Airflow.
38. As an on-call engineer, I want a run that was killed to show as interrupted, not running, so that I know nothing is still holding a target.
39. As an on-call engineer, I want a killed run to leave no lock and at most one load table that the next run removes, so that recovery is "run it again".
40. As an on-call engineer, I want `doctor` to check versions, extensions, variables, the CA bundle and every connection, running every check even after one fails, so that I find all the faults in one go. *(Superseded: `doctor` checks no extension, #224.)*
41. As an on-call engineer, I want a certificate refusal to come with advice that names scoot's own settings, so that I know which key or variable to change.
42. As a security-minded operator, I want no password ever to appear in a log line, plan output, result document, error message or state table, so that logs can be shared.
43. As an operator, I want dev kept from prod by which credentials a container holds, so that a developer's `--environment prod` fails before it connects.
44. As a DBA, I want readers of a target never to see it half loaded, and never to be killed, so that reports stay correct during a load.
45. As a DBA, I want a full load with an unchanged definition to keep the table's identity, so that grants and views survive nightly loads.
46. As a DBA, I want scoot's state in its own `_scoot` schema keyed by project, so that two projects can share a database and I can query the history.
47. As a DBA, I want scoot never to create a database, drop a managed target whose pipeline is gone, or drop a leftover table it does not own, so that nothing disappears without a person deciding.
48. As a release maintainer, I want DuckDB pinned in one place and extensions pinned by hash in one committed file, so that an image is reproducible and an upgrade is a reviewed diff. *(Superseded: there are no extensions to pin, #224.)*
49. As a release maintainer, I want a project to name the exact engine version it runs under and a mismatch to refuse to run, so that development and Airflow cannot drift apart.
50. As a release maintainer, I want the engine to exit 2 naming a missing or wrong-version extension, so that a bad image is found at start-up. *(Superseded: there is no extension to be missing, #224.)*
51. As a developer of a later client, I want the engine behind one interface whose requests, results and events are plain data, so that a transport can be added without changing it.
52. As a contributor, I want all SQL Server access behind one internal package, so that a Go driver could replace the extension for control work without touching the strategies. *(Superseded: SQL Server access is behind `internal/mssql`, on go-mssqldb, ADR 0014.)*

## Implementation Decisions

### 1. Scope and versions

- Step 1 ships exactly: `plan`, `run`, `status`, `doctor`, `validate`, and `scoot --version`. Not `init`, `airflow generate`, `ui`, `serve`, `fmt`, `unlock`, `repair` or `clean`.
- Sources: Oracle and SQL Server. Target: one SQL Server instance per environment.
- Strategies: full, append, group replace. *(Merge added by #286.)*
- Production: the target is SQL Server 2019 (CU32). SQL Server 2016 and 2017 instances exist only as sources. Oracle sources are 19c Enterprise (19.30, 19.32). Airflow is 3.1.7 with docker provider 4.5.2.
- Built on DuckDB v2.0.1 through `duckdb-go/v2` v2.20001.0, with the `mssql` extension v0.3.0 and `oracle_scanner` 0.9.1. *(Superseded: scoot loads neither extension, ADRs 0014 and 0015.)*
- **Not run:** no spike ran against Oracle 19c (they ran against Oracle 26ai Free), nor against SQL Server 2016 or 2017 as a source.

### 2. Project files

**Format.** YAML, read through the `go.yaml.in/yaml/v4` Node API. Step 1 only reads project files; no command writes one.

| Rule | Detail |
|---|---|
| Strict | An unknown key, a duplicate key or a wrong type is an error. Every problem in a file is reported at once, each with its line |
| Plain YAML only | Anchors, aliases, merge keys, custom tags and more than one document per file are rejected, by walking the parsed node tree |
| Scalars follow the schema | The field's declared type decides how a value is read. Booleans are only `true` and `false`. A string field keeps `no`, `012` or `2024-01-01` as written |
| Extension | `.yaml` only. A `.yml` file is an error that names the fix |
| Encoding | UTF-8; LF and CRLF both accepted |
| Published schema | A JSON Schema for each file kind, generated from the Go types that decode it, committed, with a test that fails when the two drift |

**Not verified:** that the v4 Node API exposes anchors, aliases and tags on each node as v3 does.

**Layout.**

```
scoot_project.yaml         the project file
sources/<name>.yaml        one file per source; flat
pipelines/**/<name>.yaml   one file per pipeline; subdirectories are organisational only
queries/                   .sql files referenced by pipelines
```

- A pipeline's name and a source's name are the file's base name. There is no `name:` key. Pipeline names are unique across the project whatever the directory.
- Pipeline, source and tag names match `[a-z][a-z0-9_]*`, at most 64 characters.

**Project file.** `name`, `engine`, `default_environment`, `environments`.

```yaml
name: finance_dw
engine: 0.3.0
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

- `default_environment` is required and must name an entry, even when there is one.
- The environment is chosen by `--environment` (`-e`), else `SCOOT_ENVIRONMENT`, else `default_environment`.
- `retention_days` was added by #277: the environment's retention period, a whole number, at least 7. Unset keeps everything (section 10).
- SQL logins only. No Windows authentication or Kerberos. *(Superseded in part: the Windows binary has Windows authentication, #506, ADR 0028, and a `user` with a backslash is a Windows account given with its password, which scoot logs in as over NTLM from Linux and through Windows on Windows, #519. Kerberos from Linux is still not offered.)*
- `engine` must equal the running engine's version exactly, patch included. On a mismatch every command except `validate` and `doctor` refuses to run, naming both versions; those two report it as a failed check. A build with no stamped version reports `dev` and skips the check with a warning (`dev_build` in `doctor`).

**Source file.** `type` is `oracle` or `sqlserver`. One connection per source, with no per-environment variants.

- `oracle`: `host`, `port` (default 1521), `service_name`, `user`, `password`. No wallets, TNS aliases or SID.
- `sqlserver`: `host`, `port`, `database`, `user`, `password`, `trust_server_certificate`, `host_name_in_certificate`. *(Four encryption keys added by ADR 0017, #225; see `docs/reference/sqlserver-encryption.md`. `authentication` added by #506, here and on an environment; with `windows`, `user` and `password` are refused.)*

**References to environment variables.**

- Any connection value may be `{env: NAME}`. A `password` must be one; a literal password is refused by `validate`. There are no secret files and no `${VAR}` interpolation. *(Superseded in part: an env file can set the variables, `scoot.env` or the one `--env-file` names, #507, ADR 0006. A project file still names no secret file.)*
- A variable that is set but empty counts as unset. A referenced value is read by the field's type, as a literal is.
- `plan` and `run` require the variables of the chosen environment and of the sources the selected pipelines use, and no others. All are checked before anything connects; one engine error `missing_env_var` names every unset one. `doctor` checks every source in the project. *(Superseded in part by #506: where a variable gives a connection's `authentication` and does not hold `password`, the variables of its `user` and `password` are not required.)*
- `trust_server_certificate: true` together with `host_name_in_certificate` is rejected: by `validate` when both are literals, otherwise when the values are resolved.
- Scoot always encrypts. There is no `encrypt` key and it never sends `Encrypt=no`. *(Amended by ADR 0017, #201: once SQL Server is reached through the Go driver, encryption is set by named keys, and a project that sets none is encrypted as before.)*

**Pipeline file.**

```yaml
# pipelines/finance/fact_activity.yaml   (name: fact_activity)
source: oracle_prod
table: FIN.ACTIVITY
target: stg.fact_activity
strategy: group_replace
group_by: [MONTH_START, REGION]
tags: [nightly, finance]
protected: false
allow_empty: false
clustered_index: [MONTH_START, REGION]
columns:
  ACCOUNT_ID: {type: int, nullable: false}
  NOTES:      {type: nvarchar(max)}
```

| Key | Rule |
|---|---|
| `source` | Required. Must match a file in `sources/` |
| `table`, `query`, `query_file` | Exactly one. `table` is a source object; `query` is inline SQL; `query_file` is a path relative to `queries/`, ending `.sql`, that must exist |
| `target` | Required. `schema.table` or `database.schema.table`. A two-part name uses the environment's default database. A three-part name is used as written in every environment |
| `strategy` | Required, no default: `full`, `append` or `group_replace`, and, added by #286, `merge` |
| `group_by` | List of grouping columns. Required for group replace, an error otherwise. An empty list, or the same column twice ignoring case, is a `validate` problem |
| `key` | Added by #286. List of key columns. Required for merge, an error otherwise. An empty list, or the same column twice ignoring case, is a `validate` problem |
| `watermark` | Added by #286. One column, optional under merge and an error under any other strategy and on an SSAS source, where the message says why. |
| `overlap` | Added by #293. Optional, and needs `watermark`. A whole number of minutes, hours or days (`2 hours`), or a whole number alone, each from 1 to 999,999. An error under any other strategy and on an SSAS source |
| `duplicate_keys` | Added by #292. `fail`, the default, or `newest`, which needs `watermark`. Optional under merge and an error under any other strategy |
| `tags` | Optional list |
| `protected` | Optional, default false. Any strategy |
| `allow_empty` | Optional, default false. An error on anything but full |
| `clustered_index` | Optional ordered list of extract columns |
| `columns` | Optional map of column overrides; only the columns being changed are listed |
| `depends_on` | Reserved. Must be absent or empty |

- Each part of a target name is a regular identifier: letters, digits and underscore, starting with a letter or underscore.
- A target whose table name starts with `scoot_load_` is refused.
- No two pipelines may share a target, compared ignoring case after filling in the default database, for every environment the project declares.
- Every database a project writes to is on the one instance its environment names. A pipeline with a three-part target is kept apart between dev and prod only when those are separate instances.

**Validated without connecting.** Everything above: file names and locations, key names and types, exactly one read key, `source` and `query_file` resolving to files, strategy and option rules, name patterns, target shape and uniqueness, the reserved prefix, override types against the fixed list of types scoot can write, literal passwords, the engine version. `validate` also lists every referenced variable. `plan` and `run` perform the same validation before anything else.

### 3. Selection and how a run executes

- `--select` takes one or more selectors, each an exact pipeline name or `tag:<tag>`; several are a union. `--exclude` takes the same grammar and is subtracted after. No `--select` means every pipeline. No wildcards, intersections or graph operators.
- `plan` and `run` take both flags with the same meaning, so a plan previews exactly the matching run. `status` takes them to filter what it shows. `validate` and `doctor` take none.
- A selector that matches nothing, a project with no pipelines, and an `--exclude` that removes everything are errors (exit 2).
- Every command takes `--project-dir`; the default is the working directory, `/project` in the image.
- Pipelines are independent. Selected pipelines run one at a time in ascending name order; the order is not a contract. There is no concurrency flag and no `--fail-fast`.
- A failed pipeline run never stops the others. The one exception: when scoot cannot write to the state schema and one reconnect attempt fails, the run stops.
- Scoot retries nothing itself: not a statement, not a slice, not a pipeline run. *(Amended by the SSAS spec, #123: for an SSAS source a chunk, or an unchunked extract, is read again, twice, on a new connection. Oracle and SQL Server sources are unchanged.)*

### 4. Strategies

Each is all or nothing per pipeline run.

| Strategy | After a successful pipeline run | Empty extract |
|---|---|---|
| Full | The target is exactly the extract | Fails with the target untouched, unless `allow_empty: true` |
| Append | Every extracted row is added. No de-duplication | Succeeds; nothing changes (a first run creates the empty target) |
| Group replace | Each group present in the extract replaces that group's rows. Absent groups are left alone | Succeeds; nothing changes (a first run creates the empty target) |
| Merge (#286) | Each row of the extract replaces the target's row with the same key, or is added if there is none. Rows absent from the extract are left alone | Succeeds; nothing changes (a first run creates the empty target) |

- A second successful append of the same extract loads the rows twice and scoot does not detect it. A load that must be safe to re-run uses group replace, or merge.
- **The key of a merge** (added by #286) names one row. A NULL in a key column fails the pipeline run in the check stage, before anything is sent. Two rows of one extract with one key fail it after the load and before the target is touched: the server is asked, in the load table, because only it compares as the target's collation does. Both hold on a first run too. A row of the extract that would replace a row of the target whose key only compares as equal, and is not the same value as the target's column stores it (case, accents, width, spaces at the end), also fails it after the load and before the target is touched (#288). The error shows up to five of the keys and names `--reread`, its way out (#297). Rows deleted at the source stay in the target, and so does the old row of a key that was changed there.
- **The watermark of a merge** (added by #286) is the greatest value of the declared column among the rows a run extracted, before an override can round it. The next extract reads from it on, itself included, with the rows that have a NULL there. A NULL is never the watermark, nor is a date more than one day ahead of scoot's clock in UTC, so those rows are read on every run, which says how many there are (under `duplicate_keys: newest` they fail the run instead). An extract with no usable value keeps the value there was, but under a reread, which records none. A first run, a full refresh, and a target with no watermark recorded, or one of another column or type family, read every row; the last two are a warning. So does a run that adds a column to the target, with a warning, so that old rows get its value (#291). A column that changed type within its family is read on from, at or just below the recorded value: the source type it was recorded from says how far the source's own conversion can have moved a row down, and the start is never above the value. Only a value that the new type cannot hold makes the run read every row, with a warning. A merge that no longer declares its watermark reads every row on every run, and its record is removed without a warning. The types: a whole or exact number, a date, a date and time without a time zone, and SQL Server's `rowversion`. In an Oracle query's result the type is told by the DuckDB type: `BIGINT`, `DECIMAL` or `TIMESTAMP`.
- **A query past a watermark** (added by #290) is not sent as written. It is the source of a SELECT of every one of its columns, with the filter outside it, on every run of a pipeline that declares a watermark, the first included (ADR 0016). SQL Server does not take a `WITH` or an outer `ORDER BY` there, so `plan` and `run` refuse such a query and say what to do.
- **A changed source, table or query** (added by #290) does not stop a merge past a watermark. The run warns once and reads on from the watermark, so a row the change brings in below it is not loaded until it changes. Under a sweep that compares the pipeline (added by #323) the warning says instead that the sweep looks for those rows and reads them, and that only a reread loads a change to what another column holds; the rows a narrowed query leaves out are then counted as rows the source no longer has. The watermark's record says afterwards what was read, as after any run, so the next run does not warn. A query is compared by the SHA-256 of its text, for which one byte order mark at the start and the kind of line endings count for nothing and an edited comment counts.
- **The overlap** (added by #293) starts each extract that far below the recorded watermark, so that a row committed late, but inside it, is read. It counts back from the watermark and not from now, in the watermark's own unit: minutes, hours or days for a date, a plain number for a number, and none for a `rowversion`. The start is never below the least value the column's type can hold, and on a SQL Server `date` it is the start of a day. The overlap is not recorded, so a change to it stops nothing and warns of nothing. A row later than it is lost in silence, until a sweep (#322) finds it.
- **How late rows were** (added by #294). A pipeline run that starts an overlap below the recorded watermark counts the rows that arrived below it and says how far below the furthest was, on its closing line: `2 rows arrived below the watermark, the furthest by 20h0m`. It warns when the furthest was over three quarters of the overlap, since others may have been later still, and names `--sweep`, which looks for them (since #328). A sweep counts the late rows it loads in the same way, with an overlap or with none, and gives no such warning (added by #328). The distance is that of the source's value: it is taken from the staged extract before a column override can round it, and loaded in a column of its own that never reaches the target. Section 10 says what counts as late and what is recorded.
- **`duplicate_keys: newest`** (added by #292) keeps, of the rows of one extract with one key, the one with the greatest watermark. The older ones are deleted from the load table on the server, before the test for one row for each key, so rows that tie for the greatest still fail the pipeline run, and the error says it is a tie. A NULL in the watermark column fails it in the check stage, and so does a date more than one day ahead of scoot's clock in UTC (added by #304), the limit that keeps such a date from being the watermark: the row would be the newest of its key on every run. It goes by the source's value, before an override rounds or converts it, and a number or a rowversion has no such limit. Two keys of one extract that the target compares as equal and that are not the same value, as its columns store them, are never versions of one row (added by #305): the pipeline run fails after the load and before any older version is deleted, on every read, a reread included, and the error shows up to five of the keys, each in both ways. The source's value decides: where a column override declares the watermark column's type, each row's place in the order of the values is ranked in the staged extract before the conversion, loaded in a column of its own and dropped from the load table again.
- **Full refresh** (`--full-refresh`) means the same for every strategy: discard the target's rows and load the current extract. On a full pipeline the flag changes nothing. An empty extract under it fails under the same rule as full. A query that scopes itself to recent periods leaves only those periods after a full refresh; the authoring docs warn that the two do not mix.
- **Reread** (`--reread`, added by #297) reads every row again and discards nothing. A merge passes over its recorded watermark, or a damaged record, and writes a new one in its ordinary commit; a run that does not succeed leaves the old one. The run is refused as a whole, before it starts and with nothing recorded, when an append pipeline is selected, naming each, and together with `--full-refresh`. It works on a protected pipeline. On a full pipeline, a group replace and a merge that would read every row without it, it changes nothing of what is read, and the log says so. It clears two stops: damaged load state, under merge and group replace; and a merge key equal only by the target's collation, on a merge with no watermark too. There the target's row is replaced, with a warning that shows up to five keys. A source that holds both keys fails the run as a repeated key, and under `duplicate_keys: newest` as a key written in two ways (#305), which a run that is no reread does too. A read of every row that nobody asked for clears neither.
- **Reread from a value** (`--reread-from <value>`, added by #298) reads the rows of one merge from that value of its watermark column on, itself included, with those that have a NULL there, and is otherwise an ordinary merge: it discards nothing, and its commit records the greatest value it read, or keeps the record where no row had one. The value is written as `plan` shows a watermark, a date alone being its midnight, is used with no overlap taken off, and has to be one the column's type can hold; it is never rounded. The run is refused as a whole, with nothing recorded, for more or fewer than one selected pipeline, for a pipeline that is no merge or declares no watermark, and together with `--full-refresh` or `--reread`. `plan` blocks the pipeline and `run` fails it, as `reread_refused` and before a row is read, where the value does not fit the column, where it is past the value the run would have started from, since the rows between would be skipped, and where the run would read every row, since that would be hidden. It clears neither of the two stops a plain reread clears: a damaged record blocks it, and a key equal only by the target's collation fails it.
- **Sweep** (`--sweep`, added by #322; spec #321) has a merge that declares a watermark compare, before its ordinary read, the key and the watermark column of every source row with its target. The key read is a SELECT of those columns alone, through a second connection opened as the first is. For a `query` or a `query_file` (added by #323) it is that SELECT with the author's query as its source, which is how a query with a watermark is always sent (ADR 0016): nothing of the query's text is rewritten, a key or watermark column the query renames or computes is read by the name the query gives it, an Oracle query that scoot wraps for a LOB, a row id or a timestamp with a local time zone is swept like any other, and a query the source does not take as the source of a SELECT is refused before a sweep as before any run, in the same words. The ranges are written in the filter outside the query, as a start is. Its rows are converted and tested as the check tests an extract and sent to a **key table** beside the load table, `scoot_load_<target table>$keys`, in the target's types, which is held to the rules of a load table: no NULL in a key column, one row for each key as the target compares keys. Either fails the pipeline run with `check_failed`, the target and the watermark unchanged, and the error says the runs before may never have seen the rows. The comparison is the server's, in the control transaction, and changes nothing: a source row whose watermark value is below the start of the ordinary read is **missing** when the target has no row with its key, and **different** when the target's row has another value in the watermark column or none; a row at or past the start, or with no value, is not compared. The rows of the target whose key the key table does not hold, as the target compares keys and whatever their watermark value, are counted too (added by #325): the source no longer has them. The count is a warning and a number in the run result; the rows stay, and it changes neither the outcome nor the exit code and is no load state. Which rows are below the start is told from the source's own value, before an override can round it. What was found is read again in ranges of the watermark column, both ends included, in the same statement as the ordinary read, and never by key (the ranges were added by #324). Found values with no row between them that was not found are one range. There are at most 200 ranges, a number that is one constant and that the measurement of #321 may change: where more are found, ranges are joined until 200 are left, and the gaps that stay apart are those with the most rows of the key table in them, so that the fewest rows are read; a gap is measured in rows, not by how far apart its ends are. Each end is a value read from the column as its type is now and is written as a start is, the low one never above its row and the high one never below: a `datetime2(7)` and an Oracle timestamp of more than six digits take in at the high end the digits the read cut off, and an Oracle `NUMBER` with no precision gives back at both ends what the read rounded away. After the column changed type within its family the start is the recorded value cut down to the new type (#291), and the ends are still the column's own values. Rows that share a watermark value with a found row are read with it, once. The rows of the load table below the start that the target already holds, with the same key and watermark value, are deleted from it before its tests, and the merge is then the merge of any extract. The watermark recorded is taken from the ordinary read alone, and no load state is added. The key table is dropped once the control transaction has ended, however the run ended, and what a killed run leaves is dropped by the pipeline's next run. A sweep has no effect, and the pipeline runs as on any run, on a full, append or group replace pipeline, a merge with no watermark (every merge of an SSAS source), and a run that reads every row anyway: no pipeline is refused or blocked because of it, and `plan` and the log say that it has no effect and why. Beside `--full-refresh`, `--reread` or `--reread-from` the run is refused as a whole, by `plan` too, before anything is connected to and with nothing recorded, as `sweep_refused` (added by #327). It works on a protected pipeline, a used run key skips it as it skips any run, and a damaged record stops it as it stops an ordinary run and names `--reread`. It has no stage point of its own. A change that does not move the watermark column is not seen and not loaded.
- **A sweep under `duplicate_keys: newest`** (added by #326; spec #321, sections 3, 4 and 7) holds the key table to the rules of a load table under `newest`, for every version the source has. The check of the key read fails on a NULL in the watermark column and on a date more than one day ahead, as the check of an extract does; every run reads such a row, so the error says that a run without a sweep fails on it too, and not that the runs before never saw it. Once the key table is filled, a key it holds in two ways that the target compares as equal fails the pipeline run, then the older versions of each key are deleted from it, and then rows that tie for the newest fail the test for one row for each key, as a tie. Each is `check_failed`, with the target and the watermark unchanged, and the error says that the runs before may never have seen the rows together. The newest is told as in a load table: by the source's value, ranked in the staged key read before the conversion where a column override declares the watermark column's type, in a column that is dropped from the key table again. So only the newest row of each key is compared, and `compared` counts those rows. After the load table is filled, and after the rows the target already holds are deleted from it, each row of it below the start of the ordinary read that is older than the key table's row of its key is deleted too: one whose value of the watermark, as the source has it, is below the key table's, or whose key the key table holds at or past the start. Both tables hold that value in a column of its own, so an override that rounds two versions to one value hides neither. What a range brought in of an older version is therefore never merged over a newer row. The rows deleted are extracted and not inserted, and the closing line counts them with those the target already holds: `left out 3 rows the target already holds or of a key that has a newer one`. The tests of the load table follow as on any run. Where the key holds the watermark column, every version is a key of its own and nothing is older.
- A **protected pipeline** is skipped under `--full-refresh`. A first run is not affected.
- A first run is the same under every strategy: scoot creates the target and loads the extract. `--full-refresh` has no effect on a first run, because there is nothing to discard.
- A first run with an empty extract under append, group replace or merge succeeds and creates the empty target, which is a managed target from then on. Under full it fails as any empty extract does, unless `allow_empty: true`, and creates nothing.
- **Guards.** A pipeline run fails before touching a target that exists and is not a managed target; there is no way to adopt a table. A pipeline run fails and asks for `--full-refresh` when its strategy, grouping columns or merge key differ from those of its last successful pipeline run. Both lists are compared as sets, ignoring case and order, so re-ordering or re-casing `group_by` or `key` is no change. A protected pipeline in that state stays failed until the protection is removed.

### 5. Target definition

**Where it comes from.**

| Case | Read from |
|---|---|
| SQL Server `table` | `sys.columns` |
| SQL Server `query` / `query_file` | `sp_describe_first_result_set` |
| Oracle `table` | `ALL_TAB_COLUMNS` (type, character length, precision, scale), through `oracle_query` *(Superseded: through go-ora, ADR 0015.)* |
| Oracle `query` / `query_file` | The DuckDB type of the result. No string lengths, no timestamp precision |

**SQL Server sources.** The target type is the source type exactly, except:

| Source | Target |
|---|---|
| `char(n)`, `varchar(n)`, `varchar(max)` | The same type, carrying the source column's collation |
| `text`, `ntext`, `image`, `xml` | `varchar(max)` in the source collation, `nvarchar(max)`, `varbinary(max)`, `nvarchar(max)` |
| `rowversion` | `binary(8)` |
| `datetime2(7)`, bare `datetime2` | `datetime2(6)` |
| `time(7)`, bare `time` | `time(6)` |
| `datetimeoffset(n)` | Refused. A column override does not lift it |
| `sql_variant`, `hierarchyid`, `geography`, `geometry` | Refused |

A SQL Server `query` / `query_file` result with a `char`, `varchar` or `text` column in a collation that is not `_UTF8` is refused; the message names each column and gives the exact cast to write. The author's cast makes the column `nvarchar(n)`; a column override is the way back to `varchar(n)`.

**Oracle `table` sources.**

| Source | Target |
|---|---|
| `VARCHAR2(n)`, `NVARCHAR2(n)` | `nvarchar(n)`, n in characters |
| `CHAR(n)`, `NCHAR(n)` | `nchar(n)`. A `CHAR(n BYTE)` holding multi-byte text gains trailing spaces up to n characters |
| A string over 4,000 characters; `CLOB`, `NCLOB`, `LONG`, `XMLTYPE`, `JSON` | `nvarchar(max)` |
| `NUMBER(p,0)`, p ≤ 18 | `bigint` |
| `NUMBER(p,s)` otherwise | `decimal(p,s)`; a scale Oracle allows and `decimal` does not (over p, or over 38) is held to what `decimal` can state. **Not run** against a live Oracle |
| `NUMBER(*,s)`, `INTEGER` | `decimal(38,s)` |
| `NUMBER(p,s)` with s < 0 | `bigint` when p − s ≤ 18, else `decimal(p − s, 0)` |
| A `NUMBER` with s < 0 that can need more than 38 digits: p − s > 38, p being 38 where none is declared (`NUMBER(38,-5)`, `NUMBER(*,-2)`) | Refused (`refused_type`) before a row is read, under every strategy, unless a column override declares the column's type. No decimal holds it, and its values are staged as text: under a `decimal(38,0)` override the check before writing fails by name on one that does not fit, and `nvarchar` takes any. A `query` reads such a column as text, as the query table below has it |
| `NUMBER` with no precision | `decimal(38,10)`, with a warning in `plan` |
| `FLOAT`, `FLOAT(p)`, any p | `float` |
| `BINARY_FLOAT`, `BINARY_DOUBLE` | `real`, `float` |
| `DATE` | `datetime2(0)` |
| `TIMESTAMP(n)`, n ≤ 6 | `datetime2(n)` |
| `TIMESTAMP(7–9)` | `datetime2(6)` |
| `TIMESTAMP(n) WITH LOCAL TIME ZONE` | `datetimeoffset(6)`, always at `+00:00` |
| `BLOB`, `LONG RAW`; `RAW(n)` | `varbinary(max)`; `varbinary(n)` |
| `ROWID` | `varchar(18)` |
| `BOOLEAN` | `bit` |
| `TIMESTAMP WITH TIME ZONE`, `INTERVAL`, `VECTOR`, `BFILE`, object types | Refused |

- Scoot sets `oracle_unconstrained_number` to `decimal(38,10)` before any Oracle read. Past 10 decimal places a value rounds half up. A value with 29 or more integer digits fails the read in DuckDB, with a message that does not name the column, and nothing is sent. *(Superseded: there is no `oracle_unconstrained_number`; `decimal(38,10)` is scoot's own mapping, still rounded half up, and a value with 29 or more integer digits fails the read naming the column, ADR 0015.)*
- Oracle strings are always Unicode on the target. Declared lengths are carried exactly.

**Oracle `query` / `query_file` sources.** The definition comes from the DuckDB type of each result column alone. Scoot does not describe the query on Oracle.

| DuckDB type | Target | Arises from |
|---|---|---|
| `BIGINT` | `bigint` | `NUMBER(p,0)`, p ≤ 18 |
| `DECIMAL(p,s)` | `decimal(p,s)` | Every other `NUMBER` |
| `FLOAT` | `real` | `BINARY_FLOAT` |
| `DOUBLE` | `float` | `BINARY_DOUBLE` |
| `VARCHAR` | `nvarchar(4000)`, with the warning `unknown_string_length` | Every string type, `CLOB`, `ROWID`, and the types that arrive as text |
| `JSON` | `nvarchar(max)`, no warning | `JSON` |
| `BLOB` | `varbinary(max)`, no warning | `BLOB`, `RAW`, `LONG RAW` |
| `TIMESTAMP` | `datetime2(6)` | `DATE`, `TIMESTAMP(0–6)` |
| `TIMESTAMP_NS` | `datetime2(6)`, cut to microseconds | `TIMESTAMP(7–9)` |
| `TIMESTAMP WITH TIME ZONE` | `datetimeoffset(6)`, at `+00:00` | `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is |
| `BOOLEAN` | `bit` | `BOOLEAN` |
| Anything else, `INTERVAL` included | Refused, naming the DuckDB type | |

- The list is closed: a type the extension starts returning later is refused, not guessed at. A column override replaces any cell that gives a type. A refused type stays refused under an override, here as for `datetimeoffset`: the author casts or drops the column in the query. *(Superseded: no extension returns a type; Oracle is read through go-ora, ADRs 0015 and 0016.)*
- Oracle `FLOAT` and `TIMESTAMP WITH TIME ZONE` arrive as text and cannot be told from a string, so they land as `nvarchar(4000)` with the warning and are not refused. For `FLOAT` the author writes `TO_BINARY_DOUBLE(col)` in the query or declares `{type: float}`; a time-zone timestamp is converted in the query. The authoring docs say so.
- Every `DECIMAL(38,10)` column carries the warning `unconstrained_number`, because an unconstrained `NUMBER` (every `SUM`, `COUNT` and arithmetic expression included) cannot be told from a real `NUMBER(38,10)`. A column override on the column silences it.
- **Not run:** a `TIMESTAMP WITH LOCAL TIME ZONE` column selected as it is through `oracle_query` (its DuckDB type was observed only through the attached catalog); what an `INTERVAL` arrives as (as text, it lands as a string); an override of a date type on a column that arrived as text. *(Superseded: `oracle_query` is gone, ADRs 0015 and 0016.)*

**A refused type** blocks the pipeline in `plan` and fails it in `run`, naming the column and telling the author to cast or drop it in the query. This holds for `table`, `query` and `query_file` alike. For `datetimeoffset` the authoring docs give `CAST(col AS datetime2(n))` for the local wall clock, `CAST(col AT TIME ZONE 'UTC' AS datetime2(n))` for UTC, and `DATEPART(tz, col)` for the offset in minutes.

**Column overrides.**

- `type` is a SQL Server type written as in T-SQL, from a fixed list of the types scoot can write. `nullable` is a boolean. Either or both.
- `datetimeoffset`, `datetime2(7)` and `datetime2` with no precision are not on the list; `validate` says to use `datetime2(6)`. `time(7)` is allowed.
- A column named in `columns` that the extract lacks is an error. `columns` does not rename.
- A column named in `columns`, `group_by`, `key` or `clustered_index` matches an extract column ignoring case. Everything scoot records or shows (`_scoot`, `plan`, DDL) uses the extract's spelling, not the file's.
- Scoot converts the extract to the declared type in DuckDB. A narrower scale or precision rounds.
- An overridden `char` or `varchar` column takes the target database's default collation. Where that database's default code page is multi-byte (932, 936, 949, 950 or 65001), any `char` or `varchar` override, `varchar(max)` included, is refused in `plan` and `run`, and the message says to declare `nchar` / `nvarchar`. A column carrying its source's collation is not an override and is unaffected. Production's default collation is single-byte.
- An override cannot state a collation. An author who needs a column in a particular collation leaves it un-overridden on a `table` pipeline, where it carries the source's.

**Names, order, nullability.**

- Target columns take the extract's names exactly, in the extract's order, bracket-quoted in DDL. An Oracle `table` lands with upper-case names.
- Two extract columns whose names differ only by case, or a name over 128 characters, is an error.
- Every column is nullable unless an override says `nullable: false`. `NOT NULL` is never copied from the source.

**Clustered index.** Nothing is inferred from the source. A target is a heap unless the pipeline declares `clustered_index`: ascending, non-unique, rowstore. No primary keys, nonclustered indexes or columnstore. It is refused when a listed column is missing, is a `max` type, or the key exceeds 900 bytes. It is never required. An index added to a managed target by hand does not survive a rebuild.

**Grouping columns.** A `group_by` list is refused when a listed column is missing from the extract or lands as a `max` type (`varchar(max)`, `nvarchar(max)`, `varbinary(max)`), on a first run as on any other; the message names the column. No other type is refused. `float` and `real` are allowed and matched exactly as stored, which the authoring docs say. A nullable grouping column is allowed: a NULL matches itself. **Not run:** a `max` column through the group match.

**Key columns** (added by #286) are held to the same rule: a `key` that names a column the extract lacks, or one that lands as a `max` type, is refused.

**Ownership.** Scoot never creates a database. It creates a missing schema when the environment's `create_schemas` is true; when false, a missing schema fails the pipeline run.

**Definition changes.** The derived definition is compared with the live table's metadata on SQL Server, not with a record. Columns match by name ignoring case; column order never counts.

| Change | Full | Append, group replace, merge |
|---|---|---|
| Column added | Applied: the table is replaced | Added as nullable with `ALTER TABLE`, at the end; existing rows hold NULL. A new column an override declares `nullable: false` cannot be added that way: it fails and asks for `--full-refresh` |
| Column removed | Applied | Fails before touching the target; asks for `--full-refresh` |
| Type, length, precision, nullability or a `char` / `varchar` column's collation changed, either direction | Applied | Fails; asks for `--full-refresh` |
| Clustered index changed or removed | Applied | Applied in place by rebuilding the index, protected pipelines included |

There is no shortcut for harmless widenings.

**Collation.** The collation of a `char` or `varchar` column is part of the target definition, because it fixes the code page and so which characters the column can hold. The collation of an `nchar` or `nvarchar` column is not part of it: scoot never writes a `COLLATE` clause on one, so the column has the default collation of the target's database, and its load table's column too. *(Corrected by #303: this said that a collation changed by hand alters only sorting and comparison.)* A key column of a merge or a grouping column of group replace whose collation is no longer that default cannot be compared with the load table's (SQL Server error 468). `plan` and `run` then block the pipeline as `collation_changed` before a row is read. The message names each column, both collations and the `ALTER TABLE … ALTER COLUMN` that puts it right, a whole statement with the target's three-part name *(whole since #498)*. On any other column nothing stops an ordinary later run of append, group replace or merge.

*(Added by #310.)* A run that switches its rows into the table it keeps, which is a later run of full and a full refresh of any other strategy, is blocked as `collation_changed` when any `nchar` or `nvarchar` column has another collation than that default: `SWITCH` takes one collation on both sides (error 4945). The table is not replaced to put it right, because the grants made on it would be lost. A run that replaces it for another change goes on, and makes the column anew. Where the column is in the clustered index, the message gives the statement that drops the index first, or the constraint it belongs to, and, for a run that switches, the one that creates it again as it was, not unique, because a table without it, or with a unique one, has another definition and is replaced. A message names at most five columns, and counts the rest: once the database's default was changed, every text column made before differs.

- What is compared is the live column's effective collation against the one scoot would now write: the source column's where it is carried, the target database's default for a column override. A carried collation equal to the database default is no change.
- A difference is a type change, in the row above; there is no separate class and no `ALTER COLUMN … COLLATE` in place. It arises when the source column's collation changes, when an override replaces a carried collation or is removed, and when the database's default changes under an overridden column.
- `plan` shows the collation in the type string, as the DDL writes it: `varchar(20) COLLATE Latin1_General_CI_AS` for a carried collation, plain `varchar(20)` for an override. In a definition change where the collations differ, both sides show their collation in full. There is no separate collation field.

### 6. Reading the extract

Every extract is read through a query, never the attached catalog (ADR 0008). A `table` pipeline's extract is a SELECT scoot generates in the source's own SQL, naming every column, sent through `oracle_query` or `mssql_scan`. A `query` / `query_file` pipeline's SQL is sent as written and never rewritten or wrapped. *(Superseded in part by ADR 0016: a query is wrapped when its pipeline declares a watermark, #290, and on Oracle when its result has a LOB, a row id, a `JSON` or a local time zone column.)* Every extract is one stream and one statement. *(Superseded: `oracle_query` and `mssql_scan` are gone; the generated SELECT and the query as written are sent through the Go drivers, ADRs 0015 and 0016.)*

Read expressions in the generated SELECT; every other column is the quoted column as it is:

| Source | Read as |
|---|---|
| Oracle `TIMESTAMP(n ≤ 6) WITH LOCAL TIME ZONE` | `SYS_EXTRACT_UTC(col)`, put at `+00:00` in DuckDB |
| Oracle `TIMESTAMP(7–9)` | `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')`, parsed in DuckDB and cut, not rounded, to microseconds |
| Oracle `TIMESTAMP(7–9) WITH LOCAL TIME ZONE` | `TO_CHAR(SYS_EXTRACT_UTC(col), 'SYYYY-MM-DD HH24:MI:SS.FF9')`, the same |
| Oracle `XMLTYPE` | `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)` |
| Oracle `FLOAT`, `FLOAT(p)` | As it is; arrives as exact text, cast to `DOUBLE` |
| SQL Server `varchar(n)`, n ≤ 4,000 | `CAST(col AS nvarchar(n))` |
| SQL Server `char(n)`, n ≤ 4,000 | `CAST(col AS nchar(n))` |
| SQL Server `char(n)` / `varchar(n)` over 4,000, `varchar(max)`, `text` | `CAST(col AS nvarchar(max))` |

- Every SQL Server `char`, `varchar` and `text` column is cast, whatever its collation, `_UTF8` included. Only the read changes; the target keeps the source type and collation.
- SQL Server `datetime2(7)` and `time(7)` keep their full range; the 7th digit is cut.
- **Not run:** the cast of a `char(n)` or `varchar(n)` over 4,000 to `nvarchar(max)`. Trailing-space padding of such a `char(n)` gets an integration test.

**What a query pipeline's author meets**, since no read expression is applied: an Oracle `FLOAT` reads as exact text and lands as a string unless cast or overridden; an Oracle `XMLTYPE` fails with an error; an Oracle `TIMESTAMP(7–9)` outside 1677–2262 fails the read; an Oracle `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is may land the twelve Julian-only leap days one day late (**untested through `oracle_query`, and accepted**). The authoring docs give the expressions above. *(Superseded: a `TIMESTAMP(7–9)` selected as it is loads at any date, cut to microseconds, and each Julian-only 29 February fails the check before writing, ADR 0016.)*

**Throughput.** One `oracle_query` stream read 350,000–480,000 rows a second on a 2,000,000-row, five-column table on a shared machine. Whether that is fast enough for the largest Oracle tables, and whether scoot should split them itself, is **not decided**; it does not block step 1. *(Superseded: `oracle_query` is gone; one stream of scoot's read is held to the Oracle read floor, ADR 0015.)*

### 7. Oracle dates (ADR 0003)

- Scoot relabels every Oracle date and timestamp value before 1582-10-15 so the target shows the date Oracle prints. It applies to every column of an Oracle extract that arrives in DuckDB as a date or timestamp, under `table`, `query` and `query_file`, with no setting to turn it off. It happens before any override conversion and before the check. Scoot says nothing when it relabels.
- Columns read as text Oracle printed (`TIMESTAMP(7–9)`, with or without a local time zone) are skipped; a value there that does not parse is an unloadable date for the check.
- SQL Server sources are never relabelled.
- Scoot has no notion of a sentinel. No value is special; there is no NULL-on-failure, clamp or policy key.
- Unloadable Oracle values are found with the relabel itself (a non-NULL value with no Gregorian label) and printed as Oracle prints them, BC years included. **Caveat:** the printing is exact except at Oracle's minimum date, `-4712-01-01`.

### 8. The check before writing (ADR 0002, "Scoot checks the extract before writing")

After the extract is staged in DuckDB and before anything is sent to SQL Server, scoot checks it against the target definition. A violation fails the pipeline run with the target untouched.

| Tested | Detail |
|---|---|
| Length of every bounded string and binary column | `nchar` / `nvarchar` are counted in UTF-16 code units (DuckDB's `length` counts code points). An overridden `varchar(n)` is counted in characters, which is exact because such an override exists only in a single-byte code page |
| NULLs in every non-nullable column | |
| Under merge, NULLs in every key column (#286); under `duplicate_keys: newest`, NULLs in the watermark column (#292) and dates there more than one day ahead of scoot's clock (#304) | The dates are tested before any conversion, on the source's value |
| Every conversion to a declared type | |
| Every `float` and `real` column for a value that is not finite | NaN, Infinity and −Infinity, which SQL Server cannot hold; DuckDB and Oracle's `BINARY_FLOAT` / `BINARY_DOUBLE` can. The violation names the column |
| Every date and time column against the range of its target type | An Oracle BC date; the twelve Oracle dates with no Gregorian label (29 February of 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400, 1500); anything before 1753-01-01 into `datetime`; anything outside 1900-01-01 to 2079-06-06 into `smalldatetime` |
| Every character of an overridden `char` / `varchar` column against the target database's default code page | Oracle sources included |

- Loss of precision is not a violation: a value rounded to fit `datetime`, `smalldatetime` or a narrower numeric scale loads silently.
- **The code-page test.** Scoot reads the target database's default collation with `DATABASEPROPERTYEX`, asks the server once which code points U+0000–U+FFFF that code page holds (cast `NCHAR(i)` to `varchar` and back, keep those unchanged under a binary comparison), builds a character class from the answer, and tests each such column with one regular expression. A table built into scoot is the wrong source. **Not run:** U+0000 through the write path, the statement path (1,000 rows or fewer), characters above U+FFFF beyond one example, columns longer than about 40 characters.
- **The failure reports**, for every offending column in one failure: the column, the target type and its bound or range, the number of offending rows, and up to five distinct offending values written as the source prints them. The message tells the author to handle the values in the query. The run's result and its log have all of it; scoot's records keep the columns, the types and the counts, and none of the values (decided with the owner in December 2026, #394). The same holds for the keys a merge fails over (section 4).
- The check is scoot's own because the extension's bulk path truncates an over-length value silently and SQL Server replaces a character outside a code page silently. It is kept even if a later extension rejects such values. *(Superseded: the check is kept; under scoot's bulk encoder the server refuses an over-length string or binary, errors 4815 and 2628, and the check stays because it fails before anything is sent and names the column, bound, row count and values, ADR 0014.)*

### 9. A pipeline run

A pipeline run has four stages, always in this order: **extract** (read the source into DuckDB), **check**, **load** (fill the load table), **apply** (the control transaction that changes the target). Only apply touches the target.

**SQL Server access (ADR 0002, "No Go SQL Server driver").** Every SQL Server statement goes through the `mssql` extension, behind one internal package. That package enforces: *(Superseded: this and the six rules below; every statement goes through go-mssqldb, and ADR 0002 says where each rule went, ADR 0014.)*

1. Any statement error rolls the transaction back. `COMMIT` is never sent after an error, because it would report success and commit nothing.
2. A connection is always rolled back before it is released.
3. The control transaction runs with `XACT_ABORT ON`.
4. Lock results are read with `mssql_scan`. Session-owned locks are not used.
5. Errors are parsed into one error type carrying the SQL Server number (zero when there is none, as for a timeout) and the raw text.
6. The control connection sends a trivial statement about once a minute while it waits. A precaution: the need is unproven.

**The control transaction.** Each pipeline run opens one transaction on a dedicated connection and takes the target's lock in it without waiting. It holds the lock while other connections load, then changes the target and writes the final state in that same transaction, in one commit.

**Locks.** Both are transaction-owned application locks taken in the environment's default database.

- The **target lock** is named for the target's `database.schema.table`, lower-cased and hashed to fit. A pipeline run that finds it held fails at once and the run carries on.
- The **run lock** is named for the run id. Each run takes it in a transaction that does nothing else and holds it until the process exits. Before starting each pipeline run scoot runs a trivial statement on that connection; if it is gone, the run stops.
- There is never a stale lock: SQL Server frees both when the connection goes.

**The load table.**

- A bare heap with the target's column definitions, in the target's own database and schema, named `scoot_load_<target table name>`, shortened with a hash when the target's name is over 117 characters. The target lock covers it.
- At the start of a pipeline run, after the lock is taken, scoot drops whatever table holds that name.
- Under a sweep (#322) a second table of the same sort stands beside it for the length of the pipeline run, the key table, named for it with `$keys` at the end, which no target's name can hold. A pipeline run drops whatever holds that name too, swept or not (ADR 0004).
- The staged extract is cut by DuckDB row number into equal slices: one per 100,000 rows, up to the environment's `load_connections`. Each slice is one atomic bulk `INSERT` on its own connection. `COPY (FORMAT bcp)` is never used: it splits the target's name on `.` and `/`. *(Superseded: one scan of the extract table hands chunks to the load connections, each one atomic bulk copy written by scoot's encoder, ADR 0014. The count of connections is unchanged.)*
- Every slice goes by the extension's bulk path, whatever its size. The extension sends an insert of `mssql_insert_bcp_threshold` rows or fewer (1,000 by default) as `INSERT` statements with the values written as text instead, and on SQL Server 2019 that path was measured to land a subnormal `float` as 0, to drop the sign of a `float` or `real` −0, and to drop a backslash that ends a line inside a string; the bulk path lands all three exactly. Scoot sets the threshold to 1, its lowest value, once and globally. One row is still not over the threshold, so a slice of one row is written twice and one of the two copies deleted, in the load table, before the control transaction sees it. *(Superseded: there is no extension, threshold or second path, ADR 0014.)*
- A bulk path error carries no SQL Server error number, so a failed load's `sql_error_number` is `null`. *(Superseded: `sql_error_number` is filled from a SQL Server error, ADR 0018.)*
- When a slice fails, scoot cancels the others, drops the load table on a best-effort basis and fails the pipeline run.
- **When it is dropped (#281).** Append, group replace and merge drop it in the control transaction, after the move. A first run and a definition change rename it. After a swap by `TRUNCATE` and `SWITCH` it is empty, and scoot drops it just after the commit. The first `TRUNCATE` in a database since the database started can leave its transaction a shared lock that every `DROP TABLE` in the database needs to itself, so a transaction that truncates and then drops can deadlock with any other drop there. No control transaction does both.
- A drop after the control transaction, after such a swap or after a failure, takes the target's lock again first, so it never drops the load table of another run of the target. It is best effort: when it fails, or another run holds the lock, the pipeline run's outcome stands, scoot warns, and the next run of the pipeline that loads drops the table. *(Added 30 December 2026: after a stop the warning says that the lock is still held, by this run's own transaction while SQL Server rolls it back or by another run, since #510 closes the connection of a statement the server does not confirm.)*
- An empty extract under append, group replace or merge on a managed target creates no load table and touches nothing: a pending added column or clustered index change is not made, and waits for a run that extracts rows. `plan`, which reads no rows, says so beside such a change. A first run always creates the load table, even with no rows, and takes the first-run apply below; the change summary is zeros (`groups_replaced` 0 under group replace), `discarded` is false, and the pipeline's closing log line says the target was created empty.

**Apply.**

| Case | Inside the control transaction |
|---|---|
| Full, target definition unchanged | `TRUNCATE` the target, then whole-table `SWITCH` from the load table, which is dropped after the commit. The table keeps its identity, so grants on it and views over it survive |
| A first run; full with a definition change; a full refresh with a definition change | Drop the target and rename the load table. Grants made directly on the table are lost; schema-level grants survive |
| A full refresh of an append, group replace or merge pipeline, definition unchanged | The same swap as full |
| Append | `INSERT INTO target WITH (TABLOCK) SELECT` from the load table |
| Group replace | Delete the target rows of every group present in the load table, matched with `INTERSECT` and under `TABLOCK`, then the same insert |
| Merge (#286) | Delete the target rows whose key is in the load table, matched by equality and under `TABLOCK`, then the same insert |

- Full builds the declared clustered index on the load table after it is filled and before the swap, on a worker connection outside the control transaction. Under append, group replace and merge the load table stays a heap and the insert sorts into the target's index.
- Under append, group replace and merge, an added column and a changed or removed clustered index are applied inside the control transaction just before the move.
- Append, group replace and merge write each row twice. That is the accepted cost of one commit for target and state (ADR 0004).
- After every control-transaction commit scoot calls `mssql_invalidate_cache()`. *(Superseded: there is no catalog cache to invalidate, ADR 0014.)*

**Readers.** They never see a half-loaded target. Under full they see the old rows until the swap. Under append, group replace and merge they wait for the whole move. Scoot never kills a reader: it sets `LOCK_TIMEOUT` in the control transaction to the environment's `lock_wait_seconds`, and a blocked swap or move fails the pipeline run with a lock-timeout error. A first run's says that it was no reader: naming the new table waits for another swap in the database, and for `sp_rename`, which SQL Server compiles once for each database and for one session of the server at a time (#283). Measured on SQL Server 2019 (#83): `SET LOCK_TIMEOUT` sent through `mssql_exec` holds for the rest of the control transaction and is gone when the connection goes back to the extension's pool; the blocked statement fails with error 1222, which the extension's error text carries, and the reader's transaction is untouched. *(Superseded: `mssql_exec` and the extension's pool and error text are gone; `LOCK_TIMEOUT` and error 1222 stand, ADR 0014.)*

**Timeouts.** Scoot sets `mssql_query_timeout` to 0 (no limit) once, globally, and has no statement-timeout setting for Oracle and SQL Server. *(An SSAS source has `time_limit_minutes`, #123.)* The lock wait and Airflow's task timeout are the bounds, and connecting to an Oracle source has 30 seconds, from reaching the server to the last statement before the first read (added by #436). A bulk round trip has a fixed 30 second limit scoot cannot change, and a bulk insert blocked by a lock is bounded by nothing, which is harmless because bulk inserts only go into a load table. *(Superseded: there is no `mssql_query_timeout` and no fixed bulk timeout of the extension's, ADR 0014.)*

**Recovery model.** Scoot behaves the same under every recovery model and never changes one. Under `FULL` recovery the moves are fully logged and scoot has no second path.

**Not established:**

- The cost of building a clustered index after the load. The only figure, 96 to 129 seconds for 5,000,000 rows, came from a busy server; the re-measurement was asked for and not reported.
- The production recovery model.
- Throughput figures (573,000 rows a second into a heap over eight connections; about 385,000 end to end for load-then-insert) are from a busy shared dev server in `SIMPLE` recovery.

### 10. State schema

A `_scoot` schema in the environment's default database. Every run and every managed target carries the project's name, so two projects can share a database. Each environment has its own. Six tables, the last added by #289; there is no lock table. All times are UTC from SQL Server's clock. The run record is pruned only where the environment sets a retention period (below). What an engine upgrade promises of these records, and what a migration may do to them: [Changing scoot's records](../maintainers/changing-the-records.md).

**`runs`**: one row per `scoot run`.

| Column | Holds |
|---|---|
| `run_id` | Primary key. A version 7 UUID generated before scoot connects to anything |
| `project`, `environment`, `engine_version` | |
| `selectors`, `excludes` | As given, as JSON arrays |
| `full_refresh`, `run_key` | |
| `reread` | Added by #297 (state schema version 3). Whether a reread was asked for; 0 for every run of an engine before it, none of which could reread |
| `sweep` | Added by #321 (state schema version 4). Whether a sweep was asked for; 0 for every run of an engine before it, none of which could sweep |
| `invoked_by` | The SQL Server login and the client host name |
| `started_at`, `finished_at` | |
| `outcome` | `running`, `succeeded`, `failed`, `interrupted` |

**`pipeline_runs`**: one row per pipeline per run.

| Column | Holds |
|---|---|
| `run_id`, `pipeline` | Primary key |
| `target` | The target as a three-part name. The project is the run's |
| `strategy`, `group_by` | As declared for this run, grouping columns in the extract's spelling. A pipeline run that is skipped, or that fails or is interrupted before its source's metadata is read, has no extract to take the spelling from and records the file's |
| `discarded` | Whether the target's rows were discarded (full, or a full refresh) |
| `started_at`, `finished_at` | |
| `outcome` | `running`, `succeeded`, `failed`, `skipped`, `interrupted` |
| `skip_reason` | |
| `extract_ms`, `check_ms`, `load_ms`, `apply_ms` | One per stage |
| `rows_extracted`, `rows_inserted`, `rows_deleted`, `groups_replaced` | The change summary |
| `definition_change` | A short text of what was applied; NULL when nothing changed |
| `error_code`, `error_number`, `error_message` | The pipeline error's code from the closed set, the SQL Server number when there is one, and the first error's text, less the values of rows that scoot shows in it: a failed check and a merge that fails over its keys record the columns and the counts. All NULL unless the pipeline run failed or was interrupted |
| `declaration_fingerprint` | The fingerprint of the declaration: a SHA-256 of the text of the pipeline file and of the query files it names, by a [method that never changes](../maintainers/changing-the-records.md#the-fingerprint-of-the-declaration) |
| `source`, `source_kind`, `source_object` | The source's name; `oracle`, `sqlserver` or `ssas`; and the source object as declared, or `a query` |
| `total_rows` | How many rows the target held after the pipeline run; NULL unless it succeeded |
| `read_from`, `read_to`, `read_reason` | Added by #286 (state schema version 3). What a merge read: the value it started from, the watermark it recorded and why. NULL for every other strategy. See below |
| `late_rows`, `furthest_late` | Added by #286 (state schema version 3). How many rows of a merge arrived below the recorded watermark, and how far below it the furthest was. NULL where they were not counted. See below |
| `sweep_compared`, `sweep_missing`, `sweep_different`, `sweep_not_at_source`, `sweep_ranges`, `sweep_ms` | Added by #321 (state schema version 4). What the pipeline run's sweep compared and found. All NULL where no comparison was made. See below |

The fingerprint of the declaration and the source's three columns were added by #272. Every pipeline run records them when its row is inserted, a skipped one too, and they are NULL only for a pipeline run made by v0.1.0: "not recorded".

`total_rows` was added by #273. It is written in the control transaction and worked out, not read there: reading table metadata after the transaction's own DDL deadlocks with other pipelines. For Full, a first run and a full refresh it is the rows inserted. For Append, Group replace and Merge it is the rows before, less the rows deleted, plus the rows inserted, and so after an empty extract the rows before. "Rows before" is the count read from table metadata once the target's lock is held. SQL Server documents it as approximate, so the total can only hint that a table was changed by hand, and it is never put below the rows inserted. NULL for a pipeline run that succeeded means "not recorded".

`read_from`, `read_to` and `read_reason` were added by #295, and apply under merge only. A value is written as the watermark's [format 1](../maintainers/changing-the-records.md#the-watermark-format-1) writes it.

- **`read_from`** is the value the read started from, itself included, whatever was taken off the watermark to get it. NULL when every row was read. Where a value was rounded as it was read, or the column has changed type since, the filter sent begins a little below it, so that no row is missed; that is not recorded.
- **`read_reason`** is why: `record`, from the recorded watermark; or everything, for `first_run`, `full_refresh`, `reread` (added by #297: the run was asked for one, and would have gone on from the record or stopped at a damaged one; since #298 it is also the reason of a reread from a value, whose `read_from` is that value), `watermark_missing`, `watermark_changed`, `column_added`, `no_value_recorded` (no row so far had a value that could be the watermark) or `no_watermark` (the pipeline declares none). A merge that declares no watermark says `no_watermark` on a first run and a full refresh too. A later engine may add a reason.
- **`read_to`** is the watermark the pipeline run recorded. NULL unless it succeeded, and when there is no watermark or none with a value.

`read_from` and `read_reason` are written once what the run reads is decided, before a row is read, so a pipeline run that then fails or is interrupted keeps them. One that is skipped, or that ends before that, has neither. `read_to` is written in the control transaction. No run reads any of the three back.

`late_rows` and `furthest_late` were added by #294.

- **A late row** is a row of the load table whose value, as the source has it, is below the recorded watermark, and that the target does not hold with the same key and the same value of the watermark column. A row the overlap, or a range of a sweep, merely read again is not late. One the target had lost is, under a sweep, and so is one that a changed source brought in (#328). Where a column override rounds the watermark column, the target's rounded value is the one compared, so a changed row whose old and new values round to the same is not counted.
- **When.** On the server, once the load table is filled and its keys are tested, and before the apply. Under a sweep that is after the rows the target already holds are dropped. Under `duplicate_keys: newest` that is after the older versions are dropped.
- **Which pipeline runs count them:** one that started from the recorded watermark (`read_reason` is `record`), with an overlap, or with a sweep that compared the pipeline, whether it declares an overlap or not (added by #328). With neither, nothing below the watermark is read. A rowversion takes no overlap, so only a sweep counts its late rows.
- **`late_rows`** (`bigint`) is 0 where none was late, an empty extract included, and NULL where they were not counted.
- **`furthest_late`** (`float`) is in seconds for a date and time, and the difference for a number. NULL where `late_rows` is 0 or NULL, and for a rowversion.

Both are written in the control transaction, so only for a pipeline run that succeeded, and no run reads them back.

The six `sweep_` columns were added by #329, for #321.

- **`sweep_compared`** (`bigint`) is the rows of the source whose key and watermark column were read: every row the source query returns, and under `duplicate_keys: newest` the newest of each key, since the older versions are not compared (#326).
- **`sweep_missing`** and **`sweep_different`** (`bigint`) are the rows below the start of the ordinary read whose key the target lacked, and those it held with another value in the watermark column.
- **`sweep_not_at_source`** (`bigint`) is the target's rows whose key no row of the source had.
- **`sweep_ranges`** (`int`) is how many ranges of the watermark column were read again; 0 where nothing was missing or different.
- **`sweep_ms`** (`bigint`) is how long the key read and the comparison took. It is part of `extract_ms`: a sweep adds no stage.
- **All six are written or none.** They are written in the control transaction, so only for a pipeline run that succeeded, and only where a comparison was made. NULL means that none was, or that the pipeline run did not succeed: a run that was no sweep, a pipeline the sweep had no effect on, and a sweep that failed, which has what it found in its log only. NULL never means "not recorded": no engine that could sweep left them out.
- **No range and no key is recorded,** and no column holds text from a cell. No run reads any of them back, so losing or pruning them changes nothing a run loads.

**Change summary.**

| Column | Full | Append | Group replace | Merge (#286) |
|---|---|---|---|---|
| `rows_extracted` | Extract size | Extract size | Extract size | Extract size |
| `rows_inserted` | Rows of the load table | Rows of the load table | Rows of the load table | Rows of the load table |
| `rows_deleted` | Rows the target held before, from table metadata | 0 | Rows removed from replaced groups | Rows replaced: those whose key the load table holds |
| `groups_replaced` | NULL | NULL | Groups present in the extract | NULL |

The load table holds every row extracted, less the older versions that `duplicate_keys: newest` leaves out (#292): then `rows_inserted` is below `rows_extracted`, and the closing log line says by how many. For a merge the closing log line says `replaced N rows, added M`: the rows deleted, and the rows inserted less those.

**Indexes (#278).** Beside their primary keys, `runs` has three indexes and `pipeline_runs` two, chosen by measuring the queries scoot sends: for the run key's check, the marking of dead runs, plain `status`, `status --runs` and `status --history`. What each serves and costs: [The run record's indexes](../maintainers/run-record-indexes.md).

**`targets`**: one row per managed target. This row is what makes a target managed and what the guard on the strategy, the grouping columns and the key reads.

| Column | Holds |
|---|---|
| `project`, `target` | Primary key; the three-part name, lower-cased |
| `pipeline` | The pipeline that owns it now |
| `strategy`, `group_by` | From its last successful pipeline run |
| `merge_key` | Added by #287 (state schema version 3). The merge key of that pipeline run, a JSON list in the extract's spelling; NULL unless it was a merge |
| `created_run_id`, `last_success_run_id`, `created_at`, `last_success_at` | |

A renamed pipeline keeps its target: the row is found by target and `pipeline` is updated. A pipeline deleted from the project leaves its row and its table.

**`definition_history`**, added by #276: how each managed target's definition changed.

| Column | Holds |
|---|---|
| `project`, `target`, `entry` | Primary key; the three-part name, lower-cased, and the entry's number, from 1 |
| `format`, `document` | The target definition and each column's source type, as a document of a numbered format: [the exact form](../maintainers/changing-the-records.md#the-definition-history) |
| `run_id`, `recorded_at` | The run that wrote it, which may no longer be recorded, and when |

An entry is what the target has once a pipeline run that succeeded has committed, and is written only when it differs from the last one. A changed source type is a difference; another column order, another case of a name and another spelling of a type are not. After an empty extract that leaves a definition change waiting, the change is not in it. An existing target's first entry is written at its next successful pipeline run, and is where the record begins, not a change. Entries are never rewritten, and a renamed pipeline, a full refresh and a target dropped by hand leave them. The history only informs: `plan` and `run` compare with the live table. A last entry that cannot be read is a warning, and a new one is written.

**`load_state`**, added by #289 (state schema version 3): how each target's rows were loaded, where the next run needs more than `targets` says.

| Column | Holds |
|---|---|
| `project`, `target`, `kind` | Primary key; the three-part name, lower-cased, and the kind of record: `watermark` |
| `format`, `document` | The record, as a document of a numbered format: [the exact form](../maintainers/changing-the-records.md#the-load-state) |
| `pipeline`, `run_id`, `written_at` | What wrote it, which may no longer be recorded, and when |

A run reads it under the target's lock. A pipeline run that succeeds leaves only what it vouches for, whatever its strategy: a merge with a watermark writes that, and any other removes what is there. A pipeline run that does not succeed leaves it as it was.

A record of a kind or in a format the engine does not know, or with a document it cannot read, is damaged (#291). It blocks a merge, a group replace and an append as `load_state_damaged`, whatever the pipeline declares. A full pipeline, a full refresh and a first run go on, since no row stays, and clear it. So does a reread of a merge or a group replace (#297), but not one from a value (#298).

**`schema_version`**: one integer.

**When rows are written.**

1. The `runs` row is inserted at the start, `running`.
2. Each `pipeline_runs` row is inserted, `running`, when that pipeline starts, outside the control transaction.
3. On success, the final update to `pipeline_runs`, the `targets` row, the `load_state` rows and, where the definition differs, the `definition_history` entry are written inside the control transaction with the change to the target.
4. On failure, the control transaction rolls back and a separate statement marks the row `failed` with the error. A pipeline that could not take its lock is `failed`, not `skipped`.
5. The `runs` row is closed at the end. A run is `failed` when any pipeline run failed and `succeeded` otherwise, including when every pipeline was skipped.

**Creating and migrating.** `run` creates `_scoot` when it is missing and applies missing migrations in order, in one transaction under an application lock, at its start. A schema that is current is only read. Before a migration changes any table it takes the version row exclusively, waiting at most `lock_wait_seconds` for that and for every lock after it; then the run stops as `state_unwritable`, nothing changed. `plan`, `status` and `doctor` never write. A schema newer than the engine: `run`, `plan` and `status` refuse, naming both versions; `doctor` fails its `state_schema` check, naming both, reads none of scoot's records and goes on with its other checks. A schema older: `plan` and `status` refuse and say the next `run` will migrate it.

**The version checks (#269).** A newer engine may migrate the schema while a run is going, so each pipeline run checks the version twice more. Both checks wait for a migration for at most `lock_wait_seconds`, and then the pipeline run fails as `lock_timeout`, its message naming the migration.

| When | How | If the schema is newer |
|---|---|---|
| Just after taking the target's lock | An ordinary read outside the control transaction: no lock on the version is held through the extract, so a migration can commit meanwhile | The pipeline run ends before it reads its source |
| At the start of apply, before the target is touched, also when no row moves | Inside the control transaction, with `HOLDLOCK`, held to the commit: a migration waits for the apply | The control transaction rolls back; the target is unchanged and the load table dropped |

- Run and migration both take the version row before anything else they change, so whichever is second waits and neither deadlocks. Without `HOLDLOCK` a migration could commit under an apply where `READ_COMMITTED_SNAPSHOT` is on.
- The pipeline run fails with `state_schema_newer`, naming both versions, and the run stops there with the engine error of the same name, exit 2. Later pipelines are not started.
- Between the two checks a pipeline run reads the run key again, the target's record and the last entry of the definition history, each for at most `lock_wait_seconds`, or 5 seconds when that is longer. A migration may have come after the first check, or, where `READ_COMMITTED_SNAPSHOT` is on, that check may not have seen it. The first two then fail the pipeline run as `lock_timeout`, as a check does; the third is a warning.
- `plan`, `status` and `doctor` read scoot's records under the same limit, and so does every read of the target's metadata by `run`, `plan` and `doctor`: SQL Server keeps that in tables which another session's change to any table of the database holds (#283). In `run` it is `lock_timeout`; in `plan` and `status` the engine error `environment_unreachable`, which says what was waited for; `doctor` fails the check.
- What is written outside the control transaction (a pipeline run's start, failure, interruption or skip, and the run's close) is not checked. Each such statement waits for a lock for `lock_wait_seconds`, or 5 seconds when that is longer, and then the state schema counts as unwritable.

**Pruning (#277).** Where the environment sets `retention_days`, a run that succeeded or failed prunes as its last act, before the closing line. A cancelled run and one that stopped early do not. No other command prunes.

It deletes rows of `runs` and `pipeline_runs` alone, of the run's own project and environment, compared exactly, whose run started longer ago than the period. These always stay, whatever their age, each pipeline judged by itself, also one that has left the project:

1. its latest pipeline run;
2. its latest success;
3. its first failure after that success, or its first failure of all where none succeeded: the same row `status --history` names. Only a `failed` pipeline run counts;
4. anything still `running`; a run still `running` is left whole;
5. the `runs` rows these belong to. So a run may be left with some of its pipeline runs.

- **In batches of at most 1,000 rows,** both tables counted, oldest first. The rows are found first, with no lock held, and deleted by primary key, each batch in its own transaction. Its first statement is the version check of an apply, with `HOLDLOCK`: a newer engine may keep kinds of row this one does not know, so pruning stops when the schema has moved.
- **It holds nobody up.** It waits for a lock at most 5 seconds, whatever `lock_wait_seconds` says, because a migration would wait behind it and every apply behind the migration. It is the one to give way in a deadlock. One run at a time prunes in a database, under the lock `scoot:prune`; another that comes to it meanwhile, of any project, leaves its pruning to a later run and says so in an info line.
- **It is outside the run's recorded duration,** and stops after 60 seconds, leaving the rest to the next run.
- **A failure is a warning,** and changes neither the outcome nor the exit code. A cancel leaves the outcome alone too: the run is already recorded.
- **It forgets run keys** (section 11). `targets` and `definition_history` are never touched, and may name a run that is no longer recorded.

**A missing state schema.** The schema is missing when there is no `_scoot.schema_version` table; an empty `_scoot` schema created ahead of time counts as missing. `run` creates the schema only when it is absent, then migrates from zero. A `_scoot` schema holding other tables but no `schema_version` gets no special handling: the first migration fails with the SQL Server error. `plan` and `status` treat a missing schema as holding no records and say in their header that it does not exist and the first `run` creates it:

- `plan`: each pipeline is a first run, or blocked as `target_not_managed` when its table exists. `--run-key` skips nothing. The exit code follows the usual rule.
- `status`: every selected pipeline is listed as never run, exit 0.
- `status --run <id>`: fails with `unknown_run`, exit 2, the message adding that there is no state schema.
- `status --history <pipeline>`: a pipeline of the project has never run, exit 0. Any other name fails with `unknown_pipeline`, exit 2, the message adding that there is no state schema.

### 11. Failure, interruption and retries

**What a dead run leaves.**

| Died during | Target | State schema | Other |
|---|---|---|---|
| Extract, check | Untouched | `runs` and `pipeline_runs` rows `running` | Nothing |
| Load | Untouched | The same | One load table |
| Apply, before the commit | Untouched; SQL Server rolls back | The same | The load table |
| After the commit | Changed; the pipeline run is `succeeded` | Only the `runs` row is `running` | Nothing; where the target was swapped by `TRUNCATE` and `SWITCH`, the emptied load table (#281) |

- **Interrupted** is the outcome of a run or pipeline run whose process ended before recording another. A `running` row whose run lock is free belongs to a dead run; nothing is judged by elapsed time. The test is `APPLOCK_TEST` with the `Session` owner form.
- **The next run marks dead runs interrupted.** At the start of every `scoot run`, scoot marks as `interrupted` every `running` row of the same project and environment whose run lock is free. It is safe to run twice at once. `status` never writes; it tests the run lock and shows such rows as interrupted. *(Added 30 December 2026, #503: a row another session holds at that moment is passed over, and a later run marks it. After a run killed just before its commit that can be its own control transaction, which holds the pipeline run's row until the server has rolled it back.)*
- **SIGTERM and SIGINT.** Scoot cancels what is in flight and rolls back the control transaction, drops the load table on a best-effort basis, records the current pipeline run and the run as `interrupted`, starts no further pipelines and writes no rows for them, and exits within about 5 seconds. A second signal exits at once. Whatever is not recorded in time stays `running` until a later run marks it. Measured (#85): the `mssql` extension cannot interrupt a statement while SQL Server is sending nothing, as when it waits for a lock or works towards the first row of a slow query; a cancelled `WAITFOR` returned only when it ended. So scoot waits half a second for a cancelled statement and then goes on without it: the statement, and a control transaction it belongs to, end when the server answers or when the process exits, whichever is first. *(Superseded: scoot no longer goes on beside such a statement but closes its connection, #510, in the note at the end of this paragraph.)* The best-effort drop of the load table sets its own `LOCK_TIMEOUT` for the same reason. Marking dead runs reads past rows another session holds locked, so it never waits for a live run's control transaction. *(Superseded: what it measured of the `mssql` extension; a cancel stops a waiting statement through the driver, ADR 0014.)* *(Added 30 December 2026, #510: the driver waits 5 seconds for SQL Server to confirm that cancel, and then 5 more. A statement on the environment that is not confirmed within half a second has its connection closed, at which the server rolls back a control transaction it belongs to. A statement outside one may still complete, and a load table it made is dropped by the next run of the pipeline that loads.)* *(Added 1 January 2027, #511: by the owner's ruling, a stop has one limit as a whole and gives up then what is left of the clean-up. The figure, 7 seconds from the cancel, and the cut of the rollback's wait were settled in the run of release 0.3.2, as the ruling left them to the ticket. The "about 5 seconds" above is the usual case, with a server that answers. At the limit scoot closes the connection under a rollback that was not answered, and gives up what is left of the drop of the load table and of its own records, with a warning for each; a later run drops the table and marks the rows.)*
- **A connection lost during the commit.** When `COMMIT` returns an error, scoot re-reads the pipeline run's row on a fresh connection. `succeeded`: the commit landed. Still `running`: it did not, and scoot marks it `failed`. The re-read fails too: the row stays `running` and the pipeline run is reported failed with "outcome unknown, check `status`".
- **The run key (ADR 0005).** `scoot run --run-key <string>` is optional: free text up to 200 characters, compared exactly. It lasts as long as the rows of the runs that carried it: for ever, unless the environment sets a retention period, after which a retry loads an `append` pipeline again and scoot cannot detect it (#277). A pipeline that already succeeded in an earlier run with the same project, environment and run key is skipped; failed, interrupted and never-started pipelines run. Flags and selectors are ignored in the match. Each skip is a `pipeline_runs` row with outcome `skipped` and a reason naming the earlier run id and when it succeeded. A run in which every pipeline is skipped this way succeeds. Without a run key every selected pipeline runs every time, and "a retry re-runs only what failed" holds only when a run key is given.

**Not established:** the run lock was held for about 10 minutes over loopback only. A hold of hours, a real network, a client host that vanishes, and a server restart or failover are not run; they are a soak test before first production use (Testing Decisions). The design assumes SQL Server's TCP Keep Alive is on (default 30 seconds), which keeps firewall and NAT state alive on an idle connection; the operations docs say how to verify it. A dropped connection is already handled: the run stops cleanly at its next pipeline and a run-key retry redoes what is left.

### 12. `plan`

- Reads metadata only: the source's column metadata, the live target table, the target database's default collation, and `_scoot.targets`. It reads no source row of the pipeline's own statement (for an SSAS source it sends the statement, reads its schema block and stops, and a values statement is read to its end; #123; an MDX chunk with no row is passed over for the next chunk value, #306, and the columns an MDX statement with no row lacks are taken from the target, #308), so it shows no extract counts and does not run the check. The one row count shown is the target's current count, from table metadata.
- Needs a connection to the environment, and tries every selected pipeline's source once. A source that cannot be reached blocks its pipelines and the rest are planned as normal. Never writes. A CI job running it needs read-only credentials for both, including `_scoot`.
- Takes `--full-refresh`, `--reread` (#297), `--reread-from` (#298), `--sweep` (#322) and `--run-key` and previews that run, with the same refusals.
- `Run` uses the same decision function `Plan` does; nothing else decides an action or a block.

**Text layout** (not a contract): a header (project, environment, pipelines selected, a line saying no source rows were read, or, since #493, one that names the pipelines whose values statement was run and says no other source row was read); a table with one line per selected pipeline in name order (mark, pipeline, strategy, target, action, definition, notes); a details section holding only marked pipelines; a one-line summary.

- Marks: blank (would run, nothing to review), `!` (something to review), `x` (blocked).
- Definition is `unchanged`, `new`, a count of changes, or `-` when it could not be derived.
- A pipeline is marked and detailed when: its definition changes (each column `+`, `-` or `~` with old and new types; a column added in place says existing rows hold NULL); the run would replace or create the table (grants lost, rows discarded); the run would create a schema; it is a first run (the whole definition); it carries a warning (on the column's line, or under the pipeline when the column has no line, as on a later run that does not change it); `--full-refresh` would discard its rows or skip it; it is blocked. Each block says what to do and, where the answer is `--full-refresh`, how many rows that would discard.

**`action`** (closed set; `null` when the pipeline is skipped or blocked):

| Code | Text | When |
|---|---|---|
| `truncate_and_switch` | `truncate and switch` | Full, definition unchanged |
| `replace_table` | `REPLACE TABLE` | Full with a definition change |
| `create_table` | `CREATE TABLE` | A first run, any strategy |
| `insert` | `insert` | Append |
| `replace_groups` | `replace groups` | Group replace |
| `merge` | `merge` | Merge (added by #286) |
| `discard_and_reload` | `DISCARD AND RELOAD` | Append, group replace or merge under `--full-refresh` |

For a merge that would run, the notes say what one row is and what is read: `one row for each order_id; reads every row`. With a watermark (#289) that is `reads changed_at from 2026-12-20 10:00 on`, or `reads every row, then keeps a watermark on changed_at`. A date and time is shown without the seconds and decimals that are zero. With an overlap (#293) it says how the start was worked out: `reads changed_at from 2026-12-20 08:00 on (the watermark 2026-12-20 10:00 less 2 hours)`.

The text table shows `SKIPPED` or `BLOCKED` in the action column from the outcome.

**Plan `outcome`:** `would_run`, `skipped`, `blocked`.

**Warning codes:** `unknown_string_length` (a string mapped to `nvarchar(4000)`), `undeclared_type` (an SSAS MDX measure with no declared type read as `float`; added by #123), `unconstrained_number` (an Oracle `NUMBER` with no precision mapped to `decimal(38,10)`; in an Oracle query result, every `DECIMAL(38,10)` column without an override). Each names its column. `reads_every_row`, added by #289, names none: a merge with a watermark will read every row, because no watermark is recorded, or it is of another column or a value the column's type can no longer hold, or because the run adds a column. `source_changed`, added by #290, names none either: a merge reads on from a watermark recorded from another source, table or query. `run` logs both as warnings.

**Skip codes** (plan and run): `protected` (a protected pipeline under `--full-refresh`), `run_key` (already succeeded under this run key).

**Block codes** (every case that plan can see from metadata):

| Code | When |
|---|---|
| `target_not_managed` | The target exists and scoot has no record of creating it |
| `strategy_changed` | The strategy differs from the last successful pipeline run |
| `group_by_changed` | The grouping columns differ, as sets ignoring case and order, from the last successful pipeline run |
| `key_changed` | Added by #286. The merge key differs, compared the same way, from the last successful pipeline run. The message names both |
| `definition_change_needs_full_refresh` | Under append, group replace or merge: a column removed, or a type, length, precision or nullability changed |
| `source_unreachable` | The pipeline's source could not be connected to |
| `column_name_collision`, `rename_column_missing`, `invalid_chunk_values` | SSAS only, added by #123: two server column names shorten to one (names both); a `rename` key matches no column; a values statement returned none, a duplicate or a NULL |
| `source_metadata_failed` | The source connected but its metadata could not be read: a source object that does not exist or cannot be seen, a query the source rejects, a missing privilege. Carries the source's error text. Also an MDX statement with no row and no column, when there is no target to take the columns from (#309) |
| `refused_type` | A source type on a refused list, `datetimeoffset` included; in an Oracle query result, a DuckDB type not in the mapping table |
| `code_page_string_in_query` | A SQL Server query result with a non-`_UTF8` `char`, `varchar` or `text` column |
| `multi_byte_code_page_override` | A `char` / `varchar` override where the target database's default code page is multi-byte |
| `override_column_missing` | `columns` names a column the extract lacks |
| `invalid_column_names` | Two extract columns differing only by case, or a name over 128 characters |
| `invalid_clustered_index` | A listed column is missing, is a `max` type, or the key exceeds 900 bytes |
| `invalid_group_by` | A grouping column is missing from the extract or is a `max` type |
| `invalid_key` | Added by #286. A column of the merge key is missing from the extract or is a `max` type |
| `invalid_watermark` | Added by #286. The watermark column is missing from the extract, or its type cannot carry one, or SQL Server does not take the pipeline's query as the source of a SELECT; or, added by #293, the overlap does not fit its type |
| `load_state_damaged` | Added by #291. Under append, group replace or merge: the target's load state has a record the engine cannot read. The message says which and why |
| `collation_changed` | Added by #303. Under group replace or merge: a grouping or key column that is `nchar` or `nvarchar` has another collation in the target than the default of its database. Added by #310: under full, and under a full refresh that keeps the table, any `nchar` or `nvarchar` column has. The message names both and says how to put it right |
| `reread_refused` | Added by #298. Under `--reread-from`: the value does not fit the watermark column, is past where the run would have started, or the run would read every row anyway. The message says what to do instead. What can be refused before the run starts is the engine error of the same name |
| `missing_database` | The target's database does not exist |
| `missing_schema` | The target's schema does not exist and `create_schemas` is false |

A pipeline blocked by `source_unreachable` or `source_metadata_failed` shows its definition as `-`. There is no block for a target whose metadata cannot be read: `plan` then fails whole with `environment_unreachable`, where `run`, which has other pipelines to go on with, fails that pipeline run as `apply_failed`. In `run`, a pipeline run connects to its source afresh, so a source that comes back during a long run is used; this is not a retry, and while a source stays down each of its pipelines costs one connection timeout. Scoot sets no connection timeout of its own.

### 13. The engine interface (ADR 0007, "Engine result types are the JSON contract")

- One operation per command: `Validate`, `Plan`, `Run`, `Status`, `Doctor`. Each takes a context and a request and returns a result and an error. `scoot --version` is a plain version function, not an operation.
- The constructor takes options, connects to nothing and loads nothing. An engine is stateless between calls and safe to call concurrently. Each call opens its own in-memory DuckDB and closes it before returning. There is no close operation. One exception: a cancelled `Run` returns within its 5 seconds, or at the stop's limit of 7 (#511), and closes its DuckDB behind it, once any statement the cancellation left running has ended, because a DuckDB cannot be closed under a statement and the statement may outlast the bound.
- Options: the environment-variable lookup, the event sink, the minimum event level, and the test-only stage points.
- The engine reads the project files and the environment variables itself. It writes nothing to stdout, stderr or a logger. It recovers its own panics and returns an error with code `internal`; the stack trace goes out as a debug-level event.

**Conventions for every request, result, event and error.**

- Plain data with JSON tags. The context and the event sink are the only non-data things crossing the interface.
- A command's `--format json` document is exactly its result, marshalled. Text forms are rendered from the same value and add no fact.
- Field names are snake case and use glossary words. A target is one three-part string. Times are UTC RFC 3339 strings; durations are integer `_ms` fields; counts are raw integers.
- Every field is always present, `null` when it does not apply. Lists are `[]`, never `null`, but for four of the plan document: `clustered_index`, `definition` and the `clustered_index` of either side of a definition change (ADR 0007, its amendment of 28 December 2026).
- Every code comes from a closed set listed here. Values may be added; none is renamed.
- The engine redacts password values from everything that leaves it.

**Requests.**

| Request | Fields |
|---|---|
| Run, Plan | `project_dir`, `environment`, `select`, `exclude`, `full_refresh`, `run_key`, `reread` (added by #297), `reread_from` (added by #298, empty when none is given) and `sweep` (added by #322) |
| Status | `project_dir`, `environment`, `select`, `exclude`, `run_id`, and, added by #274, `runs`, `limit`, and by #275, `history` |
| Doctor | `project_dir`, `environment` |
| Validate | `project_dir` |

An empty `environment` means the project's default; the CLI folds `--environment` and `SCOOT_ENVIRONMENT` into it. An empty `project_dir` on Doctor means outside a project. Log level and format are in no request.

**Error versus result.** A Go error means only "the operation could not do its job" (exit 2). Everything else is in the result, so the exit code is a function of the result and the error.

| Situation | Carried as | Exit |
|---|---|---|
| A pipeline run failed; a plan has blocked pipelines; a doctor check failed; `Validate` found problems | The result, nil error | 1 |
| The cases named by the error codes below | The engine error | 2 |
| A run stopped early because the state schema became unwritable, or a newer engine migrated it (#269) | The run result so far and an engine error | 2 |
| A run was cancelled | Run result with outcome `interrupted`, nil error | 130 or 143, chosen by the CLI |

The engine error has `code`, `message` and `problems`; a problem is `{path, line, column, message}` and only `invalid_project` fills the list.

**Engine error codes:** `invalid_project`, `no_project`, `unknown_environment`, `selector_matches_nothing`, `empty_selection`, `engine_version_mismatch`, `extension_unavailable`, `missing_env_var`, `environment_unreachable`, `state_schema_newer`, `state_schema_older`, `state_unwritable`, `unknown_run`, `unknown_pipeline` (added by #275), `reread_refused` (added by #297), `sweep_refused` (added by #327), `project_exists` (added by #518, of `scoot init`, which calls no engine), `preview_refused`, `suggest_refused`, `files_refused`, `target_lock_held` and `source_unreachable` (added by #394, whose spec says when, in its section 24), `internal`. Usage errors never reach the engine. *(Superseded: `extension_unavailable` is removed, ADR 0007, "Engine result types are the JSON contract".)*

**Cancellation.** Cancelling the context is the only way to stop a run. `Run` then rolls back the control transaction, records the pipeline run and the run as `interrupted`, and returns within about 5 seconds, and when the server does not answer at the stop's limit of 7 seconds, with what it could not record left `running` (#511). Cancelling any other operation returns the context's error and no result, whatever the cancelled statement or connection said. The engine knows nothing about signals. The CLI gives a signalled command 15 seconds to stop, then logs a warning and exits with the signal's code; a second signal ends it at once.

**Events.** The sink has one method. The engine calls it synchronously and in order, never from two goroutines at once for one run. Only `Run` emits events. An event is one flat value: `event`, `level`, `run_id`, `pipeline`, `stage`, `rows`, `duration_ms`, `outcome`, `error`, `message`.

- `event` is one of `run_started`, `pipeline_started`, `stage_finished`, `stage_progress`, `pipeline_finished`, `run_finished`, `log`, and, added by #123 for an SSAS source, `chunk_finished` and `attempt_retried`.
- `stage` is one of `extract`, `check`, `load`, `apply`.
- Warnings (for example a load table that could not be dropped) and debug SQL text are `log` events with a level.
- `run_finished` carries the same counts as the result, in a `counts` field that is `null` on every other event; the JSON log line has it too.

**Plan result.**

- Top level: `project`, `environment`, `full_refresh`, `reread` (added by #297), `reread_from` (added by #298: the value as given, or `null`; `reread` is then true too), `sweep` (added by #322: whether a sweep was asked for), `run_key`, `state_schema_exists`, `summary`, `pipelines`.
- `summary`: `selected`, `would_run`, `blocked`, `skipped`, `warnings`.
- Per pipeline: `pipeline`, `source`, `source_type`, `target`, `strategy`, `group_by`, `key`, `clustered_index`, `outcome`, `action`, `first_run`, `grants_lost`, `creates_schema`, `target_rows`, `definition`, `definition_changes`, `warnings`, `block`, `skip`, `watermark`.
- `key`, added by #286 here and in the run result, is a merge pipeline's key in the extract's spelling, and `[]` under any other strategy.
- `watermark`, added by #289 here and in the run result, is `null` for a pipeline that declares none or is blocked or skipped. Else it is `{column, recorded, overlap, reads_from, reason}`: the value recorded for this column, `null` under a full refresh and a reread of every row; the overlap as text (`2 hours`, `100`), added by #293 and `null` when none is declared; the value the read starts from, the overlap already taken off, or the value a reread was given (#298), `null` when every row is read; and why: `record`, `first_run`, `full_refresh`, `reread`, `watermark_missing`, `watermark_changed`, `column_added` or `no_value_recorded`. A value is a string, a number in full, a date and time with six decimals, a rowversion in hexadecimal.
- `sweep`, added by #322, is `null` when no sweep was asked for, and for a pipeline that is blocked or skipped. Else it is `{compares, no_effect}`: whether the run will compare the pipeline, and where not, why the sweep has no effect on it, `null` where it compares. The text form adds to the read of a compared merge `sweeps: compares the key and <column> of every row, and reads those below that are missing or differ`, and lists the pipelines the sweep has no effect on, each with why.
- `values_statement_ran`, added by #493, is `true` when this plan ran the pipeline's values statement to its end for its chunk values, whether the pipeline would run or is blocked, and `false` for every other pipeline.
- `clustered_index` is the declared key columns in key order, or `null` for a heap. It is always filled, not only on a first run, and is not part of `definition`.
- `definition` is filled on a first run and `null` otherwise; `definition_changes` is `[]` on a first run.
- A `definition` entry is `{column, type, nullable}`, one per column in the extract's order. `type` is the type as the DDL writes it, a carried collation included. A column's warnings are in `warnings` and not repeated here.
- A `definition_changes` entry is `{change, column, from, to}`. `from` and `to` are each `null` or `{type, nullable, clustered_index}`. A column change fills `type` and `nullable` on both sides and leaves `clustered_index` `null`; `from` is `null` for an added column and `to` for a removed one. An index change has `column` `null` and fills only `clustered_index`, the key columns in order; a side is `null` where there is no index.
- There is one entry per changed column and at most one for the index, in this order: changed and added columns in the extract's order, then removed columns, then the index.

| `change` | When |
|---|---|
| `column_added` | The extract has a column the target lacks |
| `column_removed` | The target has a column the extract lacks |
| `type_changed` | The type string differs, a `char` / `varchar` collation included. Nullability may differ too and shows in `from` and `to` |
| `nullability_changed` | Only nullability differs |
| `clustered_index_changed` | The clustered index is added, removed or altered |
- A warning is `{code, column, message}`; `column` is `null` when it concerns the whole pipeline. `block` and `skip` are each `null` or `{code, message}`.

**Run result.**

- `run_id`, `project`, `environment`, `run_key`, `full_refresh`, `reread` (added by #297), `reread_from` (added by #298), `sweep` (added by #322), `outcome`, `started_at`, `finished_at`, `duration_ms`, `counts`, `pipelines`.
- Run `outcome`: `succeeded`, `failed`, `interrupted`.
- `counts`: `succeeded`, `failed`, `skipped`, `interrupted`, `not_started`.
- `pipelines` has one entry per selected pipeline, including those never started (outcome `null`): `pipeline`, `target`, `strategy`, `key`, `outcome`, `skip`, `error`, `rows_extracted`, `rows_inserted`, `rows_deleted`, `groups_replaced`, `extract_ms`, `check_ms`, `load_ms`, `apply_ms`, `watermark`, `sweep`.
- `sweep`, added by #322, is `null` where no comparison was made. Else it is `{compared, missing, different, not_at_source, ranges, ms}`: the rows the key read compared, how many of those below the start of the ordinary read the target lacked and how many it held with another watermark value, how many rows of the target have a key the source no longer has (added by #325; 0 when none has), the number of ranges read again, and how long the key read and the comparison took. It is there once the comparison is made, whatever became of the pipeline run after it. The time is part of `extract_ms`.
- `watermark` has the fields it has in a plan, and `value`, what the pipeline run recorded; `rows_without_value` and `rows_ahead`, the rows every run reads again, for a NULL and for a date more than a day ahead; and, added by #294, `late_rows` and `furthest_late`, as section 10 has them. `value` and the last two are `null` unless the pipeline run succeeded.
- Pipeline `outcome`: `succeeded`, `failed`, `skipped`, `interrupted`.
- A pipeline `error` is `null` or `{code, message, sql_error_number}`.

**Pipeline error codes:**

| Code | When |
|---|---|
| Any block code above | The pipeline is blocked; it fails before touching the target |
| `target_lock_held` | Another run holds the target's lock |
| `extract_failed` | The source read failed while reading rows |
| `empty_extract` | An empty extract under full or a full refresh, without `allow_empty` |
| `check_failed` | The check before writing found a violation; or, under merge (#286), the extract has one key on more than one row, a tie for the newest row under `duplicate_keys: newest` included (#292), a key that is equal to one the target holds only as the target compares them, or, under `duplicate_keys: newest`, two such keys in the extract (#305); all are found once the load table is filled |
| `load_failed` | A slice of the load failed |
| `lock_timeout` | The apply, or the comparison of a merge's keys with the target's before it (#288), waited longer than `lock_wait_seconds`; or a version check, or a read of scoot's records or of the target's metadata before the apply, waited too long, as for a migration (section 10) or another run's swap |
| `apply_failed` | Any other failure inside the control transaction |
| `outcome_unknown` | The commit returned an error and the row could not be re-read |
| `state_schema_newer` | A newer engine migrated the state schema while the run was going (section 10). The run stops |

**Status result.**

- `project`, `environment`, `state_schema_exists`, `run`, `pipelines`.
- `run` is `null`, or under `--run` the header: `run_id`, `outcome`, `run_key`, `select`, `exclude`, `started_at`, `finished_at`, `engine_version`, `full_refresh`, `reread` (added by #297), `sweep` (added by #329), `invoked_by`.
- Per pipeline: `pipeline`, `target`, `outcome` (`null` for never run), `run_id`, `started_at`, `duration_ms`, the four change-summary numbers, `error`, `last_success_at`, `strategy`, `group_by` (`[]` where there is none), `discarded`, the four stage durations, `skip_reason`, `definition_change`, `declaration_fingerprint`, `source`, `source_kind`, `source_object`, `total_rows`, `read_from`, `read_to`, `read_reason`, `late_rows`, `furthest_late`. Each is as section 10 has it, and `null` where it does not apply. Added by #329: `sweep`, which is `null` where no comparison is recorded and otherwise `{compared, missing, different, not_at_source, ranges, ms}`, the six `sweep_` columns of section 10 as a run result writes them. `not_recorded` never names it.
- `not_recorded`, per pipeline, names the fields that are `null` because the engine that made the pipeline run was too old to record them; `[]` when there are none, and for a pipeline that has never run.
- An `outcome` here, of the run or of a pipeline, is one of the four a run records or `running`: started, not finished, and its run lock still held. Only `Status` returns `running`. A `running` row whose run lock is free is shown `interrupted`.
- `runs`, added by #274, is the list `--runs` asks for, newest first, and `[]` when it was not asked for; under `--runs` `pipelines` is `[]`. Per run: `run_id`, `outcome`, `run_key`, `started_at`, `duration_ms`.
- `history`, added by #275, is the pipeline `--history` asks for, and `null` when it was not asked for; under `--history` `pipelines` and `runs` are `[]`. It has `pipeline`, `target`, `in_project`, `failure`, `definition_history`, `load_state` and `pipeline_runs`, whose entries are those of `pipelines`, newest first, with `last_success_at` `null`. `failure` is `null` when the pipeline has not failed since it last succeeded, and otherwise has `last_success` (`null` when none is recorded) and `first_failure`, each `{run_id, started_at}`, `declaration_changed`, and `not_recorded`, which names `declaration_changed` when one of the two has no fingerprint of the declaration. `definition_history`, added by #276, is every entry of `target`, newest first, whatever `--limit` says, and `[]` when there is none. Each has `entry`, `run_id`, `recorded_at`, `columns` of `{column, type, nullable, source_type}`, `clustered_index` (`null` for a heap), `compared_with`, the number of the entry before, and `changes`. A change is `{change, column, from, to}` as in `definition_changes`, each side having `source_type` too, and `change` can also be `source_type_changed`. `compared_with` is `null` and `changes` is `[]` where there is nothing to compare: for the first entry, for one that cannot be read, whose `unreadable` says why and is otherwise `null`, and for the one after it. The stored document is never in it. `load_state`, added by #296, is what is recorded about how `target`'s rows were loaded, and `null` when there is no merge key, no watermark and no damaged record: `key` (`[]` for none), `watermark`, which is `null` or `{column, value, run_id, written_at}`, `value` being `null` when none has been found yet, `damaged`, `null` or why the record cannot be read, and `being_written`. Its stored document is never in it either.
- `Status` reads the state schema alone: it needs the environment's variables and the `mssql` extension, and neither a source's variables nor the extension that reads its kind of source. *(Superseded: it needs no extension, #224.)*

**Doctor result.** `checks`, each `{check, subject, ok, message}`; `warnings`, each `{code, subject, message, statement}`; `summary` `{checks, failed, warnings}`. `statement` is `null` except where section 14 says otherwise.

**Validate result.** `valid`, `files`, `env_vars`, `problems`, a problem having the same shape as in the engine error. `env_vars` is the name of every environment variable the project refers to, in name order, each once; `validate` reads none of them. The text form ends with the same names.

### 14. `doctor`

Read-only. Every check that can be evaluated runs even after another fails. Outside a project it runs only the checks that need none.

A **check** is something this container needs in order to run and that can be tested now. A **warning** is something found that an operator may want to act on but that stops nothing; warnings never change the exit code.

| `check` | `subject` | Passes when | Outside a project |
|---|---|---|---|
| `engine_version` | The engine | The project's `engine` equals the running version. Reports the engine and DuckDB versions | Yes (reports only) |
| `extension_loads` | `mssql`, `oracle_scanner` | The extension loads and its version matches the lock. `doctor` loads every extension *(Superseded: the check is removed, ADR 0007, "Engine result types are the JSON contract".)* | Yes |
| `ca_bundle` | The path | When `SSL_CERT_FILE` or `SSL_CERT_DIR` is set: the path exists, is readable by the container's user and, for the file, holds at least one certificate. The image presets `SSL_CERT_FILE`, so it always runs | Yes |
| `temp_dir` | The path | The temp directory is writable. The message gives its free space; no amount of free space fails it | Yes |
| `memory_limit` | The engine | Always. Reports the DuckDB memory limit in effect | Yes |
| `env_var_set` | The variable's name | Each variable the project's sources and the chosen environment refer to is set. Names only, never values *(Superseded in part by #506: not the variables of a `user` and a `password` whose connection's `authentication` is a variable that does not hold `password`.)* | No |
| `environment_connects` | The environment | The environment's instance connects | No |
| `state_schema` | The environment | No state schema is found (by the definition in section 10; the message says that it is missing or is not visible to this login, and that the first run creates it if it is missing: changed by #428, since SQL Server shows a login only what it has some right on), older than the engine (the next run migrates it) or current (the message gives its version). Fails when it is newer than the engine, naming both versions, or when its version cannot be read. Under a newer schema `doctor` reads none of scoot's records and makes its other checks, and the `target_without_pipeline` warning is left out | No |
| `database_exists` | The database | Once for each distinct database the environment's default or any pipeline's target names: the database exists. Scoot never creates one. A pass reports the recovery model (`exists; recovery model SIMPLE`). A failure of a database that needs the right to create a schema says that `doctor` did not ask for that right there: added by #429 | No |
| `create_schema_right` | The environment | Only where `create_schemas` is true, or no state schema is found (it is missing, or not visible to this login): the login may create a schema in each database that was asked, which a pass names. Left out where no database could be asked: changed by #429, since it passed without asking | No |
| `source_connects` | The source | Every source in the project connects and answers a trivial query | No |

- A certificate refusal fails the connection check, not a check of its own. The message keeps the extension's reason (`unable to get local issuer certificate`, `hostname mismatch`, `IP address mismatch`, `self-signed certificate`) and replaces its trailing advice with advice naming `host_name_in_certificate`, `trust_server_certificate` and `SSL_CERT_FILE`. A run that fails to connect uses the same wording. *(Superseded: the reason is the driver's, ADRs 0014 and 0018.)*
- A check that depends on one that failed is left out of the result, not reported as failed, so one fault shows as one failure. A connection check is left out when a variable it needs is unset. When `environment_connects` fails, `state_schema`, `database_exists`, `create_schema_right` and the warnings read from the instance are left out. `summary.checks` counts the checks reported.

| Warning `code` | `subject` | Given when | `statement` | Outside a project |
|---|---|---|---|---|
| `orphan_load_table` | The table | A `scoot_load_*` table no current pipeline owns: a load table or, since #322, the key table of a sweep, which the message says | Its `DROP TABLE` statement | No |
| `load_tables_unread` | The database | Its load tables could not be listed, so an `orphan_load_table` warning may be missing; the message says why. Added by #361: `doctor` said nothing before. The list is read up to four times where it was a deadlock victim, which a run changing any table of the database can make it | `null` | No |
| `target_without_pipeline` | The target | A managed target whose pipeline is gone | `null` | No |
| `targets_unread` | The environment | The managed targets could not be read from `_scoot`, so a `target_without_pipeline` warning may be missing; the message says why. Added by #392: `doctor` said nothing before. It is not given where `state_schema` says there are no records for this engine to read: the schema is missing or not visible to this login, is newer, or its version cannot be read | `null` | No |
| `short_password` | The variable's name | A password variable's value is shorter than 6 characters, so it is not redacted. The name only, never the value | `null` | No |
| `dev_build` | The engine | The build has no stamped version, so `engine_version` compared nothing | `null` | Yes |

- Scoot never drops an orphan load table or a target without a pipeline; `doctor` only lists them.

### 15. Streams, logging and exit codes

**Streams.** stdout carries only a command's result: the `plan` table, the `status` table, `doctor`'s lines, `validate`'s problems, or the one JSON document under `--format json`. stderr carries log lines and errors. `run` has no result document: everything it prints is a log line on stderr. Validation problems found by `plan` or `run` use `validate`'s `path:line: message` lines, on stderr, followed by one `ERROR` line.

**Flags.** `--log-format text|json` (also `SCOOT_LOG_FORMAT`), default `text`, never chosen by detecting a terminal. `--log-level debug|info|warn|error`, default `info`; SQL statements appear only at `debug`. Colour only when stderr is a terminal and `NO_COLOR` is unset. `--format json` on `plan`, `status`, `doctor` and `validate` (`files` added by #394, `init` added by #518); with exit 0 or 1 the document is complete, with exit 2 stdout is empty.

**Text line** (not a contract): UTC timestamp to the second, level, pipeline name or `-`, message. Numbers carry thousands separators. The full run id is in the first and closing lines only. *(Superseded in part by #507: where an env file is read, the line that says so comes before the first line of the run.)*

**JSON line** (a contract): an event with `time` added (UTC, RFC 3339 with milliseconds) and the message as `msg`. Every line has `time`, `level`, `msg`, `run_id`, `event`; lines about a pipeline add `pipeline` and, where they apply, `stage`, `rows`, `duration_ms`, `outcome`, `error`. `signal_received` is one more `event` value, written by the CLI itself.

**What a pipeline run logs.** One line when each stage finishes, with rows and duration. During a stage longer than 60 seconds, one progress line every 60 seconds with rows so far. One outcome line per pipeline, with the reason when it is skipped. A reread (#297) has one more line per pipeline before its extract: what is read for it, or that it has no effect there and why. So has one from a value (#298). Under a sweep (#322) each pipeline has one line before its extract: that it sweeps, or that the sweep has no effect on it and why; a pipeline that is compared has a second once the comparison is made, with what was found and the range that is read as well, or how many ranges and where the lowest starts and the highest ends (#324), and its outcome line ends `the sweep compared 150,000 rows in 476 ms: 1 missing, 1 different, read again in 1 range`, or `nothing is missing or different`. Where the target holds rows whose key the source no longer has, a warning follows the second line (#325): `<target> holds 2 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay`. The key read and the comparison report their progress as the extract stage's.

**What a run that migrated logs (#495).** One info line straight after `run_started`, a `log` event with no field of its own: `migrated the state schema from version 1 to version 5 in 1.0 s`. The time is that of the whole migration, the wait for its lock included. A run that finds the state schema current, or creates a missing one, logs nothing of it.

**What `run` prints at the end.** Each failed pipeline recapped on one line with its error, then the closing line, which is always the very last line: the run id, the outcome word (`succeeded`, `failed` or `interrupted`), the duration, and the counts (succeeded, failed, skipped, interrupted, not started), omitting zero counts other than succeeded. On a signal: a `WARN` line saying which signal was received, then the closing line with `interrupted`.

**Exit codes.**

| Code | Meaning | Cases |
|---|---|---|
| 0 | Did its job, nothing bad found | Includes a `run` where every pipeline is skipped |
| 1 | Did its job and reports a problem | `run`: any pipeline run failed, a held target lock and "outcome unknown" included. `plan`: any blocked. `validate`: any problem. `doctor`: any check failed |
| 2 | Could not do its job | A usage error; any engine error |
| 130 | Ended by SIGINT | The same if a second signal forces the exit |
| 143 | Ended by SIGTERM | The same |

- `status` exits 0 whatever outcomes it shows, and 2 if it cannot read them.
- There is no "nothing to do" code. Warnings, a table replacement and a skipped pipeline never change the code. There is no `--strict`.
- When more than one applies, the highest wins: a signal over 2 over 1.
- A panic is caught at the top, logged as one `ERROR` line saying "internal error", and exits 2.

**`status`.** One row per selected pipeline in name order, times in UTC: pipeline, outcome, started, duration, rows in, last success. A failed or interrupted row is followed by an indented line with its error. A pipeline that has never run is listed as such. `--run <id>` shows the same for that run's pipelines under a header with the run's outcome, run key, selectors, engine version, full refresh or reread, and `invoked_by`, without the last-success column, and beneath each pipeline run the other values it recorded: skip reason, source, strategy and grouping, stage durations, whether rows were discarded, the total rows, what a merge read (where it started, the reason, and the watermark recorded), how late its rows were, the definition change, and the fingerprint of the declaration. The source, the total rows and the fingerprint of the declaration read "not recorded" for a pipeline run of an engine too old to record them. No paging.

**`status --runs`,** added by #274, lists the project's recent runs in the environment instead of any pipeline: 20, unless `--limit` says otherwise.

**`status --history <pipeline>`,** added by #275, shows one pipeline's pipeline runs in the environment, newest first, each with what `--run` shows of it: 20, unless `--limit` says otherwise. After a failure it says, whatever the limit hides, whether the declaration changed between the last success and the first failure after it, or that the fingerprint of the declaration was not recorded. Since #276 it shows how the target's definition changed: every entry of its definition history, newest first, whatever the limit. A pipeline that has left the project is shown from its records; a name with neither a file nor records is `unknown_pipeline`, exit 2. Since #296 it shows the load state of the same target: the merge key, and the watermark's column and value with the run that wrote it and when. A damaged record is shown as damaged, with why, and `status` exits 0. A record that a run holds and has not committed is not waited for: it is shown as being written, or, with `READ_COMMITTED_SNAPSHOT` on, as it was before. Plain `status`, `--runs` and `--run` do not show load state.

**`doctor` and `validate` text.** `doctor`: one line per check, status word first, then one line per warning, then a closing count. `validate`: one `path:line: message` line per problem, then a count of problems and files, or a line saying the project is valid.

**Contracts.** Stable: the exit codes, the `--format json` documents, the JSON log field names and `event` values, and every code set. Fields and values may be added; none is renamed or removed without a version bump. Not stable: every text form. The docs say not to parse them.

**Passwords.** Before any line is written, on both streams and in both formats, every occurrence of the value of a variable referenced by a `password` key is replaced with `***`, errors relayed from the extensions included. Only values of 6 characters or more are redacted. Host, port, user, database and service name may be printed. The state schema records only the environment's name. *(Superseded: there are no extensions to relay errors; the drivers' errors are redacted the same way, #224.)*

### 16. The image and release (ADR 0007, "Extensions are installed when the image is built")

- **Pins.** DuckDB is pinned by the driver line in `go.mod` and nowhere else. Extensions are pinned in one committed `extensions.lock`: name, expected version and the SHA-256 of the installed file. The lock is compiled into the engine. *(Superseded: ADR 0007, the install of extensions, is retired; scoot installs and loads none, #224.)*
- **Build.** A build stage runs a small program embedding the same DuckDB, which runs `INSTALL … FROM community` into a directory. Every installed file is checked against the lock; a mismatch fails the build. The directory is copied into the image. After each release CI attaches the directory to the GitHub release as an archive; a rebuild of that version restores from it and still checks the hashes. Signature checking stays on. A plain download of the same files fails the signature check. *(Superseded: ADR 0007, the install of extensions, is retired; scoot installs and loads none, #224.)*
- **Image.** `gcr.io/distroless/cc-debian12:nonroot` pinned by digest, `linux/amd64` only. It holds the scoot binary and the extension directory at a fixed path: no shell, no project, no private CA. The entrypoint is `scoot` and the working directory `/project`. The project arrives as a bind mount or baked into a derived image. The spike image was 228 MB. *(Superseded: the image holds no extension directory, #224; its binary is built on Enterprise Linux 9 and published beside it, ADR 0013.)*
- **Publishing.** GitHub Actions builds on a version tag push and publishes to GHCR. Pull requests build without pushing. A make target produces the same image locally. A server that cannot reach GHCR takes it by `docker save` and `docker load`. No signing or SBOM. *(Superseded: a release is the image and two binaries, see `docs/maintainers/releasing.md`, #230.)*
- **Versions.** The engine version is semver, set by the git tag and stamped in at build. The image tag is exactly that version; a tag is never pushed twice and there is no `latest`. `scoot --version` prints the engine, DuckDB and each extension version; the image carries the same as labels. *(Superseded: `--version` and the image's labels give the engine and DuckDB versions only, #224.)*
- **Start-up.** The extension directory is the fixed image path, with auto-install and auto-load off; the engine never downloads. `mssql` is always loaded. A source extension is loaded only when a selected pipeline uses a source of that type. After loading, the version DuckDB reports is compared with the lock. A missing file, a failed load or a version mismatch is exit 2 (`extension_unavailable`), naming the extension, what was expected and what was found. File hashes are checked at build only. *(Superseded: ADR 0007, the install of extensions, is retired; scoot installs and loads none, #224.)*
- **Working data.** DuckDB runs in memory with no database file. Spill goes to `/tmp/scoot`, or `SCOOT_TEMP_DIR`. The memory limit is DuckDB's default, 80% of what the container is given, or `SCOOT_MEMORY_LIMIT`. *(Outside a container it is 80% of the machine's memory, see `docs/reference/variables.md`, #230.)*
- **Certificates.** The image ships only public CAs. A site supplies its CA by mounting a bundle readable by user 65532 and setting `SSL_CERT_FILE`, which replaces the public CAs for the process (`SSL_CERT_DIR` adds to them), or through a derived image. A server reached by an alias or address needs `host_name_in_certificate`. A server presenting SQL Server's self-signed fallback certificate can only be reached with `trust_server_certificate: true`. **Not tested:** a chain with an intermediate CA, an expired or wildcard certificate, SQL Server 2016 and 2017 as the server, a real network, Oracle over TCPS. **Known risk:** the extension requires TLS 1.2; an old instance that cannot speak it would be unreachable. *(Superseded: the extension's TLS 1.2 risk; the floor is Go's. And `SSL_CERT_FILE` does not remove the public CAs under Go, see `docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md`, ADR 0014.)*
- **Moving to a new DuckDB version.** Confirm both extensions are published for it; bump the driver; regenerate the lock and review the diff; run the full suite including the type round trip; release as a minor version. An extension republished for the same DuckDB version shows as a failed hash check at build, and the same steps apply. Dependabot covers the Go toolchain image, the base image and modules, and is told to ignore the DuckDB driver. A base image or Go patch update is a patch release. *(Superseded: there are no extensions or lock; see `docs/maintainers/releasing.md`, #224.)*

### 17. Modules

One Go module at the repository root. Everything except the command's `main` is internal; step 1 publishes no Go API. Spikes keep their own modules outside it.

| Module | Owns | Uses DuckDB |
|---|---|---|
| `cli` | Flags, signals, the log line writer, text and JSON rendering, the exit code | Through the local engine |
| `engine` | The contract: the interface, requests, results, events, the error, the code sets, the version | No |
| `engine/local` | The implementation. Everything across pipelines: selection, ordering, carrying on past a failure, marking dead runs interrupted, events, redaction, panic recovery | Yes |
| `project` | File schema, YAML loading, strict validation, environments and variable references, selectors, JSON Schema generation | No |
| `source` | The neutral description of a source column, and the generated SELECT text for each source kind | No |
| `definition` | Type mapping, column overrides, the target definition, definition changes, DDL rendering | No |
| `plan` | Turns project, source columns, target metadata and state into each pipeline's action, warnings, block or skip | No |
| `duck` | Opens the in-memory DuckDB, sets the temp directory, loads the extensions, checks their versions *(Superseded: it loads no extension, #224.)* | Yes |
| `mssql` | The only caller of `mssql_exec`, `mssql_scan` and the bulk write. The control transaction, the six rules, the SQL error type. Reads source and target metadata *(Superseded: it is the only importer of go-mssqldb and calls no extension function, ADR 0014.)* | Yes |
| `oracle` | The only caller of `oracle_query`. Reads source metadata *(Superseded: it is the only importer of go-ora in the product and calls no extension function, ADR 0015.)* | Yes |
| `state` | The `_scoot` tables, migrations, marking dead runs interrupted, the target and run locks. Built on `mssql`; handed a control transaction, never opens a connection | Yes |
| `pipelinerun` | The four stages of one pipeline run. The three apply paths are one internal interface with three implementations | Yes |
| `sqltext`, `numtext` | Two leaves: the quoting of a name or a value written into a statement, and a number or a count written as text | No |

Rules, enforced by one unit test that walks the import graph:

- `engine` imports the standard library only, so the contract compiles without DuckDB.
- `sqltext` and `numtext` import the standard library only, and any module but `engine` may import them.
- `cli` imports `engine`, `engine/local` and `numtext`, and nothing else of scoot's. Only `cli` and tests import `engine/local`. Nothing imports `cli`.
- `state` imports `mssql`; `mssql` and `oracle` import `duck`. The access modules import the pure ones, never the reverse.
- Only `pipelinerun` and `engine/local` import across the access, state and pure modules.
- DDL text is rendered by `definition` and state SQL by `state`, as plain functions returning strings. No module other than `mssql` and `oracle` names an extension function. *(Superseded: no module names an extension function, ADRs 0014 and 0015.)*

### 18. Airflow

- One thin DAG per project. The operator's templated `environment` carries `SCOOT_ENVIRONMENT` and the connection variables, filled from Airflow Connections. Name every password variable with `PASSWORD` in it, so Airflow redacts it in Rendered Templates. Guidance, not enforced.
- Treat every non-zero exit code as failed, set no `skip_on_exit_code`, and use retries with `--run-key` set to a value that is the same across the attempts of one task and differs between schedules, such as Airflow's run id. A constant key skips every pipeline after its first success.
- The periodic full refresh is another schedule with `--full-refresh`. Staged ordering is two tasks with different selectors.
- Airflow stops the container with SIGTERM, then SIGKILL after 10 seconds; scoot's 5 second stop fits inside that, and so does the 7 second limit of a stop on a server that does not answer (#511). *(Added 1 January 2027, #511: Airflow stops the container as `docker stop` does, SIGTERM then SIGKILL after 10 seconds, and Airflow 3.1 also ends its own task process 5 seconds after it asks it to stop. On a server that answered nothing, scoot was gone 7.2 to 7.5 seconds after the signal during extract and load, and 4.7 to 4.9 during apply: before Docker's kill, and not always within Airflow's 5 seconds.)*
- A developer on the server uses `docker run --env-file <dev env file>`.
- **Not verified:** behaviour under a real scheduler and supervisor, and how the Airflow UI renders a container line that is itself JSON.

## Testing Decisions

A good test here checks what a user or a caller can observe: the rows in a target, the rows in `_scoot`, a result document, an exit code, a log line's fields. It does not check which statements were sent or how a module is arranged inside.

**Three seams, as [Testing strategy](https://github.com/druarnfield/scoot/issues/23) decided. No new seam is added.**

| Seam | What it runs | Covers |
|---|---|---|
| **The engine interface** (the main seam) | `go test` drives the engine in-process with real DuckDB, the real extensions (installed by the same build-time install the image uses, cached) and real databases *(Superseded: the tests install and load no extension, #224.)* | Every strategy end to end, the write path and swap, state rows, locks, marking dead runs interrupted, run keys, crash safety. The type cell matrix and the Oracle early-date cases as regression tests |
| **The image's CLI** | The built image's commands as a subprocess *(Superseded: there is no extension load or missing-extension start-up, #224.)* | `plan`, `run`, `status`, `doctor`, `validate`; the offline extension load; exit codes; one log stream; the SIGTERM path; start-up with a missing or wrong-version extension |
| **The pure modules** | Go only, no DuckDB | Parsing and validation of every file kind; selectors; planning against a fake catalog; DDL and statement text; load-table naming and hashing; the type mapping table; the length, NULL and date checks. `plan` text and JSON and generated DDL are golden-file tests |

- **Contract tests** pin the exit codes, the `--format json` documents, the JSON log field names and `event` values, and every code set. Redaction is tested against real driver error text. The JSON Schema drift test and the import-graph test are unit tests.
- **Databases.** Containers only in CI and locally, started by one compose file used in both: SQL Server 2019 as target and source, SQL Server 2017 as a source only, and Oracle XE 21c, the closest free match to production's 19c. A test main checks they are reachable. Not testcontainers-go. SQL Server 2016 has no Linux image.
- **Isolation.** Each integration test creates its own uniquely named project, which gives it its own state rows, and its own randomly named target schema. Tests run in parallel against shared containers and drop what they created.
- **Data.** Small test-owned SQL fixtures, written out row by row. Generated rows (seeded, deterministic) only for volume tests and the 100,000-row slice boundary.
- **Crash safety.** The engine has named stage points that exist only under a test build tag: after staging, after the load-table fill, inside the control transaction before the commit, and after the commit. A pipeline run that fetches data files has a fifth, once its file set is fetched and before a row is read (the file sources spec). At each a test can return an injected error, `SIGKILL` the CLI subprocess, send SIGTERM, or kill the control connection from the server. Each case checks the target, the state rows, what the next run marks interrupted, and the leftover load table against "What a dead run leaves", with a run-key retry test on top.
- **What runs when.** Every pull request: all three seams against the containers with small data, within 15 minutes, and an image build that is not pushed. On demand or on a schedule, never blocking a merge: volume tests. By hand: the dev-server suite. No automatic retry of a failed test.
- **The hand-run dev-server suite** points the same integration tests at the dev SQL Server and dev Oracle 19c through environment variables, in a `scoot_test` schema. It runs before a release and after any DuckDB or extension upgrade. It also holds: the run-lock soak test, once before first production use (hold the lock for several hours from another host, idle between statements, then kill the client host and restart the server; the next run must mark the rows `interrupted` and a running process must stop cleanly at its next pipeline); connecting to the 2016 and 2017 instances over TLS 1.2; and the items marked not run above that only a real server can settle. *(Superseded: there is no extension to upgrade, #224.)*
- **Prior art.** No scoot code or tests exist yet. The spikes on their branches (`type-round-trip`, `generated-query-round-trip`, `oracle-early-dates`, `code-page-fit`, `mssql-control-plane`, `parallel-writes`, `join-group-replace`, `tls-ca-bundle`) hold the probe tables, the cell-by-cell comparison scripts and the relabel macros that the regression tests are built from. The plan prototype on its branch holds the layout the golden files start from.

## Out of Scope

- Build-order steps 2 to 6: watermark *(added by #286, under merge)*, window and fingerprints; file sources; SSAS; the UI; the Windows client.
- `scoot serve --stdio`, `scoot ui`, and the engine interface as a wire protocol.
- Dependencies between pipelines. `depends_on` is reserved only.
- Any command that writes project files *(superseded in part by #518: `scoot init` starts a project)*, a canonical file layout, and `scoot fmt`.
- Adopting an existing table as a managed target.
- Checks on data (row-count bounds, uniqueness), schema drift policy and light shaping beyond what a query does.
- Windows authentication *(superseded by #506, with the Windows binary)*, Kerberos, Oracle wallets, TNS aliases, secret files *(superseded in part by #507: an env file sets variables)*.
- A write guard, prompt or hostname check between environments.
- Per-environment database aliases for three-part targets.
- Primary keys, nonclustered indexes, columnstore.
- Preserving a `datetimeoffset` offset; counting bytes for `varchar` in a multi-byte code page; a NULL, clamp or policy for out-of-range dates.
- A statement timeout, a retry inside scoot, `--fail-fast`, a concurrency flag, parallel Oracle reads. *(For an SSAS source only, #123 adds a time limit, the retry of a chunk and `chunk_connections`.)*
- `unlock`, `repair` and `clean` commands; pruning history. *(Superseded in part: a run prunes where the environment sets a retention period, #277.)*
- Image signing, an SBOM, platforms other than `linux/amd64`.
- Server access control for developers; whether dev runs share the production host; open source or internal.

## Further Notes

**Code sets.** The engine API ticket fixed the shape of the code sets and left their members to this document. The members listed in sections 12 to 14 are taken from the tickets that defined each behaviour; the code spellings are new here, except those in the plan prototype's sketch.

**Two wording changes applied throughout.** "Target entry" and "project target" in earlier tickets are "environment" (the `runs` column included). `move_ms` is `apply_ms`, and `check_ms` exists beside it.

**ADR numbers.** `docs/adr/` holds two files numbered 0002 and two numbered 0007. This document names each by its title where the number alone is ambiguous.

**Where the weight of each fact comes from.** Rules decided by grilling are stated plainly. Extension behaviour is from spikes run against the dev servers (SQL Server 2019, Oracle 26ai Free) unless marked. Every timing is from a shared dev server, most over loopback.
