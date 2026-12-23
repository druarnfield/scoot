# Load state in other loaders: how it is stored and versioned, and what broke when it changed

Research for issue #246, on the map in #245. Researched on 23 December 2026.

**Question.** In Singer and Meltano, Airbyte, dlt and dbt's incremental models: where is load state kept, what shape does it have, how is that shape versioned, what happens to existing state when the tool is upgraded, and what can operators do to it? Which changes to the state's shape cost users a full reload or lost state, and what did each tool do afterwards?

**Labels.** Every claim is marked **[read]** with the source it was read from, or **[inferred]** where it is my reading across sources. "Load state" means what the map means by it: what a succeeded run records for the next run of the same pipeline to act on.

---

## 1. Singer (the protocol) and Meltano (the runner)

### Where and what shape

- **[read]** In Singer, a STATE message is `{"type": "STATE", "value": {...}}`, and the structure of `value` "is set by each tap". The spec recommends a `bookmarks` object keyed by stream name. The state file and the message "should be nearly identical". Taps emit state and targets pass it on once the preceding data is processed. <https://hub.meltano.com/singer/spec>
- **[read]** The spec does not version state. The only version it gives is for the spec as a whole (0.3.0). <https://hub.meltano.com/singer/spec>
- **[read]** The Meltano Singer SDK's per-stream shape is `bookmarks.<stream>` holding `replication_key` and `replication_key_value`. Partitioned streams hold a `partitions` list whose entries match their `context`. Unsorted streams carry a `progress_tracking` object, which is "ignored (reset and wiped) for the purposes of resuming a failed sync" and promoted to a bookmark only when the sync completes. <https://sdk.meltano.com/en/latest/implementation/state.html>
- **[read]** Meltano stores state in its system database by default (`state_backend.uri` is `systemdb`). Other backends are a local file, S3, Azure Blob, GCS and Snowflake (a plugin). Backends other than the database use a lock file. <https://docs.meltano.com/concepts/state_backends>
- **[read]** The system-database table is `state`, with `state_id` as primary key, `updated_at`, `partial_state` and `completed_state`. The tap's payload sits under a `singer_state` key. It "only holds the _current_ state for a given state_id", and run history is kept separately in the job model. <https://github.com/meltano/meltano/blob/main/src/meltano/core/job_state.py>
- **[read]** For `meltano run`, the state ID is `<environment>:<tap>-to-<target>(:<suffix>)`. With no active environment, no state is tracked. <https://docs.meltano.com/reference/command-line-interface/>

### How the shape is versioned

- **[read]** Meltano's own table shape is versioned by Alembic migrations of the system database. Cloud backends need 2.10 or later, so older projects must run `meltano upgrade` first. <https://docs.meltano.com/concepts/state_backends>
- **[read]** The tap's payload has no version stamp. The SDK says "any STATE bookmarks from prior versions of the tap should still be effective for incremental updates in newer versions". A tap translates legacy formats by overriding `Tap.load_state(state)`. It also warns that the exact STATE format is not guaranteed to be stable. <https://sdk.meltano.com/en/latest/implementation/state.html>
- **[inferred]** So there are two layers. The runner versions the envelope through schema migrations. Compatibility of the payload is left to each tap author, with nothing to detect a mismatch.

### Operator controls

- **[read]** `meltano state list` (with `--pattern`), `get`, `set` (with `--input-file` and `--force`), `clear` (asks for confirmation) and `merge` ("merge new state onto existing state"). The documented way to migrate between backends is `get`, then reconfigure, then `set`. <https://docs.meltano.com/reference/command-line-interface/>, <https://docs.meltano.com/concepts/state_backends>

### What broke

- **[read] Meltano 2.7.0: moving state to its own table.** 2.7.0 shipped an Alembic migration that moved state out of job payloads into the dedicated `state` table. On the first run after `meltano upgrade` it could fail when duplicate job IDs existed for one state ID, because the migration violated the new table's uniqueness on `job_name`. The advice before the fix was "downgrading to pre-2.7.0". The fix in 2.7.1 made the 2.7.0 migration a no-op and added a new migration that begins with `DROP IF EXISTS state` and then rebuilds. <https://github.com/meltano/meltano/issues/6790>
- **[read]** The downgrade path through those same migrations also failed (`UndefinedTable`). The workaround was to rewrite `alembic_version` by hand. <https://github.com/meltano/meltano/issues/6871>
- **[read] State keyed by a name that people change.** Before `meltano state` existed, renaming the job ID in `meltano.yml` meant "Meltano will see new runs as a new job and not find the existing state". The workaround was editing the `job` table by hand. This request is what led to the `meltano state` command. <https://github.com/meltano/meltano/issues/2703>
- **[inferred]** No full reload came from the 2.7 incident itself, because state could be rebuilt from job history (`JobState.from_job_history` exists for exactly that). The damage was a failed first run and a forced downgrade. The loss of state came from the identity problem: the name changed and state was orphaned.

