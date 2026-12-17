# Spike: can the `mssql` extension alone carry scoot's SQL Server control plane?

**Question.** Scoot's control-plane work on SQL Server is a per-pipeline lock,
typed DDL, a swap, and state-table writes. The reading study in
`docs/research/mssql-extension-capabilities.md` (branch
`research/mssql-extension-capabilities`) concluded all of it can go through
`mssql_exec()` inside a DuckDB `BEGIN … COMMIT`, with no second Go driver. It
ran nothing. This spike runs it.

Run on 2026-12-18 on linux_amd64 against the dev SQL Server 2019 (CU32,
Developer edition, READ COMMITTED without snapshot).

## Setup

| Piece | Value |
|---|---|
| DuckDB | v2.0.1, embedded through `github.com/duckdb/duckdb-go/v2` v2.20001.0 |
| `mssql` extension | v0.3.0, installed with `INSTALL mssql FROM community` by `installer/` (recipe from `spikes/go-duckdb-image`) |
| Go | 1.27.5, cgo, built and run inside `golang:1.27.5-bookworm` on the host network (no Go toolchain on the host) |
| Shape | One Go process, one embedded DuckDB, several `database/sql` `Conn`s named A, B, C, D and `obs` |
| Server path | Loopback TCP. No real network sat between client and server |

Every object lived in the `scoot_spike` schema with a `cp_` prefix and was
dropped at the end. The lock resource was `scoot_spike:p1`. `obs` is an
autocommit connection that reads `sys.dm_tran_locks` and
`sys.dm_exec_sessions` through `mssql_scan`. Where the observer's own pooled
connection could disturb the result (item 3), `sqlcmd` was used as an outside
client instead.

The full output of each run is in `logs/`.

The lock is taken with one of three batches:

```sql
-- plain
EXEC sp_getapplock @Resource = N'scoot_spike:p1', @LockMode = 'Exclusive', @LockOwner = 'Transaction', @LockTimeout = 0
-- throw: through mssql_exec
DECLARE @r int; EXEC @r = sp_getapplock …;
IF @r < 0 BEGIN DECLARE @m nvarchar(200) = CONCAT(N'scoot applock not granted, rc=', @r); THROW 50001, @m, 1; END
-- scan: through mssql_scan
DECLARE @r int; EXEC @r = sp_getapplock …; SELECT @r AS rc
```

## 1. Transaction-owned applock

Run: `./run.sh lock`, `./run.sh twoproc`. Logs: `lock.log`, `twoproc.log`.

**The lock is really held.** After `BEGIN` and the throw batch on A,
`sys.dm_tran_locks` read from another connection shows one row: A's session,
mode `X`, owner `TRANSACTION`, status `GRANT`. `@@SPID` read on A before and
after is the same, and `APPLOCK_MODE` on A returns `Exclusive` with
`@@TRANCOUNT = 1`.

**Learning the return code.**

- The plain batch through `mssql_exec` returns `n=1` when the lock is granted
  and `n=1` when it is refused. The return code is invisible. The plain batch
  is useless.
- The throw batch works. A refusal reaches Go as
  `Invalid Input Error: MSSQL execution error: SQL Server error 50001: scoot applock not granted, rc=-1`.
- The scan batch works. A refusal comes back as a row, `rc=-1`, with no error.
  A grant is `rc=0`. The batch runs once: a batch that inserts a row and then
  takes the lock through `mssql_scan` left exactly one row.
- `APPLOCK_TEST` through `mssql_scan` on a competing connection returns `0`.

**Competing acquire.** From connection B in the same process and from a
second process, both the throw and scan batches are refused cleanly in under
20 ms with `@LockTimeout = 0`. With `@LockTimeout = 2000` the refusal arrives
after 2.02 s. With `@LockTimeout = 20000` and `mssql_query_timeout = 5` the
call fails at 5.1 s with `MSSQL execution error: Query timeout` and no error
number: the lock timeout must stay below `mssql_query_timeout`.

