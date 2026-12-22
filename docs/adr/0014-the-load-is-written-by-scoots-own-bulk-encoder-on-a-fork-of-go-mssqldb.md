# The load is written by scoot's own bulk encoder, on a fork of go-mssqldb

SQL Server is to be written through `microsoft/go-mssqldb`, with no `mssql` extension. The driver's own bulk copy could not be the load: it took 1.7 to 4.4 times the extension's time, because it builds and encodes one row at a time, and it sends a `varchar` value's UTF-8 bytes into a column of another code page, so non-ASCII text lands garbled with no error. So scoot encodes the rows itself. One streaming scan of the extract table hands its chunks to the load connections; each connection encodes a chunk's vectors straight into TDS rows and sends them as one atomic `INSERT BULK … WITH (TABLOCK)`. Measured on 4-core GitHub runners this took 0.82 to 1.02 of the extension's time on one connection and 0.88 to 0.93 at eight, with the same checksums (`spikes/go-bulk-write/` on branch `prototype/vector-bulk-encoder`).

The driver keeps its packet buffer private, so the encoder needs an addition to it: about 40 lines in one new file, which start a copy and return its columns, and send rows already encoded. Scoot carries that as a fork: an upstream release tag plus the one file, named in `go.mod` by a `replace`. The owner chose not to offer the addition upstream for now, and will consider it once scoot has run on it in production for a while. Waiting for upstream would have held the build on a merge and a release of unknown date, and copying the file into the module at build time leaves a build nobody else can repeat from `go.mod`.

The control transaction, the lock, the swap and the state writes move to the same driver over `database/sql`. For SQL Server writes and control this supersedes the choice in ADR 0002 (no Go driver); what becomes of that ADR's text is decided separately.

## Consequences