---

## 2. Airbyte

### Where and what shape

- **[read]** State is kept in Airbyte's internal Config Database (a `state` table under "connections and syncs"), not on the destination. <https://docs.airbyte.com/platform/understanding-airbyte/database-data-catalog> (I did not read the column list.)
- **[read]** The protocol has three state types. STREAM holds one message per stream (`stream_descriptor` plus `stream_state`). GLOBAL holds `shared_state` plus `stream_states`, for sources such as CDC that share a cursor across streams. LEGACY holds an opaque `data` blob. "If type is not set, it is assumed that the state message is LEGACY." A null state for a stream means reset that stream. <https://docs.airbyte.com/understanding-airbyte/airbyte-protocol>

### How the shape is versioned

- **[read]** The protocol is versioned on its own. STREAM and GLOBAL arrived in protocol v0.2.0 (2022-06-10), and "the current version of the protocol is backwards compatible to the previous state message". LEGACY "exists for backwards compatibility", and "no new connectors should be created using Legacy state". <https://docs.airbyte.com/understanding-airbyte/airbyte-protocol>
- **[read]** Inside a stream, the state is owned by the connector and has no version field. The low-code CDK's `StateMigration` interface has `should_migrate(stream_state)`, which inspects the shape, and `migrate(stream_state)`. One built-in migration, `LegacyToPerPartitionStateMigration`, rewrites a legacy keyed-by-partition object into the per-partition format. <https://github.com/airbytehq/airbyte-python-cdk/blob/main/airbyte_cdk/sources/declarative/migrations/state_migration.py>, <https://github.com/airbytehq/airbyte-python-cdk/blob/main/airbyte_cdk/sources/declarative/declarative_component_schema.yaml>
- **[read]** Airbyte's breaking-change policy lists "the format of the source's state has changed, and the full dataset will need to be re-synced" as a breaking change. It tells maintainers to "evaluate whether a migration can eliminate the need for a breaking change before proceeding with a major version bump". A breaking change is declared in `metadata.yaml` with a message and an `upgradeDeadline` (at least 7 days for sources), and users get email reminders. <https://docs.airbyte.com/platform/connector-development/connector-breaking-changes>
- **[inferred]** A migration that sniffs the shape works without a version field, but every migration has to recognise every older shape from its contents. That gets fragile once two old shapes look alike.

### Operator controls

- **[read]** View and edit connection state as JSON in the UI (Settings, then Advanced), with the warning that edits "may break your syncs, requiring a full historical sync of your data to fix. Make changes only as directed by the Airbyte team." <https://docs.airbyte.com/platform/cloud/managing-airbyte-cloud/manage-connection-state>
- **[read]** Refresh "erases the current cursor" and comes in two forms, remove records or retain records. The new data is swapped or merged in only when the refresh succeeds. Clear deletes the destination data. <https://docs.airbyte.com/platform/operator-guides/refreshes>
- **[read]** After a breaking-change upgrade, "you must refresh affected schemas and clear your data". Self-managed users can pin a connector version. <https://docs.airbyte.com/platform/managing-airbyte/connector-updates>

### What broke

This is where the largest body of evidence is. Every one of these releases told users to reset, which means a full reload.

