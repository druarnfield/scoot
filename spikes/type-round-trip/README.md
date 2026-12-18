# Type round trip into designed tables

**Question.** Does every cell of the type mapping decided in [Type mapping and target DDL rules](https://github.com/druarnfield/scoot/issues/16) survive a real round trip into a designed SQL Server table? Which cells hold, which need amending, which types must be refused? Also: the Oracle date relabel at volume and on `TIMESTAMP WITH LOCAL TIME ZONE` ([Rule for sentinel and out-of-range dates](https://github.com/druarnfield/scoot/issues/17)), and catching unloadable dates before writing.

Setup: DuckDB 2.0.1, `oracle_scanner` 0.9.0, `mssql` v0.3.0, Oracle AI Database 26ai Free (23.26.4), SQL Server 2019 (15.0.4520.7). The database default collation is `SQL_Latin1_General_CP1_CI_AS` and the Oracle character sets are `AL32UTF8` / `AL16UTF16`. Run on 2026-12-18. Everything below was run, not read from source. Full output is in [`out/`](out/).

## Method

- Every target was created from the source's own metadata by the decided mapping. For Oracle that is `ALL_TAB_COLUMNS` read through `oracle_query`; for SQL Server, `sys.columns`. The DDL was sent through `mssql_exec`.
- Values sat at the edges of each type. Each table had five probe rows and one all-NULL row. Each was loaded three ways:
  - `INSERT` of 6 rows, which the extension sends as statements.
  - `INSERT` of 1,500 rows, which it sends as a bulk load.
  - `COPY … (FORMAT 'bcp', CREATE_TABLE false)` of 1,500 rows.
- Oracle values went through scoot's settings: `oracle_unconstrained_number = 'decimal(38,10)'`, and dates relabelled as ADR 0003 says.
- The comparison never trusts the path that moved the data. Each server renders its own side as text: SHA-256 of the UTF-8 text, the IEEE bits of floats, `TO_CHAR` / `CONVERT(…, 121)` of dates, and so on. LOBs are compared by length plus a hash of their first and last 1,000 characters. For SQL Server sources, source and target are on the same server: strings are compared as a hash of their UTF-16 text, and everything else as the hex of its binary form.

## Answer

The mapping mostly holds. Every SQL Server type and every Oracle type except those below round-trips exactly on all three write paths:

- **SQL Server:** integers, `decimal`, `money`, `smallmoney`, `real`, `float`, `date`, `datetime`, `smalldatetime`, `datetime2(0–6)`, `time(0)`, Unicode and default-collation strings, `max` types, `binary`, `uniqueidentifier`, and the four legacy types with their mapped targets.
- **Oracle:** `NUMBER` in every form, `BINARY_FLOAT`, `BINARY_DOUBLE`, `DATE`, `TIMESTAMP(0–6)`, `VARCHAR2`, `NVARCHAR2`, `NCHAR`, `CLOB`, `NCLOB`, `LONG`, `LONG RAW`, `BLOB`, `RAW`, `ROWID`, `BOOLEAN`, `JSON`, `XMLTYPE`.

Eleven cells need amending or a stated caveat, and three of them lose data silently today.

### Silent data loss found

1. **SQL Server `datetime2(7)` read through the attached catalog becomes NULL outside 1677-09-21 to 2262-04-11.** It arrives as DuckDB `TIMESTAMP_NS`. `0001-01-01` and `9999-12-31` load as NULL with no error, on every path. Read through `mssql_scan`, the same column arrives as `TIMESTAMP` (microseconds) with its full range. ([out/mssql.md](out/mssql.md), "datetime2(7) outside 1677 to 2262")
2. **Oracle `TIMESTAMP WITH LOCAL TIME ZONE` on the twelve Julian-only 29 Februaries arrives one day late.** It looks exactly like 1 March of the same year, so the relabel loads it as `0100-03-01` and nothing can catch it. `DATE` and `TIMESTAMP` columns do not do this. Reading the column as `SYS_EXTRACT_UTC(col)` through `oracle_query` gives the right day number. The value is then caught like any other Julian-only leap day. ([out/dates.md](out/dates.md))
3. **A code-page `varchar` with a collation different from the target's loses its text.** Greek `Ωμέγα` from a `Greek_CI_AS` column became `Oµ??a`, and an emoji from a `_UTF8` column became `??`. Carrying the source column's collation into the target (`varchar(10) COLLATE Greek_CI_AS`) made all three paths exact.

### Proposed amendments to the type table

| Source | Decided | Measured | Proposed |
|---|---|---|---|
| SQL Server `char`, `varchar`, `text` | the type exactly | Wrong text when the column's collation differs from the target database's | Carry the source column's collation: `varchar(n) COLLATE <source collation>`, and the same for `text` → `varchar(max)` |
| SQL Server `datetime2(7)` | `datetime2(7)` | NULL outside 1677–2262 through the attached catalog. Through `mssql_scan` the full range holds but the 7th digit is lost | Read SQL Server sources through `mssql_scan`, never the attached catalog. The 7th digit is lost; this is precision loss, which ADR 0003 already allows |
| SQL Server `time(7)`, `datetimeoffset(7)` | the type exactly | 7th fractional digit always lost (DuckDB holds microseconds) | Keep the type; record it as precision loss |
| SQL Server `datetimeoffset(n)` | the type exactly | The instant is kept; the offset is not. `12:00 +05:30` lands as `06:30 +00:00` | Keep the type and state that the target holds UTC, or refuse it. A decision for the owner |
| Oracle `NUMBER(*,s)`, `INTEGER` (= `NUMBER(*,0)`) | not covered | `DATA_PRECISION` is NULL with a scale; DuckDB reads `DECIMAL(38,s)` | `decimal(38,s)`. Round-tripped exactly |
| Oracle `NUMBER(p,s)`, s < 0 | not covered (`decimal(p,s)` is invalid T-SQL) | DuckDB reads `BIGINT` for `NUMBER(10,-2)` | `bigint` when p − s ≤ 18, else `decimal(p − s, 0)`. Round-tripped exactly |
| Oracle `FLOAT`, `FLOAT(p)` | Refused | p ≥ 39 and plain `FLOAT`: arrive as exact decimal text (`VARCHAR`), fractional part intact, unaffected by `oracle_unconstrained_number`. p ≤ 38: the attached table cannot read them (DuckDB internal error that invalidates the connection); `oracle_query` reads them as exact text | `FLOAT` and `FLOAT(p ≥ 39)` → `float`, cast from the text in DuckDB (the `float` write is the `BINARY_DOUBLE` path, which is bit-exact). `FLOAT(p ≤ 38)` stays refused for a `table`, or is read through `oracle_query` |
| Oracle `TIMESTAMP(7)` to `TIMESTAMP(9)` | `datetime2(n)`, capped at 7 | Arrive as `TIMESTAMP_NS`: nanoseconds survive and `datetime2(7)` rounds them to 100 ns. One value outside 1677–2262 fails the whole read with a conversion error. Even `CAST(x AS TIMESTAMP(6))` in Oracle fails for `9999-12-31 23:59:59.9999999` (it rounds into year 10000) | Keep the type. Scoot reports the read failure naming the column; the author's way out is in the query. The relabel must skip these columns (nothing before 1677 to relabel, and comparing with a 1582 literal is itself a conversion error) |
| Oracle `TIMESTAMP WITH LOCAL TIME ZONE` | `datetimeoffset(6)` | The instant is exact, always stored at `+00:00`. Julian-only leap days slip a day (see above) | Keep the type. Read the column as `SYS_EXTRACT_UTC(col)` so the leap days are caught |
| Oracle `CHAR(n BYTE)` | `nchar(n)` | `CHAR(10 BYTE)` holding `é` is padded to 10 bytes (9 characters) in Oracle and 10 characters in SQL Server | Keep it; the difference is one trailing space, which SQL Server's `=` ignores. Note it |
| Oracle `VARCHAR2(n CHAR)`, `NVARCHAR2(n)` | `nvarchar(n)` | n characters can need up to 2n UTF-16 code units (emoji). `a😀` fitted `nvarchar(5)`; five emoji would not | Keep `nvarchar(n)`. The check before writing must count UTF-16 code units (below), so such a value fails loudly. A column override widens it |

Smaller facts that need no change:

- **`XMLTYPE`** arrives re-serialised compactly, equal to `XMLSERIALIZE(… NO INDENT)`. `oracle_query` cannot read an `XMLTYPE` column at all (`Oracle type 109 has no mapping`), so a query pipeline must serialise it in the query.
- **`JSON`** arrives as DuckDB `JSON` and must be cast to `VARCHAR` before writing. Its text equals `JSON_SERIALIZE`.
- **`EMPTY_BLOB()`** lands as an empty `varbinary`, not NULL.
- **`BINARY_DOUBLE` 4.9E-324**, the smallest subnormal, became 0 on the statement path only. Bulk paths and every other float value, including `-0` and both maxima, are bit-exact.
- **`sql_variant` and `hierarchyid`** read as `VARCHAR`; **`geography` and `geometry`** read as `GEOMETRY`. Refusing them stays scoot's choice.

### Reading the metadata

- **`ALL_TAB_COLUMNS` through `oracle_query` works.** Under scoot's `decimal(38,10)` setting, its numeric columns arrive as `DECIMAL(38,10)` (`20.0000000000`), so scoot casts them to integers.
  - `CHAR_LENGTH` with `CHAR_USED` gives the length in characters for both `BYTE` and `CHAR` semantics.
  - `DATA_TYPE` carries the timestamp precision in its text (`TIMESTAMP(6) WITH LOCAL TIME ZONE`).
  - `FLOAT` has its own `DATA_TYPE`, with the binary precision in `DATA_PRECISION`.
- **`sys.columns` and `sp_describe_first_result_set` agree** on every SQL Server type and collation. `sp_describe_first_result_set` runs through `mssql_scan` (`EXEC sp_describe_first_result_set N'…'`) and types computed columns, for example `c_dec38_38 * 2` → `decimal(38,36)`. One quirk: a bare `NULL` column is described as `int`.

### Values the target cannot take ([out/checks.md](out/checks.md))

| Case | Statements (10 rows) | Bulk `INSERT` (1,500) | `COPY` bcp (1,500) |
|---|---|---|---|
| NULL into `NOT NULL` | fails, 0 rows land | fails, 0 rows land | fails, 0 rows land |
| Over-length into `nvarchar(5)`, `varchar(5)`, UTF-8 `varchar(5)`, `varbinary(4)` | fails (error 2628), 0 rows land | **loads, silently truncated** | **loads, silently truncated** |
| A character outside the column's code page (`Ω` into a CP1252 `varchar`) | **loads as `O`** | **loads as `O`** | **loads as `O`** |

- This confirms ADR 0002: on the bulk paths, scoot's own check is the only thing between a long value and truncation.
- The check must measure what SQL Server measures:
  - **`nvarchar(n)`:** UTF-16 code units. In DuckDB, `length(s) + length(regexp_replace(s, '[^\x{10000}-\x{10FFFF}]', '', 'g'))`. DuckDB's `length` counts code points: three emoji are 3 there but 6 in SQL Server.
  - **UTF-8 `varchar(n)`:** bytes.
  - **Code-page `varchar(n)` (only reachable through a column override):** whether each character exists in that code page at all. Even the statement path does not refuse a character outside it.
- Truncation of emoji on the bulk path kept whole characters (`😀😀😀` into `nvarchar(5)` stored `😀😀`).

### `NUMBER` with no precision as `decimal(38,10)`

It behaves as documented, with the failure in DuckDB rather than SQL Server ([out/oracle.md](out/oracle.md)):

- **More than 10 decimal places round half up.** `0.000000000051` → `0.0000000001`, `0.000000000049` → `0`, and `1E-130` → `0`.
- **28 integer digits load. 29 do not.** `12345678901234567890123456789` fails the read in DuckDB: `Could not convert string "…" to DECIMAL(38,10)`. The message does not name the column, so scoot should wrap it.
- **One such row fails the whole statement.** Nothing is sent and 0 rows land.
- **`-1E125` fails the same way.**
- Under the default (`'varchar'`) every value arrives as exact text; under `'double'` it rounds to 15–17 significant digits.

### Non-unique clustered index

Heap and clustered-on-a-repeating-key targets both loaded every row exactly, on all three paths: 900 rows by statements, 50,000 rows by bulk `INSERT`, and 50,000 by bcp. The clustered target was slower, 0.41 s and 0.59 s against 0.24 s and 0.26 s for the heap.

## The date relabel

### Cost ([out/dates.md](out/dates.md))

Each table had 2,000,000 rows with four date and timestamp columns, so 8,000,000 values were relabelled per read:

- **Through the whole read:** with the relabel, a read took 1.6–2.0 s against 0.7–1.5 s bare. The added cost is 0.2–0.9 s, the same with or without early dates.
- **On data already staged in DuckDB:** the macro ran at 7–11 million values per second. Guarding it with `CASE WHEN x >= '1582-10-15'` was no faster, because the macro already short-circuits.
- **The machine was shared and the timings are noisy.** Bare reads of identical shapes varied by 2×. The order of magnitude is the finding: negligible next to the extract itself.

### `TIMESTAMP WITH LOCAL TIME ZONE`

The relabel works on it. Applied as `timezone('UTC', oracle_label_ts(timezone('UTC', col)))`, Oracle `0001-01-01 +00:00` and `1000-01-01 12:00 -08:00` both landed in `datetimeoffset(6)` as Oracle prints them in UTC. The exception is the twelve Julian-only leap days described above.

### Detecting unloadable dates

A value is unloadable when `x IS NOT NULL AND oracle_label_date(x) IS NULL`. That caught every Oracle BC date and every Julian-only 29 February in a `DATE` column.

A new macro, `oracle_printed_date` in [`04_dates.py`](04_dates.py), rebuilds the text Oracle prints from the value DuckDB holds, including BC years. Oracle's `-0001` is astronomical year −1; it has no year 0. It matched `TO_CHAR(d, 'SYYYY-MM-DD')` on every probe except Oracle's minimum date, `-4712-01-01`, which it prints as `-4712-01-02`. That is because Oracle's own day number there is one higher than DuckDB's.

One query produces the failure report ADR 0003 describes, per column: rows out of range and up to five values as Oracle prints them.

## Not tested

- Loads larger than 1,500 rows of the full type matrix. Bulk loads over `mssql_copy_flush_rows` (102,400) are sent in several batches, and `COPY` was read to commit batch by batch. These loads did not reach that size, so a bad row in a later batch was not tested.
- A target database whose default collation differs from the source's for `nvarchar`/`nchar` columns. Unicode columns are unaffected by code pages, but comparison semantics change.
- A production Oracle version (the dev server is 26ai Free).
- `INTERVAL`, `TIMESTAMP WITH TIME ZONE`, `VECTOR`, `BFILE` and object types. These stay refused; `TIMESTAMP WITH TIME ZONE` arrives as text and `INTERVAL YEAR TO MONTH` as a DuckDB `INTERVAL`.

## Running it

`./run.sh` needs `uv` and the environment variables listed at the top of [`common.py`](common.py). It takes about four minutes. It creates `RT_*` tables in the Oracle `SCOOT_SPIKE` schema, including two of 2,000,000 rows, and `rt_*` tables in the SQL Server `scoot_spike` schema, and rewrites `out/`.

## Verdict

**works with caveats**

Every mapped type was loaded and compared value for value. Most cells hold exactly on all three write paths. Eleven need an amendment or a stated caveat. Three of those lose data silently today, and each has a measured fix:

- reading SQL Server sources through `mssql_scan`;
- reading Oracle `TIMESTAMP WITH LOCAL TIME ZONE` as `SYS_EXTRACT_UTC`;
- carrying the collation of code-page strings.

`FLOAT` can come off the refused list for p ≥ 39. The date relabel is cheap at volume, and unloadable dates can be found and reported as Oracle prints them before anything is written.