**The throw batch costs the caller its transaction.** After the 50001 error,
B's next statement fails with
`TransactionContext Error: Current transaction is aborted (please ROLLBACK)`.
The scan batch leaves B's transaction usable. See item 6.

**Transaction owner outside a transaction.** The throw batch in autocommit
fails with `rc=-999`. It does not take a lock.

What Go sees: `errors.As` to `*duckdb.Error` succeeds, `Type` is 32 (Invalid
Input), and the SQL Server number is only in the message text.

Verdict: **works with caveats.** Read the return code with `mssql_scan`; the
plain `EXEC` hides a refusal.

## 2. Release

Run: `./run.sh lock`, `./run.sh tx`, `./run.sh twoproc`. Logs: `lock.log`,
`tx.log`, `twoproc.log`.

| Event | Result |
|---|---|
| `COMMIT` | Lock gone at the next look (about 10 ms later). Work committed |
| `ROLLBACK` | Lock gone at the next look |
| `SIGKILL` of the holding process mid-transaction | Lock gone within 160 ms of the kill, measured by a second process polling every 50 ms. A second process then acquired it |
| Driver connection discarded without commit (`Conn.Raw` returning `driver.ErrBadConn`) | Lock gone within 20 ms |
| `sql.Conn.Close()` without commit | **Lock still held.** See below |
| `sql.Tx.Rollback()` | Lock gone |
| `sql.Tx` whose context is cancelled | Lock gone within 500 ms; `database/sql` rolled back |

**`sql.Conn.Close()` does not end the transaction.** `database/sql` keeps the
driver connection in its pool, with the DuckDB transaction open, the SQL
Server transaction open (`open_transaction_count = 1`) and the lock held. The
next `db.Conn()` handed out that same connection: its `BEGIN` failed with
`cannot start a transaction within a transaction`. The lock stays until
something rolls that connection back or the process exits.

The SIGKILL figure is over loopback, where the kernel closes the socket at
once. What a dead host or a dropped network path does was not tested.

Verdict: **works with caveats.** Every exit path must `ROLLBACK` before the
`Conn` is closed, or use `sql.Tx`.

## 3. Session-owned applock

Run: `./run.sh session`, and `spike sessionhold autocommit|txn` watched by
`sqlcmd`. Log: `session.log`.

- **Autocommit, default settings.** The acquire succeeds. Seen from `sqlcmd`
  two seconds later, the lock is held by an idle pooled connection, owner
  `SESSION`. It stays there until any DuckDB connection in the process next
  uses that pooled SQL Server connection, at which point the connection reset
  drops it. `APPLOCK_MODE` on the "holder" then returns `NoLock`, and
  `sp_releaseapplock` fails with error 1223, "not currently held". The caller
  cannot tell when it lost the lock.
- **Autocommit, `mssql_reset_connection = false`.** The lock survives and can
  be released, but only because the pool had one connection, so every
  statement landed on the same session. Nothing ties the lock to the DuckDB
  connection that took it.
- **Inside `BEGIN … COMMIT`.** The lock outlives the `COMMIT` on the pooled
  connection, then disappears when that connection is next used.
- Process exit released it in every case.

Verdict: **doesn't work.** Use transaction-owned locks only.

## 4. Long-held lock transaction alongside real work

Run: `./run.sh long 330`, then `./run.sh long 120` twice. Log: `long.log`.

A took the lock and ran nothing for 362 s. Meanwhile, each in a loop with a
2 s pause:

- B: `TRUNCATE` through `mssql_exec`, `INSERT INTO ms.scoot_spike.cp_stage SELECT …` of 1,000,000 rows into a heap created through `mssql_exec`, then autocommit DDL (`DROP`, `CREATE TABLE` with a primary key, `CREATE INDEX`) and an `mssql_scan` read.
- C: the same with `COPY … (FORMAT 'bcp')` of 1,000,000 rows.
- D: `BEGIN`, `TRUNCATE`, a 200,000-row insert, an `mssql_scan` aggregate, `COMMIT`, then the same DDL.

