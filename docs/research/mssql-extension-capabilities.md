# What the `mssql` extension can do beyond bulk read and write

Research for [issue #7](https://github.com/druarnfield/scoot/issues/7). Reading only: nothing here was run against a database.

## Answer

**Scoot can do its SQL Server control-plane work through the extension. A separate Go SQL Server driver is not required by any capability on the ticket's list.**

The extension has a raw T-SQL passthrough, `mssql_exec()`, and it maps a DuckDB `BEGIN … COMMIT` onto one SQL Server transaction on one pinned connection. `mssql_exec()` calls, `mssql_scan()` reads, `COPY (FORMAT bcp)` loads and catalog DML inside that DuckDB transaction all run on that same session and commit or roll back together. That is what an application lock, a typed `CREATE TABLE`, a swap by `sp_rename` or partition switch, a `MERGE` and a state-table update in one transaction need.

The limits that shape the design:

1. `sp_getapplock` is only safe with `@LockOwner = 'Transaction'` inside an explicit DuckDB transaction. Outside one, every statement takes whatever pooled connection is free and the session is reset afterwards.
2. `mssql_exec()` returns one number (a row count). It returns no result set, no procedure return code and no output parameter. Read values back with `mssql_scan()`, or make the T-SQL `THROW`.
3. An error surfaces as number and message only. Severity, state, line and procedure name are parsed and discarded on the `mssql_exec()` path.
4. `CREATE TABLE`, `ALTER TABLE`, `DROP TABLE` and CTAS written in DuckDB syntax run **outside** the transaction on another connection and autocommit. Only DDL sent through `mssql_exec()` is transactional.
5. `mssql_exec()` is subject to `mssql_query_timeout`, 30 seconds by default.
6. The extension calls itself experimental, and nothing in its tests exercises `sp_getapplock` or partition switching. Those two rest on "arbitrary T-SQL is passed through on the pinned session", which is well evidenced, not on a test of the feature itself.

## Sources

- **Extension identity.** The DuckDB community extensions descriptor for `mssql` names `hugr-lab/mssql-extension`, version 0.3.0, pinned to commit `bfd347ffa89dc520eb0fb82c857b3c7af12673dc` for DuckDB 2.0, and describes "a native TDS 7.4 implementation — no ODBC, JDBC or FreeTDS": <https://github.com/duckdb/community-extensions/blob/main/extensions/mssql/description.yml>. That commit is the `v0.3.0` tag (`git describe` confirms). It has `COPY … (FORMAT 'bcp')` and the `mssql_copy_tablock` setting, so it is the extension scoot measured.
- **Extension source and docs**, all read at that commit. Paths below are relative to <https://github.com/hugr-lab/mssql-extension/tree/bfd347ffa89dc520eb0fb82c857b3c7af12673dc>. `src/…` is C++ source; `docs/…` is the maintainers' internals notes; `website/versioned_docs/version-0.3.0/…` is the user documentation published for 0.3.0. Line numbers are for that commit.
- **`wh2` spike 01**, `druarnfield/wh2` branch `claude/vibrant-tesla-2it43d`, `spikes/01-mssql-bulk-write/`. It tested bulk write, read-back and type fidelity only. It contains no transaction, lock, `mssql_exec`, `MERGE` or rename statement, so it is evidence for none of the capabilities below. Its one relevant line is "The extension describes itself as experimental."

Where the internals notes and the source disagree, the source is followed and the difference is noted.

## Capability table

| Capability | Verdict | Evidence |
|---|---|---|
| Raw T-SQL passthrough | Supported | `mssql_exec(context, sql) -> BIGINT`, `src/mssql_functions.cpp:1626-1722` |
| Passthrough returns result sets | Supported with limits | Not from `mssql_exec`. `mssql_scan(context, query)` returns one result set per call |
| Explicit multi-statement transaction | Supported | `src/connection/mssql_connection_provider.cpp:178-338`, `src/catalog/mssql_transaction.cpp:291-408` |
| One session pinned across statements | Supported inside `BEGIN … COMMIT` only | Same files; `docs/transactions.md` |
| `sp_getapplock` | Supported with limits (transaction owner, inside a DuckDB transaction); not tested by the extension | By passthrough on the pinned session |
| Typed DDL: `varchar(50) NOT NULL`, primary key, clustered index | Supported through `mssql_exec`; DuckDB-syntax DDL is partial and non-transactional | `website/…/writing/ddl.md`, `src/catalog/mssql_ddl_translator.cpp:133-234` |
| `MERGE` | Supported, two ways | `website/…/writing/dml.md` "MERGE INTO"; or T-SQL `MERGE` through `mssql_exec` |
| Table rename (`sp_rename`) | Supported | `src/catalog/mssql_ddl_translator.cpp:240-249`; or through `mssql_exec` |
| Partition switch | Supported by passthrough only; not tested by the extension | No occurrence of `SWITCH` in source, tests or docs |
| Stored procedures | Supported with limits | No output parameters or return code; `website/…/reference/troubleshooting.md` "Unsupported Features" |
| Error detail | Supported with limits | Number and message only on `mssql_exec`; `src/include/query/mssql_simple_query.hpp:68-73` |
| Authentication | SQL login, Kerberos, Windows SSPI, Entra ID | `website/…/connection/index.md`, `kerberos.md`, `azure.md` |

## Session and transaction behaviour

This is the part the decision turns on.

### Pooling

Each attached database has its own connection pool (`mssql_connection_limit`, default 64; `mssql_idle_timeout`, default 300 s; `website/…/reference/settings.md`).

**In autocommit, a statement takes a connection from the pool and gives it back when it finishes.** Two consecutive statements are not guaranteed the same SQL Server session (`mssql_connection_provider.cpp:190-210`). A returned connection is flagged so that the next batch sent on it carries the TDS `RESET_CONNECTION` bit, which is what `sp_reset_connection` does (`mssql_connection_provider.cpp:344-373`; `website/…/performance.md` "Owning the session"). The docs state the consequence: a `#temp` or `##global` table created by one statement is gone by the next. `SET mssql_reset_connection = false` turns the reset off, at the cost of owning all session state yourself.

### What `BEGIN` does

A DuckDB `BEGIN` creates an `MSSQLTransaction` but opens nothing on the server. The **first** operation that touches the attached database then, under one lock (`mssql_connection_provider.cpp:221-337`):

1. takes a connection from the pool;
2. optionally sends `SET TRANSACTION ISOLATION LEVEL …` if the `transaction_isolation` ATTACH option asks for one;
3. sends `BEGIN TRANSACTION` and reads the 8-byte transaction descriptor from the reply;
4. pins the connection to the DuckDB transaction.

Every later operation in that DuckDB transaction gets the same pinned connection back (`:223-228`), and releasing it is a no-op until the transaction ends (`:375-376`).

`COMMIT` sends `COMMIT TRANSACTION` on the pinned connection; `ROLLBACK` sends `IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION`. Either way the connection is then flagged for reset and returned to the pool (`mssql_transaction.cpp:291-408`). A `COMMIT` the server refuses is followed by a rollback and reported as `MSSQL: Failed to commit transaction: the server refused the COMMIT, nothing was written: …`; a commit with no answer is reported as "the server may or may not have committed; check the data" (`:320-333`). A transaction object destroyed without either closes its connection, and SQL Server rolls back (`docs/transactions.md`, "Destructor behavior").

`docs/transactions.md` says a failed COMMIT leaves the connection pinned for the user to roll back. The source at this commit does the rollback itself. The source is right.

### What runs on the pinned connection, and what does not

Inside an explicit DuckDB transaction:

| Statement | On the pinned session, in the transaction? |
|---|---|
| `mssql_exec()` | Yes. The provider deliberately creates the transaction for it (`mssql_connection_provider.cpp:40-55`). Tested with commit, rollback, a `#temp` table spanning two calls, and mixed with catalog DML in `test/sql/transaction/transaction_mssql_exec.test` |
| `mssql_scan()` | Yes. Read to completion at bind and buffered, so the connection is free again; sees uncommitted rows (`website/…/writing/transactions.md`) |
| `INSERT`, `UPDATE`, `DELETE`, `MERGE` on attached tables | Yes |
| `COPY … (FORMAT 'bcp')` | Yes, with **one** writer: `mssql_copy_parallel_writers` is "ignored inside explicit transactions (the load pins one connection)" (`settings.md`). Commits with the transaction |
| `CREATE TABLE … AS SELECT` | **No.** Own connections, autocommits, survives `ROLLBACK`, unless `mssql_ctas_use_bcp = false` (`website/…/writing/copy.md`, "CTAS is not part of the transaction") |
| DuckDB-syntax `CREATE TABLE`, `DROP TABLE`, `ALTER TABLE`, `CREATE SCHEMA` | **No.** "go on a pool connection and autocommit, so ROLLBACK does not undo them" (`docs/transactions.md`; `src/catalog/mssql_catalog.cpp:1296-1340`). Exception: a pool limited to one connection |

Two more constraints of the single pinned connection:

- A `COPY` whose source reads the same attached database it writes to fails inside a transaction with `connection not in Idle state` (`copy.md`, "Reading and writing the same catalog in one transaction"). Scoot stages in DuckDB first, so its `COPY` source is local and this does not bite.
- Each DuckDB connection gets its own pinned session. Two DuckDB connections in one process can hold two concurrent SQL Server transactions (`docs/transactions.md`, "Parallel Transactions").

### `mssql_exec()` in autocommit

"Autocommits what it runs" (`website/…/writing/transactions.md`, table under "Autocommit writes follow DuckDB"). It is one batch on one pooled connection, so a batch that contains its own `BEGIN TRANSACTION … COMMIT` is a complete server transaction in a single call. The call is `VOLATILE`, so it runs once per row it is evaluated for and is not folded away (`mssql_functions.cpp:1748-1757`).

### Isolation

Default is the server's READ COMMITTED; nothing is sent. `transaction_isolation` on ATTACH (or in the connection string or secret) sets a level for explicit transactions, sent before `BEGIN TRANSACTION`, and put back to READ COMMITTED afterwards because the level survives the pool reset (`docs/transactions.md`, "SQL Server Isolation Behavior"). The docs warn that a `SET TRANSACTION ISOLATION LEVEL` sent through `mssql_exec()` in autocommit stays on that pooled connection for later statements.

## Per-capability detail

### Raw T-SQL: `mssql_exec`, `mssql_exec_params`, `mssql_scan`

`mssql_exec(context VARCHAR, sql VARCHAR) -> BIGINT`, where `context` is the ATTACH alias. It sends the text as one batch, drains the whole response, and returns the row count from the `DONE` token: affected rows for DML, 0 for DDL (`mssql_functions.cpp:1626-1722`; `src/query/mssql_simple_query.cpp:304-318`). Any rows the batch produces are read and thrown away. A read-only attach refuses it.

`mssql_exec_params(context, statement, STRUCT [, declarations])` is the same with typed `@name` parameters sent through `sp_executesql` (`website/…/reference/functions.md`). This is the way to write state-table rows without building SQL strings.

`mssql_scan(context, query)` is the function that returns rows. A batch may contain several statements but only one may produce a result set; a second raises "The SQL batch produced multiple result sets" (`src/query/mssql_result_stream.cpp:439-446`). The result shape is normally learned with `sp_describe_first_result_set` without running the statement. A batch the server cannot describe, which includes a stored procedure call and a batch reading a `#temp` it creates, is run at bind instead. `mssql_scan_unsafe(…, columns := {...})` takes the shape from the caller and asks the server nothing.

PRINT output and RAISERROR below severity 11 from an `mssql_exec` batch are written to DuckDB's log rather than dropped (`mssql_functions.cpp:1673-1679`).

### Stored procedures and `sp_getapplock`

Supported with limits. `EXEC` goes through `mssql_exec` like any batch. The user docs list "Stored Procedures with Output Parameters" under unsupported features and say to use `mssql_scan()`. Because `mssql_exec` returns only a row count, **a procedure's return code is not visible**. That matters for `sp_getapplock`, which signals a timeout or deadlock by return code (negative), not by raising an error. Two ways round it, both ordinary T-SQL:

- Make the batch fail: `DECLARE @r int; EXEC @r = sp_getapplock …; IF @r < 0 THROW 50000, 'lock not granted', 1;` through `mssql_exec`.
- Read it: the same batch ending `SELECT @r AS r` through `mssql_scan`, which runs on the pinned connection inside a transaction.

Lock ownership:

- **`@LockOwner = 'Transaction'`, called inside a DuckDB `BEGIN … COMMIT`:** the lock is taken on the pinned session inside the server transaction the extension opened, and is released by the extension's `COMMIT`/`ROLLBACK`, or by SQL Server if the process dies and the connection drops. This fits.
- **`@LockOwner = 'Session'`:** not usable in autocommit, because the session goes back to the pool and is reset. Inside a transaction it would outlive the commit until the pooled connection is next reset or closed. Avoid it.

The extension's tests never call `sp_getapplock` (no occurrence in the repository). The claim rests on the pinning evidence above.

A lock that must cover parallel bulk loading can be held by a second DuckDB connection whose only job is `BEGIN; mssql_exec(… sp_getapplock …)` and, at the end, `COMMIT`, while other connections do the work. The work connections' transactions are then separate from the lock holder's.

### DDL with type and index control

Through `mssql_exec`: any T-SQL DDL, so `varchar(50) NOT NULL`, `IDENTITY`, defaults, named constraints, clustered and nonclustered indexes, partition schemes. The user docs direct you there "for SQL Server-specific features (IDENTITY, constraints, defaults)" and for all index operations (`website/…/writing/ddl.md`). The extension's own tests create tables this way, for example `CREATE TABLE dbo.ClientNetBig (id INT NOT NULL PRIMARY KEY, s NVARCHAR(32) NOT NULL)`. Inside a DuckDB transaction it rolls back with it ("DDL sent through `mssql_exec()` has always run on the pinned connection and rolls back", `docs/transactions.md`).

Through DuckDB-syntax `CREATE TABLE attached.schema.t (…)`, partial control:

- **Sized strings: yes.** `MSSQL_VARCHAR(n [, 'collation'])` and `MSSQL_NVARCHAR(n)` produce `varchar(n)` / `nvarchar(n)`. A `MSSQL_VARCHAR` column gets a UTF-8 collation, `Latin1_General_100_BIN2_UTF8` by default, which is binary and case-sensitive (`website/…/writing/table-options.md`). A plain `VARCHAR` is `nvarchar(max)`.
- **Primary key: yes**, emitted as an unnamed `PRIMARY KEY (…)` (`mssql_ddl_translator.cpp:196-230`).
- **Clustered index: yes**, `WITH (clustered_index = 'col, …')`, plus `table_kind = 'columnstore'` and `data_compression` (`src/catalog/mssql_table_options.cpp`).
- **`NOT NULL`: not emitted.** The column builder writes name and type only, with the comment "let SQL Server use its defaults" (`mssql_ddl_translator.cpp:133-148`), and the constraint loop handles nothing but primary keys. `ALTER TABLE … SET NOT NULL` exists as a separate statement. This is read from the translator, not observed.
- **`CREATE INDEX`, `CREATE VIEW`: refused** with a message pointing at `mssql_exec()` (`src/catalog/mssql_schema_entry.cpp:287-300`).
- **Not transactional**, as above.

After DDL through `mssql_exec`, the extension's metadata cache is not invalidated by default. Call `mssql_invalidate_cache(catalog [, schema [, table]])` or set `mssql_exec_invalidate_cache = true`, or a following `COPY`/`INSERT` by catalog name may see a stale table definition (`ddl.md`, closing note). Inside a transaction, the transaction's own lookups stop trusting the shared cache after such DDL either way (`mssql_functions.cpp:1697-1710`).

For scoot: generate the typed `CREATE TABLE` as T-SQL and send it with `mssql_exec`. The DuckDB-syntax route cannot state `NOT NULL` and escapes the transaction.

### `MERGE`

Two supported routes.

- **DuckDB `MERGE INTO attached.schema.t USING …`.** Always executed by SQL Server as one T-SQL `MERGE`, never row by row on the client. With a source in the same database it is sent whole. With any other source (a DuckDB table, a file) the source rows are bulk-loaded into a session `#src_<uuid>` table on the statement's connection and one `MERGE … USING #src` runs. It joins the transaction. It is refused, with nothing sent, for shapes T-SQL lacks: `RETURNING`, a subquery in a condition or value, an insert naming the identity column, more `WHEN` clauses than T-SQL allows, a string function over the target (`website/…/writing/dml.md`, "MERGE INTO" and "Refused by name").
- **T-SQL `MERGE` through `mssql_exec`** between a staging table and the target, both already on the server. No restrictions from the extension; the return value is the row count.

Scoot's design writes a staging table first, so the second route is the natural one and avoids the refusal list.

### Rename and partition switch

`ALTER TABLE attached.schema.old RENAME TO new` translates to `EXEC sp_rename N'[schema].[old]', N'new'` (`mssql_ddl_translator.cpp:240-249`), but as catalog DDL it runs outside the transaction. For a swap that must be atomic with the state update, send `EXEC sp_rename …` through `mssql_exec` inside the transaction. The extension's tests call `sp_rename` through `mssql_exec` (`test/sql/query/mssql_scan_describe_cache.test:83`), and its DDL detector recognises it for cache invalidation.

`ALTER TABLE … SWITCH PARTITION` appears nowhere in the extension's source, tests or docs. It is plain T-SQL and would go through `mssql_exec` like any other statement. The extension does read partitioned tables through the catalog (`test/sql/catalog/partitioned_table.test`). Verdict: expected to work by passthrough, unproven.

### Error detail

- **`mssql_exec`:** `Invalid Input Error: MSSQL execution error: SQL Server error <number>: <message>` (`mssql_functions.cpp:1684-1686`; `mssql_simple_query.hpp:68-73`). Only the **first** error token of the batch is kept, on the stated ground that later ones follow from it (`mssql_simple_query.cpp:320-332`). Severity, state, line number, procedure name and server name are parsed into `TdsError` (`src/include/tds/tds_token_parser.hpp:19-27`) and not surfaced.
- **`mssql_scan`:** `SQL Server error [<number>, severity <n>]: <message>`; severity 20 and above is raised as an IO error (`mssql_result_stream.cpp:205-224`).
- **Catalog DDL:** `MSSQL DDL error: SQL Server error <number>: <message>`.
- **Timeout:** `Query timeout`, after the extension cancels the statement with a TDS ATTENTION (`mssql_simple_query.cpp:181-234`).

The error number is in the text, so scoot can match on it (1205 deadlock, 2627 duplicate key, 50000 for its own `THROW`). It arrives as a string to parse, not as a structured field.

### Timeouts

`mssql_query_timeout` (default 30 s, 0 = none) applies to `mssql_exec` and to scans (`mssql_functions.cpp:1657-1668`; `settings.md`). A swap, a large `MERGE` through `mssql_exec`, or `sp_getapplock` with a long `@LockTimeout` will be cancelled at 30 s unless scoot raises it. `mssql_acquire_timeout` (30 s) is the wait for a pooled connection.

### Authentication

| Method | How | Notes |
|---|---|---|
| SQL login | connection string or `CREATE SECRET (TYPE mssql, …)` | |
| Kerberos (POSIX) | `Trusted_Connection=yes` or `authenticator=krb5` | Ticket cache from `kinit` on Linux and macOS. Keytab, and user + password + realm (secret only), are Linux only |
| Windows SSPI | `Trusted_Connection=yes` or `authenticator=winsspi` | Current Windows logon session, Negotiate package; falls back to NTLM when no KDC is reachable |
| Entra ID | Azure secret | Service principal, Azure CLI, environment variables, device code, manual access token |

Sources: `website/…/connection/index.md` "Integrated Authentication", `connection/kerberos.md`, `connection/azure.md`; `src/tds/auth/`. TLS verifies the server certificate by default. There is no NTLM-with-password login from Linux; a domain account from Linux means Kerberos. `Application Name` can be set and shows in `sys.dm_exec_sessions.program_name`.

### Maturity

- README: "**Experimental**: This extension is under active development. APIs and behavior may change between releases."
- Community descriptor: "The extension is experimental and may not cover all edge cases."
- Version 0.3.0. The `mssql_dml()` function is documented as internal with "no compatibility promise", and two settings are marked deprecated for removal "in the next release".
- Against that: the transaction layer has seventeen SQL test files under `test/sql/transaction/`, and the docs record measured behaviour and issue numbers for most edge cases cited here.

## What this means for scoot's design

Scoot's step 6 (README section 5.4), "swap or merge into the target, and update watermarks and fingerprints, in one transaction", has two workable shapes.

**A. A DuckDB transaction.** On one DuckDB connection:

```sql
BEGIN;
SELECT mssql_exec('tgt', '<sp_getapplock, Transaction owner, THROW if not granted>');
COPY staged TO 'tgt.stg.t' (FORMAT 'bcp', CREATE_TABLE false);   -- optional here; one writer
SELECT mssql_exec('tgt', '<swap or MERGE>');
SELECT mssql_exec_params('tgt', '<update _scoot state>', {...});
COMMIT;
```

Everything is on one session and one server transaction. The cost: a bulk load placed inside it runs with a single writer and holds the transaction open for its duration.

**B. One T-SQL batch.** Bulk-load the staging table in autocommit with parallel writers, then send lock, swap or merge, and state update as a single `mssql_exec` batch that opens and commits its own transaction with `SET XACT_ABORT ON`. One round trip, one session by construction, no dependence on pinning. The lock then covers only the swap, not the load.

Either way the typed `CREATE TABLE` goes through `mssql_exec`, followed by `mssql_invalidate_cache`.

In Go, a DuckDB transaction must stay on one DuckDB connection, so shape A needs a dedicated `*sql.Conn` (or `sql.Tx`) rather than calls on the pooled `*sql.DB`. That is a property of `database/sql`, not of the extension.

## Not verified

- **Nothing was executed.** Every verdict is from reading source, tests and docs at the pinned commit.
- **`sp_getapplock` and partition switch** have no test or mention in the extension. Supported by inference from passthrough plus pinning.
- **Whether `RESET_CONNECTION` releases a session-owned application lock** was not established. It does not matter if scoot uses transaction-owned locks as recommended.
- **`NOT NULL` being dropped from DuckDB-syntax `CREATE TABLE`** is read from the translator. No test was found that asserts it either way.
- **What DuckDB does to an explicit transaction after a statement in it fails** (whether it must be rolled back before anything else runs) is DuckDB core behaviour and was not checked here. Scoot should assume a failed statement ends the transaction.
- **A long-idle pinned connection** (the lock-holder pattern): the pool pings and evicts idle pooled connections, but no keepalive for a pinned, idle one was looked for.
- **SQL Server version specifics** (2019 in particular) were not checked; nothing found is version-dependent apart from Fabric and Synapse exclusions, which do not apply.
- **`mssql_exec` batches containing `GO`** or other client-side batch separators: not looked at. `GO` is not T-SQL and should not be sent.

A short live spike would close the first, fourth and fifth items: take a transaction-owned applock through `mssql_exec` on one DuckDB connection and show a second is refused; run create-typed-table, bulk load, `sp_rename` swap and a state update in one transaction and roll it back; force an error mid-transaction and observe the state of both sides.
