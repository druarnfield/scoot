# Scoot: project foundations

Written 2026-12-17. This is the first document in the repository. It records where the project came from, what has already been tested, what is decided, what must be tested next, and what still needs planning. No scoot code exists yet.

> **Superseded on extensions.** Scoot loads no DuckDB extension: it reads Oracle and SQL Server, and writes SQL Server, through Go drivers (ADRs 0014 and 0015), and ADR 0007, the install of extensions at image build, is retired. What this document says about a pinned set of extensions, their supply chain, version lock-in and the risk of experimental extensions is kept as history.

> **Superseded on platforms.** This records the design as of 17 December 2026. Scoot is no longer Linux only or an image only: a release is an image and two native binaries, for Linux and Windows (ADR 0013), and how rows are read and written is in ADRs 0014, 0015 and 0016. Where this document says the engine runs on Linux only or that there is no native Windows engine, it is kept as history. The Windows SSH client is still not built.

## How to read this document

Every statement about the design carries one of three weights. They are kept in separate sections so nothing proposed is mistaken for something settled.

| Weight | Meaning | Section |
|---|---|---|
| **Measured** | Run and recorded in the `wh2` research repository | 3 |
| **Confirmed** | Decided by the project owner during the design discussion | 4 |
| **Working design** | Proposed during that discussion and not objected to, but not examined in detail. Expect it to change | 5 |

Anything not in those sections is open (sections 6 and 7).

---

## 1. What scoot is

Scoot is a data integration tool for SQL Server. It reads from files, databases and cubes, and loads SQL Server tables, with change detection so that only what changed is rewritten.

- **Target:** Microsoft SQL Server only.
- **Initial sources:** CSV, Excel, Parquet, Oracle, SQL Server, and SSAS (SQL Server Analysis Services).
- **Engine:** a Go program that embeds DuckDB and a pinned set of DuckDB extensions. DuckDB does the reading, staging, comparing and writing; Go does the orchestration.
- **Authoring:** a git-tracked project of declarative files, in the spirit of dbt, with a local visual editor on top.
- **Scheduling:** not scoot's job. Airflow, or any CI system, runs it.

The name implies motion, and a cheap runabout next to expensive integration suites. The command is `scoot`.

---

## 2. Where it started

### The setting

A small data team runs an analytics warehouse on SQL Server. It is fed by Excel files, Oracle, and SSAS, with **linked servers** as the glue. dbt builds a star schema in SQL Server using T-SQL. Airflow orchestrates, and runs dbt in a container through the docker socket. Reporting tools (Qlik Sense, SSRS, Power BI, Excel, Python) all read SQL Server.

### The pain

- **Getting data in.** Linked servers are unreliable and unpleasant to work with.
- **Authoring in Airflow.** The team can see when a run has failed and get on with fixing it. What they struggle with is writing DAGs. This is the main reason scoot has a visual editor and owns its own dependency graph.

### The research project: `wh2`

The idea began as a broad data engineering multitool in Go embedding DuckDB 2.x. Discussion narrowed it to two jobs:

1. Replace linked servers: read from Oracle, SSAS and Excel, write to SQL Server.
2. Provide a semantic layer: declare joins and measures once (using Malloy), compute metrics, land marts in SQL Server.

Before any Go was written, a set of SQL-only feasibility spikes tested each unknown in the DuckDB command-line shell. Those spikes, and a later round of work on SSAS, live in the research repository:

