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

## Amendment: the read of a table may name fewer columns, and read ranges besides a start

*Added 26 December 2026 (#321, #322).*

A sweep (`run --sweep`) reads the key columns and the watermark column of every row of a table or a query before the ordinary read, and then has the ordinary read take in the ranges of the watermark column that hold what the target lacks. So between opening a source query and extracting from it, the engine may ask two more things of it:

- **To read only the columns it names.** The columns the source query returns are then those, in the source's order.
- **To read ranges of the start's column as well,** once it has been told where to start. Each range has both ends included. The extract is still one statement: the rows from the start on, the rows with no value in the column, and the rows inside any range.

Both are written by the kind, in the source's own SQL, into the SELECT scoot generates for a table or around a query (ADR 0016). The ends of a range are values scoot read, and a read can cut a value down or round it. So the kind writes the low end as it writes a start, never above the row it came from, and the high end never below: a `datetime2(7)` and an Oracle timestamp of more than six digits take in the digits the read cut off, and an Oracle `NUMBER` with no precision takes in what the read rounded away. Still no rows cross the interface.

- **Every source query whose SELECT scoot generates offers them:** the read of a table, and that of a query opened to be told where to start, which is the source of a SELECT of scoot's (added by #323). A query sent as written offers neither, as it offers no start.
- **An SSAS source offers neither,** for the reason it offers no start: scoot never adds to a DAX or MDX statement. No pipeline of an SSAS source can declare a watermark, so there is nothing a sweep would compare there, and it has no effect on one.
- **The key read goes through a second connection,** opened as the first is: one connection carries one extract.

The alternative was to fetch the rows that were found by a list of their keys. The owner turned it down (#321, section 3): a list of keys has to be written in each source's SQL for every key type, meets limits such as Oracle's 1,000 values in a list, and is compared by the source's collation and not the target's.

## Amendment (proposed): a source query over data files may be asked about its files, and shows a person what one holds

*Added 28 December 2026 on `feat/file-sources` (#394). **A proposal, for the owner to accept or change when that branch is reviewed.** The branch is built as it says. No ticket named the conflict with the text above.*

**What a run loads still never crosses the interface.** A source fills the extract table and gives its row count, for a data file as for a table. Two things are added for the kinds whose source query is a set of data files, and any other kind answers them with an error.

**Between opening a source query and extracting from it, the engine may ask about the files.** Opening lists them. Which of them a run reads is decided above the interface, from the list of loaded files and the strategy, so the engine asks for what it decides by, and then says what it decided:

- to take the SHA-256 of a file (`HashFile`), which tells a changed file from one whose listing alone moved;
- to compare the footers of Parquet files (`CompareFiles`), after which the source query's columns are known;
- whether a file gives any row at all (`HoldsRow`), for a group replace that would otherwise leave an emptied file's old rows unsaid;
- to read only the files it names (`ReadFiles`), and to mark each row with the file it came from (`MarkFiles`), for an error that must name the file.

None of these hands over a row. The order of connect, open, then extract or close stands.

**`scoot preview` and `scoot suggest` take what a file holds as Go values** (`FileRecords`, `FileSheets`, `DraftBook`): a CSV file's records, a sheet's rows, a workbook's cells. This departs from two sentences above: that rows never cross the interface, and that a preview is the same read with a row limit, landing in a DuckDB table. The reasons:

- **What a preview shows is not the extract.** It shows the rows that were dropped and by which rule, where the table ended, a value beside what it became, and the values that do not fit. An extract table has none of that, and a read that fails leaves no table at all (ADR 0015), where a preview must show the most.
- **The reasons a rows interface was turned down do not reach it.** Those were that DuckDB's own readers would be pushed through Go, that one value type would be fixed for every kind, and that nothing above the extract stage gains from seeing rows. No row of a preview is loaded, its values are text for a person, and showing them is the whole of the command.
- **The conversion is the run's own.** A preview goes through the same reader and the same conversion, so it cannot say that a value fits which a run refuses.

What bounds it: these calls are for a person's eyes alone. `run` and `plan` use none of them, and nothing they give is written to a target or to scoot's records.

The other ways, which this proposal does not take:

- **Landing a preview in DuckDB tables,** one for the rows and others for what became of them. The engine would read them straight back into Go to print them, and the shape of those tables would be a second interface.
- **An interface of its own beside this one.** It would open the same connection and list, fetch and read the same files, with every kind behind both.

A preview of a table or a query of a database is still not built, and the text above still says how it would be: the same read with a row limit.
