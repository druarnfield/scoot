# What wh2 established about Oracle and SQL Server types and extension settings

Research for issue #6. Written 2026-12-17.

## Sources and how to read the evidence labels

| Label | Meaning |
|---|---|
| **Measured** | Observed by a `wh2` spike on 2026-12-12 (DuckDB v2.0.1, SQL Server 2019 and Oracle 26ai Free in Docker on one host). One run, a handful of values per type. |
| **Documented** | Stated in the extension's own README or docs at the pinned release commit. Not run by `wh2`. |
| **Source** | Read from the extension's C++ at the pinned release commit. Not run by `wh2`, and not always in the docs. |

Nothing in this file was run for this ticket. No database was contacted.

Primary sources, all pinned:

- `wh2` branch `claude/vibrant-tesla-2it43d` at commit `7aab821`: [`spikes/01-mssql-bulk-write/README.md`](https://github.com/druarnfield/wh2/blob/7aab82190945675ff6134ce54cd526c174e6c4cf/spikes/01-mssql-bulk-write/README.md), [`spikes/02-oracle-read/README.md`](https://github.com/druarnfield/wh2/blob/7aab82190945675ff6134ce54cd526c174e6c4cf/spikes/02-oracle-read/README.md), [`docs/plans/2026-12-12-feasibility-findings.md`](https://github.com/druarnfield/wh2/blob/7aab82190945675ff6134ce54cd526c174e6c4cf/docs/plans/2026-12-12-feasibility-findings.md), and the scripts beside them (`generate_star.sql`, `write_ext.sql`, `readback.sql`, `verify.sql`, `oracle_setup.sh`, `read.sql`, `copy_through.sql`).
- `mssql` v0.3.0 = [`hugr-lab/mssql-extension@bfd347f`](https://github.com/hugr-lab/mssql-extension/tree/bfd347ffa89dc520eb0fb82c857b3c7af12673dc), the commit the [community descriptor](https://github.com/duckdb/community-extensions/blob/main/extensions/mssql/description.yml) pins for DuckDB 2.0.
- `oracle_scanner` 0.9.0 = [`krokozyab/quack-oracle@57de409`](https://github.com/krokozyab/quack-oracle/tree/57de4095cca6840038bb89ca436f1aeba7b4a0df), the commit the [community descriptor](https://github.com/duckdb/community-extensions/blob/main/extensions/oracle_scanner/description.yml) pins for DuckDB v2.0.1.

The `mssql` in-repo `docs/type-mapping.md` lags its source in places (it lists `TEXT`/`NTEXT`/`IMAGE` and spatial types as unsupported and maps every `datetime2` to `TIMESTAMP`; the v0.3.0 source does otherwise). Where they disagree this file follows the source. The `mssql` hosted documentation site was not read; the in-repo docs, changelog and source at the pinned commit were.

## Headline corrections to what wh2 and the scoot README say

1. **The year-1 Oracle date is not a bug; it is the documented calendar rule.** `oracle_scanner` 0.9.0 deliberately carries pre-1582 dates across "at the same day" (Julian day number), because Oracle keeps them in the Julian calendar and DuckDB in the proleptic Gregorian one. Oracle `0001-01-01` is the day DuckDB calls `0001-12-30 (BC)`. `wh2` measured exactly that and guessed the cause; the docs confirm it and confirm it affects every date before 1582-10-15. See [Oracle dates](#oracle-dates-before-1582-10-15).
2. **`oracle_unconstrained_number` is documented as "before the table's first use", not "before `ATTACH`".** `wh2` only showed that setting it after the table had already been described does nothing, and that setting it before `ATTACH` works. Both fit the documented rule. Whether "after `ATTACH`, before first use" works was not run.
3. **`nvarchar(max)` and "everything nullable" are defaults of CTAS, and there are settings and casts for the first.** `mssql_default_string_length`, `mssql_ctas_text_type`, and per-column `MSSQL_NVARCHAR(n)` / `MSSQL_VARCHAR(n)` casts change what CTAS and COPY create. `wh2` tested none of them. Nullability has no setting: CTAS hard-codes nullable.
4. **`wh2` never wrote into a designed table.** Its "existing table" targets (routes C and D) were created by `CREATE TABLE ... AS SELECT ... LIMIT 0`, so they were the same nullable heaps with the same CTAS-chosen types. Sized strings, `NOT NULL`, keys, indexes and non-default target types (`varchar`, `datetime`, `money`, ...) are all unmeasured. This is the path scoot will use.
5. **Reading a SQL Server *source* will show a type wh2 never saw.** With the default `mssql_catalog_native_types = true`, a bounded string column of an attached table is reported as `MSSQL_NVARCHAR(n)` / `MSSQL_VARCHAR(n)`, not plain `VARCHAR`. `wh2` only read back tables it had created itself with `nvarchar(max)`, which stay plain `VARCHAR`.

## 1. Oracle to DuckDB (`oracle_scanner` 0.9.0)

`wh2` test table `T_TYPES`: three rows (ordinary values, edge values, all NULL), one column per type below. Read through `ATTACH ... (TYPE oracle_scanner)`.

| Oracle type | DuckDB type | Evidence | Caveats |
|---|---|---|---|
| `NUMBER` (no precision), default | `VARCHAR` | Measured (`123456789.123456789` and `-0.000001` arrive as text); Documented | Deliberate: text is the only exact form. A schema of plain `NUMBER` columns arrives "all text". |
| `NUMBER` (no precision), with `oracle_unconstrained_number = 'decimal(38,10)'` | `DECIMAL(38,10)` | Measured (value correct); Documented | See [the setting](#oracle_unconstrained_number). Rounds digits past the scale silently; raises if integer digits do not fit. Disables pushdown on that column. |
| `NUMBER(p,0)`, p <= 18 | `BIGINT` | Measured for `NUMBER(10)`, `NUMBER(18)`; Documented | Note: `BIGINT` even for `NUMBER(1)`..`NUMBER(9)`; the extension never produces `INTEGER`. |
| `NUMBER(p,0)`, 19 <= p <= 38 | `DECIMAL(p,0)` | Documented only | |
| `NUMBER(p,s)` | `DECIMAL(p,s)` | Measured for `NUMBER(18,4)` and (in `T_ORDERS`) `NUMBER(12,2)`; Documented | Negative scale and scale > precision have special rules (Documented, not measured). |
| `INTEGER` / `NUMBER(*,0)` | `DECIMAL(38,0)` | Documented (0.9.0 release notes) | Changed in 0.9.0. |
| `DATE` | `TIMESTAMP` | Measured (time part `13:14:15` kept); Documented | Never a DuckDB `DATE`. Pre-1582 values: see below. |
| `TIMESTAMP(0..6)` | `TIMESTAMP` | Measured for `TIMESTAMP(6)`, including `9999-12-31 23:59:59.999999`; Documented | |
| `TIMESTAMP(7..9)` | `TIMESTAMP_NS` | Documented only | Values past 2262 raise a range error (0.9.0 release notes). |
| `TIMESTAMP WITH TIME ZONE` | `VARCHAR` | Documented only | Text keeps the offset. |
| `TIMESTAMP WITH LOCAL TIME ZONE` | `TIMESTAMPTZ` | Documented only | Refused if `DBTIMEZONE` is a region name. |
| `VARCHAR2`, `CHAR` | `VARCHAR` | Measured for `VARCHAR2(200)` with Latin, CJK and Polish characters; Documented | `CHAR` not measured. Declared length is not carried into DuckDB. |
| `NVARCHAR2`, `NCHAR` | `VARCHAR` | Measured for `NVARCHAR2(200)`; Documented | `NCHAR` not measured. |
| `CLOB`, `NCLOB` | `VARCHAR` | Measured for `CLOB` **by length only** (8000 characters) plus a two-character CJK value; Documented | Content never compared. LOBs cost extra round trips per value (documented: 2,000 rows with a 2,000-character CLOB took 1.22 s against 0.004 s without). `NCLOB` not measured. |
| `BLOB`, `RAW` | `BLOB` | Documented only | |
| `BINARY_FLOAT`, `BINARY_DOUBLE` | `FLOAT`, `DOUBLE` | Documented only | |
| `INTERVAL ...` | `INTERVAL` | Documented only | |
| `BOOLEAN`, `JSON`, `VECTOR` (23ai) | `BOOLEAN`, `JSON`, arrays | Documented only | |
| `XMLTYPE`, `ROWID`, `LONG` | `VARCHAR` | Documented only | `LONG` capped at 1 MiB a value. |
| `BFILE`, object and collection types | refused at bind | Documented only | Error names the column. |
| NULL in every column | NULL | Measured | |

Sources: `wh2` `spikes/02-oracle-read/README.md` and `oracle_setup.sh`; `oracle_scanner` [README section 9](https://github.com/krokozyab/quack-oracle/blob/57de4095cca6840038bb89ca436f1aeba7b4a0df/README.md#9-which-oracle-types-work); [0.9.0 release notes](https://github.com/krokozyab/quack-oracle/blob/57de4095cca6840038bb89ca436f1aeba7b4a0df/docs/RELEASE_NOTES_0.9.0.md); `src/oracle_types.cpp` (`MapNumber`).

**Nullability (Source, not measured).** An Oracle `NOT NULL` column is given a DuckDB `NOT NULL` constraint on the attached table, and the primary key is carried too (`src/oracle_catalog.cpp`, `OracleAttachedTableEntry::Create`). `wh2` did not look at this. It does not survive a `CREATE TABLE ... AS SELECT` into DuckDB, which never copies constraints, so staging through DuckDB loses it unless scoot reads it from the catalog first.

### `oracle_unconstrained_number`

| Fact | Evidence |
|---|---|
| Values: `'varchar'` (default), `'double'`, `'decimal(p,s)'`. | Documented; Source |
| Setting it after the table had been described in the session changes nothing, silently. | Measured (`read.sql` ran `DESCRIBE`, then `SET`, then `DESCRIBE`: no change) |
| Setting it before `ATTACH` works. | Measured ("verified separately"; that run was not saved to a log) |
| The rule is "read when the query is bound or the table is first used". The table entry is built, and the setting stamped on it, on first lookup of that table. | Documented (README section 8 and 9, and the setting's own description); Source (`ApplyUnconstrainedNumberSetting` called from `OracleAttachedTableEntry::Create`) |
| Set after `ATTACH` but before the table's first use: should work per the docs. | **Not tested** |
| It also applies to `SUM(x)` and `count(*)` results in `oracle_query`. | Documented |
| With `'double'` or a `DECIMAL`, a filter, `GROUP BY` key, join key or `ORDER BY ... LIMIT` key on such a column is evaluated in DuckDB, not pushed to Oracle. | Documented; Source (`src/oracle_filter.cpp`) |
| A `DECIMAL` rounds digits past its scale and raises when integer digits do not fit. | Documented |

Consequence for scoot: apply the setting when the connection is opened, before `ATTACH`, which is the only ordering `wh2` proved. Choosing a single global `decimal(p,s)` trades exactness for a numeric type and turns off filter pushdown on those columns, which matters for incremental extraction filtered on an unconstrained `NUMBER` key. The alternative the docs recommend is to leave the default and `CAST` per column.

### Oracle dates before 1582-10-15

| Fact | Evidence |
|---|---|
| Oracle `DATE '0001-01-01'` arrives as `0001-12-30 (BC)`. | Measured (one value) |
| The cause is the calendar: Oracle stores pre-1582 dates as Julian, DuckDB is proleptic Gregorian, and 0.9.0 carries the value across at the same Julian day number. Example given: Oracle `1500-02-29` reads as `1500-03-10`. BC dates are also labelled one year earlier. | Documented (README section 9; 0.9.0 release notes, "Behaviour changes") |
| Before 0.9.0 the behaviour was different (about ten days off, BC a year off). The rule is new in the release `wh2` used. | Documented |
| The `mssql` extension refuses the resulting value as outside SQL Server's range, and the whole copy fails with a clear error. | Measured. Matches the v0.3.0 changelog entry for issue #447 (a load carrying a date SQL Server cannot hold fails, naming the value and column). |

Worked out from the documented rule (calendar arithmetic, not run against a database):

- Only Oracle `0001-01-01` and `0001-01-02` land before SQL Server's minimum date and fail the load. Oracle `0001-01-03` is proleptic Gregorian `0001-01-01`.
- Every other Oracle date before 1582-10-15 loads without error but **prints as a different date** in DuckDB and SQL Server, by 0 to 10 days depending on the century (the two calendars agree only from 200-03-01 to 300-02-28).
- So the failing sentinel is the visible part of a wider silent relabelling. A sentinel such as `0001-01-01` is almost certainly meant as a label, not as a day, and scoot needs a rule that says which it preserves.

## 2. SQL Server to DuckDB (`mssql` v0.3.0)

`wh2` read back only tables that its own CTAS had created, so only the six SQL Server types CTAS produces were measured.

| SQL Server type | DuckDB type | Evidence | Caveats |
|---|---|---|---|
| `int`, `bigint` | `INTEGER`, `BIGINT` | Measured (including `BIGINT` min and max) | |
| `decimal(p,s)` / `numeric(p,s)` | `DECIMAL(p,s)` | Measured for `(12,2)`, `(5,4)`, `(18,4)`, `(38,10)` with 30 significant digits and a tiny negative | |
| `date` | `DATE` | Measured (`0001-01-01` and `9999-12-31` exact) | |
| `datetime2(6)` | `TIMESTAMP` | Measured (microseconds exact) | |
| `bit` | `BOOLEAN` | Measured | |
| `nvarchar(max)` | `VARCHAR` | Measured (emoji, CJK, accented Latin; empty string distinct from NULL; 50,000 names with zero differences) | |
| `nvarchar(n)`, `nchar(n)` | `MSSQL_NVARCHAR(n)` by default (a `VARCHAR` with an annotation); plain `VARCHAR` if `mssql_catalog_native_types = false` or `ATTACH ... (native_types false)` | Source; changelog | **Not measured.** `nchar` trailing spaces trimmed. |
| `varchar(n)`, `char(n)` | `MSSQL_VARCHAR(n)` carrying the column's collation, by default | Source | **Not measured.** Under a non-UTF-8 collation (the SQL Server installation default is one) the scan wraps the column in `CAST(... AS NVARCHAR(n))` server-side, `NCHAR(n)` for `char`. |
| `varchar(max)` | `VARCHAR` | Source | **Not measured.** Converted to `NVARCHAR(MAX)` server-side under a non-UTF-8 collation. |
| `text`, `ntext`, `xml`, `json` | `VARCHAR` | Source | Not measured. |
| `tinyint` | `UTINYINT` | Documented; Source | Not measured. SQL Server `tinyint` is unsigned. |
| `smallint` | `SMALLINT` | Documented; Source | Not measured. |
| `real`, `float` | `FLOAT`, `DOUBLE` | Documented; Source | Not measured. |
| `money`, `smallmoney` | `DECIMAL(19,4)`, `DECIMAL(10,4)` | Documented; Source | Not measured. |
| `datetime`, `smalldatetime` | `TIMESTAMP` | Documented; Source | Not measured. |
| `datetime2(s)` other than 4..6 | scale 0: `TIMESTAMP_S`; 1..3: `TIMESTAMP_MS`; 7: `TIMESTAMP_NS` | Source | Not measured. `datetime2(7)` is SQL Server's default precision, and `TIMESTAMP_NS` only spans 1677 to 2262. |
| `time` | `TIME` | Documented; Source | Not measured. |
| `datetimeoffset` | `TIMESTAMP WITH TIME ZONE` (UTC instant; scale 7 loses a digit) | Documented; Source | Not measured. The original offset is not kept. |
| `binary`, `varbinary`, `image`, `rowversion`/`timestamp` | `BLOB` | Source | Not measured. |
| `uniqueidentifier` | `UUID` | Documented; Source | Not measured. |
| `geometry`, `geography` | `GEOMETRY` (via `STAsBinary()`) | Source | Not measured. |
| `hierarchyid`, `sql_variant`, other unknown types | `VARCHAR` via a server-side cast | Source | Not measured. |

Sources: `wh2` `spikes/01-mssql-bulk-write/README.md`, `readback.sql`, `verify.sql`, `generate_star.sql`; `mssql` [`src/catalog/mssql_column_info.cpp`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/src/catalog/mssql_column_info.cpp) (`MapSQLServerTypeToDuckDB`, `NativeDuckDBType`, `NeedsNVarcharConversion`); [`docs/type-mapping.md`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/docs/type-mapping.md); [`CHANGELOG.md`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/CHANGELOG.md).

**Nullability (Source, not measured).** No `NOT NULL` constraint is attached to an `mssql` table entry anywhere in the v0.3.0 source, so a SQL Server source's nullability does not appear to reach DuckDB's catalog. `wh2` did not look. Scoot should expect to read nullability from SQL Server's own catalog views.

**String comparison (Documented).** Pushed filters, and with `mssql_remote_pushdown` on (the default) also `GROUP BY`, `DISTINCT` and join keys, follow the column's collation, so a case-insensitive column groups `'a'` with `'A'`. This is not a type mapping but it changes results by column type. `wh2` confirmed pushdown happens; it did not test collation effects.

## 3. DuckDB to SQL Server (`mssql` v0.3.0)

What `CREATE TABLE ... AS SELECT` creates. `COPY` to a new table uses the same mapping.

| DuckDB type | SQL Server type created | Evidence | Caveats |
|---|---|---|---|
| `INTEGER`, `BIGINT` | `int`, `bigint` | Measured | |
| `DECIMAL(p,s)` | `decimal(p,s)` | Measured; values exact to 38 digits | |
| `DATE` | `date` | Measured (`0001-01-01`, `9999-12-31`) | A date outside year 1..9999 fails the load (Measured via the Oracle copy; Documented, changelog #447). |
| `TIMESTAMP` | `datetime2(6)` | Measured (microseconds; `1753-01-01`) | |
| `BOOLEAN` | `bit` | Measured | |
| `VARCHAR` | `nvarchar(max)` | Measured, including the `VARCHAR` that came from an Oracle `CLOB`, `VARCHAR2` and `NVARCHAR2` | Default only. See settings below. Cannot be an index key. The extension's maintainers measured `nvarchar(max)` 4.1 times slower to load than a sized column (source comment on `mssql_default_string_length`; their measurement, not `wh2`'s). |
| `VARCHAR` cast to `MSSQL_NVARCHAR(n)` / `MSSQL_VARCHAR(n[, 'collation'])` | `nvarchar(n)` / `varchar(n)` | Source; changelog | **Not measured.** Also what a column read from an attached SQL Server table carries, so SQL Server to SQL Server CTAS reproduces declared lengths. Whether the annotation survives being staged in a local DuckDB table is unknown. |
| `TINYINT` | `smallint` | Source | Not measured. Widened because SQL Server `tinyint` is unsigned. |
| `UTINYINT`, `SMALLINT` | `tinyint`, `smallint` | Source | Not measured. |
| `USMALLINT`, `UINTEGER` | `int`, `bigint` | Source | Not measured. |
| `UBIGINT` | `decimal(20,0)` | Source | Not measured. |
| `HUGEINT`, `UHUGEINT` | `decimal(38,0)` | Source | Not measured. |
| `FLOAT`, `DOUBLE` | `real`, `float` | Source | Not measured. NaN and infinity are rejected (Documented). |
| `TIME` | `time(6)` | Source | Not measured. |
| `TIMESTAMP_S` / `_MS` / `_NS` | `datetime2(0)` / `(3)` / `(7)` | Source | Not measured. |
| `TIMESTAMP WITH TIME ZONE` | `datetimeoffset(7)` | Source | Not measured. |
| `BLOB`, `GEOMETRY` | `varbinary(max)` | Source | Not measured. |
| `UUID` | `uniqueidentifier` | Source | Not measured. |
| `INTERVAL` | `nvarchar(50)` | Source | Not measured. |
| `LIST`, `STRUCT`, `MAP`, `UNION`, `ENUM`, `ARRAY`, `BIT` | error | Source | Not measured. `JSON` from Oracle is a `VARCHAR` alias; behaviour not checked. |

Sources: `wh2` `spikes/01-mssql-bulk-write/README.md`, `write_ext.sql`, `spikes/02-oracle-read/README.md` ("Copy-through fidelity"); `mssql` `src/codec/*_codec.cpp` (`FormatDdlTypeName`), `src/codec/type_family.cpp`, [`src/dml/ctas/mssql_ctas_planner.cpp`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/src/dml/ctas/mssql_ctas_planner.cpp).

**Table shape.** CTAS makes a heap with no keys or indexes and **every column nullable** (Measured). The source sets `nullable = true` for every CTAS column unconditionally, with the comment that `NOT NULL` cannot be determined from the query plan; there is no setting for it. An explicit DuckDB-side `CREATE TABLE` through the attached catalog does honour `PRIMARY KEY` and leaves nullability to SQL Server's default (Source, `mssql_ddl_translator.cpp`); `wh2` did not try it.

**Writing into an existing table.** `wh2` measured routes C (`INSERT ... SELECT`) and D (`COPY ... (FORMAT bcp)`) for speed and row count only, into tables with CTAS-chosen types. Value conversion into any other target type was not exercised.

### Settings that decide what is created or how it loads

All are DuckDB `SET` options with global scope. Defaults are from [`src/connection/mssql_settings.cpp`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/src/connection/mssql_settings.cpp).

| Setting | Default | Effect | When it applies | Evidence |
|---|---|---|---|---|
| `mssql_copy_parallel_writers` | `0` (DuckDB threads, capped at 8) | Bulk-load sessions per CTAS/COPY/INSERT. `1` disables parallelism. Ignored inside an explicit transaction. | Per statement | **Measured**: `1` took CTAS from 4.4 s to 18.3 s. The only `mssql` setting `wh2` changed. |
| `mssql_ctas_text_type` | `NVARCHAR` | Type for an unannotated `VARCHAR` in CTAS and COPY: `NVARCHAR` or `VARCHAR` (needs a UTF-8 collation). | Per statement | Source |
| `mssql_default_string_length` | `0` (= MAX) | Length for an unannotated `VARCHAR` in CTAS/COPY. One value for every string column; over 4000 (`NVARCHAR`) or 8000 (`VARCHAR`) stays MAX. A longer value fails the load. | Per statement | Source |
| `mssql_utf8_collation` | `Latin1_General_100_BIN2_UTF8` | Collation given to `varchar` columns CTAS creates. Binary, so case-sensitive. | Per statement | Source |
| `mssql_default_table_kind` | `HEAP` | `HEAP` or `COLUMNSTORE` for a table CTAS/COPY creates. | Per statement | Source |
| `mssql_copy_tablock` | `auto` | `TABLOCK` hint: on for a heap, off for anything clustered. | Per statement | Source. `wh2` named it as something to check, and did not. |
| `mssql_insert_use_bcp`, `mssql_insert_bcp_threshold` | `true`, `1000` | An `INSERT` over 1000 rows goes through the bulk protocol. | Per statement | Source; changelog |
| `mssql_ctas_use_bcp` | `true` | CTAS data goes through the bulk protocol. | Per statement | Source |
| `mssql_copy_flush_rows` | `102400` | Rows per bulk batch. | Per statement | Source |
| `mssql_catalog_native_types` | `true` | Attached bounded string columns report `MSSQL_VARCHAR(n)` / `MSSQL_NVARCHAR(n)`. | **When a table entry is built**: set before `ATTACH`, use the `native_types` ATTACH option, or call `mssql_invalidate_cache()` after changing it. | Source; changelog |
| `mssql_remote_pushdown` | `true` | Whole statements run on SQL Server; string grouping follows collation. | Before `ATTACH`, or the `remote_pushdown` ATTACH option. | Documented |
| `mssql_utf8_support` | `true` | UTF-8 collation columns arrive as UTF-8 rather than UTF-16. | At login | Source |

**A discrepancy `wh2` left open.** `wh2` found routes C and D at single-writer speed and suspected parallel writers do not apply to them. The v0.3.0 source says an `INSERT` does use `mssql_copy_parallel_writers`, but only when the target's locks allow it: a heap with **no nonclustered index** under `TABLOCK`, or a clustered columnstore without `TABLOCK`. A clustered rowstore index, or any nonclustered index, forces one writer ([`src/dml/insert/mssql_physical_insert.cpp`](https://github.com/hugr-lab/mssql-extension/blob/bfd347ffa89dc520eb0fb82c857b3c7af12673dc/src/dml/insert/mssql_physical_insert.cpp)). `wh2`'s route C target was a bare heap, which by that rule should have loaded in parallel, yet it measured 15.2 s against 4.4 s. The source and the measurement do not agree and nothing here explains it. Either way, a designed table with a clustered primary key gets one writer by design.

## 4. Caveats the ticket asked about

| Topic | State of knowledge |
|---|---|
| Unconstrained `NUMBER` | Measured: text by default; `DECIMAL(38,10)` with the setting applied before `ATTACH`; no effect once the table has been described. Documented: real rule is "before first use"; non-default modes round and block pushdown. |
| `CLOB` | Measured: arrives as `VARCHAR`, length 8000 correct, lands as `nvarchar(max)` with length 8000. Content never compared, nothing over 8000 characters, no `NCLOB`, no timing. Documented: slow per value. |
| `nvarchar(max)` | Measured: every `VARCHAR` becomes `nvarchar(max)` under CTAS, whatever the Oracle source length was. Source: three ways to avoid it (`mssql_default_string_length`, a per-column cast, or a pre-built table), none measured. |
| Nullability | Measured: CTAS makes every column nullable. Source: hard-coded, no setting. Oracle `NOT NULL` reaches the DuckDB catalog; SQL Server `NOT NULL` apparently does not; neither survives staging in a DuckDB table. None of that was measured. |
| Old dates | Measured: one value, shifted, and rejected by SQL Server. Documented: intentional, affects all dates before 1582-10-15. |

## 5. Not tested by wh2

Oracle to DuckDB:

- `CHAR`, `NCHAR`, `NCLOB`, `BLOB`, `RAW`, `LONG`, `FLOAT`, `BINARY_FLOAT`, `BINARY_DOUBLE`, `INTERVAL`, `TIMESTAMP(7..9)`, both time-zone timestamp types, `XMLTYPE`, `JSON`, `BOOLEAN`, `ROWID`. (Oracle `FLOAT` is not in the extension's documented type table at all.)
- `NUMBER(p,0)` with p from 19 to 38, `INTEGER`, negative scale, scale above precision.
- `oracle_unconstrained_number = 'double'`; the setting applied after `ATTACH` but before first use; a value that overflows the chosen `DECIMAL`.
- Any pre-1582 date other than `0001-01-01`; any BC date.
- CLOB content, large CLOBs, and CLOB read speed.
- A non-UTF-8 Oracle database character set. Empty strings (Oracle stores them as NULL).
- Nullability and key metadata. Views. Tables outside the connecting user's schema.
- Any Oracle version other than 26ai Free. The production Oracle version is not known.

SQL Server to DuckDB:

- Every type except `int`, `bigint`, `decimal`, `date`, `datetime2(6)`, `bit` and `nvarchar(max)`. In particular the common ones: `varchar(n)`, `nvarchar(n)`, `char(n)`, `datetime`, `datetime2(7)`, `money`, `tinyint`, `smallint`, `float`, `uniqueidentifier`, `varbinary`, `datetimeoffset`, `time`.
- The `MSSQL_VARCHAR(n)` / `MSSQL_NVARCHAR(n)` annotation: what `DESCRIBE` shows, whether it survives into a local DuckDB table, and how downstream code that matches on `VARCHAR` behaves.
- `varchar` data under a code-page collation with non-ASCII characters.
- Nullability, keys, computed columns, identity columns, a table that was not created by the extension.

DuckDB to SQL Server:

- Every DuckDB type except `INTEGER`, `BIGINT`, `DECIMAL`, `DATE`, `TIMESTAMP`, `BOOLEAN`, `VARCHAR`.
- Loading a table scoot designed: sized `nvarchar(n)` / `varchar(n)`, `NOT NULL` columns, primary key, clustered or nonclustered indexes, columnstore, identity, defaults, and target types that differ from the CTAS default (for example `datetime`, `money`, `char`).
- A string longer than the target column; a NULL into a `NOT NULL` column; how such failures are reported and whether the load is atomic.
- Every `mssql` setting except `mssql_copy_parallel_writers`.
- Dates outside year 1..9999 other than the single Oracle case; `TIMESTAMP` infinity values; NaN.
- Strings beyond a few dozen characters into `nvarchar(max)` (the 8000-character CLOB was checked by length only).

General:

- Everything ran once, on one host, against synthetic data. No real source schema was read.
- Some results were one-off commands not saved to logs: the before-`ATTACH` number check and the `T_TYPES` copy with the year-1 date replaced by NULL.