Result: 75 rounds on B, 77 on C, 132 on D. A warm round of B or C, million-row load included,
took 2.6 to 2.9 s. The pool grew to 6 SQL Server connections, with 2,521 acquisitions.
A's session id never changed. After 362 s A reported `@@TRANCOUNT = 1`,
`XACT_STATE() = 1`, `APPLOCK_MODE = Exclusive`, the observer saw the lock at
every one-minute check, and A went on to do the swap in item 5 and commit.

Settings:

- `mssql_query_timeout` (30 s) bounds one statement. It did not touch A while
  A was idle for twelve times that long.
- `mssql_idle_timeout` (300 s) evicts idle *pooled* connections. A's pinned
  connection was idle for 362 s and was not evicted.
- No reset reached A: the workers never got A's session id.
- A statement on A that outruns `mssql_query_timeout` is cancelled and aborts
  A's DuckDB transaction (item 6). Raise the timeout on the lock connection
  before a slow swap or `MERGE`.

**One unexplained failure.** In the 362 s run, one of C's rounds failed after
2.6 s in total with `MSSQL execution error: Query timeout`, with the timeout
at 30 s. That is one `mssql_exec` call out of roughly 1,400. The run did not
record which statement it was. Two further 120 s runs with per-statement
reporting (168 rounds) did not reproduce it. Nothing about A was affected.

Not tested: an idle period longer than six minutes, a real network with
stateful firewalls or load balancers that drop idle TCP connections, and a
server restart or failover under the lock.

Verdict: **works with caveats.** The lock-holder pattern holds. The spurious
timeout means worker statements need a retry policy.

## 5. Swap and state in one transaction

Run: `./run.sh long` (rename, commit), `./run.sh swap` (the rest). Logs:
`long.log`, `swap.log`.

Inside A's transaction, lock held, all through `mssql_exec`: the swap, an
`UPDATE` of the state row, and an `INSERT` of a second state row (once through
`mssql_exec_params` with a typed `STRUCT`, which worked).

| Swap | End | Tables after | State after |
|---|---|---|---|
| `sp_rename` target to `_old`, stage to target | `COMMIT` | target holds the 1,000,000 staged rows; `_old` holds the old row | updated row and new row present |
| `sp_rename`, same | `ROLLBACK` | names back as they were; target holds the old row; stage still holds its 100,000 rows | unchanged; new row absent |
| `TRUNCATE` target, `ALTER TABLE stage SWITCH TO target` | `COMMIT` | target holds the 100,000 staged rows; stage empty | updated row and new row present |
| `TRUNCATE` + `SWITCH`, same | `ROLLBACK` | target holds its old row again; stage holds its 100,000 rows | unchanged; new row absent |

In every case A saw the new arrangement through `mssql_scan` before the end of
the transaction, and the lock was gone after it.

**Readers block during the swap.** While A's rename was uncommitted, an
`mssql_scan` of the target from B waited on the schema lock and failed after
10.1 s (with `mssql_query_timeout = 5`; a blocked read in item 7 failed the
same way after 5.3 s) with
`IO Error: Connection closed while waiting for COLMETADATA`, not
`Query timeout`. This is ordinary SQL Server blocking; the error text is the
extension's. Keep the swap transaction short.

**Cache invalidation.** `mssql_scan` always saw the true shape. The catalog
path did not: B had read `ms.scoot_spike.cp_target` before the swap, and the
swapped-in table had one more column. After the commit, B's
`SELECT * FROM ms.scoot_spike.cp_target` returned rows of the new table with
the **old** three columns. After `SELECT mssql_invalidate_cache('ms')` it
returned four. When the staged table has the same columns as the target,
nothing stale is visible. So `mssql_invalidate_cache()` is needed after a swap
that changes the table's shape, for any connection that reads or writes the
target by catalog name. It is one call and affects every connection.

Verdict: **works.** Atomic both ways, by rename and by switch.

## 6. Failure inside the transaction

Run: `./run.sh fail`, `./run.sh tx`. Logs: `fail.log`, `tx.log`.

Each case: A does `BEGIN`, takes the lock, updates the state row, then runs a
failing statement.

