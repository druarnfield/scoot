# A table pipeline is still read through a generated query, and the extensions' limits are kept

ADR 0008 chose to read every extract through a query and not the attached catalog, because the catalog lost data silently, and it fixed the read expressions and refusals that the two extensions then needed. Oracle and SQL Server sources are now to be read by Go drivers (ADR 0015). There is no catalog to turn down any more, and several of ADR 0008's limits were the extensions' and are not the drivers'. Scoot keeps all of them. From a source kind's read cutover this ADR supersedes ADR 0008 for that kind; ADR 0008 stays as the record of what the spikes found through the extensions. An SSAS source is untouched (ADR 0010).

They are kept because a pipeline's target definition and loaded values must be the same before and after the move, and the check that retires each extension compares exactly those. The alternative was to lift each limit as soon as a driver allowed it. That would change target definitions, turn refusals into loads and change `varchar` targets to `nvarchar` or back, all in the change that swaps the reader, so a difference the comparison found could not be told from one that was meant. Each limit a driver could lift is a later option, to be taken one at a time as a change to what a pipeline means.

## What is still scoot's rule

- A `table` pipeline is read through a SELECT that scoot generates in the source's own SQL, naming every column. It is sent by the kind's driver, where it was sent through `oracle_query` or `mssql_scan`.
- A `query` or `query_file` pipeline's SQL is sent as written, with two exceptions: some Oracle queries, and a query read past a watermark. Both are below.
- Every extract is one statement in one stream. Oracle therefore reads it consistently without flashback grants.
- Filters scoot needs later (watermark, window) are written into the generated SQL by scoot.

## The read expressions, all kept

| Read expression | Does the driver still need it? |
|---|---|
| Oracle `TIMESTAMP WITH LOCAL TIME ZONE` as `SYS_EXTRACT_UTC(col)` | Kept as the way these columns were read when the round trip on go-ora landed the extension's values. Reading them as they are was not tried for a `table` pipeline. |
| Oracle `XMLTYPE` as `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)` | Yes. go-ora returns an `XMLTYPE` as text Oracle has re-indented. |
| Oracle `TIMESTAMP(7–9)` as `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')`, and with `SYS_EXTRACT_UTC` inside it for a local time zone | Probably not: scoot's own decoder reads the timestamp's bytes and could cut the digits itself. Not run. A later option. |
| SQL Server `char`, `varchar` and `text` cast to `nvarchar`, `nchar` or `nvarchar(max)` | Probably not: go-mssqldb converts from the column's code page itself (read in the driver, not run without the cast). A later option. |

## The limits, all kept

- **Scoot carries microseconds.** Oracle `TIMESTAMP(7–9)` and SQL Server `datetime2(7)` and `time(7)` lose the 7th digit, and their targets are declared `datetime2(6)` and `time(6)`.
- **A column override may not declare `datetime2(7)` or `datetime2` without a precision.** The reason was the extension's `INSERT`, which refused values outside 1677–2262 for such a column. Scoot's encoder writes the load now (ADR 0014); whether it could write a seventh digit was not run.
- **A SQL Server query pipeline whose result has a `char`, `varchar` or `text` column in a collation that is not `_UTF8` is still refused** by `plan` and `run`, with the same message and the same cast to write. The reason was that `mssql_scan` returned the column's bytes without converting them.
- **An unconstrained Oracle `NUMBER` is still `decimal(38,10)`,** and an Oracle `FLOAT` still arrives as exact text. The first was a setting of `oracle_scanner`; it is now a line of scoot's own mapping.
- **A `TIMESTAMP(7–9)` value that does not parse is still an unloadable date** for the check before writing.

No longer said, because nothing is left for it to be about: that the catalog could read an Oracle table in parallel, that no filter is pushed down by an extension, and that the speed of one `oracle_query` stream is unmeasured. The speed of one stream is now held to a floor (ADR 0015). The relabel of ADR 0003 no longer runs on any Oracle date read by go-ora, so there is nothing for a `TIMESTAMP(7–9)` to be skipped by.

## An Oracle query pipeline

*Decided with the owner on 21 December 2026 and first recorded as an amendment to ADR 0008. For a `query` or `query_file` pipeline on Oracle, three of ADR 0008's sentences change.*

With the extension, DuckDB typed a query's result and scoot derived the definition from the DuckDB type. With go-ora there is no such type, and three values arrive differently with no error: an empty LOB arrives as NULL, a NULL `ROWID` as the text `AAAAAAAAAAAAAAAAAA` and a NULL `UROWID` as an empty string. A `table` pipeline closes these with a hidden `NVL2(col, 0, 1)` column in its generated SELECT. A query's SQL had been sent as written, so it had no such column.

