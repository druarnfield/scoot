# The `_scoot` state schema today: what scoot acts on, and what an engine upgrade would do to it

Research for issue #247 (map #245). Baseline: `main` at `850cff0`. Everything was read from the repo; nothing was run. "Read" marks what the cited lines say; "Inferred" marks a conclusion drawn from them. The schema is at version 1 (`len(migrations)`, `internal/state/migrate.go:78`), so no migration has ever run past creation.

Note: the map says the term "load state" is in `GLOSSARY.md`. It is not there at this commit (`grep -i "load state" GLOSSARY.md` is empty), so this file uses the map's definition: what a succeeded pipeline run records on the target for the next run of the same pipeline to act on.

## (a) Columns: acted on, or only shown

"Acts" means the value changes what a run, `plan` or `doctor` does. "Shown" means it is read into `status` output or a message, or only written.

### `runs`

| Column | Verdict | Where (read) |
|---|---|---|
| `run_id` | Acts. Keys the row; names the run lock, which the sweep and `status` test (`APPLOCK_TEST`) to decide a `running` row is dead | `state/sweep.go:15` (`dead`), `state/status.go:49-52` |
| `project`, `environment` | Acts. Scope every sweep, run-key match and `status` read | `sweep.go:33`, `records.go:150`, `status.go:82-83` |
| `engine_version` | Only written (`records.go:52`); never read | none |
| `selectors`, `excludes` | Shown. Read by `status --run` | `status.go:108,122` |
| `full_refresh` | Only written; never read. ADR 0005 says flags are ignored in the run-key match | `records.go:53` |
| `run_key` | Acts. Compared exactly (binary collation, `DATALENGTH`) to skip a pipeline that already succeeded under the key; also shown by `status --run` | `records.go:147-163`, `engine/local/run.go:438`, `engine/local/plan.go:61` |
| `invoked_by` | Only written (`SUSER_SNAME()@HOST_NAME()`); never read | `records.go:50` |
| `started_at` | Shown (`status --run`) | `status.go:116` |
| `finished_at` | Shown | `status.go:116` |
| `outcome` | Acts for `running` (the sweep and the dead-run test select `outcome = 'running'`); otherwise shown | `sweep.go:39-45`, `status.go:49` |

### `pipeline_runs`

| Column | Verdict | Where |
|---|---|---|
| `run_id`, `pipeline` | Act. Primary key; `pipeline` is the key of the run-key skip and of "latest per pipeline" in `status` | `records.go:148`, `status.go:81` |
| `project` | Only written; every read joins to `runs.project` instead | `records.go:98` |
| `target` | Shown (`status`) | `status.go:56,61` |
| `strategy` | Only written; the guard reads `targets.strategy`, not this | `records.go:98` |
| `group_by` | Only written (at start, and again by `Succeed`); never read | `records.go:196` |
| `discarded` | Only written; never read | `records.go:195` |
| `started_at` | Shown; also orders "latest" in `status` | `status.go:81` |
| `finished_at` | Acts in one place: orders the run-key match so the earliest success wins (`ORDER BY pr.finished_at DESC`), and its value is shown as "when it succeeded" in the skip reason. Otherwise shown | `records.go:152,160` |
| `outcome` | Acts. `succeeded` under a run key causes a skip; `running` selects sweep rows; the rest is shown | `records.go:150`, `sweep.go:39-45` |
| `skip_reason`, `extract_ms`, `check_ms`, `load_ms`, `apply_ms`, `definition_change`, `error_*` | Only written; `status` reads `error_code`, `error_number` and `error_message` (shown) but not the others | `status.go:57` |
| `rows_extracted`, `rows_inserted`, `rows_deleted`, `groups_replaced` | Shown | `status.go:57,63` |

### `targets`

