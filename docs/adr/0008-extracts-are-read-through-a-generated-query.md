# Extracts are read through a generated query, not the attached catalog

*Superseded by ADR 0016, decided with the owner on 21 December 2026: for Oracle from the Oracle read cutover and for SQL Server from the SQL Server read cutover, when each source is read by a Go driver and not an extension (ADR 0015). The generated SELECT, the read expressions and every limit below are kept; ADR 0016 says which of them a driver still needs and which are kept so that targets do not change. Until a source's cutover the text below describes the running code for it. It is kept as the record of what the spikes found through the extensions. The amendment on Oracle query pipelines that stood here has moved into ADR 0016.*

Both extensions offer two ways to read a source: through the attached catalog (`FROM o.SCHEMA.TABLE`, `FROM ms.schema.table`) or through a table function that runs SQL as written (`oracle_query`, `mssql_scan`). The round-trip spike (`spikes/type-round-trip/` on its branch) found that only the catalog loses data silently. Through the catalog, SQL Server `datetime2(7)` arrives as `TIMESTAMP_NS` and values outside 1677–2262 become NULL with no error. Oracle `TIMESTAMP WITH LOCAL TIME ZONE` moves the twelve Julian-only 29 Februaries to 1 March. Oracle `FLOAT(p ≤ 38)` hits an internal error that leaves the connection unusable. So scoot reads every extract through a query: for a `table` pipeline it generates a SELECT in the source's own SQL, naming every column, and sends it through `oracle_query` or `mssql_scan`. A `query` or `query_file` pipeline's SQL is sent as written and never rewritten.

This decision covers the sources scoot reads through a DuckDB extension. An SSAS source has no extension and no catalog: scoot's XMLA client sends the statement as written, and the rows reach DuckDB another way (ADR 0010).

Most columns are read as they are. The exceptions are the read expressions:

- Oracle `TIMESTAMP WITH LOCAL TIME ZONE` is read as `SYS_EXTRACT_UTC(col)`.
- Oracle `XMLTYPE`, which `oracle_query` cannot read, is read as `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)`.
- Oracle `TIMESTAMP(7–9)` is read as `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')` and parsed in DuckDB, cut to microseconds.
- Oracle `TIMESTAMP(7–9) WITH LOCAL TIME ZONE` takes both: `TO_CHAR(SYS_EXTRACT_UTC(col), 'SYYYY-MM-DD HH24:MI:SS.FF9')`. `SYS_EXTRACT_UTC` alone fails outside 1677–2262.
- SQL Server `char`, `varchar` and `text` are cast to Unicode: `CAST(col AS nvarchar(n))` for `varchar(n)`, `nchar(n)` for `char(n)`, and `nvarchar(max)` for `varchar(max)`, `text` and any length over 4,000. `mssql_scan` returns these columns' bytes in the column's code page without transcoding, so read as they are, any non-ASCII character fails the whole extract, and bytes that happen to be valid UTF-8 land as different text with no error (`spikes/generated-query-round-trip/` on its branch). Every such column is cast, whatever its collation. The target keeps the source type and collation; only the read changes.

The alternative was the catalog, which is the only form that can read an Oracle table in parallel: up to 8 sessions over ROWID ranges at one SCN. It does so only when the table's statistics, its size and four grants all allow it, and otherwise it reads in one stream without saying so. Using the catalog only for Oracle tables without a hazardous column would have meant two read paths, and whether a read ran in parallel would depend on facts the author cannot see. For SQL Server both forms read in one stream, so the query form costs nothing there.

## Consequences

- Every extract is read in one stream per pipeline run. A large Oracle table loses the catalog's parallel reads. How fast one `oracle_query` stream is has not been measured.
- Every extract is one statement, so Oracle reads it consistently without needing flashback grants.
- No filter is pushed down by an extension. Filters scoot needs later (watermark, window) are written into the generated SQL by scoot itself.
- Oracle `FLOAT(p ≤ 38)` is no longer refused. It arrives as exact text like every other `FLOAT`.
- Scoot carries microseconds. Oracle `TIMESTAMP(7–9)` and SQL Server `datetime2(7)` and `time(7)` keep their full range and lose the 7th digit, so their targets are declared with 6: `datetime2(6)` and `time(6)`. A `datetime2(7)` target would also refuse any value outside 1677–2262 on an `INSERT` through the extension, `0001-01-01` and `9999-12-31` among them, so a column override may not declare `datetime2(7)` or `datetime2` without a precision.
- A `TIMESTAMP(7–9)` value, with or without a local time zone, is the date Oracle prints, so the relabel (ADR 0003) skips it, and a value that does not parse is an unloadable date for the check before writing (ADR 0002).
- A query pipeline gets no read expressions. An Oracle author selecting `XMLTYPE` gets an error. An author selecting `TIMESTAMP(7–9)` outside 1677–2262 also gets an error. An author selecting a `TIMESTAMP WITH LOCAL TIME ZONE` column as it is may get the leap-day slip. The authoring docs give the Oracle expressions.
- A SQL Server query pipeline whose result has a `char`, `varchar` or `text` column in a collation that is not `_UTF8` is refused by `plan` and `run`, because the failure would otherwise wait for the first non-ASCII value. The message names each column and gives the cast to write. The cast makes the column `nvarchar`, so its target is `nvarchar` where a `table` pipeline's would be `varchar` in the source collation.