- **[read]** Typeform 1.1.0, the move to low-code: "a breaking change to the state format of the `responses` stream". Incremental connections "will need to be reset after the upgrade to avoid sync failures." <https://docs.airbyte.com/integrations/sources/typeform-migrations>
- **[read]** Pinterest 2.0.0: "We've evolved and standardized how state is managed for incremental streams that are nested within a parent stream". It "highly recommend[s] resetting your data". <https://docs.airbyte.com/integrations/sources/pinterest-migrations>
- **[read, through a search summary; page not opened]** Mixpanel 3.0.0 (CohortMembers state moved to per-partition), Notion 3.0.0 (state of nested incremental streams) and Google Search Console 2.0.0 (a new primary key not compatible with existing state) all ask users to reset. <https://docs.airbyte.com/integrations/sources/mixpanel-migrations>, <https://docs.airbyte.com/integrations/sources/notion-migrations>, <https://docs.airbyte.com/integrations/sources/google-search-console-migrations>
- **[read]** What Airbyte did afterwards was build machinery and process rather than make a single fix: state migrations in the CDK, a written policy that a state change is a breaking change unless a migration avoids it, in-app notices, deadlines and version pinning (sources above).
- **[inferred]** The pattern is that the state belongs to the connector, so every connector rewrite was a chance to change its shape, and the platform could not see the change coming. The migration tool came after many resets, and it is opt-in for each connector.

---

## 3. dlt

### Where and what shape

- **[read]** Pipeline state is a Python dict that must be JSON-serialisable. It lives in the local pipeline working directory and is also written to the destination in the `_dlt_pipeline_state` table. With a clean working directory, dlt "will try to restore the state from the destination", keyed by pipeline name and destination location. Restore can be turned off with `restore_from_destination=false`. <https://dlthub.com/docs/general-usage/state>
- **[read]** Each row in `_dlt_pipeline_state` carries `version` (a counter bumped on every change), `engine_version` (the shape version), `pipeline_name`, `state` (the whole dict compressed and base64-encoded, `compressed_b64encode`), `created_at`, `version_hash` and `_dlt_load_id`. The section kept only locally, `_local`, is stripped before writing. <https://github.com/dlt-hub/dlt/blob/devel/dlt/pipeline/state_sync.py>, <https://github.com/dlt-hub/dlt/blob/devel/dlt/common/versioned_state.py>
- **[read]** The state is written into the same load package as the data. The read path takes the newest state row whose load committed: it joins `_dlt_loads` on load ID, filters on `status = 0` and orders by load ID descending. A row whose load never committed is therefore ignored. <https://github.com/dlt-hub/dlt/blob/devel/dlt/destinations/job_client_impl.py> (`get_stored_state`)
- **[read]** State is append-only: every change adds a row, and the newest committed row wins. A later issue notes that the stored schema history in the sibling `_dlt_version` table "grows unboundedly" in one pattern of use. <https://github.com/dlt-hub/dlt/blob/devel/dlt/destinations/job_client_impl.py>, issue <https://github.com/dlt-hub/dlt/issues/4584> (title only read)

### How the shape is versioned

- **[read]** `PIPELINE_STATE_ENGINE_VERSION = 4`. `migrate_pipeline_state` steps through 1 to 2 (add `_local`), 2 to 3 (recompute the hash) and 3 to 4 (split `destination` into `destination_type` and `destination_name`, and the same for staging). Each step is written by hand. If no chain reaches the current version, it raises `PipelineStateEngineNoUpgradePathException`. A comment records the practice of changing the state without bumping the engine version "as long as changes are backward compatible". State loaded from the destination is decompressed and then migrated on read. <https://github.com/dlt-hub/dlt/blob/devel/dlt/pipeline/state_sync.py>
- **[inferred]** The engine version covers dlt's own envelope. The incremental cursor values inside it (`last_value` and the like, set by each source) are values, and how they are encoded is not versioned. The incident below is in that gap.

### Operator controls

- **[read]** `dlt pipeline -v <name> info` shows the state. `dlt pipeline <name> sync` pulls it back from the destination. `dlt pipeline <name> drop --state-paths ...` resets part of the state "without touching the tables and data", and `drop --drop-all` drops the state and tables. Full reset is also possible by dropping the dataset or using `dev_mode`. <https://dlthub.com/docs/general-usage/state>
- **[read]** An open bug: `pipeline drop` wipes local state and leaves a package that never loads when the destination location is set in code. <https://github.com/dlt-hub/dlt/issues/4807> (title only read)

### What broke

