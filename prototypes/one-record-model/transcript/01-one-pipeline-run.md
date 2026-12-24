# What one pipeline run reads and writes, of every kind at once

A group replace with a window, fingerprints and two declared checks, on schema version 2. These are the statements of its control transaction as sent. Changing the target itself is left out.

**After taking the target's lock** (extract, check and load follow):

1. `EXEC sp_getapplock @Resource = N'scoot:target:9b6cf980e9f34e75c60209566bd24c2f36a4f97039fddbba85f4ab66c24d5365', @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = 0`
2. `SELECT version FROM _scoot.schema_version`, on another connection, so that it holds no lock through the extract
3. `SELECT load_state_id, kind, format, document FROM _scoot.load_state WHERE project = N'demo' AND target = N'dw.finance.fact_sales'`

**At the start of apply, before the target is touched:**

4. `SELECT version FROM _scoot.schema_version WITH (HOLDLOCK)`

**After the target is changed, then `COMMIT`:**

5. `UPDATE _scoot.pipeline_runs SET outcome = N'succeeded', finished_at = SYSUTCDATETIME(), rows_extracted = 3000, rows_inserted = 3000, target_rows = 36000, declaration_hash = N'abababababababababababababababababababababababababababababababab', source = N'erp', source_kind = N'oracle', source_object = N'a query', fresh_at = N'2026-12-23 23:59:58' WHERE run_id = N'00000000-0000-7000-8000-000000000001' AND pipeline = N'fact_sales'`
6. `INSERT INTO _scoot.check_results (run_id, pipeline, ordinal, check_kind, columns, on_failure, outcome, measured, bound) VALUES (N'00000000-0000-7000-8000-000000000001', N'fact_sales', 1, N'min_rows', NULL, N'stop', N'passed', N'3000', N'1'), (N'00000000-0000-7000-8000-000000000001', N'fact_sales', 2, N'no_nulls', N'["month"]', N'warn', N'passed', N'0', N'0')`
7. `UPDATE _scoot.targets SET pipeline = N'fact_sales', strategy = N'group_replace', group_by = N'["month"]', key_columns = NULL, last_success_run_id = N'00000000-0000-7000-8000-000000000001', last_success_at = SYSUTCDATETIME() WHERE project = N'demo' AND target = N'dw.finance.fact_sales'; IF @@ROWCOUNT = 0 INSERT INTO _scoot.targets (project, target, pipeline, strategy, group_by, key_columns, created_run_id, last_success_run_id, created_at, last_success_at) VALUES (N'demo', N'dw.finance.fact_sales', N'fact_sales', N'group_replace', N'["month"]', NULL, N'00000000-0000-7000-8000-000000000001', N'00000000-0000-7000-8000-000000000001', SYSUTCDATETIME(), SYSUTCDATETIME())`
8. `INSERT INTO _scoot.definition_history (project, target, entry, format, document, run_id, recorded_at) SELECT N'demo', N'dw.finance.fact_sales', COALESCE(MAX(entry), 0) + 1, 1, N'{"columns":[{"name":"month","type":"int","nullable":true,"from":"NUMBER(6)"},{"name":"amount","type":"decimal(18,2)","nullable":true,"from":"NUMBER(18,2)"}]}', N'00000000-0000-7000-8000-000000000001', SYSUTCDATETIME() FROM _scoot.definition_history WHERE project = N'demo' AND target = N'dw.finance.fact_sales'`
9. `DELETE f FROM _scoot.fingerprints f JOIN _scoot.load_state s ON s.load_state_id = f.load_state_id WHERE project = N'demo' AND target = N'dw.finance.fact_sales' AND kind NOT IN (N'fingerprints', N'newest_period'); DELETE FROM _scoot.load_state WHERE project = N'demo' AND target = N'dw.finance.fact_sales' AND kind NOT IN (N'fingerprints', N'newest_period')`
10. `UPDATE _scoot.load_state SET format = 1, document = N'{"grouping":["month"],"columns":["month","amount"]}', pipeline = N'fact_sales', run_id = N'00000000-0000-7000-8000-000000000001', written_at = SYSUTCDATETIME() WHERE project = N'demo' AND target = N'dw.finance.fact_sales' AND kind = N'fingerprints'; IF @@ROWCOUNT = 0 INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at) VALUES (N'demo', N'dw.finance.fact_sales', N'fingerprints', 1, N'{"grouping":["month"],"columns":["month","amount"]}', N'fact_sales', N'00000000-0000-7000-8000-000000000001', SYSUTCDATETIME())`
11. `UPDATE _scoot.load_state SET format = 1, document = N'{"column":"month","period":"month","written":"yyyymm","newest":"202612","source":"erp","reads":"query:9f2c"}', pipeline = N'fact_sales', run_id = N'00000000-0000-7000-8000-000000000001', written_at = SYSUTCDATETIME() WHERE project = N'demo' AND target = N'dw.finance.fact_sales' AND kind = N'newest_period'; IF @@ROWCOUNT = 0 INSERT INTO _scoot.load_state (project, target, kind, format, document, pipeline, run_id, written_at) VALUES (N'demo', N'dw.finance.fact_sales', N'newest_period', 1, N'{"column":"month","period":"month","written":"yyyymm","newest":"202612","source":"erp","reads":"query:9f2c"}', N'fact_sales', N'00000000-0000-7000-8000-000000000001', SYSUTCDATETIME())`

The changed groups' fingerprints go in by one set-based statement from the load, not shown.

## What is there afterwards

`load_state`

| kind | format | document |
|---|---|---|
| fingerprints | 1 | {"grouping":["month"],"columns":["month","amount"]} |
| newest_period | 1 | {"column":"month","period":"month","written":"yyyymm","newest":"202612","source":"erp","reads":"query:9f2c"} |

`fingerprints`

| group_key | method | row_count | hash |
|---|---|---|---|
| ["202612"] | 1 | 3000 | 0x76D01633B20B7FEE59E1F6DDD55468ED |

`check_results`

| ordinal | check_kind | columns | on_failure | outcome | measured | bound |
|---|---|---|---|---|---|---|
| 1 | min_rows | NULL | stop | passed | 3000 | 1 |
| 2 | no_nulls | ["month"] | warn | passed | 0 | 0 |

`definition_history`

| entry | format | document |
|---|---|---|
| 1 | 1 | {"columns":[{"name":"month","type":"int","nullable":true,"from":"NUMBER(6)"},{"name":"amount","type":"decimal(18,2)","nullable":true,"from":"NUMBER(18,2)"}]} |

`pipeline_runs`, the columns that are new

| source | source_kind | source_object | fresh_at | target_rows | declaration_hash |
|---|---|---|---|---|---|
| erp | oracle | a query | 2026-12-23 23:59:58 | 36000 | abababab... |
