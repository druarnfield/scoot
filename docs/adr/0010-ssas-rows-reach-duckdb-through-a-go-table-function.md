# SSAS rows are read in Go and reach DuckDB through a Go table function

*Superseded for the hand-off by ADR 0015, which makes this table function the one every source kind read in Go uses, in a package of its own. What follows is the record of the choice for SSAS and of what was measured for it.*

Scoot reads Oracle and SQL Server through DuckDB extensions, so DuckDB does the reading and Go only waits (ADRs 0002 and 0008). SSAS is different. The forked `xmla` extension is being replaced by scoot's own XMLA client, a Go package, so for an SSAS source Go reads the rows and something has to hand them to DuckDB. Scoot does it with a table function written in Go: the extract is still one DuckDB statement, `CREATE TABLE … AS SELECT <stage expressions> FROM <the function>`, and the function hands DuckDB batches of rows the XMLA client has already read and typed. An extract read in chunks is one such statement for each chunk (ADR 0011).

The order is fixed by what a table function needs. Go opens the session and sends the statement first, and reads the rowset's schema block, which names every column and its type before the first row. Only then does the DuckDB statement start, with those columns. No statement is run twice or run early to learn its columns. The XMLA client parses each value once, by the type the server declared, and the engine maps each XMLA type to one DuckDB type; any further conversion is a DuckDB expression in the same statement, as an Oracle column's is. Reader goroutines put batches of rows on one bounded queue and the function drains it, so a slow DuckDB slows the readers.

The alternatives were measured on 10,000,000 synthetic rows of 30 columns (`spikes/xmla-rows-into-duckdb/` on its branch):

| Mechanism | Rows a second | After an error part-way | Cancel returns in |
|---|---|---|---|
| Appender, a row at a time | 109,000 | A part-filled table | 0.5 s, if scoot's own loop checks |
| Go table function, a chunk at a time | 179,000 | No table | 0.07 s |
| Arrow view, 122,880-row batches | 412,000 | No table | 4.3 s |
| Arrow view, 2,048-row batches | 250,000 | No table | 0.2 s |

The one real query measured so far delivered about 1,000 rows a second, so every mechanism is far faster than the server and speed did not decide it. The table function was chosen for what it leaves behind and what it reuses. [MS-SSAS] lets an error arrive after rows, and the prototype saw one arrive after 199,998 of them; a `CREATE TABLE … AS` that fails leaves no table, so a failed statement's rows cannot reach the check. The appender commits rows as it goes and would need its own clean-up. The statement has the shape the engine already runs for `oracle_query`, so stage expressions, the row counter, progress lines and cancel work unchanged. Arrow is faster but needs a build tag, a direct dependency on the Arrow library and more memory, and nothing measured calls for it. Writing a Parquet or CSV file for DuckDB to read was not built: it writes every row twice and leaves a file to clean up. The binding does not let Go append a whole chunk through the appender.

The fork's weaknesses came from living inside a table function: a login per call, a first query run at bind time, and retry and progress with nowhere else to live. None of that returns here, because Go owns the session, the statement and anything above them, and the function is only the last hop.

## Consequences

- Parsing an SSAS response is heavy work done in Go, the one place scoot's Go code computes rather than orchestrates. ADR 0009 was amended to say so; it is now retired, and the rule it set for these loops with it.
- The XMLA client imports neither scoot nor DuckDB. A separate engine package, the counterpart of the Oracle one, owns the table function.
- A statement that ends in error, even after its last row, fails the extract and leaves no extract table.
- A statement the server refuses before any schema block arrives fails the extract with no DuckDB statement started.
- When a pipeline run reads several chunks, the first chunk value's schema block, in the author's order, fixes the extract table's columns, and the table is created before any other chunk starts. A later chunk may declare another type for a column only if it holds no value in it; SSAS types a column that is all blank as `xsd:long`. Any other disagreement fails the extract, naming the column and both types. *(Amended by #306 and #309: an MDX result with no row lacks the columns of its row axis, of its column axis or of both, so an MDX chunk with no row fixes nothing. The first chunk value with a row does, and the chunks before it are read one after another until it is found. A chunk with no row is empty when each axis's columns are the extract table's or are gone, and is refused otherwise.)*
- The extract table promises no row order. An `ORDER BY` in a DAX or MDX statement means nothing to the target.
- Memory in Go follows the batches in flight, not the size of the result. The extract table is DuckDB's to hold and spill: under a 2 GB limit the 10,000,000-row load finished in about the same time.
- One statement's rows pass through one function on one DuckDB thread, measured at about 179,000 rows a second. The chunks of a chunked extract are separate statements and run side by side (ADR 0011). The binding's parallel table function is the next step if a single statement's server ever beats that; it has not been tried.
- The function's callback runs on a DuckDB thread and must watch the context while it waits on the queue, or cancel waits as long as the queue is empty.
- The table function is the engine's own. A pipeline's SQL cannot call it, and batch size and queue depth are not settings.
- The measurements are of the hand-off alone, on generated rows with no XML and no network. The whole path has not been timed against a server.