- **[read] dlt 1.11: how a stored cursor is encoded changed under existing pipelines.** A user incrementally loading from SQL Server on a `datetime` column (no offset) upgraded from 1.10 to 1.11 and got "Conversion failed when converting date and/or time from character string". The maintainer explained: "cursor values that are datetimes are converted to tz-aware UTC datetimes for comparisons and stored in the pipeline state. In 1.10 we had a bug where tz was removed on deserialization so your code worked." The workaround was a query adapter. The fix was promised for 1.16.0, and a later user reported it "popped up again" on a subsequent upgrade. <https://github.com/dlt-hub/dlt/issues/2658>
- **[read] State and data not committed together.** In 1.27.2 a failed state job aborted the package after the data jobs had already inserted rows, with no transaction across tables. The next run restored the older state from the destination and appended the same rows again. The maintainer: "to fully deal with that problem we'd need to have a way to put the whole load in a single atomic transaction... data without corresponding _dlt_load_id in `_dlt_loads` table should be considered invalid... we do not however delete such data automatically." The immediate fix addressed a staging truncation race (#4079), and a deeper loading refactor is under way (#3557). <https://github.com/dlt-hub/dlt/issues/4052>
- **[read] Write disposition resets resource state.** With `write_disposition="replace"`, the state of that resource is reset on every run. A user mistook this for lost state, and it was undocumented at the time. <https://github.com/dlt-hub/dlt/issues/2738>
- **[inferred]** I found no dlt incident where an engine-version bump itself lost state. The failures sat in what the engine version does not cover (how cursor values are encoded) and in atomicity.

---

## 4. dbt incremental models

### Where and what shape

- **[read]** dbt keeps no watermark. An incremental model finds its high-water mark at run time from the target table itself, for example `where event_time >= (select coalesce(max(event_time), '1900-01-01') from {{ this }})`. `is_incremental()` is true only if the table exists, the model is incremental and `--full-refresh` is not passed. <https://docs.getdbt.com/docs/build/incremental-models>
- **[read]** `--full-refresh` drops the table and rebuilds it. `on_schema_change` is one of `ignore`, `fail`, `append_new_columns` or `sync_all_columns`. Under `ignore`, removing a column makes the run fail, and the docs say: "whenever the logic of your incremental changes, execute a full-refresh run". <https://docs.getdbt.com/docs/build/incremental-models>
- **[inferred]** Deriving the state from the data means the state cannot drift from the data and nothing needs migrating. The cost is a scan on every run, no record of anything that is not visible in the data (deletes, files, fingerprints), and full refresh as the answer to any change of logic.

### Versioned state elsewhere in dbt: the manifest used by `--state`

dbt's state for selecting changed models (the `manifest.json` artifact) is versioned, and it gives the clearest evidence of a full rebuild caused by an upgrade.

- **[read]** "Artifact versions may change in any minor version of dbt (v1.x.0). Each artifact is versioned independently." Each artifact carries a `dbt_schema_version` URL. <https://docs.getdbt.com/reference/artifacts/dbt-artifacts>
- **[read]** In 1.9, the v12 manifest lists `compatible_previous_versions` v4 to v11 and upgrades those on read (`upgrade_manifest_json`). Older versions raise `IncompatibleSchemaError`. The upgrade is lossy where it has to be: metrics from v9 and earlier are dropped. <https://github.com/dbt-labs/dbt/blob/v1.9.0/core/dbt/artifacts/schemas/manifest/v12/manifest.py>, <https://github.com/dbt-labs/dbt/blob/v1.9.0/core/dbt/artifacts/schemas/upgrades/upgrade_manifest.py>, <https://github.com/dbt-labs/dbt/blob/v1.9.0/core/dbt/artifacts/schemas/base.py>
- **[read] A change in meaning, not in shape, caused a full rebuild.** The `state_modified_compare_more_unrendered_values` flag (default true in 1.12) stores unrendered rather than rendered config. "If the baseline manifest was captured before the flag is set ... every node whose YAML config contains Jinja will appear as `state:modified`, even if nothing changed. This causes a full rebuild on the first CI run after the upgrade." The remedy is to rebuild the state directory. <https://docs.getdbt.com/reference/global-configs/behavior-flags/state_modified_compare_more_unrendered_values>, <https://docs.getdbt.com/reference/node-selection/state-comparison-caveats>
- **[inferred]** The manifest reader accepted the old file, because the shape was compatible. Comparing a value stored under one meaning against a value computed under another produced a false difference everywhere. Upgrading on read did not help, because the field's meaning changed while its name and type stayed the same.

---

## 5. Across the four

| | Where | Shape | Version of the shape | Upgrade of old state | Operator controls |
|---|---|---|---|---|---|
| Singer / Meltano | runner's own database or object store | JSON document owned by the tap, in a table the runner owns | runner: Alembic; payload: none | runner migrates its table; tap may translate in `load_state` | list, get, set, clear, merge |
| Airbyte | platform's Config Database | per-stream or global JSON owned by the connector | protocol version; payload: none, migrations sniff the shape | CDK `StateMigration` if the connector author wrote one, otherwise reset | view, edit JSON, refresh, clear, pin version |
| dlt | local directory and a table on the destination | whole dict, compressed blob, append-only rows | `engine_version` integer, stepwise migration on read | migrated on read; no path means an error | info, sync, drop by state path, drop all |
| dbt incremental | none; derived from the target table | n/a | n/a | n/a | `--full-refresh` |

**[inferred]** Observations that bear on the decision:

1. **Every full reload I found came from a change to state that the tool could not see.** Airbyte connectors changed their own payloads, a dlt cursor's encoding changed, and a dbt field changed meaning. The parts the runner owned and versioned (Meltano's table, dlt's envelope, dbt's manifest) were migrated, sometimes badly (Meltano 2.7.0) but without loss.
2. **The runner, not each producer, should own the state's shape.** Where the shape belonged to a plugin, compatibility was a request ("should still be effective") and the fallback was a reset.
3. **A version on every stored record makes migrate-on-read possible.** dlt and dbt both do it and refuse below a floor. Sniffing the shape (Airbyte) works, but each migration has to recognise every old shape.
4. **A migration that rewrites stored state in place is the risky step.** Meltano's only incident was a one-shot migration that failed partway and needed a downgrade. Reading old shapes and writing only the current one avoids rewriting at upgrade time.
5. **How values are encoded is part of the contract.** Time zones, types, collation: dlt's 1.11 break came from a value's encoding changing while the shape stayed the same.
6. **The meaning of a stored value is part of the contract too.** dbt's flag changed nothing in the shape and still forced a full rebuild.
7. **Atomicity of state and data matters as much as versioning.** dlt's duplicates came from state and data committed separately. Scoot's control transaction already commits both together.
8. **Identity is where state gets orphaned.** Meltano keyed state by a name users changed, and the `state` command (copy, move, set) was added afterwards for that reason. The map already lists this as open.
9. **Operators need show, reset and set.** Every tool grew them. Airbyte's direct JSON edit carries a "may break your syncs" warning. A typed, validated set (for example rewinding a watermark to a value) is safer than editing raw JSON.

