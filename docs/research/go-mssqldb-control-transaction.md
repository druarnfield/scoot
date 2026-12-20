# Can go-mssqldb carry the control transaction: the lock, the swap, state writes and cancel?

Research for [issue #155](https://github.com/druarnfield/scoot/issues/155), on the map [#152](https://github.com/druarnfield/scoot/issues/152). Reading only. Nothing here was run against a database. Every claim is labelled:

- **[source]**: read in source code, cited by file and line.
- **[docs]**: read in documentation, cited by URL.
- **[inference]**: my own reasoning from the two above. Not read anywhere and not tested.

## Answer

**Yes. `microsoft/go-mssqldb` over `database/sql` can carry the control transaction, and it removes most of what ADR 0002 works around. Four things the extension forced are gone outright: the lock result read through `mssql_scan`, the three error text formats, the silent `COMMIT`, and the statement that cannot be interrupted while the server is silent. Three survive as rules scoot keeps, with new reasons: `XACT_ABORT ON`, no `COMMIT` after an error, and ending every transaction explicitly. The once-a-minute keep-alive statement looks redundant.** The driver also brings hazards of its own. The ones that matter here are a known hang after a statement error inside a transaction (open issue #407, its fix reverted in v1.11.1), a race when a transaction's context is cancelled (open issue #390), the `connection timeout` setting acting as a socket deadline on every read (open issue #474), and defaults that turn certificate checking off when `encrypt` is not given.

All of this comes from reading code and docs. Nothing in this ticket ran against a server. The prototype (#160 or a control-plane spike) has to check the points marked "to confirm" in the last section before the write-path design (#167) relies on them.

Version read: `microsoft/go-mssqldb` at `97760b1` (2026-12-09), one commit after tag **v1.12.0**. Go's `database/sql` from Go 1.27.5. Line numbers refer to those trees. Scoot needs **v1.10.0 or later**, because the detection of a transaction the server aborted (PR #370, commit `586ea53`) first shipped in v1.10.0.

## The shape to build

[inference] The control transaction would be built like this, and the sections below explain each part:

1. `db.Conn(ctx)` gives one `*sql.Conn` per control transaction and per run lock, kept for the life of that transaction.
2. `conn.BeginTx(txCtx, nil)` starts the transaction as a TDS transaction-manager request. Never a T-SQL `BEGIN TRAN` string.
3. The lock is an RPC call, `tx.ExecContext(ctx, "sp_getapplock", sql.Named("Resource", r), sql.Named("LockMode", "Exclusive"), sql.Named("LockOwner", "Transaction"), sql.Named("LockTimeout", ms), &rs)`, with `rs` a `mssql.ReturnStatus`.
4. `SET XACT_ABORT ON` and `SET LOCK_TIMEOUT n` are sent as batches with no parameters, or `XACT_ABORT` goes in `Connector.SessionInitSQL`.
5. Each statement runs with its own context. Cancelling that context sends an attention.
6. Every transaction ends in `tx.Commit()` or `tx.Rollback()`, and then `conn.Close()`. A connection whose state is in doubt is discarded, not returned to the pool.

## Workaround by workaround

### 1. A transaction pinned through DuckDB's `BEGIN … COMMIT`

**Retired. `sql.Conn` plus `BeginTx` replaces it.**

- [source] `database/sql`'s `Conn.grabConn` always returns the one driver connection the `Conn` holds, with no choice of pool connection and no retry (`database/sql/sql.go:2005-2014`). A `Tx` holds its `driverConn` "exclusively until Commit or Rollback" (`sql.go:2179-2180`).
- [source] `BeginTx` sends a TDS BEGIN transaction-manager request (`mssql.go:1302-1315`, `412-426`). The server's ENVCHANGE gives a transaction id, which the driver keeps in `sess.tranid` (`token.go:286-299`). Every later batch or RPC carries that id in its transaction-descriptor header (`mssql.go:552-555`). ENVCHANGE commit or rollback sets it back to 0 (`token.go:300-314`).
- [source] Within one `sql.Conn`, the session is never reset between statements. A reset happens only when `database/sql` takes a returned connection out of the pool again (`sql.go:601-612`, `1353`, `1426`; `releaseConn` calls `putConn(dc, err, true)` at `sql.go:582-583`).
- [inference] Other connections can load while the control transaction holds its lock: they come from the same `*sql.DB` pool and never get the pinned one.

### 2. A `COMMIT` that reports success on a dead transaction

**Changed. The silent no-op commit is gone. The rule "never `COMMIT` after an error" survives, for a different reason.**

- [source] Since v1.10.0 the driver remembers that it began a transaction (`inTransaction`, `mssql.go:250-251`, set at `434`). If the server rolled the transaction back on its own (for example under `XACT_ABORT`), `tranid` is 0. `Commit` then returns an `mssql.Error` with `Number 0` and the message "server does not have an active transaction: the transaction was aborted by the server … any changes have been rolled back" (`mssql.go:309-319`, `334-346`). Every statement sent after that fails fast with the same error (`mssql.go:546-551`), so later statements cannot run in autocommit by accident. `Rollback` sends nothing and returns nil (`mssql.go:363-376`).
- [source] Before that fix, a broken transaction did not report an error until `Commit`, and what had already run was committed. That is go-mssqldb issue #244 (closed by PR #370): <https://github.com/microsoft/go-mssqldb/issues/244>. Scoot has to pin v1.10.0 or later.
- [docs] With `XACT_ABORT OFF`, "in some cases only the Transact-SQL statement that raised the error is rolled back and the transaction continues processing" (<https://learn.microsoft.com/en-us/sql/t-sql/statements/set-xact-abort-transact-sql>).
- [inference] So with the driver, a `COMMIT` sent after an error does not do nothing. Without `XACT_ABORT` it can **commit the statements that succeeded**, which is worse than the extension's silent no-op. Scoot's `Tx` should still treat its first statement error as the end of the transaction and roll back. Only the reason changes, and that belongs in the replacement for ADR 0002's consequences.
- [source] `database/sql`'s `Tx.Commit` returns `ctx.Err()` without calling the driver if the context the transaction began with is already done (`sql.go:2292-2303`). The driver reads the commit reply under that same context (`c.transactionCtx`, `mssql.go:334-346`, `412-413`), so a commit can be bounded only through the transaction's context.
- [inference] `CommitError` ("the COMMIT was sent and its outcome is not known") still applies when the connection drops during the commit. The re-read of the pipeline run's row on a fresh connection (spec section 11) stays.

### 3. Roll back before a connection is released

**Mostly retired if scoot always uses `sql.Tx`. It survives as "every `Tx` ends in `Commit` or `Rollback`, and no raw `BEGIN TRAN` on a `sql.Conn`".**

- [source] `Tx.Commit` and `Tx.Rollback` end the transaction in the driver and release the connection (`sql.go:2292-2325`, `2331-2363`). The spike measured the same thing through the extension: `sql.Tx.Rollback()` released the lock (spike README, item 2).
- [source] `sql.Conn.Close()` only returns the connection to the pool (`sql.go:2157-2159`). go-mssqldb's README says the same: "conn.Close() merely returns conn to pool" (README, "Caveat for local temporary tables", line 433 onward).
- [source] go-mssqldb's `ResetSession` sets a flag and nothing else (`mssql_go110.go:15-35`). The reset travels as status bit `0x08` (RESETCONNECTION) on the next batch, RPC or transaction request (`buf.go:136-145`).
- [docs] RESETCONNECTION makes the server "clean up the environment state of the connection back to the default environment setting, effectively simulating a logout and a subsequent login" (MS-TDS 2.2.3.1.2, <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-tds/ce398f9a-7d47-4ede-8f36-9dd6fc21ca43>). Microsoft's blocking guide: "The connection isn't reset until it's reused from the connection pool, so it's possible that a user could open a transaction and then release the connection to the connection pool, but it might not be reused for several seconds, during which time the transaction would remain open" (<https://learn.microsoft.com/en-us/troubleshoot/sql/database-engine/performance/understand-resolve-blocking>).
- [inference] The hazard is the same one the spike found, with a different cause. A transaction opened with a T-SQL `BEGIN TRAN` string on a `sql.Conn`, and then `Close`d, stays open with its lock held until another caller happens to take that connection. Using `BeginTx` and always ending the `Tx` avoids it. A connection in doubt (a cancel with no acknowledgement, a commit with no answer) should be discarded, not returned. `database/sql` discards a connection whose driver reports `IsValid() == false` (`sql.go:616-626`, driver `mssql.go:262-265`). Scoot can force a discard with `conn.Raw(func(any) error { return driver.ErrBadConn })`: the spike saw the lock released within 20 ms that way.

### 4. `XACT_ABORT ON`

**Survives, and gets stronger reasons. Where it is set changes.**

- [docs] With `XACT_ABORT ON`, "if a Transact-SQL statement raises a run-time error, the entire transaction is terminated and rolled back". Compile errors are not affected (SET XACT_ABORT page, above).
- [docs] A cancel leaves the transaction open: "When an SPID receives a query timeout or a cancel, it terminates the current query and batch but doesn't automatically roll back or commit the transaction" (Microsoft's blocking guide, above).
- Secondary source (Erland Sommarskog, "Error and Transaction Handling in SQL Server", Part 2, "Attention Signal"; <https://www.sommarskog.se/error_handling/Part2.html>): on an attention, "If there is an open user transaction, SQL Server rolls back the transaction if XACT_ABORT is ON. If this setting is OFF, SQL Server will leave the transaction open." He shows it with a cancelled `WAITFOR`. This is not in Microsoft's own docs that I read.
- [docs] "If you specify a SET statement in a dynamic SQL string that runs by using either sp_executesql or EXECUTE, the value of the SET option gets restored after control returns from the batch" (<https://learn.microsoft.com/en-us/sql/t-sql/statements/set-statements-transact-sql>).
- [source] The driver sends a statement with no parameters as a plain SQL batch. A statement with parameters goes as an RPC to `sp_executesql` (`mssql.go:583-614`). A bare procedure name goes as an RPC to that procedure (`isProc`, `mssql.go:626-690`).
- [inference] So `SET XACT_ABORT ON` and `SET LOCK_TIMEOUT n` must be sent **with no parameters**. If they were sent with parameters they would run inside `sp_executesql` and be undone when it returned. `Connector.SessionInitSQL` (`mssql.go:186-203`) runs after every session reset (`mssql_go110.go:21-33`) and when a connection is opened (`mssql_go110.go:38-44`), so `SessionInitSQL = "SET XACT_ABORT ON"` would put it on every connection the pool hands out. The reporter of issue #244 configured it that way.
- [inference] With the driver, `XACT_ABORT ON` is what makes a cancelled statement end the transaction on the server. Without it, scoot would have to roll back after every cancel to free the lock, and a rollback that could not be sent would leave the lock held until the session ended.
- **Take the lock before `XACT_ABORT`.** The build notes record error 3971 when the lock's result was read under `XACT_ABORT`. That came from reading the result through `mssql_scan`. [inference] Through an RPC the return status arrives as a RETURNSTATUS token in the same reply, with no second statement, so the cause is probably gone. Whether the order still matters is unknown. Keeping the lock first costs nothing.

### 5. Lock results read back with `mssql_scan`. No session-owned locks

**Retired. The return value is read directly.**

- [source] Pass a `*mssql.ReturnStatus` as an argument and the driver fills it from the procedure's RETURNSTATUS token (`mssql.go:26-31`, `mssql_go19.go:147-150`, filled at `mssql.go:824-826`, `958`, and in `iterateResponse` at `token.go`, case `ReturnStatus`). README "Return Status" (line 472): it works with `ExecContext` and `QueryContext`, but "ReturnStatus cannot be retrieved using QueryRow" (line 497).
- [source] A query text that is a bare procedure name (`sp_getapplock`) goes as an RPC with typed named parameters (`mssql.go:592-597`). Nothing is quoted into T-SQL, so `sqltext.NString(resource)` is not needed here.
- [docs] Return codes: 0 granted, 1 granted after waiting, -1 timed out, -2 cancelled, -3 deadlock victim, -999 parameter or call error. With `Transaction` as owner, the call "must be executed from within a transaction". "A deadlock with an application lock doesn't roll back the transaction that requested the application lock" (<https://learn.microsoft.com/en-us/sql/relational-databases/system-stored-procedures/sp-getapplock-transact-sql>). `lockResult` in `internal/mssql/tx.go` already reads these codes correctly and can stay.
- [inference] Session-owned locks now work on a pinned `sql.Conn`, because nothing resets it until it goes back to the pool. Scoot should still use transaction-owned locks: a lock owned by the transaction is released by the same commit or rollback that ends scoot's work, and a session lock left on a connection returned to the pool would be held until that connection is reused (section 3). `APPLOCK_TEST(…, 'Session')` in the sweep is a query and is unaffected.

### 6. Errors parsed from three text formats, with no severity, state, line or procedure

**Retired for server errors. Errors that are not server errors still need classifying.**

- [source] `mssql.Error` has `Number int32`, `State uint8`, `Class uint8` (severity), `Message`, `ServerName`, `ProcName`, `LineNo int32`, and `All []Error`, every error of the reply in order (`error.go:14-25`). It also has accessor methods (`error.go:46-72`).
- [source] When a reply holds several errors, the top-level fields are the **last** one, and `All` holds them all (`token.go:162-172`, with the comment "should this return the most severe error?"). A lock timeout followed by a later error would therefore show the later number. Scoot should look in `All` for 1222 or 1205, not only at `Number`.
- [source] The other errors scoot will see from the driver:
  - `context.Canceled` or `DeadlineExceeded` after a cancel the server acknowledged (`token.go:1321-1322`, `1346-1347`).
  - `StreamError` when no acknowledgement came (`token.go:131-145`).
  - `ServerError`, a fatal error with DONE_SRVERROR that wraps the `mssql.Error` (`error.go:91-107`, `token.go:1098-1099`).
  - `net.Error` and `io.EOF` for a lost connection (`mssql.go:274-296`).
  - `RetryableError`, which `errors.Is` reads as `driver.ErrBadConn` (`error.go:119-135`).
  - `driver.ErrBadConn` itself on a connection already marked bad.
  - The `Number 0` error for a transaction the server aborted (section 2).
- [source] Login failures arrive as `mssql.Error` with "login error: " in front of the message (`tds.go:1418-1423`), so 18456 and 4060 keep their numbers.
- [source] TLS failures in `encrypt=true` mode are formatted with `%v` ("TLS Handshake failed: %v", `tds.go:1292`), which drops the type of the `x509` error. Only `encrypt=strict` wraps it with `%w` (`tds.go:1162`).
- [inference] `internal/mssql.Error` can carry the driver's fields and stop parsing text. `Number` 0 for "no SQL Server number" still holds for timeouts and lost connections. `certificateAdvice` still has to match text (now `x509:` text, not the extension's "certificate verification failed … Set TrustServerCertificate=yes") unless scoot moves to `encrypt=strict`.

### 7. A keep-alive statement once a minute

**Probably retired. The driver turns TCP keep-alive on by default. The trivial statement before each pipeline run (the run-lock check) stays.**

- [source] The driver dials with `net.Dialer{KeepAlive: 30s}` unless `keepalive` is set (`mssql.go:36-46`, `msdsn/conn_str.go:489-499`, citing MS-TDS for the 30 s default). Go turns that into TCP keep-alive with that idle time and, by default, a 15 s probe interval and 9 probes (`net/tcpsock.go:132-148`, `289-307`; `net/dial.go:18-27`).
- [docs] The step 1 spec (section 11) already assumes SQL Server's own TCP keep-alive (30 s by default) keeps firewall and NAT state alive on an idle connection.
- [inference] With probes from both ends every 30 s or so, an application statement once a minute adds nothing for idle-drop protection. The spike's question (a real network, holds longer than six minutes) is still open, but the driver's keep-alive answers it at least as well as the `SELECT 1` does.

**A dead connection noticed while idle: no.**

- [source] The driver has no background reader. `IsValid` returns a flag that changes only when an I/O call fails (`mssql.go:262-265`, `274-296`).
- [inference] A connection that died while idle is noticed at its next use. When TCP keep-alive gives up (about 30 s + 9 × 15 s after the peer goes, at Go's defaults), the socket is marked failed and the next write or read fails at once, without waiting for a TCP timeout. The run lock's "trivial statement before each pipeline run" stays as the check.

### 8. No way to interrupt a statement while the server is silent

**Retired for the control connection, in principle. A bounded wait survives as a backstop against driver bugs.**

- [source] Every reply is read by its own goroutine, which sends tokens on a channel (`token.go:1202-1225`). The caller's `nextToken` selects on that channel **and** on `ctx.Done()` (`token.go:1264-1300`). It can therefore react to a cancel while the server sends nothing, for example during a lock wait or a `WAITFOR`.
- [source] When the context is done, the driver sends an Attention packet (`token.go:1300-1305`, `tds.go:986-990`). It then waits up to 5 s (`cancelDrainTimeout`, `token.go:115-118`) for a DONE token with DONE_ATTN, and another 5 s on the next reply if needed (`token.go:1313-1358`). With an acknowledgement it returns `ctx.Err()` and the connection stays usable. Without one it returns a `StreamError`, which marks the connection bad so `database/sql` discards it (`mssql.go:288-296`).
- [docs] "The Attention packet is the only way to interrupt a complete request that has already been sent to the server" (MS-TDS Attention, <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-tds/dc28579f-49b1-4a78-9c5f-63fbda002d2e>).
- [docs] A cancel ends the batch, but the open transaction is not rolled back unless `XACT_ABORT` is ON (section 4).
- [inference] A cancelled lock wait or blocked swap should return within milliseconds when the server acknowledges, and within about 10 s at worst. `duck.Await`, `duck.LeaveAfter` and the "leaving" bookkeeping in `internal/mssql` exist only because the extension could not do this. For control statements they can go, but issues #407 and #390 below are reasons to keep a bounded wait around `Rollback` and `Commit`.
- [source] `database/sql`'s `Tx.Rollback` waits for any statement still running on the transaction before it rolls back (`tx.closemu.Lock()`, `sql.go:2343-2347`). Scoot should cancel the statement's context first, then roll back.
- [inference] ADR 0009 (async preemption off) exists because the extension's `poll()` gives up on EINTR. The driver is pure Go on Go's netpoller, which retries on EINTR, so the control plane gives ADR 0009 no reason. ADR 0009 stays needed as long as anything else does SQL Server I/O in C++ (bulk writes through the extension, if #160 keeps them).

### Also: `mssql_query_timeout = 0`

- [source] The driver has no per-statement timeout. Only the context bounds a statement, except for one trap: a `connection timeout` value becomes a socket deadline that is reset on **every** read and write for the life of the connection (`net.go:21-39`, applied at `tds.go:1215`; the default is 0, `msdsn/conn_str.go:143`, `480-487`). See open issue #474, <https://github.com/microsoft/go-mssqldb/issues/474>, and the opt-in fix proposed in PR #475.
- [inference] Scoot must not set `connection timeout`, or a lock wait longer than it kills the connection. Bound the login with the context passed to `Connect` or `PingContext`. `dial timeout` (15 s by default per protocol, `msdsn/conn_str.go:590-598`) covers only the TCP dial.

### Also: `mssql_invalidate_cache`

[inference] It exists for the extension's attached catalog. Statements on a driver connection bypass that catalog, so the control transaction no longer needs it. Whether it is still called after a commit depends on whether the extension still writes the load tables (#160 and #167).

## TLS: `trust_server_certificate` and `host_name_in_certificate`

- [source] Both map directly onto connection-string keys: `trustservercertificate` sets `tls.Config.InsecureSkipVerify`, and `hostnameincertificate` sets `tls.Config.ServerName`, falling back to the host when absent (`msdsn/conn_str.go:328-339`, `601-609`, `SetupTLS` at `208-252`). `certificate` names a CA file (chain validation). `serverCertificate` pins one certificate exactly, and cannot be combined with `hostnameincertificate` (`msdsn/conn_str.go:341-349`).
- [source] When no `certificate` is given, `RootCAs` is nil and Go uses the system pool. On Linux that pool honours `SSL_CERT_FILE` (Go `crypto/x509` docs). [inference] So `CertificateAdvice` ("set SSL_CERT_FILE to a bundle holding it") is still true.
- [source] **Defaults are unsafe for scoot.** With no `encrypt` key, encryption is `EncryptionOff`, which encrypts only the login packet, and `trustServerCert` is **true** (`msdsn/conn_str.go:308-327`; README lines 35-39 and 68-69: "Default is true if encrypt is not specified"). `encrypt=strict` forces certificate checking (`msdsn/conn_str.go:353-355`).
- [inference] Scoot ("always encrypts") must always write `encrypt=true` (or `strict`) and an explicit `trustservercertificate=false|true` into the DSN. A test should hold that a project without `trust_server_certificate` gets a certificate check.
- [source] Open issue #455: `msdsn.Config.URL()` loses TLS, authentication and connection settings on the round trip (<https://github.com/microsoft/go-mssqldb/issues/455>). Build the DSN as a `sqlserver://` URL from scoot's own `Config` and pass it to `mssql.NewConnector`. Do not build an `msdsn.Config` and call `URL()`.

## New hazards the driver brings

1. **A statement error inside a transaction can hang the next call on that connection, rollback included.** Open issue #407 (<https://github.com/microsoft/go-mssqldb/issues/407>). The reporter hit a lock timeout (1222) inside a `Tx`, and then the retry, and later a `Rollback`, hung forever in `startResponseReader`. The fix, PR #410, described the cause: a statement-level error "does not abort the rest of the batch, so the server keeps streaming any subsequent result sets. processQueryResponse returned on the error DONE token without draining the response, leaving the background processSingleResponse goroutine blocked forever". It was reverted in v1.11.1 (commit `46dbf85`, "This intentionally reintroduces the known Tx.Query/startResponseReader hang"). [source] The current code returns on an error DONE without draining (`mssql.go:817-822`), while `Exec` reads the whole reply (`processExec`, `mssql.go:865-873`; `iterateResponse`, `token.go`). [inference] Under `XACT_ABORT ON`, 1222 ends the batch, so no further result sets follow and the trigger probably does not arise. Scoot should still send control statements that return no rows with `ExecContext`, keep each `QueryContext` to one `SELECT`, and wrap `Rollback` in a bounded wait that discards the connection when the wait runs out.
2. **Cancelling the transaction's own context races with reuse of the connection.** Open issue #390 (<https://github.com/microsoft/go-mssqldb/issues/390>), with a fix in open PR #486. When the context passed to `BeginTx` is cancelled, `database/sql`'s `awaitDone` rolls back in the background (`sql.go:2214-2227`). The connection goes back to the pool while the rollback reply is still being read. One reporter sees `unable to begin transaction: Read: EOF` on the next `BeginTx`. [inference] Scoot should cancel statement contexts, not the transaction's context, and roll back explicitly. A connection is discarded after any abnormal end.
3. **Pool reuse of a session that carries state.** [source] and [docs] A connection returned to the pool keeps its `SET LOCK_TIMEOUT`, `XACT_ABORT`, open transaction and session locks until the next request from its next user carries RESETCONNECTION (section 3). [inference] Within scoot this is safe as long as every control transaction ends explicitly and session state is set only on pinned connections. Pool statements must never depend on session state.
4. **Parameters change the scope.** [source] and [docs] A statement with parameters runs inside `sp_executesql`. `SET` options in it are undone afterwards, and temp tables made in it are dropped (README line 433 onward). [inference] `SET` statements and `#temp` tables go in batches with no parameters.
5. **Implicit reconnects.** [source] For statements on the `*sql.DB` pool, a failure **while sending** marks the connection bad and returns `RetryableError` (`mssql.go:297-300`, called with `mayRetry=true` only on send failure at `783-785`, `857-859`, `401-402`). `database/sql` then retries on another connection up to three times (`sql.go:1574-1589`). A failure after the request was sent is not retried (`mayRetry=false` at `831-833`, `869-871`). `disableretry` turns it off (`msdsn/conn_str.go:552`). `sql.Conn` and `sql.Tx` never retry (`sql.go:2005-2014`, `2250` onward). On connect only, the driver can try a failover partner (`mssql.go:448-486`). [inference] The control transaction cannot silently move to another session. A pooled state write could in theory be sent twice if a send failed after the server had received the whole request. The writes already made safe to repeat (`INSERT … WHERE NOT EXISTS`, build notes) cover that.
6. **`connection timeout` is a deadline on every read**, not only on login (above, issue #474).
7. **Unsafe TLS defaults** when `encrypt` is absent (above).
8. **Connect can hang in pre-login.** Open issue #254 and open PR #514 ("stop connect from hanging past its context in pre-login"). [inference] Scoot's `Connect` should run under a deadline it can walk away from.

## Summary table

| ADR 0002 / build-notes workaround | With go-mssqldb | Evidence |
|---|---|---|
| Transaction pinned through DuckDB `BEGIN … COMMIT` | Retired: `sql.Conn` + `BeginTx` | source |
| `COMMIT` reports success on a dead transaction | Changed: the driver errors (v1.10.0+). The "no `COMMIT` after an error" rule stays, because without `XACT_ABORT` a commit would keep the partial work | source, docs |
| Roll back before release | Mostly retired with `sql.Tx`. Stays as "always end the `Tx`, never raw `BEGIN TRAN`, discard connections in doubt" | source, docs |
| `XACT_ABORT ON` | Stays, with stronger reasons (attention rollback). Send it with no parameters or in `SessionInitSQL` | docs, secondary, inference |
| Lock taken before `XACT_ABORT` | Probably not needed. Kept because it costs nothing | inference |
| Lock result read through `mssql_scan` | Retired: RPC + `mssql.ReturnStatus` | source, docs |
| Session-owned locks unusable | Usable on a pinned `Conn`, still not recommended | inference |
| Errors parsed from three text formats | Retired: `mssql.Error` with number, state, class, line, procedure, server, all errors. Check `All`, not only `Number`. TLS errors are still text | source |
| `mssql_query_timeout = 0` | Not needed. Never set `connection timeout` | source, issue |
| Keep-alive statement once a minute | Probably retired: TCP keep-alive at 30 s from the driver | source, docs, inference |
| Cannot interrupt a silent statement (`duck.Await`) | Retired in principle: attention on cancel, acknowledgement within 5 to 10 s or the connection is discarded. A bounded wait around rollback stays because of #407 and #390 | source, docs, issues |
| `mssql_invalidate_cache` after commit | Not needed for the control connection | inference |
| ADR 0009 restart | Not needed for the driver's I/O. Still needed while the extension does SQL Server I/O | inference |

## To confirm in a prototype (not established here)

1. `sp_getapplock` through RPC with `ReturnStatus` inside a `BeginTx` transaction. Refusal gives -1 with no error. Taken before and after `SET XACT_ABORT ON`.
2. A cancelled `sp_getapplock` wait and a cancelled blocked `TRUNCATE`/`SWITCH`: time to return, whether the connection stays usable, and under `XACT_ABORT ON` that the transaction and lock are gone afterwards. Does the driver's `tranid` go to 0 (so that `Commit` reports the abort) after an attention under `XACT_ABORT`?
3. Error 1222 inside the control transaction under `XACT_ABORT ON`, followed by `Rollback`: no hang (#407).
4. A `SET LOCK_TIMEOUT` sent as a batch with no parameters holds for the transaction, and is gone after the connection returns to the pool and is reused.
5. A project without `trust_server_certificate` against the compose servers' self-signed certificate is refused, and the error text can still be matched for `CertificateAdvice`.
6. A run lock held for an hour over a real network with the driver's TCP keep-alive and no application keep-alive.

## Sources

- go-mssqldb: <https://github.com/microsoft/go-mssqldb>, cloned at `97760b19de8c57ba590c99b1df1e9496ac8fe2c1` (v1.12.0 + 1). Files: `mssql.go`, `mssql_go110.go`, `mssql_go19.go`, `token.go`, `tds.go`, `error.go`, `buf.go`, `net.go`, `msdsn/conn_str.go`, `README.md`. History: `586ea53` (#370), `1f52296` (#410), `46dbf85` (#469).
- go-mssqldb issues: #244, #254, #390, #407, #455, #474. PRs: #370, #410, #469, #475, #486, #514.
- Go 1.27.5 standard library: `database/sql/sql.go`, `net/dial.go`, `net/tcpsock.go`.
- Microsoft: sp_getapplock, SET XACT_ABORT, SET statements, MS-TDS packet header status, MS-TDS Attention, "Understand and resolve SQL Server blocking problems" (URLs inline).
- Secondary: Erland Sommarskog, "Error and Transaction Handling in SQL Server, Part Two", section "Attention Signal".
- In this repo: ADR 0002, 0004, 0005, 0009; `docs/maintainers/step-1-build-notes.md`; spec section 9 and 11; `internal/mssql/tx.go`, `error.go`, `server.go`; `internal/state/`; `spikes/mssql-control-plane/README.md` on `origin/spike/mssql-control-plane`.
