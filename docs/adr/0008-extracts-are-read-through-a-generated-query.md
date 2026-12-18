# Extracts are read through a generated query, not the attached catalog

Both extensions offer two ways to read a source: through the attached catalog (`FROM o.SCHEMA.TABLE`, `FROM ms.schema.table`) or through a table function that runs SQL as written (`oracle_query`, `mssql_scan`). The round-trip spike (`spikes/type-round-trip/` on its branch) found that only the catalog loses data silently. Through the catalog, SQL Server `datetime2(7)` arrives as `TIMESTAMP_NS` and values outside 1677–2262 become NULL with no error. Oracle `TIMESTAMP WITH LOCAL TIME ZONE` moves the twelve Julian-only 29 Februaries to 1 March. Oracle `FLOAT(p ≤ 38)` hits an internal error that leaves the connection unusable. So scoot reads every extract through a query: for a `table` pipeline it generates a SELECT in the source's own SQL, naming every column, and sends it through `oracle_query` or `mssql_scan`. A `query` or `query_file` pipeline's SQL is sent as written and never rewritten.

Most columns are read as they are. The exceptions are in Oracle:

- `TIMESTAMP WITH LOCAL TIME ZONE` is read as `SYS_EXTRACT_UTC(col)`.
- `XMLTYPE`, which `oracle_query` cannot read, is read as `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)`.
- `TIMESTAMP(7–9)` is read as `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')` and parsed in DuckDB, cut to microseconds.

The alternative was the catalog, which is the only form that can read an Oracle table in parallel: up to 8 sessions over ROWID ranges at one SCN. It does so only when the table's statistics, its size and four grants all allow it, and otherwise it reads in one stream without saying so. Using the catalog only for Oracle tables without a hazardous column would have meant two read paths, and whether a read ran in parallel would depend on facts the author cannot see. For SQL Server both forms read in one stream, so the query form costs nothing there.

## Consequences

- Every extract is read in one stream per pipeline run. A large Oracle table loses the catalog's parallel reads. How fast one `oracle_query` stream is has not been measured.
- Every extract is one statement, so Oracle reads it consistently without needing flashback grants.
- No filter is pushed down by an extension. Filters scoot needs later (watermark, window) are written into the generated SQL by scoot itself.
- Oracle `FLOAT(p ≤ 38)` is no longer refused. It arrives as exact text like every other `FLOAT`.
- Oracle `TIMESTAMP(7–9)` and SQL Server `datetime2(7)` and `time(7)` keep their full range and land with microseconds; the 7th digit is lost. A `TIMESTAMP(7–9)` value is the date Oracle prints, so the relabel (ADR 0003) skips it, and a value that does not parse is an unloadable date for the check before writing (ADR 0002).
- A query pipeline gets no read expressions. An author selecting `XMLTYPE` gets an error. An author selecting `TIMESTAMP(7–9)` outside 1677–2262 also gets an error. An author selecting a `TIMESTAMP WITH LOCAL TIME ZONE` column as it is may get the leap-day slip. The authoring docs give the three expressions.
