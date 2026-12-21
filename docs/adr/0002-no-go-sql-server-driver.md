# All SQL Server work goes through the DuckDB mssql extension, with no Go driver

*Superseded, decided with the owner on 21 December 2026. ADR 0014 replaces this decision for the load and the control transaction, from the SQL Server target cutover, and ADR 0015 for reading a SQL Server source, from the SQL Server read cutover. Until the target cutover the text below still describes the running code. It is kept as the record of why the extension was chosen and of what the spike found.*

*Where each consequence went:*

| Consequence below | After the target cutover |
|---|---|
| One control transaction takes the lock, holds it during the load and does the swap and the state writes | Stays. It is scoot's design, not the extension's (ADR 0014). |
| Never `COMMIT` after a failed statement | Stays, for a new reason: on the driver a `COMMIT` after an error could commit partial work, where the extension's committed nothing (ADR 0014). |
| Always roll back before a connection is released | Stays as a bounded wait around `Rollback` and `Commit`. When the wait runs out scoot closes a socket it keeps, because closing the connection hangs with it (ADR 0014's amendment). |
| `XACT_ABORT ON` | Stays, and is now sent before the lock is taken (ADR 0014's amendment). |
| Lock results read back with `mssql_scan` | Retired. The lock is read from the procedure's return status, after the error. Session-owned locks are still not used. |
| Errors parsed from text in three formats | Retired. The driver's error carries the number, severity, state, line and procedure. |
| A trivial statement about once a minute | Stays until a lock has been held for an hour against a server on another machine without it. |

*All SQL Server access still sits behind one internal Go package, `internal/mssql`, now the only importer of the driver.*

Scoot is a Go program whose target is SQL Server, yet it carries no Go SQL Server driver. Bulk loads already had to go through the DuckDB `mssql` extension, and the question was whether the control-plane work (the per-pipeline lock, typed DDL, the swap, state-table writes) should use a second connection through a driver such as go-mssqldb. A live spike (`spikes/mssql-control-plane/`) showed the extension carries all of it: `mssql_exec()` inside a DuckDB `BEGIN … COMMIT` pins one SQL Server session, a transaction-owned application lock holds for the life of that transaction, and a swap plus state writes commit or roll back together. A second driver would have meant two authentication paths and two sets of connection settings to keep in step, and the parallel-writes spike had already shown a Go bulk loader would not be faster. The cost is depending on one extension that calls itself experimental, so all SQL Server access sits behind one internal Go package that a driver could later replace.

## Consequences

- Each pipeline run opens one control transaction on a dedicated connection, takes the pipeline's lock in it without waiting, holds it while other connections load, and does the swap and final state writes in that same transaction. The swap can therefore only happen under the lock.
- After any failed statement the DuckDB transaction is dead and `COMMIT` reports success while committing nothing. The access package rolls back on any statement error and never sends `COMMIT` after one.
- A connection is always rolled back before it is released; closing it otherwise returns it to the pool with the transaction open and the lock held.
- The control transaction runs with `XACT_ABORT ON`, so SQL Server and DuckDB agree when it is dead.
- Lock results are read back with `mssql_scan`; a plain `EXEC sp_getapplock` reports success whether or not the lock was granted. Session-owned locks are not usable.
- SQL Server errors arrive as text in three formats. The access package parses them into one error type carrying the error number (zero when there is none, as for a timeout) and the raw text. Severity, state, line and procedure are not available.
- The control connection sends a trivial statement about once a minute while it waits. This is a precaution: the spike ran over loopback only, and a real network, holds longer than six minutes and a server restart are untested.