| Failing statement | What Go sees | SQL Server transaction afterwards | Applock afterwards |
|---|---|---|---|
| Duplicate key through `mssql_exec` | `Invalid Input Error: MSSQL execution error: SQL Server error 2627: Violation of PRIMARY KEY constraint …` | open | held |
| Syntax error through `mssql_exec` | `… SQL Server error 102: Incorrect syntax near 'FROMM'.` | open | held |
| `THROW 50002` through `mssql_exec` | `… SQL Server error 50002: scoot test throw` | open | held |
| `RAISERROR(…, 16, 1)` through `mssql_exec` | `… SQL Server error 50000: scoot raiserror 7` | open | held |
| `SET XACT_ABORT ON; THROW 50003` through `mssql_exec` | `… SQL Server error 50003: …` | **gone** | **released** |
| Conversion error through `mssql_scan` | `Invalid Input Error: SQL Server error [245, severity 16]: Conversion failed …` | **gone**; the pinned connection is closed | **released** |
| Duplicate key through a catalog `INSERT` | `IO Error: INSERT failed at statement 0 (rows 0-0): [2627] Violation of PRIMARY KEY constraint …` | open | held |
| `SELECT error('…')`, no SQL Server involved | `Invalid Input Error: duckdb-side failure` | open | held |
| A DuckDB parser error (`SELEC 1`) | `Parser Error: syntax error at or near "SELEC"` | open | held |
| `mssql_exec` running past `mssql_query_timeout` | `Invalid Input Error: MSSQL execution error: Query timeout` | open | held |

After **every** one of these, including the parser error:

- **The DuckDB transaction cannot continue.** Every later statement on A,
  `SET` included, fails with
  `TransactionContext Error: Current transaction is aborted (please ROLLBACK)`.
  `@@TRANCOUNT` and `XACT_STATE()` cannot be read from A; the "open / held"
  columns above were read from outside.
- **`COMMIT` returns no error and commits nothing.** A's `COMMIT` came back
  `nil` to Go in all ten cases and the state row was unchanged afterwards.
  `sql.Tx.Commit()` behaves the same: after a failed statement it returned
  `nil` and zero rows were committed.
- Where the server transaction was still open, it and the applock stayed until
  that `COMMIT` or a `ROLLBACK` was sent. The lock is not released by the
  failure itself.
- In the two "gone" rows the server side has already rolled back and released
  the lock while DuckDB still reports an open, aborted transaction. With
  `XACT_ABORT ON` the next statement on A fails with error 3971, "The server
  failed to resume the transaction".

Error text comes in three formats depending on the path: `SQL Server error
<n>: <msg>` from `mssql_exec`, `SQL Server error [<n>, severity <s>]: <msg>`
from `mssql_scan`, and `[<n>] <msg>` from a catalog insert. A timeout carries
no number. Only `mssql_scan` reports severity.

**A failure on B does not affect A.** With A in a transaction holding the lock
and an uncommitted update, B failed in autocommit (`THROW`), inside its own
transaction, and with a pure DuckDB error. A still had `@@TRANCOUNT = 1`, the
lock, and its update, and committed.

Verdict: **works with caveats.** A failure never leaves a half-applied
transaction. But scoot must treat the first error on the connection as the end
of the transaction and must never take a `nil` from `COMMIT` as proof that
work was committed.

## 7. Reading values back

Run: `./run.sh read`. Log: `read.log`.

A inserted a state row through `mssql_exec` and, before committing, read it
with `mssql_scan` and through the catalog. Both saw the uncommitted row. From
another connection a plain read blocked, and a `NOLOCK` read saw it. After
`ROLLBACK` the row was gone.

| SQL Server type | DuckDB type | Go type from `Scan(&any)` |
|---|---|---|
| `varchar(100)` | `VARCHAR` | `string` |
| `bigint` | `BIGINT` | `int64` (9007199254740993 came back exact) |
| `int` | `INTEGER` | `int32` |
| `binary(8)` | `BLOB` | `[]byte` |
| `bit` | `BOOLEAN` | `bool` |
| `decimal(9,4)` | `DECIMAL(9,4)` | `duckdb.Decimal` |
| `nvarchar(200)` | `VARCHAR` | `string` (non-ASCII intact) |
| `datetime2(3)` | `TIMESTAMP` | `time.Time`, UTC |
| `datetimeoffset(3)` | `TIMESTAMPTZ` | `time.Time`, converted to UTC; the original offset is not kept |
| `uniqueidentifier` | `UUID` | `[]byte`, 16 bytes |

