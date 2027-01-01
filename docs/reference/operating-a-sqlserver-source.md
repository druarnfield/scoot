# Operating a SQL Server source

For the operator: what scoot sets on every connection to a SQL Server source, and what to expect of its errors, logins, cancels and speed.

Scoot reads a SQL Server source through a Go driver built into the binary.

What scoot sets on every connection to a SQL Server source, none of it a setting of yours but the encryption:

- The whole session is encrypted and the certificate is checked, unless [the encryption keys](sqlserver-encryption.md) say otherwise.
- Packets are 16 K.
- No connection timeout: a read has no time limit.
- One connection for each pipeline run, opened fresh and never reused after an extract, a cancel or an error.

What to expect:

- **Errors.** A failed connect, extract or metadata read carries the server's message, followed by `(SQL Server error N, state S)`, with the procedure and line when the error came from one; a reply with several errors gives every message in the order sent.
- A failure to connect names the host and the port.
- Scoot adds no statement, password or cell value.
- The words the extension put in front (`MSSQL connection validation failed:`, `Authentication failed for user`, `Invalid Error:`) are gone from a source's errors: match on the error code, never on the text.
- SQL Server's message is passed on as sent, and two of its messages quote part of a cell value: error 245 (a failed conversion) and error 2628 (a value too long for its column). Two more quote a key's values, where somebody has put a unique constraint (2627) or a unique index (2601) on a target. An error text, a log line or the run's row in the state schema can therefore hold part of a value.
- **A refused login** is SQL Server's error 18456 or 18452. The second is its answer to a Windows account it could not check, for any of the reasons in [The environment's connections](environment-connections.md). Either is remembered for the run: scoot does not try that source's login again for another pipeline, so a wrong password is one bad login.
- Every other failure to connect says "could not connect", a database that cannot be opened and a locked or expired login (18486, 18487, 18488, not tested) included, and is tried again for each pipeline.
- Nothing is retried within a pipeline run.
- **A column scoot cannot read** (a `sql_variant`, a CLR type such as `geography`, or a `char`, `varchar` or `text` column of a query in a collation that is not `_UTF8`) is refused by `plan` and `run` by its name before a row is read, as before.
- **Cancel.** A cancelled run returns promptly, whether SQL Server was still working on the statement, sending rows, or no longer answering: the driver tells the server to stop, and scoot closes the connection when the server does not confirm it within 2 seconds.
- **A lost connection** fails the extract, saying how many rows had arrived.
- A connection to the environment that is lost fails the load or the apply.
- The message does not say why the connection went: run with `--log-level debug`, and the log has the driver's own reason, for Oracle too.
- **Speed.** An extract is one statement on one connection, read in one stream.
- The build is held to 1.25 times the time the `mssql` extension took on the same table, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested in part: [what is tested](what-is-tested.md#operating-a-sql-server-source).