---

## 6. What this suggests for scoot's contract (recommendation, not a finding)

- **Scoot owns the shape of every kind of load state.** Kinds are a closed set defined in the engine, not open documents written by strategies. Each kind has typed columns, or at least a document whose shape the engine defines and validates.
- **Stamp each record with the format version of its kind** (not only the schema-wide `schema_version`). The engine reads every version it has ever written, upgrading on read in code, and writes only the current one. The shared schema DDL may still advance through ordinary migrations, but those migrations only add, never rewrite or drop load-state data. This avoids Meltano's 2.7.0 failure mode.
- **Never reuse a version number or change a field's meaning under the same name.** A new meaning gets a new field or a new version, with an upgrade written down: dbt's flag is the cautionary case. Pin down the encoding of every stored value, such as the type and precision of a watermark, its time zone or lack of one, and collation for strings. This is the gap dlt fell into.
- **When the engine cannot interpret a record, it refuses with an error naming the pipeline and the kind.** It never silently treats the record as absent, because that would be a quiet full reload or a quiet gap. Any full reload is an explicit operator action, never a side effect of an upgrade.
- **Keep load state written inside the control transaction**, as now, so it can never get ahead of or behind the data (dlt #4052).
- **Give operators typed commands:** show the state for a pipeline, reset it, and set or rewind a watermark to a value that is validated against the kind. Do not offer raw editing of the stored document.
- **Test the contract:** a fixture of state written by every released engine version, read by the current one, in CI. No source above does this as far as I could see **[inferred]**, and it is the cheapest way to make "any older engine" a checked promise.

## Not established

- I did not read the column list of Airbyte's Config Database `state` table, or how the platform converted existing LEGACY state when connectors moved to STREAM or GLOBAL.
- The Mixpanel, Notion and Google Search Console migration claims come from a search summary. I did not open those pages.
- I did not find a public post-mortem with counts of affected users for any of these incidents. The evidence is issue threads and migration guides.
- I did not establish whether dlt has ever raised `PipelineStateEngineNoUpgradePathException` in a real user report.