| Repository | Branch | Contents |
|---|---|---|
| `druarnfield/wh2` | `claude/vibrant-tesla-2it43d` (newest, unmerged) | Spike scripts, per-spike READMEs, findings summary, SSAS container images and write-ups |
| `druarnfield/xmla-extension` | `claude/chunked-execute` | **Superseded** by the XMLA client (spec #123). Our fork of the `hugr-lab/xmla-extention` DuckDB extension (upstream spells it that way) |

### The narrowing to scoot

The spikes showed the linked-server replacement to be the strongest result. Scoot is that job grown into a product: **data integration into SQL Server**. It is a fresh repository that inherits the research; it is not a continuation of the `wh2` code.

The semantic layer and the T-SQL translation work are **not part of scoot**. Their findings are summarised in section 3 so they are not lost.

---

## 3. What has been done already (measured)

All figures come from `wh2`. Unless noted they were taken on 2026-12-12 with DuckDB v2.0.1 on linux_amd64 (16 cores), against SQL Server 2019 and Oracle 26ai Free running in Docker **on the same host**. Each timing is a single run on an idle machine, so treat them as best cases. Nothing has been measured across a real network.

### 3.1 Summary

| Capability | Verdict | Headline |
|---|---|---|
| Write DuckDB to SQL Server | Works with caveats | 1,140,000 rows/sec when DuckDB creates the table; about 300,000 into an existing table |
| Read SQL Server into DuckDB | Works | 625,000 rows/sec; filters and aggregates pushed down |
| Read Oracle | Works with caveats | 682,000 rows/sec; pushdown works; no Oracle client needed |
| Oracle to SQL Server | Works with caveats | 345,000 rows/sec staged through DuckDB; 102,000 in one statement |
| SSAS over XMLA from Linux | Works with caveats | NTLM login, DAX and MDX all work with no Windows machine involved; needs our fork |
| Excel, CSV, Parquet as sources | **Not tested** | Excel was explicitly out of scope for the spikes |

Nothing tested came back as "doesn't work".

### 3.2 Writing to SQL Server (`mssql` extension v0.3.0)

Test: a 5,000,000-row, 10-column fact table.

| Route | Seconds | Rows/sec |
|---|---|---|
| A. `CREATE TABLE AS`, default parallel writers | 4.4 | 1,140,000 |
| B. `CREATE TABLE AS`, one writer | 18.3 | 273,000 |
| C. `INSERT ... SELECT` into an existing table | 15.2 | 328,000 |
| D. `COPY (FORMAT bcp)` into an existing table | 18.4 | 272,000 |
| Reference: CSV export, then `bcp` | 28.2 | 177,000 |

What this means for scoot:

- **The fast route makes poor tables.** `CREATE TABLE AS` produces heaps with every column nullable and every string as `nvarchar(max)`, which cannot be an index key and slows joins and grouping.
- **The route that respects a designed table is about four times slower.** Routes C and D run at single-writer speed. Why was not investigated. Scoot generates typed target tables, so this is the path it will use. See spike S2.
- **Type fidelity is exact** for every type tested: decimals to 38 digits, dates from year 1 to 9999, microsecond timestamps, booleans, Unicode including emoji, and empty string kept distinct from NULL.
- Both directions slow noticeably under CPU contention.
- ODBC was not tested (no extension published for v2.0.1).

### 3.3 Reading Oracle (`oracle_scanner` extension 0.9.0)

- No Oracle client install is needed.
- Filters and aggregates are pushed down to Oracle.
- **Stage, don't stream.** Oracle to DuckDB to SQL Server in two steps ran at 345,000 rows/sec. A single statement straight through ran at 102,000. The likely cause is that the direct path gets no parallel writers; unconfirmed.
- **Unconstrained `NUMBER` arrives as text** unless the setting `oracle_unconstrained_number` is applied *before* `ATTACH`. Setting it afterwards does nothing.
- **Very old dates shift.** `0001-01-01` arrived two days earlier, in 1 BC, which fits a Julian-calendar conversion. If so, every date before October 1582 is affected; only one value was tested. The `mssql` extension then refuses the value as out of range and the whole copy fails. Sentinel dates like this are common in source systems, so scoot needs a rule for them.
- `CLOB` was checked by length only.

### 3.4 SSAS (the `xmla` extension, our fork)

> **Superseded as a design.** Scoot's SSAS source is on its own XMLA client, not this extension (spec #123, ADRs 0010 and 0011). The numbers below are kept as history of what the fork measured; the fork is not used.

Tested 2026-12-17 against one real Tabular database (compatibility level 1500) with a 30-column query. Server, database, cube, column and measure names are deliberately kept out of both repositories; keep it that way.

**Performance of one MDX query (12,864 rows by 30 columns):**

| Client | Time |
|---|---|
| Upstream extension | 74.5 s and 100.7 s |
| Our fork | 13.7 s |
| A Windows MDX client | 11 s |
| Same query in DAX, our fork | About half the MDX time |

**What the fork changes:**

- **Speed.** Upstream re-decoded the whole message after every network read and re-shifted the parser buffer before every row. Both costs grew with the square of the response size.
- **Limits.** Response size and server wait time are options (defaults 1024 MiB and 600 s) instead of fixed at 64 MiB and 30 s.
- **Types, order and names.** Columns come back in the server's order with the server's declared types. MDX measures are `DOUBLE`. Names are shortened (`[Measures].[Name]` becomes `Name`).
- **Errors inside a response** are surfaced. Upstream read them as empty results, so any "zero rows" from the upstream extension may have been a hidden server error.
- **Chunked queries**, described next.

**Chunked extraction.** `xmla_execute` can split one statement across a list of values (typically periods) and run the chunks in parallel. The wrapping tool owns the calendar: it decides which values to load and passes them in.

```sql
COPY (
  FROM xmla_execute('secret=ssas', $statement, catalog := $database,
      chunk_column   := '[Calendar].[Month Key]',
      chunk_values   := ['202601', '202602', '202603'],
      chunk_size     := 1,
      chunk_parallel := 4,
      timeout_after  := 299,
      chunk_on_error := 'skip',
      run_id         := 'load-42')
) TO 'out.parquet';
```

| Behaviour | Detail |
|---|---|
| Progress | `xmla_run_log('<run_id>')` returns one row per chunk with status, seconds, rows and error. It lives in the process, so it is read from a **second connection to the same DuckDB instance** |
| Failed chunks | With `chunk_on_error := 'skip'` the statement succeeds with the chunks that worked; the log lists the values to re-run |
| Time limit | A multi-value chunk that hits `timeout_after` is split in two and retried. A single-value chunk that hits it fails, and the query must be made cheaper |
| Memory | Follows the chunks in flight, not the size of the run. A 24-period, 320,202-row run peaked at 688 MiB |
| Cancel | The server refused cancel-by-session for an ordinary account. Closing the connection is the only stop |

The fork's contract is in `wh2` at `spikes/03-ssas-xmla/TOOL-INTERFACE.md`, **superseded** by spec #123 and kept as history.

**Facts scoot must design around:**

- The fork is unsigned, so DuckDB must start with unsigned extensions allowed.
- The fork is built from source (about 15 minutes cold) and nothing has been offered upstream.
- MDX attribute columns arrive as text because the server declares them so. That keeps leading zeros, and means numeric or date attributes need a cast.
- The query runs when it is *planned*, so `EXPLAIN` or `DESCRIBE` executes it against the server.
- Each call opens a new connection and logs in again.
- An MDX member range `a:b` includes whatever the model sorts between the ends, which can pull in unexpected members.
- DAX is faster than MDX on a Tabular model, because the server translates MDX first.

**Untested for SSAS:** Kerberos, a Multidimensional database, `ATTACH ... (TYPE xmla)`, results of several GB, the numbers checked against a Windows client, reading the run log from a second connection during a run, and whether a stopped query really ends on the server.

### 3.5 Version constraints

- `mssql` v0.3.0, `oracle_scanner` 0.9.0, `malloy` and `polyglot` v0.7.0 all install from the community repository into DuckDB v2.0.1 and load together in one process.
- `xmla` is not published for v2.0.1 and must be built from source.
- **Extensions load only into the exact DuckDB version they were built for.** A binary that embeds DuckDB is pinned to a version every extension supports, and an upgrade waits for all of them.
- `mssql` and `xmla` describe themselves as experimental or early.

### 3.6 Research that is parked, not part of scoot

Kept here so it can be picked up later without re-running it.

| Topic | Finding |
|---|---|
| Malloy semantic layer over a DuckDB mirror | Works; results match hand-written SQL to the row; about 5 s start-up per session; the extension is an early prototype |
| T-SQL in (running T-SQL on DuckDB via `polyglot`) | 5 of 10 test queries matched SQL Server. `IIF`, string `+`, `CONVERT` with a style and `CROSS APPLY` failed or differed; **one differed silently** |
| T-SQL dbt models on dbt-duckdb | Unmodified T-SQL model files run with the session dialect set. Coverage is the limit, not dbt |
| T-SQL out (a Malloy metric pushed down to SQL Server) | Matches after two mechanical edits. `polyglot_transpile` output cannot be trusted without running it |

---

## 4. Confirmed decisions

These were decided by the project owner. Change them deliberately, not by drift.

### 4.1 Product

| Decision | Detail |
|---|---|
| Purpose | A data integration tool for SQL Server targets |
| Sources at first | CSV, Excel, Parquet, Oracle, SQL Server, SSAS |
| Implementation | A Go wrapper and orchestrator around DuckDB and its community extensions |
| Repository | Fresh. Based on the `wh2` research, not built on its code |
| Name | `scoot` |

### 4.2 Shape: a hybrid with no hosted service

Three shapes were considered:

| Option | Outcome |
|---|---|
| CLI only, run from CI or Airflow, dbt-style project | The core, but not enough alone: the team would still hand-write every file |
| Long-running web service with UI-configured pipelines | Rejected. It adds a second orchestrator beside Airflow and a service to host |
| **Hybrid: a git-committed project is the source of truth, with a UI on top** | **Chosen** |

The hybrid is delivered as a **local UI**: a web app embedded in the scoot binary and opened on localhost. It builds configuration visually by editing project files. The person then commits and opens a pull request in the ordinary way. This avoids a hosted UI that has to commit to git on someone's behalf.

### 4.3 Platforms

- *(Superseded, with the next point, by ADR 0013: there is a native binary for Linux and one for Windows.)* **The engine runs on Linux only**, packaged as a Docker image. This is how it deploys to the team's Linux server and how Airflow runs it, matching how dbt already runs.
- **There is no native Windows engine.** A Windows build of DuckDB plus every extension (above all the xmla fork and its authentication libraries) was considered and dropped.
- **Development is overwhelmingly on Windows 10.** Developers get a Windows client that behaves like an SSH client: it connects to a Linux server that has the image, makes the project available there, and runs it. The local UI remains available on Windows.
- Every team member already has SSH access to the server.

### 4.4 Orchestration and state

- **Airflow stays** as the scheduler.
- **Projects are git-tracked.**
- **Run metadata is centralised on the target SQL Server, per project,** and read through the CLI.

### 4.5 Change detection

Not change data capture. Four ways to load, chosen per pipeline:

| Strategy | Source needs | Behaviour |
|---|---|---|
| Full | Nothing | Reload everything |
| Append | Nothing | Add new rows |
| Merge | A key. For a watermark, a column that rises with every change, such as `updated_at` | Replace or add rows by key. With a **watermark**, which is an option of merge and not a strategy of its own, take only the rows changed since the last run |
| Window | A grain column such as `month_start` | Take anything new, plus the previous N periods in case something changed. Aimed at statewide measures and snapshots, which get restated |

*(As built, December 2026: the strategies are full, append, group replace and merge. Merge was listed here as "Watermark" until #286. The window is not built, and is to be an option of group replace.)*

**Group fingerprints.** Any pipeline may name a set of columns to group by. Each distinct combination of values is a group and gets one hash covering all of its rows.

| Group state | Action |
|---|---|
| New | Insert its rows |
| Fingerprint changed | **Replace the whole group.** No attempt to find the individual changed rows |
| Fingerprint unchanged | Skip |

This was chosen over row-level diffing because it is simpler to build and needs no per-row bookkeeping. The grouping is arbitrary (`x, y, z`), not limited to a period.

**Deletes are out of scope** for incremental loads. The team already runs periodic full refreshes, and those clear out removed rows. Replacing a whole changed group does remove deleted rows inside that group as a side effect.

---

## 5. Working design

Proposed during the design discussion and not objected to. None of it has been examined in detail, and none of it is built. Treat it as the starting point for the detailed design, not as a specification.

### 5.1 Architecture

```
  Windows 10 workstation                     Linux server
 ┌───────────────────────────┐             ┌──────────────────────────────────┐
 │ browser ── localhost UI   │             │ docker                           │
 │              │            │             │  ┌────────────────────────────┐  │
 │ scoot.exe (pure Go)       │    SSH      │  │ scoot image                │  │
 │  - serves the UI          │────────────▶│  │  scoot engine (Go)         │  │
 │  - edits project files    │  engine API │  │  DuckDB, pinned version    │  │
 │  - syncs working tree     │             │  │  extensions + xmla fork    │  │
 │ git working tree          │             │  └────────────┬───────────────┘  │
 └───────────────────────────┘             │               │                  │
                                           │  Airflow ─ docker socket ─ same image
                                           └───────────────┼──────────────────┘
                                                           │
                    sources: Oracle, SQL Server, SSAS, files on server-visible paths
                                                           │
                                                           ▼
                                   target SQL Server: data tables + _scoot metadata
```

### 5.2 Components

| Component | Responsibility | Depends on |
|---|---|---|
| **Engine** | Parse the project, resolve the dependency graph, plan and run pipelines | DuckDB and extensions (cgo), Linux |
| **Engine API** | One set of operations: browse a source, preview rows, plan, run, status | Engine |
| **CLI** | Commands over the engine API, in-process | Engine |
| **State store** | Runs, pipeline results, chunk results, watermarks, fingerprints, locks | Target SQL Server |
| **Local UI** | A web app embedded in the binary; a view over the engine API that writes project files only | Engine API |
| **Windows client** | Serves the UI, edits files, carries engine API calls over SSH. No DuckDB inside, so no cgo | SSH access, the image on the server |
| **Image** | The unit of release: scoot, pinned DuckDB, all extensions pre-installed | CI build |

**One API, two transports.** On Linux the CLI calls the engine in-process. From Windows, the client starts `scoot serve --stdio` in a container over SSH and sends the same requests down that channel, the pattern VS Code Remote and Docker's `ssh://` transport use. Containers are per session and disposable; nothing runs permanently.

**Sync, don't mount.** A true mount from Windows to the server is fragile. The project is a handful of small text files, so the client sends the working tree at session start and on each save. Uncommitted edits can then be run without a push.

**The project pins its engine.** The project file names the image tag; the client asks for that tag and a handshake rejects a mismatch, so development and Airflow cannot drift.

### 5.3 Project layout

Illustrative. The file format (YAML or TOML) and the schema are open.

```
scoot_project.yml      name, targets (dev, prod), engine image tag
sources/               one file per connection
pipelines/             one file per target table
queries/               .sql, .mdx and .dax files referenced by pipelines
```

- **One pipeline per file.** The UI rewrites whole small files, diffs stay readable in review, and hand edits and UI edits do not collide.
- **Secrets come from the environment** and never live in the repository. Source credentials sit on the server, not on laptops.
- **Dev and prod targets,** as in dbt profiles.

```yaml
# pipelines/fact_activity.yml  (illustrative only)
source: oracle_prod.activity
target: stg.fact_activity
strategy: window
grain: month_start
lookback: 3 months
fingerprint_by: [month_start, region, measure_group]
```

### 5.4 How a pipeline runs

A pipeline declares a load strategy, not a list of steps. The engine always does the same thing:

1. **Extract** from the source into DuckDB, limited by the strategy (watermark, window, or everything).
2. **Stage** in DuckDB. Section 3.3 measured this as over three times faster than streaming straight through.
3. **Check** the staged data. A failure stops here, before the target is touched.
4. **Compare** fingerprints with the previous load, if the pipeline uses them.
5. **Write** to a staging table in SQL Server.
6. **Swap or merge** into the target, and update watermarks and fingerprints, in one transaction.

Target tables are created by scoot with proper types. Section 3.2 is why: letting DuckDB create them gives `nvarchar(max)` heaps.

**One write path.** Window loads, fingerprint loads and full refresh all reduce to "replace a set of groups", with full refresh being every group. Merge replaces by key, with a watermark or without. That is two write paths to build and test, not five.

### 5.5 Fingerprints in detail

- **Row hash, then one `GROUP BY`** producing a row count and a combined hash per group.
- **The combination must ignore row order,** because DuckDB aggregates in parallel. Summing the row hashes and keeping the count beside it does this in one pass. XOR is the usual shortcut, but two identical rows cancel out. Hashing a sorted list of row hashes is strictest and slowest. Spike S1 chooses.
- **Use a hash that is stable across DuckDB versions.** DuckDB's built-in `hash()` is not guaranteed to be, so an engine upgrade could make every group look changed. MD5 or SHA-256 over a canonical text form of the row avoids that.
- **Hash after casting to target types,** so decimal and date formatting cannot fake a change.
- **Replace by join.** Load the changed group keys into a small table and delete with a join to it, not with a `WHERE` clause that grows with the number of groups.
- **Null-safe matching.** A NULL in a grouping column is a real group and must match itself next run.
- **Commit data and fingerprints together** so they cannot disagree.
- **Granularity is the tuning knob.** Finer groups rewrite less per change but cost more to store and compare. They work best when aligned with the target's clustered index. A grouping that approaches one row per group is a key, and merge fits better.
- **It composes with the window.** The window decides what is extracted; fingerprints decide what is written.
- Groups that vanish from the source are left alone and reported in the run summary.

### 5.6 Between extract and load

Staging in DuckDB makes several things cheap. Proposed in scope:

- **Checks:** row-count bounds, not-null, key uniqueness.
- **Schema drift detection:** compare the source's columns with the last run and fail or adapt by policy.
- **A change summary per run:** groups and rows inserted, replaced and skipped, stored in the metadata and shown by `plan`.
- **Light shaping only:** rename, cast, trim, de-duplicate. Real transformation stays in dbt.

Proposed for later: history tables that keep earlier versions of changed rows, and a Parquet archive of each extract for replay.

### 5.7 Commands

| Command | Purpose |
|---|---|
| `scoot plan` | Show the table changes and what would load, without writing. The reviewable output in CI and the preview pane in the UI |
| `scoot run` | Run selected pipelines. Selection by name or tag, as dbt does (`--select tag:nightly`) |
| `scoot run --full-refresh` | Rebuild targets from scratch. This is how deletes are handled |
| `scoot status` | Read run history from the target |
| `scoot ui` | Serve the local UI |
| `scoot serve --stdio` | The engine API over standard input and output, for the Windows client |
| `scoot doctor` | Report which sources and extensions are usable in this environment |

### 5.8 Airflow

- **One thin DAG per project.** Airflow starts the image through the docker socket and calls `scoot run` with a selector. Scoot resolves the order.
- **Adding a pipeline means adding a file,** never editing a DAG. This is the answer to the team's authoring problem.
- **Retries are cheap** because state is on the target: a retry under a run key re-runs only a pipeline that failed. For SSAS that pipeline run is read again in all its chunks: there is no resume by chunk.
- **The periodic full refresh is another schedule** on the same DAG with `--full-refresh`.
- A `scoot airflow generate` command could emit a DAG with one task per pipeline, if finer visibility in the Airflow UI is wanted later.

### 5.9 State on the target

A `_scoot` schema, keyed by project, holding at least:

| Table | Holds |
|---|---|
| Runs | One row per invocation: who, when, selector, outcome |
| Pipeline runs | One row per pipeline per run: rows, timings, change summary, error |
| Chunk runs | One row per chunk, for chunked sources |
| Watermarks | Last committed value per pipeline |
| Fingerprints | Group key, row count and hash per pipeline |

Concurrency would be guarded with a SQL Server application lock (`sp_getapplock`) per pipeline. The SSH user should be recorded on development runs, since those all use the server's service credentials.

### 5.10 Development workflow on Windows

- Developers edit in the local UI or a text editor, preview and run against the dev target over SSH, then commit.
- **Dev runs are sample-sized by default** (a row limit or one period). Full loads belong to the server schedule.
- **File sources point at server-visible locations** (a share or drop folder), which production needs anyway. A CSV or Excel file on a developer's PC is invisible to the engine; the client could upload a sample for development.
- Editing and validation work offline. Preview and run need the connection.

---

## 6. Spikes to run next

In the style of the `wh2` spikes: short, scripted, each ending in a README with a verdict of works, works with caveats, or doesn't work. S1 and S2 can be run in the DuckDB shell before any Go exists.

### S1. Group fingerprints

**Question.** Is fingerprinting cheap enough to run on every load, and which combining method should it use?

Use the synthetic star schema generator from `wh2`.

| Measure | Vary |
|---|---|
| Row hash cost per million rows | 10, 30 and 100 columns; MD5 against SHA-256 against the built-in `hash()` as a baseline |
| Combining method | Sum plus count, against hash of a sorted list |
| Storing and comparing fingerprints | 100, 10,000 and 1,000,000 groups |
| Join-based group replace on SQL Server | The same three sizes, on a heap and on a clustered index aligned with the grouping |
| Crossover | The share of groups changed at which fingerprint-and-replace stops beating a full reload |

**Done when** a combining method is chosen, there is a recommended upper bound on group count, and the crossover is known.

### S2. Writing into a pre-built table

**Question.** Can routes C and D from section 3.2 be made to run in parallel?

This matters more now that scoot writes only to designed tables and staging tables.

- Check whether `mssql_copy_tablock` and the parallel-writer setting apply to `INSERT` and `COPY`, not just `CREATE TABLE AS`.
- Try `CREATE TABLE AS` into a staging heap followed by `INSERT ... SELECT` or a partition switch inside SQL Server, and time the whole thing.
- Confirm whether the same cause explains the slow one-statement Oracle copy.

**Done when** there is a recommended write path for typed tables with a measured rate. If nothing beats about 300,000 rows/sec, decide whether that is acceptable or whether scoot needs its own bulk loader in Go.

### S3. File sources

**Question.** Do CSV, Parquet and above all Excel behave well enough to be sources?

Excel has never been tested. Cover: multiple sheets, named ranges, merged header cells, mixed types in a column, dates stored as numbers, empty trailing rows, and files held open by a user on a share. Decide between DuckDB's Excel reader and reading in Go (the `wh2` design mentioned the `excelize` library as the alternative).

### S4. Go embedding and the image

*Closed for SSAS: the xmla fork is not loaded; SSAS is read by scoot's own client (spec #123, ADR 0010). The rest stands.*

**Question.** Does a Go binary embedding the pinned DuckDB load every extension, including the unsigned fork, inside one image?

- Build a minimal binary with the DuckDB Go driver.
- Load `mssql`, `oracle_scanner` and the xmla fork from a local directory, with no network install at runtime.
- **Open two connections to the same instance** and read `xmla_run_log` from one while the other runs a chunked extraction. This is listed as not yet run, and the progress design depends on it.
- Record image size and build time, cold and cached.

### S5. The remote development loop

**Question.** Is running the engine over SSH responsive enough to author against?

- Start `scoot serve --stdio` in a container over SSH and exchange a request and response.
- Measure container start-up and round-trip time for a source browse and a 100-row preview.
- Sync a working tree of realistic size and time it.
- First version: run `scoot ui` in the container and reach it through `ssh -L`, with the project cloned on the server. This proves the API and UI before any Windows client exists.

### S6. Realistic conditions

Everything in section 3 ran on one host. Repeat the read and write timings against a remote SQL Server and a remote Oracle, and re-time one SSAS run, from the Linux server that will host the image.

### SSAS checks carried over

From `wh2`, still outstanding: Kerberos, a Multidimensional database, a result of several GB, numbers verified against a Windows client, a dropped connection mid-run, and whether a query stopped at the time limit really ends on the server (needs a server administrator).

---

## 7. Open questions and areas needing planning

### Decisions not yet made

| Question | Notes |
|---|---|
| YAML or TOML for project files | YAML is familiar from dbt. Whichever is chosen, the UI must rewrite files without mangling hand edits and comments |
| Pipeline file schema | Section 5.3 is a sketch. Needs a full definition and a published JSON Schema for editor autocomplete |
| Where fingerprints are stored | A metadata table is assumed. A million groups per pipeline may argue for something else; S1 informs this |
| Do dev runs share the production host? | They compete with nightly loads for memory. A separate dev host or per-container memory caps |
| Open source or internal | Affects naming and packaging. "scoot" is already used by an unrelated command-line tool (`sergenes/scootcli`), a macOS utility (`mjrusso/scoot`) and Twitter's archived task runner. None is a data tool. Fine internally; a public release may want a qualified package name with the binary still called `scoot` |

### Areas needing their own design

- **Server access control.** Membership of the `docker` group is equivalent to root on that host. Developers should be able to start the scoot image and nothing else, for example through a forced-command SSH key or a wrapper.
- **Secrets.** Where source and target credentials live on the server, how dev and prod are separated, and how Airflow supplies them.
- **Type mapping and target DDL.** Rules from each source type to SQL Server types, string sizing, nullability, keys and indexes, and what `plan` does when a source column changes.
- **Out-of-range and sentinel dates.** A rule for values such as `0001-01-01`, and a decision on the Oracle early-date shift (section 3.3).
- **Dependency graph.** What a dependency between pipelines means in an extract-and-load tool, and how it is declared.
- **Watermark details.** The overlap window, late-arriving rows, and sources whose `updated_at` is unreliable.
- **Window details.** How "new" periods are discovered at the source, and how the lookback interacts with SSAS chunk values.
- **Failure and resume semantics.** What is left behind when a run dies between staging and swap, and how the next run cleans up.
- **Extension supply chain.** *(The xmla fork part is closed: spec #123 replaces it with scoot's own client.)* Building, versioning and storing the fork; whether to offer the speed fix upstream; the process for moving to a new DuckDB version when every extension must move together.
- **UI scope.** Which screens exist in the first version. Candidates: source browser, pipeline form, plan preview, dev run, run history.
- **Windows client distribution.** A single executable with no installer and no admin rights is the aim; how it is updated and kept in step with the image.
- **Logging and exit codes.** What Airflow sees, and structured logs for diagnosis.
- **Testing strategy.** Unit tests for planning, and integration tests against SQL Server and Oracle containers as `wh2` used. SSAS cannot run in a Linux container, so it needs a different approach.

### Known risks

| Risk | Why it matters |
|---|---|
| Experimental extensions | `mssql` and `xmla` both describe themselves as early. Scoot's core paths rest on them |
| Version lock-in | One slow extension holds back every DuckDB upgrade |
| Maintaining a fork | The xmla fork is ours to build and fix until changes go upstream |
| Best-case numbers | Every timing so far is same-host and single-run |
| Single engine host | Development and production share one kind of environment, and possibly one machine |

---

## 8. Proposed build order

> **Superseded on the order.** The owner ranked what follows step 1 again on 24 December 2026: the records foundation, then watermark, window and fingerprints with the other features they allow, all against SQL Server, Oracle and SSAS, then file sources. See section 6 of [Scoot's records](scoots-records.md).

1. **Engine and CLI in the image,** for Oracle and SQL Server sources: `plan`, `run`, `status`, the state schema, full and append strategies, group replace. Usable from Airflow at this point.
2. **Watermark, window and fingerprints.**
3. **File sources:** CSV, Parquet, Excel.
4. **SSAS** with chunking: built to spec #123 (closed as a step; the interface "already written" was the fork's and is superseded).
5. **The UI,** served from the container and reached through `ssh -L`.
6. **The Windows client,** automating the tunnel and the working-tree sync.

Spikes S1 and S2 come before step 1 because they decide the write path. S4 is the first task of step 1.

---

## 9. Out of scope

| Item | Reason |
|---|---|
| A hosted, long-running scoot service | Rejected in favour of the local UI and Airflow |
| A scheduler | Airflow does this |
| A native Windows engine | Dropped in favour of the SSH client. *(Superseded: a release has a Windows binary, ADR 0013. The SSH client stays out of scope.)* |
| Change data capture | Change detection here is watermark, window and fingerprint only |
| Delete propagation in incremental loads | Handled by periodic full refresh |
| Targets other than SQL Server | By definition of the product |
| Transformation beyond light shaping | dbt's job |
| Semantic layer, Malloy, T-SQL translation | Researched in `wh2` and parked (section 3.6) |

---

## 10. Source material

All in `druarnfield/wh2`, branch `claude/vibrant-tesla-2it43d`.

| Path | What it is |
|---|---|
| `docs/plans/2026-12-12-feasibility-spikes-design.md` | Background, the original two jobs, and the spike design |
| `docs/plans/2026-12-12-feasibility-findings.md` | Verdicts and numbers for every spike |
| `spikes/01-mssql-bulk-write/README.md` | SQL Server write and read detail |
| `spikes/02-oracle-read/README.md` | Oracle type mapping, pushdown and caveats |
| `spikes/03-ssas-xmla/HANDOVER.md` | Everything done on SSAS and what is open |
| `spikes/03-ssas-xmla/TOOL-INTERFACE.md` | The contract between a wrapping tool and the xmla fork (**superseded** by spec #123) |
| `docs/plans/2026-12-17-ssas-chunked-queries-design.md` | Design of chunked SSAS queries |
| `spikes/05-polyglot/README.md` | T-SQL translation results (parked) |