- **The definition is unchanged.** It is derived from go-ora's type name, precision and scale for each column, through a fixed table that gives the DuckDB type the extension gave. What go-ora does not report (a timestamp's digits, the length of `CHAR` and `NCHAR`, `CLOB` apart from `NCLOB`) the definition never used. Oracle is not asked to describe the query a second way.
- **The columns are still learned without reading a row,** from the query as the source of a SELECT that can return none, as before.
- **A query is wrapped when its result has a `CLOB`, `NCLOB`, `BLOB`, `ROWID` or `UROWID` column.** The statement sent is then a SELECT of every column of the author's query plus one hidden `NVL2` column for each such column, with the author's query as its source. Scoot uses the hidden column to tell NULL from empty and drops it. Every other query is still sent as written. "Never rewritten" no longer holds for these. Every query already had to parse as the source of a SELECT to be described, so the wrap asks nothing new of an author's SQL.
- **`XMLTYPE` and `INTERVAL` selected as they are are refused when the query is opened,** by `plan` and `run`, before any row is read. go-ora would otherwise load an `XMLTYPE` as text Oracle has re-indented and an `INTERVAL` as a string.
- **`TIMESTAMP(7–9)` selected as it is now loads,** cut to microseconds, where a value outside 1677–2262 failed the read and a local-time-zone column failed whatever its value. go-ora does not report a timestamp's digits, so scoot cannot tell these columns from `TIMESTAMP(0–6)` and cannot keep the failure. No value that loaded before changes and the target is still `datetime2(6)`. This is the one limit of this ADR lifted by the move to go-ora.
- **`TIMESTAMP WITH LOCAL TIME ZONE` selected as it is is read by scoot's own decoder** (ADR 0003's amendment), with the session time zone at +00:00, and its target is still `datetimeoffset(6)`. The leap-day slip goes: each of the twelve Julian-only 29 Februaries fails the check before writing, where it loaded as 1 March. Not yet run; if the decoder cannot read these columns correctly when the database time zone is a region name, the fallback is a hidden `SYS_EXTRACT_UTC` column in the wrap.
- **`TIMESTAMP WITH TIME ZONE` lands as the same text as before** when the value has an offset. A value with a region name still fails the read. How scoot recognises a region name has not been run.

The alternatives for the empty LOB and the NULL `ROWID` were to tell them apart inside the driver, which needs a fork of go-ora that had not been decided on, and to let an empty LOB in a query load as NULL, which changes loaded values. The alternative for `TIMESTAMP(7–9)` was to learn the digits from a fork or from a describe on the server (`DBMS_SQL.DESCRIBE_COLUMNS3`), to keep a failure no author wants.

### Amendment: row ids, `JSON` and local time zone timestamps in the wrap

*Added 22 December 2026, with the Oracle read cutover (#218).*

- **A query is also wrapped when its result has a `JSON` column or a `TIMESTAMP WITH LOCAL TIME ZONE`.** The list is `CLOB`, `NCLOB`, `BLOB`, `ROWID`, `UROWID`, `JSON` and `TIMESTAMP WITH LOCAL TIME ZONE`. The hidden `NVL2(col, 0, 1)` column is added for each LOB only.
- **The wrap reads a row id through `ROWIDTOCHAR(col)` and a `JSON` column through `JSON_SERIALIZE(col RETURNING CLOB)`,** and a `table` pipeline's generated SELECT does the same, with the hidden `NVL2` column beside each `CLOB`, `NCLOB` and `BLOB`. These are three read expressions more than the ones kept above. Oracle then sends a NULL row id as NULL and `JSON` as its text, so neither needs a hidden column.
- **A row id still lands in the 18 characters of the extended form.** Oracle prints a row id that names no data object, as one written by hand does, in the restricted form. Scoot writes the same block, row and file in the extended form, which is what the extension landed.
- **An empty LOB loads as empty and a NULL row id as NULL through the wrap.** Both are run, on XE 21.
- **A `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is was run through the sink under a database time zone that names a region, and was wrong.** The server sends the value on the database's own clock, so the value decoded as it came was out by the region's offset. It was run by hand on an XE 21 whose pluggable database was set to a region; the test databases keep an offset, where it was right. The fallback this ADR named is therefore in: a query whose result has such a column is wrapped too, and the wrap reads the column through `SYS_EXTRACT_UTC(col)`, as a `table` pipeline's SELECT does. It is not a hidden column beside the author's: the expression takes the column's place under its name. The column still lands at +00:00, cut to microseconds, and the twelve dates still fail the check.
- **The two refusals keep the codes they had.** An `XMLTYPE` selected as it is blocks `plan` and fails `run` with `source_metadata_failed`, naming the column. An `INTERVAL` of either kind is `refused_type`, under the name `INTERVAL`.

## Amendment: a query read past a watermark is wrapped

*Added 25 December 2026 (#286, #290). Decided with the owner.*

**A `query` or `query_file` whose pipeline declares a `watermark` is sent as the source of a SELECT of every one of its columns, with the filter outside it.** Scoot cannot limit a query's read to the rows past a watermark in any other way without the author's help. A query with no watermark is still sent as written, but for the Oracle wrap above.

- **It is wrapped on every run,** the first one and a full refresh included, where there is no filter. A query that cannot be wrapped is therefore refused at once, by `plan` too, and not on its second run.
- **Oracle takes any query it could describe,** a `WITH` and an `ORDER BY` included. For a query it already wraps, the filter is added to the same SELECT.
- **SQL Server does not take a `WITH`, an outer `ORDER BY`, an `OPTION`, a semicolon at the end or more than one statement** as the source of a SELECT. Scoot describes the query as written first, so an error of the query's own is reported as it always was, and then the wrapped one. If only that fails, the pipeline is refused with what to do.
- **The columns are still those of the query as written.** The wrap reads each by its name, with no cast, so what lands is the same with a watermark and without one.

Two alternatives were turned down. A mark in the query for where the filter goes would let every query keep its form, but a filter in the wrong place misses rows in silence; it can still be added. Taking the `ORDER BY` or the semicolon out of the author's text would need scoot to parse T-SQL.

## Consequences

- A reader of the code finds a cast, a conversion to text and two refusals that the drivers probably do not need. They are deliberate, and this ADR is why.
- Lifting a limit changes targets that are already loaded: a `datetime2(6)` column would become `datetime2(7)`, and a query pipeline's `nvarchar` column could become `varchar`. Each is a decision of its own, with its own account of what happens to an existing target.
- One limit is lifted by the move itself, and only because it cannot be kept: `TIMESTAMP(7–9)` selected as it is in an Oracle query.
- Until a kind's read cutover, ADR 0008 describes the running code for that kind.
- The Oracle parts rest on scoot's own decoders, which are conditional on a round trip of every mapped type (#192).