Scanning into `int64`, `bool`, `time.Time` and `string` variables worked. The
lock return code read the same way gives `rc=0`.

Verdict: **works.**

## 8. Other things that bear on the decision

- **A silent `COMMIT` after an error** (item 6) is the finding most likely to
  cause a wrong result. It is DuckDB behaviour, not the extension's, so it
  would apply to any design that puts control-plane statements in a DuckDB
  transaction.
- **`sql.Conn.Close()` leaks an open transaction and its lock into
  `database/sql`'s pool** (item 2). Also not the extension's doing.
- **The lock connection is one of the pool's connections.** It counts against
  `mssql_connection_limit` (64) and showed as `pinned_count = 1` in
  `mssql_pool_stats()`.
- **Errors arrive as text** in three formats; scoot needs one parser for the
  error number.
- **A blocked `mssql_scan` reports a closed connection**, not a timeout, after
  one to two times `mssql_query_timeout`.
- **One spurious `Query timeout`** in about 1,400 autocommit `mssql_exec`
  calls under load, not reproduced (item 4).
- `mssql_exec_params` with a `STRUCT` of typed parameters works inside the
  transaction.

## Not tested

- Any network other than loopback: idle TCP drops, a dead client host, how
  long SQL Server takes to notice a vanished client.
- Server restart or failover while the lock is held.
- A lock held for longer than six minutes.
- Whether `SET mssql_query_timeout` on one DuckDB connection changes it for
  the others. It was only ever set and observed on the same connection.
- Which statement produced the spurious `Query timeout`.
- Partition switching between partitioned tables. Only the whole-table
  `SWITCH TO` was run.
- T-SQL `MERGE`, Kerberos, and TLS certificate verification (the run used
  `TrustServerCertificate=yes`).

## Files

- `main.go`: the scenarios (`lock`, `tx`, `session`, `sessionhold`, `long`, `swap`, `fail`, `read`) and the two-process helpers (`hold`, `try`, `poll`).
- `installer/main.go`: installs the extension, copied from `spikes/go-duckdb-image`.
- `run.sh`: builds and runs inside a Go container; connection details come from the caller's environment.
- `logs/`: output of the runs described above.

## Running it

```sh
export MSSQL_CONN='Server=<host>,<port>;Database=<db>;User Id=<user>;Password=<password>;TrustServerCertificate=yes'
export SPIKE_CACHE=<scratch directory>
./run.sh up
./run.sh lock && ./run.sh tx && ./run.sh twoproc && ./run.sh session
./run.sh swap && ./run.sh fail && ./run.sh read
./run.sh long 330
./run.sh down
```

A `scoot_spike` schema must exist in the database. The scenarios share one
lock resource, so run them one at a time.

## Verdict

**Works with caveats.** The extension alone carried every control-plane
operation tried: a transaction-owned applock held by one DuckDB connection for
six minutes while three others loaded and ran DDL, a swap by rename and by
switch committed and rolled back together with state-table writes, and typed
values read back inside the transaction. No capability was missing that a
second driver would supply. The caveats are about how scoot must drive it:

1. Transaction-owned locks only, with the return code read through `mssql_scan`.
2. Any error ends the DuckDB transaction, and `COMMIT` afterwards returns no error while committing nothing. Scoot must track statement errors itself and roll back.
3. Always roll back before releasing a `sql.Conn`, or the lock stays held in `database/sql`'s pool.
4. Keep every statement on the lock connection, and every `@LockTimeout`, under `mssql_query_timeout`, or raise it.
5. Call `mssql_invalidate_cache()` after a swap that changes the table's shape.
6. Parse error numbers out of three message formats.