| Column | Verdict | Where |
|---|---|---|
| `project`, `target` | Act. The row's existence makes a target managed; without it, an existing table is blocked as `target_not_managed` | `pipelinerun/inspect.go:144-152`, `plan/decide.go:339` |
| `strategy`, `group_by` | Act. The guard blocks a run whose declared strategy, or grouping columns (as a set, case and order ignored), differ from these, unless `--full-refresh`. `group_by` is parsed as a JSON list and a malformed value is a hard error | `records.go:249-259`, `plan/decide.go:420-433` |
| `pipeline` | Read by `ReadTarget` (`records.go:254`) but `Inspect` copies only `Strategy` and `GroupBy` (`inspect.go:149`), so no run decision uses it. `doctor` reads it for a warning message naming the last writer (`records.go:266`, `doctor.go:410-417`). Shown | |
| `created_run_id`, `last_success_run_id`, `created_at`, `last_success_at` | Only written; never read. (`status` computes "last success" from `pipeline_runs`, not from here: `status.go:84`) | `records.go:240` |

### `schema_version`

`version` acts: every command compares `MAX(version)` to `state.Version` (`migrate.go:138-143`).

### Totals (read)

The engine decides things from: `runs.{run_id, project, environment, run_key, outcome}`, `pipeline_runs.{run_id, pipeline, outcome, finished_at}`, `targets.{project, target, strategy, group_by}`, `schema_version.version`. Everything else is written for people, and about half of it (`engine_version`, `full_refresh`, `invoked_by`, `pipeline_runs.project/strategy/group_by/discarded/*_ms/definition_change`, four `targets` bookkeeping columns) is never read back by any code.

## (b) What is already load state

By the map's definition (a succeeded run records it; the next run of the same pipeline acts on it):

