# Round trip through the generated query

**Question.** Does every mapped type still round-trip exactly when the extract is read through the SELECT scoot generates, rather than the attached catalog? ([Spike: round-trip through the generated query](https://github.com/druarnfield/scoot/issues/47))

[Spike: round-trip every mapped type into a designed table](https://github.com/druarnfield/scoot/issues/30) read every table through the attached catalog. ADR 0008 then decided that every extract goes through `oracle_query` or `mssql_scan`. This spike re-runs that spike's probe tables through the generated SELECT.

Setup: DuckDB 2.0.1, `oracle_scanner` 0.9.0, `mssql` v0.3.0, Oracle AI Database 26ai Free (23.26.4), SQL Server 2019 (15.0.4520.7). The database default collation is `SQL_Latin1_General_CP1_CI_AS`. Run on 2026-12-18 against the dev servers. Everything below was run. Full output is in [`out/`](out/); the catalog spike's output is kept in [`catalog-run/`](catalog-run/) for reference.

## Method

- Each probe table is read twice in the same run: through the attached catalog, as before, and through the generated SELECT. Both reads are staged in DuckDB, loaded on all three write paths (`INSERT` of a few rows, bulk `INSERT` of 1,500, `COPY … FORMAT 'bcp'` of 1,500) and compared with what the source server holds, cell by cell.
- The comparison is the earlier spike's: each server renders its own side as text, so a value is never judged by the path that moved it.
- The read expressions are the ones ADR 0008 decided. Cells the catalog could not read at all (Oracle `FLOAT(p ≤ 38)`, `TIMESTAMP(7–9)` outside 1677–2262) are in their own tables, read through the generated SELECT only.

## Answer

Oracle holds. SQL Server does not hold as decided: two things fail, and one of them can lose data silently.

### What holds

- **Oracle, every cell.** `RT_ORA` stages to the same text through both forms except `TIMESTAMP(7)` and `TIMESTAMP(9)`, and lands the same in every other cell on every path. ([out/oracle.md](out/oracle.md))
- **`TIMESTAMP(7–9)` as `TO_CHAR` text** keeps its full range. `9999-12-31 23:59:59.999999999`, `0001-01-01` and `1582-10-04` all arrive, cut (not rounded) to microseconds. A Julian-only leap day and a BC value fail to parse and are caught by the check, reported as Oracle prints them.
- **`TIMESTAMP WITH LOCAL TIME ZONE` as `SYS_EXTRACT_UTC`** arrives as a plain `TIMESTAMP`. Every Julian-only leap day probed (years 100, 200, 300, 1000 and 1500) is now caught as unloadable instead of slipping to 1 March, and every loadable probe lands on the date Oracle prints. ([out/dates.md](out/dates.md))
- **`FLOAT` at every precision** (1, 10, 38, 39, 126 and plain) arrives as exact text, and lands in `float` as the same double Oracle's own `TO_BINARY_DOUBLE` gives, on all three paths.
- **`XMLTYPE` as `XMLSERIALIZE`**, `LONG`, `LONG RAW`, `JSON`, `BOOLEAN`, `ROWID`, LOBs, every `NUMBER` form: unchanged from the catalog run.
- **SQL Server**, apart from the two cases below: every type stages to the same text through both forms. `datetime2(7)` outside 1677–2262 arrives with its value instead of NULL.

### Cells that differ from the catalog run

| Cell | Catalog run | Generated query |
|---|---|---|
| Oracle `TIMESTAMP(7)` | exact | 7th digit cut |
| Oracle `TIMESTAMP(9)` | rounded to 100 ns (`…59.999999999` became the next day) | cut to microseconds |
| SQL Server `datetime2(7)`, 1677–2262 | exact | 7th digit cut |
| SQL Server `datetime2(7)`, outside 1677–2262 | NULL, silently | the value, 7th digit cut — but see finding 2 |
| SQL Server `char`, `varchar`, `text` with non-ASCII text | read correctly | **fails or reads wrongly, see finding 1** |

All but the last are what ADR 0008 expected. `time(7)` and `datetimeoffset(7)` behave the same through both forms.

### Finding 1: code-page strings come through `mssql_scan` untranscoded

`mssql_scan` returns a `char`, `varchar` or `text` column's bytes as they are in the column's code page. The catalog read casts them to Unicode on the server; `mssql_scan` does not. The extension says as much in the description of its `mssql_warn_non_utf8_collation` setting. ([out/mssql.md](out/mssql.md), "Every column as it is")

- **Any non-ASCII character fails the read.** `café`, `café €` and Greek `Ωμέγα` each give `Invalid Input Error: Invalid unicode (byte sequence mismatch)`. One such value fails the whole extract.
- **A value whose code-page bytes happen to be valid UTF-8 reads as different text, with no error.** CP1252 `Ã©` landed as `é`, and `â‚¬ 5` as `€ 5`. This is the new silent loss. It needs text that is already mojibake in the source, so it is rare, but nothing catches it.
- A column with a `_UTF8` collation is unaffected.
- **Fix, measured:** cast in the generated SELECT: `CAST(col AS nvarchar(n))` for `varchar(n)`, `nchar(n)` for `char(n)`, `nvarchar(max)` for `varchar(max)` and `text`. With that, and the source collation carried into the target as the catalog spike proposed, every non-Unicode string cell is exact on all three paths.

This is a fourth read expression, and the first for SQL Server. A `query` pipeline gets no read expressions, so its author meets the error on the first non-ASCII value.

### Finding 2: an `INSERT` cannot write a microsecond timestamp outside 1677–2262 into `datetime2(7)`

The extension treats a `datetime2(7)` target column as nanoseconds. On an `INSERT`, by statements or by bulk load, DuckDB casts the staged microsecond `TIMESTAMP` to nanoseconds first, and a value outside the nanosecond range fails: `Conversion Error: Could not convert Timestamp to higher precision`. Nothing lands. ([out/mssql.md](out/mssql.md), "Writing a microsecond timestamp into a 7-digit column")

| DuckDB value | target | `INSERT` (statements and bulk) | `COPY` bcp |
|---|---|---|---|
| `0001-01-01`, `9999-12-31 23:59:59.999999`, `1677-09-21`, `2262-04-12` | `datetime2(7)` | error | lands |
| the same | `datetime2(6)`, `datetime2(0)` | lands | lands |
| `2020-01-01 00:00:00.123456` | `datetime2(7)` | lands | lands |
| `0001-01-01`, `9999-12-31` as `TIMESTAMPTZ` | `datetimeoffset(7)` | lands | lands |
| `23:59:59.999999` | `time(7)` | lands | lands |

- It is loud, not silent. But `datetime2` with no precision is `datetime2(7)`, and `0001-01-01` and `9999-12-31` are the usual open-ended markers, so it will be met.
- It affects SQL Server `datetime2(7)` sources and Oracle `TIMESTAMP(7–9)`, whose target is `datetime2(7)`.
- The catalog run did not show it because the catalog had already turned those values into NULL.
- The decided write path is a bulk `INSERT` into the load table, never `COPY`.
- **Measured way out:** declare the target `datetime2(6)`. Both main tables were re-run that way and loaded on all three paths, every value correct to the microsecond. The 7th digit is already lost on the read, so the column loses nothing it would have held.

### Finding 3: `TIMESTAMP(7–9) WITH LOCAL TIME ZONE` needs both expressions

ADR 0008 gives one expression for local-time-zone columns and one for 7-to-9-digit timestamps. A column that is both, read as `SYS_EXTRACT_UTC(col)`, arrives as `TIMESTAMP_NS` and fails loudly outside 1677–2262. `TO_CHAR(SYS_EXTRACT_UTC(col), 'SYYYY-MM-DD HH24:MI:SS.FF9')` reads the full range. ([out/oracle.md](out/oracle.md), last section)

### Read speed

Two tables of 2,000,000 rows and five columns ([out/dates.md](out/dates.md)):

| Read | rows/s |
|---|---|
| attached catalog | 1.7–2.0 million |
| one `oracle_query` stream | 350,000–480,000 |

- The tables' statistics are large enough for the catalog's parallel read. Whether it read in parallel was not observed.
- The machine was shared and timings varied by 30% between runs.
- Relabelling in the same statement as `oracle_query` added 1.7–2.4 s per table. Staging the read first and relabelling from the stage added under a second.

## Not tested

- A production Oracle version (the dev server is 26ai Free), or SQL Server 2016 and 2017 as sources.
- A `varchar` column in a double-byte code page (for example a Japanese or Chinese collation).
- Loads larger than 1,500 rows of the type matrix.
- Whether a newer `mssql` extension changes how `datetime2(7)` is written.

## Running it

`./run.sh` needs `uv` and the environment variables listed at the top of [`common.py`](common.py). It takes about three minutes. It creates `RT_*` tables in the Oracle `SCOOT_SPIKE` schema, reusing the two 2,000,000-row tables if the earlier spike left them, and `rt_*` tables in the SQL Server `scoot_spike` schema, and rewrites `out/`.

## Verdict

**works with caveats**

Oracle round-trips through the generated SELECT with the decided read expressions, and the two Oracle losses the catalog had are gone. SQL Server does not work as decided. Non-Unicode strings need a cast in the generated SELECT, without which non-ASCII text fails the read or, rarely, lands as different text with no error. And a `datetime2(7)` target cannot take a value outside 1677–2262 on the decided write path. Both have a measured fix. The first reopens the read decision.
