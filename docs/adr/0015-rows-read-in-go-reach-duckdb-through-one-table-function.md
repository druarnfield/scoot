# Rows read in Go reach DuckDB through one table function, for every source kind

Oracle and SQL Server sources are to be read by Go drivers (`sijms/go-ora` and `microsoft/go-mssqldb`), as an SSAS source already is by scoot's XMLA client. All three kinds then have rows in Go to hand to DuckDB, below the interface of ADR 0012. They share one hand-off: the Go table function ADR 0010 chose for SSAS, in a package of its own. An extract is still one DuckDB statement, `CREATE TABLE … AS SELECT <stage expressions> FROM <the function>`. This supersedes ADR 0010 for the hand-off; ADR 0010 stays as the record of why the table function was chosen for SSAS and of what was measured then.

The alternatives were measured against the extensions on 4-core GitHub runners, on tables of 2,000,000 to 5,000,000 rows, twice (`spikes/read-rate/` on its branch). Each figure is the time to land a table over the extension's time in the same repetition, first run then second:

| Table | Driver's fetch alone | Table function as built | Parallel table function | Arrow, 122,880-row batches |
|---|---|---|---|---|
| Oracle, 10 columns | 3.15, 3.22 | 4.19, 4.09 | 4.19, 4.17 | 3.80, 3.75 |
| Oracle, 30 columns | 2.61, 2.61 | 3.12, 3.16 | 3.09, 3.17 | 3.24, 3.20 |
| SQL Server, 10 columns | 2.51, 2.51 | 3.16, 3.00 | 3.16, 3.01 | 3.00, 2.86 |
| SQL Server, 30 columns | 1.46, 1.38 | 1.89, 1.67 | 1.92, 1.68 | 1.96, 1.62 |

The driver's fetch is the limit, so no hand-off recovers the difference, and the owner accepted the Go drivers' speed as fit for purpose. The three hand-offs landed within about 10% of each other. The binding's parallel table function gained nothing, because one reader feeds it. Arrow in large batches was 5 to 10% ahead on narrow tables at up to twice the memory, and still needs a build tag and a direct dependency on the Arrow library. With nothing to choose on speed, the reasons of ADR 0010 decide it again: a failed `CREATE TABLE … AS` leaves no table, cancel returns quickly, and the statement has the shape the engine already runs.

The seam has no value type of its own. Each kind decodes a driver's value once, straight into a typed column of a batch: an integer, a double, a decimal, text, bytes, a boolean, or a timestamp as microseconds. The shared package owns the batches, the queue and the function, and knows nothing of any driver. A row of Go values would box every cell and would fix one representation for every kind, which is what ADR 0012 turned down one level up. A timestamp set as microseconds is never a Go time value, so nothing at the seam can apply a time zone to it.

## Consequences

