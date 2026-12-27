# Scoot's records: what they are, what they enable, and what to specify next

Written 24 December 2026, at the end of the exploration mapped in [#245](https://github.com/druarnfield/scoot/issues/245). It gathers what 17 tickets and eight prototypes settled.

**This is not a spec, and nothing in it was built when it was written.** "Scoot today" is `main` at `850cff0`, whose state schema is that of v0.1.0. *(Built since: the records foundation, #265, merge past a watermark, #286, and sweep, #321, which are the first three rows of section 6. How they work is in the step 1 spec and [Changing scoot's records](maintainers/changing-the-records.md).)* A later spec or ADR overrides this document. Names of options, commands, fields, codes and tables are the prototypes' placeholders. Terms are those of [`GLOSSARY.md`](../GLOSSARY.md).

Where a ticket was later amended, this gives the rule as it now stands, once. Three kinds of claim are kept apart:

| Mark | Meaning |
|---|---|
| **Run** | Built on a throwaway branch and run, or measured there |
| **Read** | Taken from scoot's code or another tool's docs and source; not run |
| **Decided** | Settled by the owner, but not built or tested |

## 1. The short version

- Scoot keeps **three kinds of records** in the `_scoot` schema: load state, the run record and the target record. All of them fit one model.
- **An engine upgrade never forces a full refresh.** With the project unchanged, the next run of every pipeline loads correctly from what any older engine recorded, back to v0.1.0.
- The records make four ways of loading less possible: **merge past a watermark**, **a window on group replace**, **fingerprints**, and **a watermark on `append`**. They also support **pipeline health in `status`** and **declared checks**.
- **Specify the records foundation first,** then the features against the sources scoot already has, then file sources (section 6).

## 2. What scoot records

A value gets in only if scoot acts on it or `status` shows it, and it cannot be worked out from the project files or from records already kept ([#255][255]).

| Kind | What it is | Kept |
|---|---|---|
| **Load state** | How the rows a target holds were loaded, so that the next run into it loads correctly | Until replaced or no longer vouched for; never pruned |
| **Run record** | The account of what happened in each run and pipeline run | For ever, unless the environment sets a retention period |
| **Target record** | That scoot created a target, and its definitions over time | For ever |

### 2.1 Load state

Keyed by project, target and kind ([#248][248]). The strategy and grouping exist today; the rest are new.

| Recorded | What writes it | What reads it |
|---|---|---|
| **Strategy, grouping, merge key**, as columns of `targets`. The merge key gets a column of its own | The commit that changes the target | The next run: a change stops it and asks for `--full-refresh` |
| **Watermark:** the column, its type family, the source column's exact type, the greatest value loaded, the source and what was read | The same commit; `watermark set` on `append` | The next extract; `plan`; `status` for one pipeline |
| **Newest period loaded,** for a window: the column, the kind of period, how it is written, the newest period that has begun, the source and what was read | The same commit | The next extract; `plan`; `status` for one pipeline |
| **Fingerprints:** the settings and the target's row count in the load state row; a hash, a row count and the hashing method for each group, in a table of their own | The same commit | The next run, to decide which groups to write; `plan`; `status` for one pipeline |
| **Files already loaded** | Not designed. The model has room for a list; what identifies a file is open | |

**The rules**

1. **It is about the target's rows, not the pipeline.** A renamed pipeline keeps it. A pipeline pointed at a new target starts from nothing.
2. **It is read under the target's lock and written only in the control transaction,** in the commit that changes the target. The one other writer is `watermark set`, under the same lock.
3. **It is replaced when the rows are discarded.** A full refresh ignores it, reads everything and writes it anew in the same commit. So does an ordinary `full` run, unless the pipeline has fingerprints: then the run compares first, and an unchanged table is left alone.
4. **A run that does not succeed leaves it as it was.** So does a skipped one, a protected pipeline under a full refresh included.
5. **After a success, only what that run vouches for remains.** A kind the pipeline no longer declares is removed. The exception is a watermark on `append`, below.
6. **It is true only while scoot is the table's only writer.** Changing the records by hand in SQL is tolerated, not supported. A missing table counts as a first run.

**When a record cannot be used as it is.** The test is whether carrying on could load rows twice or miss some.

| | Missing | Settings changed | Source or query changed | Damaged |
|---|---|---|---|---|
| **Watermark, `append`** | Stops | Column, type family, or declaration removed: stops | Warns | Stops |
| **Watermark, merge** | Reads every row once, warns | Column or type family: the same. A changed **key** stops. Declaration removed: reads every row | Warns | Stops |
| **Newest period** | Reads everything once, warns | Period column or its type family: the same. Length: carries on | Warns; older periods stay as they were | Stops |
| **Fingerprints** | Every group is written | Columns changed: every group is written. Hashing method: compares by the old one, records the new | No effect of its own | Stops |

- **Damaged** means a kind or format the engine does not know, or a document it cannot read. It stops the run under every kind.
- **The ways out** of a stop: `run --reread` under merge, group replace and `full` with fingerprints; `watermark set` under `append`; `--full-refresh` anywhere but on a protected pipeline, which it skips. An `append` pipeline that removed its `watermark:` has only the last, and so does a changed merge key.
- **A watermark's source type** may change within its family. The value is read back through the recorded type. *(Superseded by #291: it is cut down to what the column's type can hold now, so that the read never starts above it.)*
- **A target whose row count is not what scoot left** has every group written, with a warning, where fingerprints are declared.

From [#248][248], [#250][250], [#251][251], [#252][252], [#258][258], [#259][259] and [#260][260]. That `--reread` works on `full` with fingerprints was settled in [#263][263]; without it a protected `full` pipeline with a damaged record had no way out.

### 2.2 The run record

Its readers, in order: an operator through `status`; scoot itself, for the run key and for finding dead runs; an orchestrator through the JSON ([#254][254]).

| Recorded | What writes it | What reads it |
|---|---|---|
| **What `runs` and `pipeline_runs` hold today** | The run, as it goes | The run key's skip; marking dead runs interrupted; `status`, which starts to show the columns nothing reads today |
| **Fingerprint of the declaration:** a hash of the pipeline file and any query file, as text | The pipeline run | `status`: did the declaration change between the last success and the first failure? |
| **Source identity:** the source's name and kind, and the object, or "a query" | The pipeline run, once known | `status` |
| **Data files,** where the pipeline reads them: the file pattern, the files listed, matched and left out, the files read and how many of those were changed or read again with their group, and the rows dropped ([file sources spec](specs/file-sources.md), section 23) | The pipeline run, as each is known | `status` |
| **Data freshness:** the newest value of one declared column, exactly as found | The pipeline run, once measured | `status`, `status --check-fresh` |
| **Target's total rows** after the run | A successful pipeline run | `status`; `plan` and `run` may compare it with the live table |
| **Groups left unchanged,** where fingerprints are declared | The pipeline run | `status` |
| **Where the read started and ended,** and whether the start came from the record, a reread or an operator; for the run, whether a reread was asked for | The pipeline run; the run | `status` |
| **Check results:** each declared check, its outcome, the measured value and its bounds, passes included | The pipeline run, once measured | `status` |

`pipeline_runs.project` goes, as `runs.project` holds the same.

**The rules**

1. **The run key's skip is the only case where the past changes what a run loads.** Everything else informs. Losing the run record cannot make an ordinary load wrong.
2. **Retention is optional,** in days, for each environment. `run` prunes as its last act, and a failure to prune is only a warning. These always stay: each pipeline's latest pipeline run, its latest success, its latest success that measured freshness, anything still running, and the `runs` rows they belong to.
3. **Pruning forgets run keys.** An orchestrator retry older than the retention period loads an `append` pipeline again.
4. **A short retention period also starves "the usual"** (section 3.5), which wants 35 successes and needs 5. Pruning promises to keep far fewer.
5. **No text from a cell and no failing row is ever recorded.** Check results hold counts, dates and bounds.
6. **Work the target's row count out;** do not read it inside the control transaction. Reading it after the transaction's own DDL deadlocked with other pipelines (**run**, [#260][260]).
7. **It needs indexes.** The state tables have only primary keys today (**read**).

From [#254][254], [#255][255], [#251][251] and [#261][261].

### 2.3 The target record

| Recorded | What writes it | What reads it |
|---|---|---|
| **That scoot created the target:** the row in `targets` | The commit that creates it | Every run: scoot writes only to managed targets |
| **Definition history:** the full target definition, each column with the source type it came from, and a date | The commit that changes the target, only when the definition differs from the last entry | `status` for one pipeline; `plan` and `run` may compare it with the live table |

The history survives a rename, a full refresh and a table dropped by hand. For an existing target it starts at the next successful run. It only informs: the live table stays the authority for definition changes. When a newer engine records something the last entry lacks, it writes one entry marked "more detail, no change" ([#255][255], [#250][250]).

### 2.4 The rule that keeps records readable

This is the **compatibility contract** ([#249][249], as amended by [#250][250] and [#251][251]).

> After an engine upgrade, with the project unchanged, the next ordinary run of every pipeline loads correctly from the records already there, and never stops to ask for a full refresh because of the upgrade.

It reaches back to v0.1.0 for ever, for all three kinds. The one exception is an older release whose bug recorded something wrong. An older engine still refuses a newer schema.

**One principle sits under the rules:** a new engine compares only what the old record holds, by the method it was made with, and records what it now knows.

| Records | Shape | Moved forward by |
|---|---|---|
| Run record, `targets` | Typed columns | Migrations |
| Load state | A row with a format number and a JSON document | Go code, on read. Only the current format is written |
| Fingerprints | A typed table, the hashing method on each row | Comparing by the old method |
| Definition history | A format number and a document for each entry | Conversion on read; entries are never rewritten |

1. **The schema version is the only gate.** Every new kind or format raises it, even when no table changes.
2. **A format covers fields, encoding and meaning.** A change to any of them needs a new number and a conversion.
3. **Migrations** may add a table, an index, or a column that is nullable or has a default, widen a column, and drop one that is held elsewhere or read by nothing. They may not rewrite load state or the target record, change what a value means, or be edited once released. In practice a run record column is permanent.
4. **The version is checked three times:** when the run starts, after taking the target's lock, and at the start of apply. The last check is held with `HOLDLOCK` to the commit, and a migration takes the version row as its first statement. Checked just before the commit instead, the two deadlocked (**run**).
5. **`plan` and `status` refuse an older schema** until a run has migrated it, so a first run on a new engine cannot be previewed. **`doctor`** stops reading scoot's records when the schema is newer.
6. **Scoot pins its own hashing method** and never relies on a DuckDB built-in: `hash()` gave three answers over nine DuckDB versions (**run**).
7. **Four checks keep a release from breaking it:** a saved schema with rows for each released version, the first made by the real v0.1.0; a saved document for every format; checksums of released migrations and saved files; and an upgrade test before each release.

**v0.1.0 has no check in the middle of a run,** so the documentation must say not to upgrade while a run is in progress. Every engine released without that check has the same gap.

## 3. What the records enable

| Functionality | Records it needs | Worth | Shown by |
|---|---|---|---|
| [Merge past a watermark](#31-merge-past-a-watermark) | Watermark, merge key | High | [`merge-by-key`][p-merge] |
| [Sweep](#32-sweep) | The same; nothing new | High after an outage | [`key-sweep`][p-sweep] |
| [Window on group replace](#33-window-on-group-replace) | Newest period loaded | High | [`window-on-group-replace`][p-window] |
| [Fingerprints](#34-fingerprints) | Fingerprints | High where writing is the slow part | [`fingerprints`][p-finger] |
| [Health in `status`](#35-health-in-status) | Run record, target record | High, and cheap | [`pipeline-health`][p-health] |
| [Declared checks](#36-declared-checks) | Check results | High for `full` | [`declared-checks`][p-checks] |
| [Watermark on `append`](#37-watermark-on-append) | Watermark | Lower: the owner's real cases have keys | [`watermark-on-append`][p-append] |
| `plan` says what the next run will read | Load state | Medium | Part of the first, third and seventh |
| Run id on every target row | None: an opt-in column of the target | Medium | Described only |
| Warning that a table was changed by hand | Target's total rows, definition history | Low: SQL Server documents that count as approximate | Described only |
| Lineage export | Source identity | Low | Described only |
| Files already loaded | A list of files | High | Nothing yet |

The worth of each was agreed in discussion ([#256][256]); it was not measured. The eighth prototype, [`one-record-model`][p-model], drafts all the records in one schema.

### Which sources each one works with

This matters because the features come before file sources.

| | SQL Server | Oracle | SSAS |
|---|---|---|---|
| Merge past a watermark | Run | Run | Refused by the prototype: scoot cannot add a filter to DAX or MDX |
| Merge without a watermark | Run | Not tried | Not tried |
| Sweep | Run | Run | Not possible as built: it needs a watermark |
| Window | Run | Run | Run against the tests' fake server only. The window picks chunks, so the extract must be chunked by period |
| Fingerprints | Run | Run on two rows | Not tried |
| Declared checks | Run | Not tried | Not tried |
| Watermark on `append` | Run | Run | Refused by the prototype |
| Health | Made-up history; no source involved | | |

So for an SSAS source, the way to read less is a window over chunks. Fingerprints and checks act on the extract after it is read, so nothing known rules SSAS out, but each spec has to show it.

### 3.1 Merge past a watermark

Reads only rows at or past the watermark, then replaces or adds them by key ([#258][258]).

- **Declared** as `strategy: merge`, `key`, and optionally `watermark`, `overlap` and `duplicate_keys`.
- **Reading again is harmless.** The extract starts at the watermark itself, so ties, NULLs and far-future dates lose nothing. An `overlap` catches late rows inside it.
- **The same key twice in one extract fails,** unless the author sets `duplicate_keys: newest`. An exact tie still fails, and so does a NULL key.
- **A key equal only by the target's collation** (`a1`, `A1`) stops the run (**decided**, not built). The prototype loses a row in silence there.
- **Rows deleted at the source stay,** and nothing says so without a sweep.
- **`run --reread`** reads everything, or from `--reread-from <value>`, and discards nothing (**decided**, not built; [#251][251]). It is refused if any selected pipeline is `append`, and together with `--full-refresh`.
- **Speed,** one noisy run on a million rows with 1% changed: a whole run took 0.9 to 2.2 s against 2.3 to 2.9 s for `full`. Apply, which locks the target, took 0.2 to 1.8 s against under 0.1 s.

### 3.2 Sweep

`run --sweep` compares the key and watermark of every source row with the target, and reads again only the ranges that hold missing or different rows, however old ([#257][257]).

- **Only when asked for.** A scheduler can ask; a pipeline cannot declare it.
- **Rows the source no longer has** are counted in a warning and stay.
- **A change that does not move the watermark column** is missed in silence.
- **Speed,** on 150,000 rows: 1.5 to 2 s more than an ordinary run when nothing was missing. Rows missing together cost little more; scattered ones took about as long as reading everything.
- Every merge can say how late its rows were, and warn when that nears the overlap.

### 3.3 Window on group replace

Reads the last N periods again, plus anything newer, and replaces those groups ([#259][259]).

- **It counts back from the newest period loaded,** not from today, so a pipeline that was down for longer misses nothing.
- **The grouping must include the period column.** Otherwise rows would be lost, and `validate` refuses it.
- **A period that has not begun is loaded but not recorded,** so forecasts and typing errors cannot move the window.
- **A group that vanished from the source** is kept with a warning. `vanished: remove` deletes it, never outside the declared window, and never when there is no usable record (the bound is **decided**, not built).
- **A restatement older than the window** is missed in silence; `run --reread` repairs it.
- **The fiscal year needs a setting.** The owner's starts in July and is numbered by the year it ends in. As built, a window of 3 would read nine periods there (worked out from the code, not run). A thirteenth period is left out.

### 3.4 Fingerprints

Writes only the groups whose hash or row count changed. Saves writing, not reading ([#260][260]).

- **Opt-in,** on group replace and on `full`. With them, a value edited by hand on the target stays until its group changes at the source.
- **It pays when little changes.** With nine groups in ten unchanged, everything after the extract was 1.5 to 7 times faster, at 100 to 1,000,000 groups. With half unchanged it was about even. One reading each, on a busy machine ([measurements][measured]).
- **The hash** is MD5 over a text form scoot fixes, taken after conversion to the target's types.
- **Watch for** groups equal only by the target's collation, and lock escalation on a shared fingerprint table.

### 3.5 Health in `status`

Shown over made-up history with no database ([#261][261]).

- **Plain `status` puts what needs a look first,** with a line under a row for each finding. It still exits 0.
- **"The usual"** is the range of the last 35 successes of the same kind. A figure is unusual when it is outside that by half again; a duration must also be over by a minute. An odd run is held aside until 5 are alike. Under 5 earlier successes there is too little history. The figures include the rows a file pipeline's rules dropped (`rows_dropped`, [file sources spec](specs/file-sources.md), section 20).
- **`status --check-fresh`** exits 0 when every selected pipeline is fresh, 1 when one is not or cannot be told, and 2 when one has no limit. The limit is declared, and the caller may replace it. The freshness column has a time zone, UTC by default.
- **`overdue`** reports a pipeline nobody runs any more.
- `status` also gains a list of runs and one pipeline's history. The same JSON was enough to draw a rough dev UI.

### 3.6 Declared checks

A list in the pipeline file, tested in the check stage before anything is sent ([#262][262]).

- **`min_rows`, `unique` and `not_null`** stop the run unless they say `on_failure: warn`.
- **`usual_rows`** compares the extract with past runs and only ever warns, after the target has changed. It follows the one rule for "the usual" in 3.5, its percentage taking the place of "half again" (**decided** in [#263][263]; the prototype used another rule).
- **`min_rows` closes a gap that exists today.** A `full` pipeline refuses an empty extract, but in the prototype 3 rows replaced 1,000 and the run succeeded.
- **`unique` misses** keys equal only by the target's collation, and times that a column override rounds. Accepted, to be documented.
- **A short group** under group replace is not seen.

### 3.7 Watermark on `append`

Reads past the greatest value loaded ([#252][252]).

- **A retry without a run key loads nothing twice.**
- **Late rows and ties are lost in silence.** This is documented, not solved; where rows have a key, merge is the answer ([#257][257]).
- **One date far in the future** stops all loading while every run succeeds. `watermark set` repairs it (**decided**, not built).
- **SQL Server queries with a `WITH` or an `ORDER BY`** cannot be wrapped to add the filter, and are refused. This holds for merge too.

## 4. What the prototypes did not show

Each branch is throwaway and never to be merged. None ran the full test suite. Speed figures come from one shared, busy machine.

| Prototype | Ran on | Not shown |
|---|---|---|
| [`watermark-on-append`][p-append] | SQL Server, Oracle | Speed; whether the filter uses an index |
| [`merge-by-key`][p-merge] | SQL Server, Oracle | Keys equal only by collation (loses a row); larger targets; no index on the watermark. It carries on past a damaged record, which now stops |
| [`key-sweep`][p-sweep] | SQL Server, Oracle | More than 150,000 rows; Oracle timings |
| [`window-on-group-replace`][p-window] | SQL Server, Oracle, a fake SSAS server | Speed; fiscal data; weeks and quarters. It carries on past a damaged record, and its `vanished: remove` is not bounded |
| [`fingerprints`][p-finger] | SQL Server 2019; Oracle barely | Chunked extracts; SSAS; other row widths; fingerprints with a window. It carries on past a damaged record |
| [`one-record-model`][p-model] | SQL Server 2019 | The upgrade was played by test code; Oracle type changes; a migration with many runs going |
| [`pipeline-health`][p-health] | No database; made-up history | Queries, indexes, speed; whether "the usual" suits real histories |
| [`declared-checks`][p-checks] | SQL Server as source and target | Oracle and SSAS sources; pruning of results |

**Decided and built nowhere:** `--reread`, `--reread-from` and `watermark set`; the stop on a collation-only key; the bound on `vanished: remove`; one rule for "the usual"; retention and pruning.

Research, all **read** and nothing run: [the state schema today][r-today], [how other loaders keep load state][r-prior], [what other loaders record][r-others].

## 5. What existing documents must change

Each change belongs to the effort that builds it.

| Document | Today | Becomes |
|---|---|---|
| [ADR 0005](adr/0005-a-run-key-makes-retries-safe.md) | "A key never expires" | True unless the environment sets a retention period |
| [Step 1 spec](specs/step-1-engine-cli.md), section 10 | "Exactly four tables" | More tables, as kinds arrive |
| | "No history is pruned" | Pruned where a retention period is set |
| | "The target definition is not stored" | Definition history |
| | The columns of `runs`, `pipeline_runs` and `targets` | As in section 2 |
| `doctor` | Carries on reading a schema newer than itself, against section 10 | Stops reading scoot's records, and still runs its other checks |
| Step 1 spec section 11, `docs/airflow.md`, `state.Sweep` | Call the marking of dead runs "the sweep" | **Sweep** now means the merge sweep. Say "the next run marks dead runs interrupted"; no noun is needed |

## 6. What to specify next

Ranked by the owner on 24 December 2026. Each row is one spec. This replaces the order of 20 December, which put file sources before pipeline features: the features are built first, against SQL Server, Oracle and SSAS.

| | Effort | Holds | Needs |
|---|---|---|---|
| 1 | **Records foundation** | The first migration; the compatibility contract, its version checks and its tests; the run record values that need no declaration (the declaration's fingerprint, source identity, total rows); definition history; retention; the run list and one pipeline's history in `status`; the documents in section 5 | Nothing |
| 2 | **Merge past a watermark** | `strategy: merge`, overlap, `--reread`, load state in `status` and `plan`, how late rows were | 1 |
| 3 | **Sweep** | `run --sweep` | 2 |
| 4 | **Window on group replace** | The window, the fiscal year's first month, windows over SSAS chunks, `--reread` for group replace | 1, 2 |
| 5 | **Health and declared checks** | Findings in `status`, freshness, `--check-fresh`, the checks, one rule for "the usual" | 1 |
| 6 | **Fingerprints** | Group replace and `full` | 1, 2 |
| 7 | **Watermark on `append`** | The watermark, `watermark set` | 1, 2 |
| 8 | **File sources** | Their own map first | 1 for files already loaded |

**Why the foundation is first**

- An engine released without the version checks can never be protected from a newer one migrating under it. Today only v0.1.0 lacks them.
- History cannot be filled in later. "The usual" needs 5 successes, and definition history starts at the next run.

It changes no strategy, and leaves out the `load_state` table, which arrives with the first kind that needs it. Values that belong to a feature (freshness, check results, groups left unchanged, where a read started) arrive with that feature. Effort 5 could move up to second at no cost, since it needs only the foundation.

### For the file sources' map

- **It is large, because it is two questions:** what a file holds (Parquet, Excel, CSV) and where it lives (a local disk, FTP, SFTP, S3 and others).
- **The owner's starting point:** the local filesystem only, behind an interface that other locations can be put behind later. Which locations follow, and in what order, is not decided.
- **Files already loaded** is a kind of load state. The model has room for it, shaped like fingerprints. No identity tried was right in every case ([transcript][file-id]), and which changed settings stop a run is open. What a location can say about a file bears on its identity, so the interface and the identity should be designed together.
- **Excel has never been tested** as a source (foundations, spike S3).

### Questions left to the specs

| Effort | Question |
|---|---|
| Foundation | Which indexes; how long the first migration holds up other runs on a large run record |
| Merge | The way out when the source really holds two keys the target calls equal; indexes and speed on large targets; queries that cannot be wrapped |
| Sweep | Fetching scattered rows by key; what the run record shows of a sweep; whether one pipeline that cannot be swept refuses the whole run |
| Window | How "has begun" follows the fiscal year; a type override on the period column |
| Health and checks | Whether runs that swept or read everything count towards "the usual"; whether the rule suits real histories; how check results show as findings |
| Fingerprints | Collation-equal groups; one table or one for each target; fingerprints with a window |

[248]: https://github.com/druarnfield/scoot/issues/248
[249]: https://github.com/druarnfield/scoot/issues/249
[250]: https://github.com/druarnfield/scoot/issues/250
[251]: https://github.com/druarnfield/scoot/issues/251
[252]: https://github.com/druarnfield/scoot/issues/252
[254]: https://github.com/druarnfield/scoot/issues/254
[255]: https://github.com/druarnfield/scoot/issues/255
[256]: https://github.com/druarnfield/scoot/issues/256
[257]: https://github.com/druarnfield/scoot/issues/257
[258]: https://github.com/druarnfield/scoot/issues/258
[259]: https://github.com/druarnfield/scoot/issues/259
[260]: https://github.com/druarnfield/scoot/issues/260
[261]: https://github.com/druarnfield/scoot/issues/261
[262]: https://github.com/druarnfield/scoot/issues/262
[263]: https://github.com/druarnfield/scoot/issues/263
[p-append]: https://github.com/druarnfield/scoot/blob/31031992a890aadc1421df39f492afc9192a4729/prototypes/watermark-on-append/README.md
[p-merge]: https://github.com/druarnfield/scoot/blob/b81f1a7de10dff5a564a03b2326086be7f62b269/prototypes/merge-by-key/README.md
[p-sweep]: https://github.com/druarnfield/scoot/blob/979f15157580f3dce4b24d29d0f6defef0a32718/prototypes/key-sweep/README.md
[p-window]: https://github.com/druarnfield/scoot/blob/38f6a1ecb0446f4b2502e3ea42e64d46feca0417/prototypes/window-on-group-replace/README.md
[p-finger]: https://github.com/druarnfield/scoot/blob/9ef83e109b8b7af3831bed1b1a8ed4693320edae/prototypes/fingerprints/README.md
[p-model]: https://github.com/druarnfield/scoot/blob/8fdbd3003a692fc41e3b58ec22c421c600bf241a/prototypes/one-record-model/README.md
[p-health]: https://github.com/druarnfield/scoot/blob/c2f4856011def3b21a061a21f3822b4f9683b7c2/prototypes/pipeline-health/README.md
[p-checks]: https://github.com/druarnfield/scoot/blob/4923af5464985ffb27ff1d972ae3e6cb5960eb34/prototypes/declared-checks/README.md
[measured]: https://github.com/druarnfield/scoot/blob/9ef83e109b8b7af3831bed1b1a8ed4693320edae/prototypes/fingerprints/measured.md
[file-id]: https://github.com/druarnfield/scoot/blob/8fdbd3003a692fc41e3b58ec22c421c600bf241a/prototypes/one-record-model/transcript/09-what-identifies-a-file.md
[r-today]: https://github.com/druarnfield/scoot/blob/406621a1c2f76e96196a41012c4c7b87184a3b3d/docs/research/state-schema-today.md
[r-prior]: https://github.com/druarnfield/scoot/blob/50fb7e69b3d70f856adc1062bf0de786af8c5925/docs/research/load-state-prior-art.md
[r-others]: https://github.com/druarnfield/scoot/blob/c18829db27819904247ae6f30da574407a73254e/docs/research/what-other-loaders-record.md
