# What other loaders record beside load state, and what they build on it

Research for issue #253, on the map in #245. Researched on 23 December 2026.

**Question.** For dlt, Airbyte, Meltano, dbt (its artifacts, and the packages that load them into the warehouse), SQL Server Integration Services (the SSISDB catalog) and Azure Data Factory: what does each record about runs, schemas, columns, lineage, freshness, row counts and data quality? Where is it kept: in the destination, in a database of its own, or in files? What reads it, in the tool and in what people build on top? What did each choose not to keep in the destination, and why, where that is stated?

**Scope.** How these tools store and version *load state* is covered in `docs/research/load-state-prior-art.md` on branch `research/load-state-prior-art` (issue #246) and is not repeated here. This file is about everything else they record.

**Labels.** Each claim is marked **[read]** with the source it was read from, or **[inferred]** where it is my own reading across sources. Nothing here was run or tested. "Read" means I read the page or source file named, on the date above.

---

## 1. dlt

### What it records, and where

dlt keeps three tables of its own in the destination dataset and stamps data rows with two columns.

- **[read]** `_dlt_loads` has one row per load package: `load_id` (text, not null), `schema_name`, `status` (bigint, not null), `inserted_at` (timestamp, not null) and `schema_version_hash`. "Only rows with `status = 0` are considered complete." <https://dlthub.com/docs/general-usage/destination-tables>, <https://github.com/dlt-hub/dlt/blob/devel/dlt/common/schema/utils.py>
- **[read]** The row is written only when the load completes. `complete_load` inserts `(load_id, schema name, 0, now, schema version_hash)`. <https://github.com/dlt-hub/dlt/blob/devel/dlt/destinations/job_client_impl.py>
- **[read]** `_dlt_version` "tracks every schema version the pipeline has used". Its columns are `version`, `engine_version`, `inserted_at`, `schema_name`, `version_hash`, and `schema`, which holds the full schema as JSON. <https://dlthub.com/docs/general-usage/destination-tables>, <https://github.com/dlt-hub/dlt/blob/devel/dlt/common/schema/utils.py>
- **[read]** `_dlt_pipeline_state` holds the load state. It is covered in the earlier research file.
- **[read]** Every data row carries `_dlt_id`, a unique row key, and nested tables carry `_dlt_parent_id`. Top-level tables carry `_dlt_load_id`, the load package that wrote the row. <https://dlthub.com/docs/general-usage/destination-tables>
- **[read]** Run details stay local unless the user chooses to load them. `load_info` holds each package's jobs, file sizes and errors. The trace holds the timings of extract, normalize and load, plus the config values used and where they came from. Normalize info holds `row_counts` per table. Each package's `schema_update` lists the tables and columns it created. By default the loaded packages stay in the local working directory. <https://dlthub.com/docs/running-in-production/running>
- **[read]** The docs show how to load these records into the destination yourself: `pipeline.run([load_info], table_name="_load_info")`, `pipeline.run([pipeline.last_trace], table_name="_trace")` (with the code comment "save trace to destination, sensitive data will be removed"), and `pipeline.run(table_updates, table_name="_new_tables")`. <https://dlthub.com/docs/running-in-production/running>
- **[read]** Under schema contracts (`evolve`, `freeze`, `discard_row`, `discard_value`), the docs do not say that discarded rows or values are recorded anywhere. Under `freeze`, a violation raises an exception that carries the schema, table, column and the offending item. <https://dlthub.com/docs/general-usage/schema-contracts>

### What reads it

- **[read] The engine reads its own schema history to decide whether to migrate.** `update_stored_schema` looks up the current schema's hash in `_dlt_version`. If the hash is there, "no upgrade required". If it is not, dlt applies the DDL and stores the new schema version. `get_stored_schema` takes the newest row for the schema name. <https://github.com/dlt-hub/dlt/blob/devel/dlt/destinations/job_client_impl.py>
- **[read] The loads table acts as the commit marker.** "Any row with a `load_id` that does not exist in `_dlt_loads` is not yet completed." The same check can find and delete data from packages that never finished. <https://dlthub.com/docs/general-usage/destination-tables>
- **[read] Chaining downstream work.** The docs suggest that transformations start on loads with status `0`, set them to `1`, and that the next step moves them from `1` to `2`. <https://dlthub.com/docs/general-usage/destination-tables>
- **[read] Lineage.** The pipeline name plus `load_id` identifies the source and time of each row. <https://dlthub.com/docs/general-usage/destination-tables>
- **[read] Alerts on schema change.** The docs give a script that walks each package's `schema_update` and posts every new column to Slack. <https://dlthub.com/docs/general-usage/schema-evolution>
- **[read]** The CLI reports per-table row counts for a load ID, and "it works even after the package is gone from the working directory". <https://dlthub.com/docs/running-in-production/running>

### What it does not keep in the destination

- **[read]** The trace, `load_info` and row counts are not written to the destination by default.
- **[inferred]** The reason is not stated. The code comment about removing sensitive data suggests that the trace carries config and secret provenance, so writing it to the destination is left to the user.
- **[read]** One issue title says `_dlt_version` "grows unboundedly" in one pattern of use. <https://github.com/dlt-hub/dlt/issues/4584> (I read only the title.)

---

## 2. Airbyte

### What it records, and where

Airbyte keeps almost everything in its own platform databases. The destination gets columns on each row and one small internal table.

- **[read] Columns on every row in the destination.** `_airbyte_raw_id` ("A random UUID assigned to each incoming record"), `_airbyte_extracted_at`, `_airbyte_loaded_at` (not filled by every destination), `_airbyte_generation_id` ("Incremented each time you execute a refresh"), and `_airbyte_meta`. `_airbyte_meta` holds `sync_id`, which "increases monotonically across syncs", and `changes`, a list of what Airbyte did to the record, for example `{"field": "foo", "change": "NULLED", "reason": "DESTINATION_SERIALIZATION_ERROR"}`. The stated purpose: "These fields can aid in understanding your data and debugging errors." <https://docs.airbyte.com/platform/understanding-airbyte/airbyte-metadata-fields>
- **[read] Quality problems are recorded on the row, not as a failed sync.** "Airbyte will now populate typing changes in the `_airbyte_meta` column instead of failing your sync." The docs suggest filtering downstream to rows whose changes list is empty. <https://docs.airbyte.com/platform/using-airbyte/core-concepts/typing-deduping>
- **[read] Raw tables.** Under typing and deduping, raw JSON records go to `airbyte_internal.raw_{namespace}__{stream}`: "We no longer clutter your desired schema with raw data tables." Typing and deduping "is currently being phased out in favor of Direct-Load", in which "there is no intermediate table result containing the raw JSON blob". <https://docs.airbyte.com/platform/using-airbyte/core-concepts/typing-deduping>
- **[read] Destination-side engine state.** Destinations built on the JDBC CDK keep a table `_airbyte_destination_state` in the raw-table namespace, with columns for name, namespace, state (JSON) and `updated_at`, one row per stream. They delete and rewrite those rows in `commitDestinationStates`. Every destination state must carry a `needsSoftReset` flag, and migrations may set it to true but never to false. <https://github.com/airbytehq/airbyte/blob/master/airbyte-cdk/java/airbyte-cdk/db-destinations/src/main/kotlin/io/airbyte/cdk/integrations/destination/jdbc/typing_deduping/JdbcDestinationHandler.kt>, <https://github.com/airbytehq/airbyte/blob/master/airbyte-cdk/java/airbyte-cdk/typing-deduping/src/main/kotlin/io/airbyte/integrations/base/destination/typing_deduping/migrators/MinimumDestinationState.kt>
- **[read] The platform's Jobs database.** `jobs` holds `config_type`, `scope`, `config`, `status`, timestamps and `is_scheduled`. `attempts` holds `attempt_number`, `log_path`, `output`, `status`, timestamps and `failure_summary`. <https://docs.airbyte.com/platform/understanding-airbyte/database-data-catalog/jobs-database>
- **[read]** The schema dump also has `stream_stats`, one row per attempt and stream, with `records_emitted`, `bytes_emitted`, `estimated_records`, `estimated_bytes`, `records_committed`, `bytes_committed`, `records_rejected` and `additional_stats`. `sync_stats` has the same per attempt, plus counts and timings of state messages (for example `max_seconds_between_state_message_emitted_and_committed`). There are also `stream_statuses`, `stream_attempt_metadata`, `retry_states` and `normalization_summaries`. <https://github.com/airbytehq/airbyte-platform/blob/main/airbyte-db/db-lib/src/main/resources/jobs_database/schema_dump.txt>
- **[read] The platform's Config database** lists, among others, `state`, `stream_generation`, `stream_refreshes`, `stream_reset`, `connection_timeline_event`, `schema_management`, `actor_catalog` and `actor_catalog_fetch_event`. <https://docs.airbyte.com/platform/understanding-airbyte/database-data-catalog> (I did not read their columns.)

### What reads it

- **[read] Schema change detection.** Airbyte compares the source schema with the connection's schema "immediately before syncing", at most every 15 minutes on Cloud and every 24 hours when self-managed. Depending on a per-connection setting, it propagates the change, holds it until approved, or pauses the connection. Breaking changes (a removed primary key or cursor) always pause it. <https://docs.airbyte.com/platform/using-airbyte/schema-change-management>
- **[read] The status page and timeline.** It shows connection and stream status, "Streams status and Records loaded for the last 8 syncs" (Cloud), and per stream the time since the last record was loaded, which is a freshness figure. <https://docs.airbyte.com/platform/cloud/managing-airbyte-cloud/review-connection-status>
- **[read] Soft reset.** Final tables can be rebuilt from raw tables. <https://docs.airbyte.com/platform/using-airbyte/core-concepts/typing-deduping>
- **[inferred]** `_airbyte_generation_id` and `sync_id` let a downstream model select or drop the rows of one refresh or one sync without asking the platform.

### What it does not keep in the destination

- **[read]** Run history, per-stream counts, the discovered catalog and state are all in the platform databases (sources above).
- **[read]** Raw tables were moved out of the user's schema to avoid clutter, and are now being dropped altogether in favour of Direct-Load. The page gives no further reason.
- **[inferred]** The destination keeps only what a SQL reader of the data needs (per-row provenance and per-row errors) and what the destination connector itself needs on its next run (`_airbyte_destination_state`).

---

## 3. Meltano (and the Singer SDK)

### What it records, and where

- **[read] The system database** is SQLite at `.meltano/meltano.db` by default. PostgreSQL and SQL Server are supported. It "is also environment-specific". It holds `runs` and, for read-only deployments, `plugin_settings`. <https://docs.meltano.com/concepts/project>
- **[read] Columns of `runs`.** `id`, `job_name`, `run_id` (GUID), `state` (`IDLE`, `RUNNING`, `SUCCESS`, `FAIL`, `DEAD`, `STATE_EDIT`), `started_at`, `last_heartbeat_at`, `ended_at`, `payload` (JSON, which holds `error` on failure), `payload_flags` and `trigger` (from `MELTANO_JOB_TRIGGER`). `STATE_EDIT` rows record `meltano state` edits, not runs. <https://github.com/meltano/meltano/blob/main/src/meltano/core/job/job.py>
- **[read] Detecting stale runs.** A running job writes a heartbeat (default every second). It is stale 5 minutes after its last heartbeat, or 24 hours after it started if it never wrote one. `fail_stale()` marks it failed with a reason. <https://github.com/meltano/meltano/blob/main/src/meltano/core/job/job.py>
- **[read] Metrics are written to the log, not stored.** The SDK emits `record_count`, `http_request_duration`, `sync_duration` and `batch_processing_time` "at the `INFO` level" through the `singer_sdk.metrics` logger. <https://sdk.meltano.com/en/latest/implementation/metrics.html>
- **[read] Optional columns in the destination.** When a target supports `add_record_metadata` and the user turns it on, rows get `_sdc_extracted_at`, `_sdc_received_at`, `_sdc_batched_at`, `_sdc_deleted_at`, `_sdc_sequence` and `_sdc_table_version`. The last is "used to determine when to issue TRUNCATE commands". <https://sdk.meltano.com/en/latest/implementation/record_metadata.html>

### What reads it

- **[read]** `meltano state` reads and edits state, and stale-run detection reads the heartbeats (sources above).
- **[read]** dbt's freshness docs give `loaded_at_query: select max(_sdc_batched_at) from ...` as an example, so people build freshness checks on these columns. <https://docs.getdbt.com/reference/resource-properties/freshness>

### What it does not keep in the destination

- **[inferred]** Meltano writes nothing to the destination itself. The `_sdc_*` columns belong to each target and are opt-in. I found no stated reason. It fits Meltano being a runner of plugins it does not own.

---

## 4. dbt, and the packages that load its artifacts into the warehouse

### What dbt records, and where

- **[read] Artifacts are JSON files** written to `target/` on each invocation: `manifest.json`, `run_results.json`, `catalog.json`, `sources.json`, `freshness.json`, `semantic_manifest.json` and others. They carry common metadata (`dbt_version`, `dbt_schema_version`, `generated_at`, `invocation_id`). The listed uses are documentation, state selection, "run timing analysis" and source freshness. <https://docs.getdbt.com/reference/artifacts/dbt-artifacts>
- **[read] `run_results.json`.** For each node: `status`, `timing` (compile and execute), `thread_id`, `execution_time`, `message`, `adapter_response` (for example `rows_affected`, which is `-1` when unknown, and `bytes_processed`), `compiled_code`, `relation_name` and, for tests, `failures`. At the top level: `args` and `elapsed_time`. <https://docs.getdbt.com/reference/artifacts/run-results-json>
- **[read] `catalog.json`.** Per relation: type, database, schema, name, comment and owner. Per column: name, type, comment and ordinal index. `stats` "differs by database and relation type". The file holds "information from your data warehouse about the tables and views". <https://docs.getdbt.com/reference/artifacts/catalog-json>
- **[read] Source freshness.** `sources.json` records `max_loaded_at`, `snapshotted_at`, `max_loaded_at_time_ago_in_s`, `criteria` and `status` (`pass`, `warn`, `error`, `runtime error`). <https://docs.getdbt.com/reference/artifacts/sources-json> "If `loaded_at_field` is provided, dbt calculates freshness via a select query. If `loaded_at_field` is _not_ provided, dbt calculates freshness via warehouse metadata tables when possible." <https://docs.getdbt.com/reference/resource-properties/freshness>
- **[read] Test failures in the warehouse.** With `store_failures`, the failing rows are saved "in a new table with the name of the test" in the schema `{{ profile.schema }}_dbt_test__audit`. "A test's results will always **replace** previous failures for the same test". <https://docs.getdbt.com/reference/resource-configs/store_failures>
- **[read] dbt 2.0's Information Schema is deliberately not in the warehouse.** It is local Parquet under `target/info_schema/v1/`, written by an embedded DuckDB. "They aren't stored in your data warehouse." It "doesn't use warehouse compute to build or to query it". It is described as "a contracted interface into your project's metadata", versioned by directory (`info_schema: version: 1`, "the only available version"). It is about 5 MB where `manifest.json` and `catalog.json` total about 70 MB. <https://docs.getdbt.com/docs/build/dbt-information-schema>

### What people build on top: loading artifacts into the warehouse

- **[read] dbt_artifacts (Brooklyn Data).** An `on-run-end` hook, `{{ dbt_artifacts.upload_results(results) }}`, inserts invocations and run results, and optionally the manifest, in chunks. It builds `fct_dbt__invocations`, `fct_dbt__model_executions`, `fct_dbt__test_executions`, `fct_dbt__seed_executions` and `fct_dbt__snapshot_executions`, plus `dim_dbt__models`, `dim_dbt__sources`, `dim_dbt__tests`, `dim_dbt__exposures` and others. Snowflake-only marts include `dim_dbt__lineage_edges`, `fct_dbt__model_performance` and `fct_dbt__flaky_tests`. The named uses are run health, runtime regressions, DAG bottlenecks, flaky tests and cost. SQL Server is supported on dbt Core. The README recommends uploading only from the production target. <https://github.com/brooklyn-data/dbt_artifacts>
- **[read] Elementary (`dbt-data-reliability`).** The package "automatically parses your dbt artifacts and run results and loads them as structured tables into your warehouse" through the same kind of hook. It also ships tests for "volume, freshness, column distributions, schema changes". Elementary OSS reads the tables for alerts and a report. <https://github.com/elementary-data/dbt-data-reliability> The tables include:
  - `dbt_run_results`, `dbt_invocations`, `dbt_models`, `dbt_sources`, `dbt_tests`, `dbt_columns`, `dbt_exposures` and `dbt_source_freshness_results`;
  - `elementary_test_results`, which holds `test_unique_id`, `model_unique_id`, `invocation_id`, `detected_at`, `table_name`, `column_name`, `test_type`, `severity`, `status`, `failures`, `failed_row_count`, `result_rows` and `test_results_query`, among others;
  - `data_monitoring_metrics`, which holds `full_table_name`, `column_name`, `metric_name`, `metric_value`, `bucket_start`, `bucket_end`, `bucket_duration_hours`, `dimension` and `dimension_value`, append-only;
  - `schema_columns_snapshot`, which holds `full_table_name`, `column_name`, `data_type`, `is_new` and `detected_at`, append-only;
  - `alerts_*` views over the above for anomalies, schema changes, freshness, models and tests;
  - `metadata`, which holds the package version.

  <https://github.com/elementary-data/dbt-data-reliability/tree/master/models>, <https://github.com/elementary-data/dbt-data-reliability/blob/master/macros/edr/system/system_utils/empty_table.sql>
- **[inferred]** Anomaly detection in Elementary works on a time series of one metric per table, column and time bucket (`data_monitoring_metrics`). Schema-change alerts come from comparing successive column snapshots (`schema_columns_snapshot`). I read the table shapes, not the detection SQL.

### What dbt chose not to keep in the warehouse

- **[read]** dbt Core writes artifacts to files. The two packages exist to put them in the warehouse, and dbt_artifacts advises doing so only in production.
- **[read]** The 2.0 Information Schema is kept out of the warehouse explicitly, on grounds of warehouse compute and size (quoted above).
- **[read]** The one record dbt itself puts in the warehouse, stored test failures, replaces itself on every run, so it keeps no history.

---

## 5. SQL Server Integration Services: the SSISDB catalog

### What it records, and where

- **[read] SSISDB is a separate database.** It stores "projects, packages, parameters, environments, and operational history", along with previous versions of each redeployed project. <https://learn.microsoft.com/en-us/sql/integration-services/catalog/ssis-catalog>
- **[read] `catalog.executions`.** One row per execution: folder, project and package names, environment reference, `project_lsn` (the project version), the identity it ran as, the caller, `status` (created 1, running 2, canceled 3, failed 4, pending 5, ended unexpectedly 6, succeeded 7, stopping 8, completed 9), start and end time, server and machine name, and memory and CPU count at start. <https://learn.microsoft.com/en-us/sql/integration-services/system-views/catalog-executions-ssisdb-database>
- **[read] Row counts are recorded only at Verbose.** `catalog.execution_data_statistics` has a row "each time a data flow component sends data to a downstream component", with source and destination component, data-flow path and `rows_sent`. "By default ... the information about the number of rows that are sent is not logged." It needs the **Verbose** logging level. <https://learn.microsoft.com/en-us/sql/integration-services/system-views/catalog-execution-data-statistics>
- **[read] Logging levels decide what is kept.** The levels are:
  - **None**: "Only the package execution status is logged."
  - **Basic**: the default; all events except custom and diagnostic events.
  - **Performance**: statistics plus errors and warnings. `catalog.execution_component_phases` holds the time of each phase.
  - **Verbose**: everything, including `DiagnosticEx`, which writes a data-flow lineage map and the parameter values passed to child packages.
  - **RuntimeLineage**: "Collects the data required to track lineage information in the data flow ... ISVs and developers can build custom lineage mapping tools with this information."

  Custom levels can pick statistics and events, optionally with context (variable values, connection strings, component properties). <https://learn.microsoft.com/en-us/sql/integration-services/performance/integration-services-ssis-logging>
- **[read] Retention is a catalog property.** The SSIS Server Maintenance Job, a SQL Agent job, removes operations data older than `RETENTION_WINDOW` days when `OPERATION_CLEANUP_ENABLED` is true. It removes project versions beyond `MAX_PROJECT_VERSIONS`. `SERVER_LOGGING_LEVEL` sets the default logging level. <https://learn.microsoft.com/en-us/sql/integration-services/catalog/ssis-catalog>
- **[read] The older log providers.** The SQL Server log provider writes to a `sysssislog` table in the database the package names. The docs warn of "decreased performance if you log to a system database" and advise "a separate database for Integration Services logging". <https://learn.microsoft.com/en-us/sql/integration-services/performance/integration-services-ssis-logging>
- **[read] Columns on rows are the package author's choice.** The Audit transformation adds columns such as `ExecutionInstanceGUID`, `PackageName`, `VersionID`, `ExecutionStartTime`, `MachineName`, `UserName` and `TaskName` to the rows. <https://learn.microsoft.com/en-us/sql/integration-services/data-flow/transformations/audit-transformation>

### What reads it

- **[read] Built-in SSMS reports.**
  - The **Integration Services Dashboard** shows the last 24 hours by state, failed connections, and duration against "the average duration of executions for over the past three months".
  - **Execution Performance** shows the past 10 successful runs and the active and total time of each component, at Performance or Verbose.
  - **All Executions** shows any date range with the parameter values used. **All Connections** shows connections that failed.

  "The **SSISDB** database stores execution history in internal tables that are not visible to users. However it exposes the information that you need through public views". Custom `.rdl` reports can be added. <https://learn.microsoft.com/en-us/sql/integration-services/performance/monitor-running-packages-and-other-operations>
- **[read]** Purview can capture lineage from Execute SSIS Package runs in ADF (section 6).

### What it does not keep in the destination

- **[read]** Nothing, by default. The record lives in SSISDB or in a logging database chosen for the purpose, with an explicit warning against system databases. Anything on the rows is opt-in through the Audit transformation.
- **[read]** It stores internal tables behind public views (quoted above). That is the same split scoot's owner has chosen: tables with no promise of shape, and a stable view on top.

---

## 6. Azure Data Factory

### What it records, and where

- **[read] Run history is short-lived in the service.** "Data Factory stores pipeline run data for only 45 days. Use Azure Monitor to route diagnostic logs if you want to keep the data longer." Logs routed to Log Analytics land in tables such as `ADFPipelineRun` and `ADFActivityRun`, queried in KQL. <https://learn.microsoft.com/en-us/azure/data-factory/monitor-data-factory>
- **[read] The Copy activity's output** includes `dataRead`, `dataWritten`, `filesRead`, `filesWritten`, `filesSkipped`, `rowsRead`, `rowsCopied`, `rowsSkipped` ("incompatible rows"), `copyDuration`, `throughput`, `dataConsistencyVerification` (`VerificationResult`, `InconsistentData`), the integration runtime used, `billingReference`, `durationInQueue`, `perfRecommendation` and `executionDetails`. The docs say of the last: "We don't recommend that you parse this section because it might change." <https://learn.microsoft.com/en-us/azure/data-factory/copy-activity-monitoring>
- **[read] The session log** goes to a Blob or ADLS storage account, not to the sink. It is CSV with `Timestamp, Level, OperationName (FileRead | FileWrite | FileSkip | TabularRowSkip), OperationItem, Message`. "Info" logs every file copied, "Warning" only what was skipped. Reliable mode flushes per file and costs throughput, while best-effort mode may lose the last batch on failure. The docs show it being imported into a SQL table for queries such as "the copied file list" and "the reason why a particular file skipped". <https://learn.microsoft.com/en-us/azure/data-factory/copy-activity-log>
- **[read] The metadata-driven copy keeps its control table in the user's database.** The Copy Data tool generates SQL to create a control table "in your SQL database". It has one row per object, with source and sink settings, column mapping, `DataLoadingBehaviorSettings` (full or delta, holding the watermark), `TaskId` (ordering), `CopyEnabled`, `TopLevelPipelineName` and `TriggerName`. A stored procedure writes the new watermark after each delta copy. The stated benefit: "you will have single place to easily check which objects copied by which pipelines/triggers with defined copy behaviors." <https://learn.microsoft.com/en-us/azure/data-factory/copy-data-tool-metadata-driven>
- **[read] Lineage goes to Microsoft Purview.** When an ADF factory is connected, each Copy Data, Data Flow or Execute SSIS Package run "automatically ingests metadata about the activity's source data, output data, and the activity". The lineage is at dataset level, with column-level lineage in some cases, and only for tables and views ("doesn't support query or stored procedure for lineage"). The asset's schema is reported for SQL Server and others. Purview's data governance capabilities are retiring, with "maintenance mode through November 12, 2027". <https://learn.microsoft.com/en-us/purview/data-map-lineage-azure-data-factory>

### What reads it

- **[read]** The ADF Studio monitor, Azure Monitor metrics and alerts (for example on the count of failed pipeline runs), KQL in Log Analytics, workbooks, Grafana and Power BI. <https://learn.microsoft.com/en-us/azure/data-factory/monitor-data-factory>
- **[inferred]** Activity output is the common way to pass row counts on: a later activity reads `@activity('Copy').output.rowsCopied`, often into a log table that the user designs in their own database. The docs I read do not show that pattern. It is widespread in community posts I did not read for this file.

### What it does not keep in the destination

- **[read]** Nothing, by default. Run data stays in the service for 45 days, then in Azure Monitor if the user routes it there. Session logs go to storage, and lineage goes to Purview. The single exception is the generated control table, which is placed in a SQL database the user chooses, and it holds configuration and watermarks, not history.

---

## 7. Across the six

| | Run history | Row counts | Schema / columns | Lineage | Freshness | Data quality | In the destination |
|---|---|---|---|---|---|---|---|
| dlt | `_dlt_loads`, a commit marker only; trace local | normalize info, local | `_dlt_version`, the full schema per hash | `_dlt_load_id` on rows | none built in | contracts discard without a record | yes: loads, schemas, state, row columns |
| Airbyte | platform Jobs DB | `stream_stats`, platform | catalog, platform; change detection before each sync | `sync_id` and `generation_id` on rows | time since last record, UI | `_airbyte_meta.changes` per row | row columns, `_airbyte_destination_state` |
| Meltano | system DB `runs`, with heartbeat | SDK metrics in the log | none | `_sdc_*` columns, opt-in | none | none | nothing of its own |
| dbt | `run_results.json`, files | `adapter_response.rows_affected` | `catalog.json`; 2.0 local Parquet | manifest DAG | `sources.json`, from data or metadata | test results; `store_failures` tables | stored failures only; packages add the rest |
| SSIS | SSISDB `executions`, with retention window | at Verbose only | none | RuntimeLineage, DiagnosticEx | none | error outputs, author's design | nothing unless the author adds columns |
| ADF | service, 45 days; Azure Monitor | Copy output | to Purview | to Purview | none | `rowsSkipped`, consistency check, session log | the control table, if generated |

**[inferred]** Patterns that bear on scoot:

1. **Only dlt keeps its run and schema records in the destination as the source of truth, and it does so because the engine reads them back.** Its schema-hash lookup decides whether to migrate, and its loads table decides which rows count. Every other tool keeps run history somewhere of its own. When people want that history in the warehouse, they build a package to put it there (dbt_artifacts, Elementary, dlt's "load `load_info` yourself").
2. **What does land in the destination falls into two kinds.** One is per-row provenance (a load or sync ID, extracted-at and loaded-at times), which every tool except dbt offers or makes possible. The other is a small table the engine needs on its next run (dlt's three tables, `_airbyte_destination_state`, ADF's control table).
3. **The functionality people build is the same everywhere:** run-health dashboards, duration against a historical average, volume (row-count) anomalies, freshness, schema-change alerts, test or check result history, flaky checks, and lineage. Each needs a time series kept per run and per table. Several tools have it only in logs (Meltano) or only for 45 days (ADF).
4. **Retention is always explicit where history is kept centrally:** SSISDB's `RETENTION_WINDOW` and ADF's 45 days. dlt's unpruned `_dlt_version` drew an issue about growth.
5. **Detail costs something, so it is graded.** SSIS records row counts only at Verbose, and ADF's reliable logging costs throughput. dbt moved its 2.0 metadata out of the warehouse because of warehouse compute and size.
6. **Quality outcomes are kept per row or per check, not only as pass or fail.** Airbyte keeps `_airbyte_meta.changes` on each row. dbt keeps the failing rows, overwritten on each run. Elementary keeps `failed_row_count` and sample rows per test over time.
7. **A stable view over internal tables is an established pattern.** SSISDB exposes "public views" over "internal tables that are not visible to users". ADF warns not to parse `executionDetails`. dbt calls its Information Schema a "contracted interface". This matches the owner's rule that scoot reads its own tables and people get a stable view through `status` and the JSON documents.

---

## 8. Record kinds and functionality worth scoot's consideration (my suggestion, not a finding)

Scoot today records `runs`, `pipeline_runs` (with stage timings, the change summary and errors), `targets` and `schema_version` (`internal/state/migrate.go`, spec section 10). The list below is what the six tools suggest scoot could add or lean on. Each item names what it would enable.

**Record kinds**

1. **A snapshot of each target's columns, appended only when it changes**, keyed by target and a hash of the column list (name, type, nullability, order), and written in the control transaction when a definition change is applied. This is dlt's `_dlt_version` and Elementary's `schema_columns_snapshot`. Scoot now keeps only `definition_change` text and says "The target definition is not stored".
   - Enables: a schema history per target, "what did this table look like at run X", detecting drift when someone alters a managed table outside scoot, and a column catalogue.
2. **Per-pipeline-run quality outcomes from the check before writing** (ADR 0002): which check, its result, and counts such as rows rejected. This is Elementary's `elementary_test_results` and Airbyte's `records_rejected`.
   - Enables: a history of check results, and detecting checks that pass and fail by turns.
3. **The source's identity on each pipeline run**: connection name, source object or a hash of the query, and the source's row count where the source can give it cheaply. This is the minimum for dataset-level lineage, as Purview gets from ADF.
   - Enables: a lineage graph from source to target, and "which targets read this source".
4. **Optionally, the run ID on target rows** (dlt `_dlt_load_id`, Airbyte `sync_id`, Meltano `_sdc_batched_at`, SSIS Audit `ExecutionInstanceGUID`). This changes the shape of targets, so it belongs to the target definition and would be a strategy-level decision.
   - Enables: downstream processing that picks up only the rows of new runs, without a watermark of its own, and tracing a row back to its run.
5. **A small table of the engine's own pending work**, for example `_airbyte_destination_state`'s `needsSoftReset`, which a migration may set and only the engine clears. This could carry "this target must be rebuilt at its next run" across an engine upgrade without a full refresh being forced at upgrade time. It bears on the owner's future-proof rule.
6. **A retention rule for history**, stated even if it is "keep everything". SSISDB and ADF both make it explicit, and dlt's unbounded growth drew an issue.

**Functionality the records enable** (most of it reads only what `pipeline_runs` already holds)

- Freshness per target from `targets.last_success_at`, with thresholds declared per pipeline, like dbt's `warn_after` and `error_after`. It needs no query against the data, unlike dbt's `loaded_at_field`.
- Volume anomalies from the `rows_extracted` and `rows_inserted` history, like Elementary's volume tests and `data_monitoring_metrics`.
- Duration against a historical average for each stage, like the SSIS dashboard's three-month average and dbt_artifacts' model performance.
- Schema-change reporting and alerts from item 1.
- Lineage from item 3.
- All of it shown through `status` and the JSON documents, not through the tables directly (pattern 7).

---

## Not established

- I did not read the columns of Airbyte's Config database tables (`state`, `actor_catalog`, `schema_management`, `connection_timeline_event`), or what `attempts.output` holds.
- I did not confirm whether `_airbyte_destination_state` exists in Airbyte's newer Kotlin "bulk" destinations (Direct-Load), or only in those built on the JDBC CDK.
- Elementary's documentation site redirected to a different domain (help.boomi.com) when fetched. I used the package's source on GitHub instead, so I have the shapes of its tables but not its documented semantics or detection SQL.
- I did not read dbt Cloud's Discovery API, which keeps artifacts in dbt's own service, or the dbt 2.0 Information Schema's table reference.
- I did not find a stated reason why Meltano writes nothing to the destination, or why dlt keeps the trace local beyond the sensitive-data comment.
- The ADF pattern of writing `@activity(...).output` into a log table is common knowledge, not something read from a first-party page for this file.
- Nothing here was run against a real destination.