- **`targets.strategy` and `targets.group_by`** are load state, with certainty. `RecordTarget` writes them inside the control transaction on success (`pipelinerun/run.go:437`, `records.go:235`), and the next run's guard reads them (`inspect.go:149`). The existence of the `targets` row is load state too: it is the ownership record that makes a target writable.
- **The run-key skip is a boundary case** (inferred). It reads `pipeline_runs` (history) and acts on it, which the map says nothing does. It fits the definition only loosely: the record is read by a later run, but keyed by a caller-supplied label, not by "the next run of the same pipeline". It is written by the run's own succeed update in the same control transaction (`pipelinerun/run.go:430`), and a retry under the key depends on it. A model that says "history is never acted on" is false today for `pipeline_runs.outcome/finished_at/pipeline` plus `runs.run_key`.
- **The sweep acts on history rows** (`running` outcome) but only to repair liveness. It is housekeeping, not load state (inferred).
- Nothing else is load state. No watermark, fingerprint or file list exists. `docs/project-foundations.md` 5.9 planned them and nothing built them (per the map's Notes; not re-read here).

Not recorded anywhere: the target definition ("The target definition is not stored", step 1 spec section 10). A definition change is found by comparing the live table's metadata to the derived definition (`inspect.go:readTarget`), not by comparing to state.

## (c) How migrations work today

**What a migration is** (read, `migrate.go:15-26`): `migrations` is a `[][]string`, a list of steps, each a list of static T-SQL statement strings. There is no Go code in a step, no parameters, no per-row callback. A released entry is never edited. `Version` is `len(migrations)`, so the version number is the step count. Step 1 creates the schema (if absent), then the four tables. Nothing prevents a step from containing `ALTER TABLE`, `UPDATE` or `INSERT ... SELECT`; T-SQL is whatever the statement says (inferred), and `tx.Exec` runs each in order (`migrate.go:144-150`).

**How a migration runs** (read, `migrate.go:126-153`): `Migrate` takes the application lock `scoot:migrate` (waits one minute, else an error), reads the version, refuses if `version > Version`, returns if equal, otherwise runs every statement of `migrations[version:]` in order inside the caller's transaction, then does `DELETE FROM _scoot.schema_version; INSERT ... (Version)` once at the end. The caller (`engine/local/run.go:646-662`) opens a transaction, calls it, commits; failure rolls back everything. SQL Server DDL is transactional, so a half-applied migration rolls back whole (inferred; the step 1 spec section 10 says "in one transaction under an application lock").

**How the version is checked** (read, `migrate.go:90-106`): missing means no `_scoot.schema_version` table (`OBJECT_ID`), so an empty `_scoot` schema is missing and version 0. Otherwise `MAX(version)`. Note the first migration creates `schema_version` but inserts no row; the row appears only at the end of `Migrate` (read).

**What each command does:**

| Schema | `run` | `plan` | `status` | `doctor` |
|---|---|---|---|---|
| Missing | Creates it, migrates from 0, commits, then sweeps (`run.go:157-164`) | Proceeds; header says it does not exist; no run-key skip; existing tables blocked `target_not_managed` (`plan.go:48-62`, `cli/plan.go:107`) | Proceeds; every pipeline never run; `--run` fails `unknown_run` (`status.go:42-62`) | Check passes: "missing; the first run creates it" (`doctor.go:297-301`) |
| Older | Migrates, then runs | Refuses: `state_schema_older` (`plan.go:54`) | Refuses: `state_schema_older` (`status.go:48`) | Check passes, "older ... the next run migrates it"; continues and still reads `targets` (`doctor.go:306`) |
| Current | Migrate is a no-op under the lock | Reads | Reads | Check passes |
| Newer | Refuses inside `Migrate`: `state_schema_newer`, nothing written (`migrate.go:138`) | Refuses (`plan.go:52`) | Refuses (`status.go:46`) | Check fails but doctor carries on; it still calls `state.Targets` against the newer schema (`doctor.go:288-290,410`); an error there is swallowed (`return` at `doctor.go:412`) |

Gap against the spec (read and compared): section 10 says "A schema newer than the engine: every command refuses, naming both versions." `doctor` reports a failed check rather than refusing, and goes on to read a schema it has just said it cannot read. This works today only because there is one version.

## (d) What would stop a migration from keeping old rows usable

Read from the code unless marked inferred. None of these is a current bug; each is a rule a migration would have to respect or the spec would have to change.

1. **Strategy and outcome values are compared as literal strings.** `t.Strategy != in.Strategy` (`plan/decide.go:425`) compares the stored strategy name to the declared one; `outcome` is compared to `'running'`, `'succeeded'` and so on in SQL (`records.go:150`, `sweep.go:39-45`). Renaming or adding a strategy name or an outcome value would need a data rewrite of old rows, or the old rows turn into a spurious `strategy_changed` block on every managed target.
2. **`group_by` is a JSON array of text in the extract's spelling**, parsed on read with a hard error for anything else (`records.go:256`). A change in format needs a rewrite of `targets.group_by`; the spelling-vs-declared comparison ignores case and order only (`decide.go:sameSet`).
3. **The key of `targets` is `(project, target)`, target lower-cased** (`records.go:242`). No environment in the key (one `_scoot` per environment's database, by the map's baseline). Changing what identifies a target needs a key rewrite.
4. **A new NOT NULL column needs a default or a backfill.** Old rows exist with no value; there is no backfill facility beyond what static T-SQL in a step can do (inferred).
5. **Reads select columns by position, from fixed lists.** `recordedColumns` and the `ReadRun`/`ReadTarget` selects index `row[n]` (`status.go:56-73,108-137`, `records.go:249-254`). Adding a column is safe; reordering or changing a column's type in a select is not. `Latest` uses `SELECT pr.*` inside a CTE but reads named columns out of it (`status.go:81`), so it is also safe to extend (inferred).
6. **Inserts name their columns** (`records.go:48,98,117,240`). A new engine inserting into an older-shaped table is a non-issue because it migrates first; an older engine mid-run while a newer one migrates is the only exposure. The older engine's named inserts would fail on a new NOT NULL column with no default (inferred). An older run past its own `Migrate` is not stopped from continuing (read: the check happens once, at the start).
7. **One transaction, one-minute wait.** A data migration over many `pipeline_runs` rows runs in the single migration transaction holding `scoot:migrate`; other runs wait one minute, then fail with a `state_unwritable` error (`migrate.go:84,131-133`, `run.go:652-656`). History is never pruned (spec section 10), so a rewrite grows with use (inferred).
8. **The version is one integer, the whole schema's, set at the end.** There is no per-table version and no record of which migrations ran (read). A schema at version 3 cannot say it came from 1 or 2.
9. **The spec fixes the shape.** "Exactly four tables; there is no lock table" and "The target definition is not stored" (section 10) would have to be revised for a new kind of load state. "A released entry is never edited" is only a code comment (`migrate.go:15-16`); no test enforces it. Nothing in the repo tests a migration with rows in the tables: all three `migrate_test.go` tests start from nothing, an empty schema, or a newer version (`migrate_test.go:62,90,104`), and the older-schema tests set the version by hand (`plan_test.go:316`, `status_test.go:303`).
10. **Status and the JSON documents expose some column values by name.** `status` shows `rows_*`, `error`, `last_success_at`, `run_key`, `select`, `exclude` (`engine/status.go`). Those are covered by `engine/contract_test.go`; a migration that changed their stored form would need a read-side conversion, because the JSON is the contract (ADR 0007, per the map's notes).
11. **Spec text that conflicts with a stricter contract:** section 10 "plan and status refuse when older" is built (`plan.go:54`, `status.go:48`). If a newer engine is to read old state without migration (for `plan`/`status`), that rule has to change; if migration stays a `run`-only act, it stands. Not a blocker for migrations themselves (inferred).

## (e) Everything outside `internal/state` that knows a table's shape

Production code (read):

- `internal/engine/local/run.go:157-164, 192-194, 258-278, 327-356, 392-397, 438`: calls `Migrate`, `Sweep`, `StartRun`, `SkipPipelineRun`, `StartPipelineRun`, `Interrupt`, `Fail`, `Skip`, `FinishRun`, `SucceededUnder`; error text names `%s.runs`, `%s.pipeline_runs`. Line 646 `migrate` wrapper.
- `internal/pipelinerun/run.go:430-441`: `Succeed` and `RecordTarget`, the only writes in the control transaction. Line 269 passes `StateSchemaExists: true`.
- `internal/pipelinerun/inspect.go:55-57,144-152`: `ReadTarget`; turns the row into `Managed`, `Strategy`, `GroupBy` on `plan.Target`.
- `internal/plan/decide.go:51,339,420-433` and `plan/result.go:52-61`: `Managed`, strategy and group-by guard (the row shape reaches `plan` as `plan.Target` fields, not SQL).
- `internal/engine/local/plan.go:48-62,106,122`, `engine/local/status.go:42-103`, `engine/local/doctor.go:280-310,408-420`: version checks, `succeededUnder`, `Latest`, `ReadRun`, `Targets`.
- `internal/engine/local/status.go:106-125` maps `state.Recorded` to `engine.PipelineStatus`.
- JSON documents: `internal/engine/plan.go:13-27`, `engine/status.go:5-69` (`state_schema_exists`, `run_key`, `rows_*`, `last_success_at`, `error`); `engine/error.go:43-44` codes `state_schema_newer` and `state_schema_older`; `engine/doctor.go:48` check code `state_schema`.
- CLI text: `internal/cli/plan.go:108` and `internal/cli/status.go:79` say the state schema does not exist.
- `docs/operations.md:151,263,269` and `docs/specs/step-1-engine-cli.md` section 10 describe the shape.

Tests (read, by grep):

- `internal/testdb/testdb.go:411-420`: cleanup deletes from `pipeline_runs`, `targets`, `runs` by `project` column, so each of those tables must keep a `project` column.
- SQL against table names in `internal/engine/local/{run,runkey,status,plan,doctor,crash,interrupt,append,full,full_refresh,group_replace,many,ssas_chunk}_test.go`, `internal/state/{migrate,records,sweep}_test.go`, `cmd/scoot/interrupt_image_test.go`, `cmd/scoot/doctor_image_test.go`. They query columns directly (for example `runkey_test.go:63,97,126` on `runs` and `pipeline_runs`; `run_test.go:254,277,360,411-417` on all three). `plan_test.go:316,347`, `status_test.go:303` and `doctor_test.go:495-506` set `schema_version` by hand.
- `internal/engine/contract_test.go:28,53,136-160`: pins error codes, check codes and the field names of the plan and status JSON.
- `internal/glossary_test.go` and `internal/plan/result_test.go` also matched the grep for `_scoot` or `state_schema` (not read in detail).

## What I could not establish

- Whether `docs/project-foundations.md` 5.9 says more about where watermarks go; not read, the map's Notes taken as given.
- Which of the `cmd/scoot/*_image_test.go` assertions read columns by name (matched by grep, not read).
- How an older engine mid-run behaves when a newer engine migrates under it (inferred only; no code or test covers it).
- The `load state` term in `GLOSSARY.md`: absent at this commit.
