# The engine asks a source to fill the extract table, and no rows cross the interface

Oracle, SQL Server and SSAS sources are all to be read by Go, and file sources come next. The engine sees every source kind through one interface, and what it asks of a source is to fill a named extract table and say how many rows it read. Rows never cross the interface. The order is the same for every kind: connect, open a source query, which returns its columns, then either extract from it or close it.

The alternative was an interface that hands the engine rows in Go, with the engine owning the one hand-off to DuckDB. It was turned down for three reasons. DuckDB reads CSV and Parquet files itself, so a file source has no rows in Go to hand over, and a rows interface would push DuckDB's own readers through Go to satisfy it. The value type of a rows interface would be fixed for every kind, and one kind already breaks the obvious choice: an Oracle date can carry a label the Gregorian calendar lacks, which a Go time value cannot hold (ADR 0003). And everything above the extract stage already works from an extract table and a row count, so nothing gains from seeing rows.

The order comes from SSAS, the kind with least freedom. Its columns are known only from the reply to the statement, and its rows are read from that same statement, so that no statement is run twice (ADR 0010). Opening a source query before extracting it fits that. For an Oracle or SQL Server source the opened source query holds nothing on the server, so the order costs them nothing.

## Consequences

- The kinds that read rows in Go share a second, lower seam: rows from Go into DuckDB. It sits below this interface and may change without changing it.
- The generated SELECT, read expressions, stage expressions, the handling of Oracle dates and the mapping of source types stay inside each kind. Only the neutral description of a column crosses.
- A plan is "open, read the columns, close" for every kind.
- Chunking is private to a kind that offers it (ADR 0011). The engine sees one extract, and is told of a finished chunk or a retried attempt as progress.
- Cancel is the context alone. Each kind must return promptly from a cancelled read by whatever its driver needs, and the connection is of no use afterwards.
- The interface says nothing of the SQL Server instance a run writes to.
- A preview of rows is the same read with a row limit, landing in a DuckDB table. Listing what a source holds is a separate capability a kind may lack. Neither is built.
- The interface names a DuckDB table, so it cannot live in a package that must stay free of DuckDB.

## Amendment: a source query may be told where to start

*Added 25 December 2026 (#286, #289).*

A merge past a watermark reads only the rows from a recorded value on. So between opening a source query and extracting from it, the engine may tell it to start at a value of one of its columns, that value included. The order stays: the columns have to be known first, because the value is compared in the column's own type. Still no rows cross the interface, and the filter is written by the kind, in the source's own SQL, into the SELECT that ADR 0016 has scoot generate. A query has such a SELECT only when it was opened to be told where to start, which the engine asks for whenever a watermark is declared (#290).

A kind that cannot limit a read does not offer it. SSAS cannot: scoot sends a DAX or MDX statement as its author wrote it and never adds to it (ADR 0011), so `validate` refuses a watermark there before anything connects.

The alternative was to give the value with the source query when it is opened. It was turned down because the value is decided from the columns: whether the declared column is there, and what its type is.

## Amendment: which driver errors are the failures named in common

*Added 22 December 2026. Decided with the owner.*

The interface names four failures the engine acts on: could not connect, the login was refused, there is no such source object, and the read reached its time limit. Which errors of go-ora and go-mssqldb are each, how they are worded, and that Oracle and SQL Server sources remember a refused login for the run from their cutovers, are in ADR 0018. Only an SSAS source sets a time limit, so neither driver has an error for the fourth.
