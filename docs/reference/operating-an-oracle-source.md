# Operating an Oracle source

For the operator: what scoot sets on every Oracle connection, and what to expect of its errors, logins, cancels and speed.

Scoot reads Oracle through a Go driver built into the binary.

What scoot sets on every Oracle connection, none of it a setting of yours but the encryption:

- The session time zone is `+00:00`.
- `FAST LOGIN` is off. The driver hangs connecting to a release 23 server with it on.
- `PREFETCH_ROWS` is 25,000, so Oracle sends that many rows for each round trip, and LOBs are read inline.

Encryption is yours to set: see [Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md).

What to expect:

- **Errors.** A failed connect, extract or metadata read carries the server's own code and message (`ORA-…`), the host and the port. Scoot adds no statement, password or cell value to it.
- An unconstrained `NUMBER` that does not fit `decimal(38,10)` fails the read with an error that names the column and not the value.
- **A refused login** is `ORA-01017`, `ORA-28000`, `ORA-28001` or `ORA-01045`. It is remembered for the run: scoot does not try that source's login again for another pipeline.
- Every other failure to connect says "could not connect". Nothing is retried.
- **A connect has 30 seconds:** reaching the server, the login and the two statements scoot sends before the first read, together. A server that has not answered by then is a failed connect, `could not connect to the Oracle server at <host>:<port>: the server did not answer within 30s`, whether nothing answers at the port or the server takes the connection and says nothing. It is not a setting. A read, once connected, has no time limit.
- **Cancel.** A cancelled run returns promptly, whether Oracle was still working on the statement, sending rows, or no longer answering.
- **Native network encryption does not work on an unpatched Oracle 19c.** Whichever side turns it on, over TCP or TCPS, the driver fails while connecting; scoot reports it as could not connect, and says so. TCPS to such a server that *requires* native encryption fails under every setting, with "the server closed the connection during the handshake". `data_integrity` on its own works.
- **Speed.** An extract is one statement on one connection, read in one stream.
- The build is held to 1.25 times the time the `oracle_scanner` extension took on the same table, measured on a CI runner. That is what the build is held to, not a promise for your tables.

Tested in part: [what is tested](what-is-tested.md#operating-an-oracle-source).

Text that is not valid in a UTF-8 database's character set, which a client that misstates its own character set can store, fails the read with an error that names the column. Scoot does not replace or drop the bytes.
