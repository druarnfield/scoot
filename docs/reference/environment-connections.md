# The environment's connections

For the operator: what scoot sets on its connections to the environment's SQL Server, what to expect of them, and how to verify TCP Keep Alive.

Scoot reaches the environment's SQL Server through the Go driver a [SQL Server source](operating-a-sqlserver-source.md) is read through, for everything: the lock, the control transaction that changes a target, the reads of what a target is, the state schema, the creation of a load table and the load into it.

What scoot sets, none of it a setting of yours but the encryption:

- The login is the environment's `user` and `password`. Under `authentication: windows` it is the Windows account scoot is running as, on every connection, and scoot gives the driver no user and no password: [How scoot logs in](project-file.md#how-scoot-logs-in). Windows chooses between Kerberos and NTLM, and scoot names the server to it as `MSSQLSvc/<host>:<port>`.
- The whole session is encrypted and the certificate is checked, unless [the encryption keys](sqlserver-encryption.md) say otherwise.
- Packets are 16 K.
- No connection timeout is set.
- One pool of connections for the environment.
- A statement runs on one connection and is sent once: nothing is sent again on another.
- The run lock and each pipeline run's control transaction each hold one connection of their own for as long as they last. Both are application locks (`sp_getapplock`) owned by a transaction, so SQL Server frees them when the transaction or the connection ends.
- `SET XACT_ABORT ON` is the first statement of the control transaction, before the lock: any error in it rolls the whole transaction back on the server.
- A load uses one connection for each 100,000 rows of the extract, up to `load_connections`. Each is one atomic bulk copy (`INSERT BULK` with `TABLOCK`, `KEEP_NULLS`, `CHECK_CONSTRAINTS` and `FIRE_TRIGGERS`) into the load table. The rows the server counts across them must equal the extract's.
- An empty extract sends no copy.

What to expect:

- **Cancel.** A cancelled run stops a statement that is waiting, for a lock or for a reader of the target, as promptly as one that is working: the driver tells the server to stop, and the server rolls the control transaction back and frees its lock. A load in progress stops too.
- **A commit or rollback the server does not answer** within 10 seconds, or within half a second of a cancel, ends with scoot closing the connection, at which the server rolls back whatever was open. After a commit that ended so, the pipeline run's row is read again to find out whether it landed, as after any commit that returns an error (`outcome_unknown` when that cannot be read).
- **What a target is can be held by another run.** SQL Server keeps the columns, indexes and row counts of all tables of a database together, and another run's swap of any of them holds that for the moment it lasts. A run or a `plan` that reads its target waits for it for `lock_wait_seconds`, at least 5 seconds, and then the pipeline run fails with `lock_timeout`, nothing changed, or `plan` ends with exit code 2. A lock of any other session that a run waits for longer than that, a long read of the target among them, fails the pipeline run with `lock_timeout` too.
- **A first run can wait for more than its own table.** The new table is given its name in the apply, and SQL Server lets that wait for another run's swap in the same database. It also prepares the statement once for each database, about half a second, for one session of the whole server at a time. With the default of 60 seconds that is not noticed; with a `lock_wait_seconds` of 1 or 2 a first run may fail with `lock_timeout`, and the next run loads it.
- **The wait for a lock is counted by the server, and SQL Server 2019 on Linux can count it short.** `lock_wait_seconds` is handed to SQL Server, which counts the wait by its own timer. On some hosts SQL Server 2019 on Linux runs that timer fast, and a wait then ends early, by as much as the same ratio. Measured in December 2026 with build 15.0.4520.7 (CU32-GDR) in a container, on 45 GitHub-hosted runners, all of one kernel and image: on 42 the timer was right, and on the others it ran at 1.08, 1.47 and 1.5 times the speed of the server's own wall clock. At 1.5 times a wait of 60 seconds was given up after 40. A SQL Server 2017 beside it on the same host counted exactly. A fast timer was not shown outside a container. To check a server, run `SELECT ms_ticks, SYSUTCDATETIME() AS at FROM sys.dm_os_sys_info` twice, some seconds apart: `ms_ticks` advances by 1,000 for each second between the two values of `at` on a server that counts rightly. On one where it advances faster, raise `lock_wait_seconds` by the same ratio.
- **A load that fails or is cancelled** leaves the target untouched and at most a load table, which scoot tries to drop.
- The first failure stops the other load connections.
- **Errors.** As for a SQL Server source: the server's message, then `(SQL Server error N, state S)`, with procedure and line when there are any.
- **A login that fails under Windows authentication** names the account Windows reports for the process, before the server's message: `the SQL Server at <host>:<port> refused the login of the Windows account <account>` for error 18456, and `could not connect to the SQL Server at <host>:<port> as the Windows account <account>` for any other error of the login. A binary that is not the Windows one fails before it dials, with `Windows authentication needs the Windows binary, scoot.exe`.
- `sql_error_number` is the first error of the reply of severity 11 or higher.
- `lock_timeout` is SQL Server's error 1222 anywhere in the reply.
- **A refused TLS version can end someone else's session, on SQL Server 2019 on Linux.** When any client, scoot or not, asks for a TLS version the server does not have, the server refuses it, and may then end a healthy encrypted session at some later moment. A load it hits fails with `the connection to the SQL Server at … was lost`, the target is untouched, and the next run loads it. The server's error log then has error 4014 with `input error: -2146893052`. If you see it, look for a client, or a security scanner, that offers only TLS versions the server lacks. Seen with CU32 on Linux; not tried on Windows or on another version.
- **A failed load** is `load_failed`, and its message starts `the load into <table> failed:`, naming the load table, followed by the first error only.
- **A value scoot cannot send** is a `load_failed` that calls itself a fault in scoot and names the column and the kind of value: the check before writing should have stopped it. Please report it, with the target column's type.
- **Speed.** The build is held to 1.25 times the time the `mssql` extension took to load the same table over the same number of connections, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested in part: [what is tested](what-is-tested.md#the-environments-connections).

## Verifying TCP Keep Alive

A run holds one connection (its run lock) for its whole length, and each pipeline run holds another while it waits. Both hold an application lock in an open transaction and are otherwise idle. Two things keep firewall and NAT state alive on them: TCP Keep Alive, which scoot turns on at its own end at 30 seconds and SQL Server has on at its default of 30 seconds, and a trivial statement scoot sends on each about once a minute. The statement stays until a lock held for an hour against a server on another machine has been seen to survive without it; that hold has passed over loopback only. To verify the keep-alive, capture traffic on the scoot host while a run waits (for example `tcpdump -n port 1433` filtered to the server; on Windows, `pktmon` or Wireshark) and confirm a small packet crosses about every 30 seconds on an otherwise idle connection; check too that no firewall on the path has an idle timeout shorter than that. A run that holds its lock for hours, over a real network, has not been tested. A dropped connection already stops the run cleanly at its next pipeline, and a run-key retry redoes what is left.