- ADRs 0001, 0004 and 0005 hold unchanged. A failed or cancelled load still leaves only a load table, which is dropped, and the target is untouched.
- A load connection that fails or is cancelled is discarded without ending its copy; ending it would commit the rows already sent. Cancel is honoured between chunks.
- The scan decides as it runs which rows go down which connection, so no connection's row count is known beforehand. The count checked is the total: the rows the server reports across the connections must equal the extract's.
- A load still gets one connection per 100,000 rows, up to `load_connections`. There is no second path for a small load, and an empty extract sends no copy.
- A `char` or `varchar` column in a collation that is not UTF-8 is declared `nvarchar` on the wire and sent as UTF-16, as the extension does, so the server converts it and scoot holds no code-page tables. This rests on a run not yet made (#185); the fallback is scoot encoding single-byte code pages itself. It makes the addition to the driver larger.
- The control transaction is a `BeginTx` on a pinned connection. The lock is `sp_getapplock` called as a procedure, read from its return status. `SET XACT_ABORT ON` and `SET LOCK_TIMEOUT` are sent as batches with no parameters, or they are undone when the statement returns.
- Scoot cancels a statement's context, never the transaction's, never sends `COMMIT` after an error, and puts a bounded wait around `Rollback` and `Commit`, discarding a connection whose state is in doubt. The driver has open faults behind both rules (a hang after an error inside a transaction, a race when a transaction's context is cancelled), so they are permanent.
- A commit whose connection drops is still of unknown outcome, so the re-read of the pipeline run's row stays.
- Retired with the extension: the lock read back through a scan, errors parsed from text, the statement that could not be interrupted, the catalog refresh. The once-a-minute keep-alive goes only if a lock held for an hour over a real network survives without it (#184).
- Every connection is sent `encrypt=true` and an explicit `trustservercertificate`, since the driver's defaults encrypt only the login and skip the certificate check. `connection timeout` is never set: the driver makes it a deadline on every read. Packets are 16 K. None of these is a setting of scoot's.
- A bulk error now carries SQL Server's error number, so `sql_error_number` is filled where it is null today.
- `internal/mssql` is the only importer of the driver. It owns connecting, the error type, the control transaction, target metadata and the load, with the encoder in a package beneath it; the SQL Server source of ADR 0012 uses its connecting and its error type. An environment has one `sql.DB`, and the control connection and each load connection are pinned from it.
- The streaming read uses a DuckDB C API call the binding marks deprecated. The engine's pin on an exact DuckDB version keeps it available; a DuckDB upgrade must check it is still there.
- Moving to a new driver release means moving the fork's tag. A test holds the fork to an upstream tag plus the added file.
- Not run: the control transaction on the driver (six checks, #184), and the encoder on `time`, `datetimeoffset`, `uniqueidentifier`, `money`, `real`, the legacy `datetime` and a timestamp finer than its column's scale (#185).

## Amendment: what the control-transaction checks and the type round trip settled

*Added 21 December 2026, from the two runs the last consequence above names (#184 and #185). Decided with the owner.*

- **The control transaction holds on the driver.** Five of the six checks passed on SQL Server 2019 and 2017 with go-mssqldb v1.12.0, unpatched. A cancelled lock wait, `TRUNCATE` or `SWITCH` returns in milliseconds.
- **`SET XACT_ABORT ON` is the first batch after `BeginTx`, before the lock,** so no statement of the control transaction runs without it. ADR 0002 took the lock first; on the driver the order has no effect.
- **The error is read before the return status.** A cancelled lock wait leaves the status at 0.
- **The keep-alive stays.** The hour-long hold passed over loopback only, which says nothing of a firewall. One run would retire it: the same hold against a server on another machine.
- **Scoot keeps each connection's socket.** When the bounded wait around `Rollback` or `Commit` runs out, scoot closes the socket; closing the connection hangs with it. The connector's dialer, inside `internal/mssql`, keeps the socket.
- **The fork carries no fix for the driver's hang after an error in a transaction.** It was reproduced only with `XACT_ABORT` off.
- **`nvarchar` on the wire stands, and the fallback is not needed.** Every cell the check before writing lets through lands as the extension's, once the encoder declares the extension's wire types, asks for `KEEP_NULLS`, `CHECK_CONSTRAINTS` and `FIRE_TRIGGERS` as it does, and copies its rounding. The text table took 1.02, 0.83 and 0.97 of the extension's time at one, four and eight connections on a runner.
- **The addition to the driver is about 125 lines in one new file,** or about 40 with a three-line edit to an existing function. It is still one fork on an upstream tag.
- Not run: SQL Server 2017 for the encoder, cancel during a copy, and the hold against a server on another machine.

With this, ADR 0002 (no Go driver) is marked superseded, and its text says where each of its consequences went.

## Amendment: encryption becomes a setting

*Added 22 December 2026, decided with the owner (#201).*

The consequence above that says every connection is sent `encrypt=true` and that none of this is a setting of scoot's no longer holds for encryption. From the SQL Server target cutover, what is sent is what the author's keys say (ADR 0017), and a project that sets none is still sent `encrypt=true` and `trustservercertificate=false`. Scoot still writes both out on every connection and never leaves them to the driver's defaults. `connection timeout` and the 16 K packets stay fixed and are not settings.

## Amendment: how the fork is held

*Added 22 December 2026, decided with the owner (#200).*

The fork is a directory in scoot's repo, `third_party/go-mssqldb/`, and the `replace` in `go.mod` points to it (ADR 0019). There is no fork repository. The test that holds it to an upstream tag plus the added file is ADR 0019's check, which rebuilds the directory from upstream's module and a patch file. The addition is the one new file of about 125 lines; the shorter form with a three-line edit to the driver is turned down, so that no file of upstream's is edited. It is still not offered upstream.

*22 December 2026 (#222): the same directory now also carries a raw row sink, for reading a SQL Server source, and that change does edit one file of upstream's (ADR 0019's second amendment). The bulk copy's own file still edits none.*