- There is one table function. The SSAS kind moves onto it when the Oracle read path lands, and `internal/ssas` no longer owns a function of its own.
- What the function promises every kind is what ADR 0010 promised SSAS. An error from the kind's reader at any point, even after the last row, fails the DuckDB statement and leaves no extract table. *Added 28 December 2026:* the statement runs in a DuckDB transaction of its own, committed once its row count is read. Left to commit by itself, a statement DuckDB had finished was still reported as cancelled when the cancel came before the count was read, and its table, or an insert's rows, stayed. A statement the source refuses before its columns are known fails with no DuckDB statement started. Memory in Go follows the batches in flight; batch size and queue depth are fixed and are not settings.
- Cancel is the context alone (ADR 0012). The function stops waiting on the queue when the context ends. Unblocking the driver is the kind's work: go-ora does not return from a cancelled fetch unless scoot closes the socket, and go-mssqldb sends an attention. *Added 28 December 2026 (#236):* go-mssqldb then waits 5 seconds for the server to confirm the attention, and 5 more. A SQL Server source that has not confirmed it within 2 seconds has its socket closed, as an Oracle source has.
- An Oracle or SQL Server extract is one source statement on one connection, landed by one DuckDB statement. Reading through several streams was left out by the owner as a later option, and chunking stays SSAS-only (ADR 0011).
- Read expressions stay in the source's SQL and stage expressions stay DuckDB expressions in the same statement. Go decodes each value into the DuckDB type the extension staged, so the extract table is column for column what it was, and the check before writing works from it as before. The one change is to Oracle dates (ADR 0003).
- The settings the measurements were taken with are fixed, and none is a setting of scoot's: the driver's own rows and not `database/sql`'s `Scan` (5 to 25% slower), go-ora's `PREFETCH_ROWS` at 1,000 with LOBs read inline (`LOB FETCH=STREAM` took 16 times as long), and 16 K packets for go-mssqldb. *(Amended 27 December 2026: `PREFETCH_ROWS` is 25,000. See the last amendment.)*
- The build must not be slower than the figures on the read floor ticket (#161), measured the same way on a runner.
- Not measured: a database on another machine, an Oracle 19c, and a query pipeline.

## Amendment: Oracle is read through a fork of go-ora, to a floor

*Added 21 December 2026, decided with the owner (#188). The hand-off above stands. Two of its consequences change for Oracle: the read settings, and what the build is held to.*

go-ora as pinned landed tables in 4.4 to 8.8 times the extension's time on the runners this was measured on, and the time was in allocation, about 5 objects a value. So scoot carries a fork of go-ora v3 with four changes: three small ones (32 lines) and a raw sink (92 lines), which hands each column's bytes as the server sent them to the caller. Scoot decodes every Oracle value itself, straight into the typed columns of this ADR's seam. Measured twice on 4-core GitHub runners with `PREFETCH_ROWS` at 1,000, this landed a 10-column table in 1.09 to 1.13 of the extension's time, a table of dates in 0.96, and a 30-column table in 1.19 and 1.28, each the extension's by count, types and checksum.

- **The Oracle read floor is 1.25 times the extension's time on one stream,** with `PREFETCH_ROWS` at 1,000, in place of "not slower than the figures on the read floor ticket". It is provisional on wide tables until their strings are looked at (#193). For SQL Server the consequence above is unchanged. *(Amended 27 December 2026: the floor stands, and is measured with `PREFETCH_ROWS` at 25,000. See the last amendment.)*
- "The driver's own rows" above now means, for Oracle, the fork's raw sink.
- The sink carries the date decoder of ADR 0003's amendment.
- It is conditional on a round trip of every mapped Oracle type through scoot's decoders (#192). The fallback is the driver's own decoding with the three small changes, at 2.8 to 5.4 times the extension's time.
- Not built: a database character set that is not UTF-8, and LOBs through the sink.
- Not decided: how the fork is held in the build, and whether any change is offered upstream.
- *Added 22 December 2026 (#200).* Both are decided in ADR 0019: the fork is a directory in scoot's repo that `go.mod` names with a `replace`, and nothing is offered upstream for now. Since this amendment the round trip (#192) confirmed the sink, dropped the fallback and added three changes to the four above, and the floor is treated as met on every table (#193).

## Amendment: cancel on Oracle

*Added 22 December 2026, with the Oracle read cutover (#218). It says how the Oracle kind does the work the consequence on cancel leaves to it.*

- A cancel returns promptly both while Oracle is still executing the statement, before the first row, and during a fetch. Both are tests on XE 21.
- When the context ends, scoot waits up to 2 seconds for the driver to stop. Then it returns whether the driver has stopped or not, and closes the connection. *Added 23 December 2026:* a driver that has not stopped by then has its socket closed under it first, which ends its wait even when the server never answers the break; closing the connection does not wait for it. A test holds this with a relay that goes silent in the middle of the rows.
- *Added 27 December 2026:* closing the connection is bounded by itself. A cancel the sink sees among rows that have already arrived stops the driver at once, so its socket is not closed under it, and the driver's own close logs off and waits for the answer with no limit. A server that does not answer the logoff within 2 seconds has the socket closed. The more rows a fetch, the longer a cancel can be seen so. A test holds this with a relay that goes silent with no statement on the connection.
- *Added 28 December 2026 (#236):* the same 2 seconds hold for a cancel under any statement on the connection, the reads of metadata and the ones a connect sends included. Only the read of rows had them before, and a cancelled plan of a silent server waited for good. A cancel while scoot connects closes the socket at once: go-ora waits for a TLS handshake with no regard for the context. One table of tests now asks this of every source kind (`internal/extract/silent_test.go`).
- The sink looks at the context at every 64th row, not at each row as the spec says. It is a departure made for the read floor, which holds every row's path to time; 64 rows pass in a fraction of a millisecond, so a cancel is seen as promptly. The code says the same where it looks (`internal/oracle/stage.go`).
- Any error that arrives under a context that is done is reported as the cancel, whatever the driver called it. The driver's own error is kept as its cause.

## Amendment: Oracle sends 25,000 rows at a time

*Added 27 December 2026, decided by the owner (#388). It replaces `PREFETCH_ROWS` at 1,000 wherever this ADR names it as what scoot is set to. The figures above that were measured at 1,000 stay as they were measured.*

`PREFETCH_ROWS` is 25,000: fixed, not worked out from the row, and not a setting.

- **Why it changed.** 1,000 came from measurements with Oracle on the same machine. Scoot waits a round trip for every fetch, so from an Oracle 15 ms away it spent its reads waiting. At 25,000 whole tables were read two to five times as fast and the two columns of a sweep's key read twelve times.
- **With Oracle close by no read was slower,** the three tables of the read floor among them. Scoot held at most about 20 MB more, and Oracle's session no more. The figures are in [How many rows Oracle sends at a time](../maintainers/oracle-rows-a-fetch.md).
- **Why not 65,535.** That is the driver's limit: it writes the number in two bytes, and for a larger one asks for far fewer rows with no error. Whole tables gained nothing past 25,000, so the value stays clear of the limit. Only the key read gained, half a second for each million rows.
- **Why not worked out from the row.** Neither side holds a whole fetch in memory, so wide rows need no smaller number.
- **Why not a setting.** No read that was measured wanted another number.
- **The floor is unchanged:** 1.25 times the extension's time on one stream. It is measured again on a runner, twice, before this is merged.
