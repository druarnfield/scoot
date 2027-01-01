# Scoot recognises a driver's error by its code and words it itself

Once Oracle and SQL Server are reached through `sijms/go-ora` and `microsoft/go-mssqldb`, a failure arrives as a typed Go error: an Oracle error with its code and the server's message, a SQL Server error with its number, state, severity, line and procedure, or one of Go's own network errors. Scoot recognises a failure from that type and code and never from text, and writes the message itself from the error's fields. The error codes in scoot's JSON are the contract; the text of a message is not, and may change.

The alternative was to relay each driver's own text, as scoot relayed the extensions'. It was turned down because the drivers' text is poor in the places an operator most needs it. go-ora ends every server error with a character position that counts into SQL scoot generated or wrapped, and is 0 at login. It replaces a lost session's error with `driver: bad connection`, which has no code. A port that answers but is not the server gives the one word `EOF` from both drivers. Scoot knows the host, the port, the source object and how many rows had arrived, and says them, as it already does for an SSAS source.

## Consequences

- **A refused login is a short list of codes, and anything else that stops a connection is "could not connect".** Oracle: 1017, 28000, 28001 and 1045. SQL Server: 18456. A code missing from the list is tried again for each pipeline, which is what happened before the list existed, so a short list is never worse; a code is added when a test has shown it.
- **Oracle and SQL Server sources remember a refused login for the run, each from its cutover,** as only an SSAS source did (ADR 0012). The pipelines that read the source afterwards fail with the same error and do not connect, so a wrong password is one bad login.
- **Nothing is retried for Oracle or SQL Server, as before.** Every login and statement goes on a pinned connection, because `database/sql` resends a statement on another connection of a pool after `driver: bad connection`, and a login sent twice is how an account is locked.
- **A missing source object is still found by the catalog read,** and worded by scoot. Oracle's 942 and SQL Server's 208 from an author's query stay the server's message: 942 does not name the object.
- **A server error keeps its code in the text.** An Oracle message is the server's, without the position. A SQL Server message is followed by its number and state, and its procedure and line when it has them. The words the extensions put in front (`MSSQL connection validation failed`, `Invalid Error`) are gone, and anything matching on them breaks.
- **When a SQL Server reply has several errors, the number kept is the first of severity 11 or higher,** and the message has every error in the order sent. The driver's own number is the last. SQL Server sends the cause first. A lock timeout is looked for among all of them.
- **No error holds a cell's value, a statement or a password.** A value scoot's own Oracle decoders cannot read fails the extract naming the column and the row. A value scoot's bulk encoder cannot send fails the load as a fault in scoot, since the check before writing (ADR 0002) should have stopped it.
- **Any error from a read whose context is cancelled is the cancel** (ADR 0012). Oracle's 1013 with the context live is a failed extract: someone cancelled the statement on the server.
- **`doctor`, `plan` and a run say the same thing for the same failure,** because each source kind recognises and words its errors in one place. The SQL Server instance a run writes to is treated as a SQL Server source is.
- **No JSON field is added.** `sql_error_number` is filled from a SQL Server error only; an Oracle code is in the message. A field for it is a later option.
- **A certificate refusal is the one failure matched on text** (ADR 0014), because go-mssqldb gives it no type.
- **The drivers are given their settings as a value, never as a connection URL,** so no error can repeat a password in an escaped form that redaction by value would miss (ADR 0006).
- Tested on Oracle XE 21 and SQL Server 2019 with throwaway probes: the codes above, the network errors, an error while fetching and a killed session. The Oracle codes were verified on a 19c. Not tested: SQL Server's locked and expired logins (18486, 18487, 18488), a table the account has no privilege on, and a server whose messages are not in English.

## Amendment: Oracle 12660

*Added 22 December 2026, decided with the owner (#202, the Go drivers spec #209, section 5).*

- **ORA-12660 is "could not connect".** It is the server refusing the native encryption or integrity level asked for. Scoot words it with the two keys in force, `native_encryption` and `data_integrity` (ADR 0017), so the author sees which setting met the refusal. It is not a refused login and is not remembered for the run.
- **go-ora returns it because scoot's copy is changed to** (ADR 0019's amendment, the eighth change). As upstream has it the driver reported ORA-00001 for a refused level, a code that names a unique constraint and could only have been matched by text.


## Amendment: a handshake the server ended is matched on text too

*Added 23 December 2026, from the final review of the Go drivers branch (#209). The consequence "a certificate refusal is the one failure matched on text" is no longer true; this says what else is, and how far.*

- **A TLS handshake the SQL Server ended is the second failure matched on text,** because go-mssqldb gives it no type either: it wraps whatever the handshake met in the text `TLS Handshake failed: ` and nothing else. Scoot reads it in one place, `handshakeRefused` (`internal/mssql/encryption.go`). The certificate refusal it stands beside is matched on the same words with `x509:` after them, and a certificate that is not the one `server_certificate` names on the same words with the driver's own sentence for that.
- **Its bounds.** It is looked for only while connecting, and only after the driver's types, a server error, the certificate refusals, a failed lookup and a login that timed out have been ruled out. The text after `TLS Handshake failed: ` is quoted, not matched. A reason that holds `i/o timeout` is a server that went silent, not one that refused, and is left to the plain "could not connect". It is worded only when the setting in force accounts for it (`encrypt: disable` beside a server that forces encryption, `encrypt: strict`, or a `tls_min` above 1.0), since those servers all end the handshake alike; otherwise the failure is the plain "could not connect" with the driver's text.
- **What breaks it.** A go-mssqldb whose text changes there. Scoot's copy is held as a directory (ADR 0019), so the text changes only when scoot moves the driver, and the tests of each wording (`internal/mssql/error_test.go` and the encryption tests against the compose servers) fail then.

## Amendment: a server's message is passed on as the server sent it

*Added 23 December 2026, decided with the owner before the Go drivers branch (#209) merged.*

- **Scoot adds no cell value to an error, and takes none out of the server's message.** The spec asked for both "the server's own message" and "no cell value in an error". Two of SQL Server's own messages quote part of a value: error 245, a failed conversion, and error 2628, a value too long for its column. Scoot passes both on whole, as the `mssql` extension's text did.
- **Why.** The quoted value is what whoever mends the pipeline needs, and taking it out would mean matching a server's message on text for two error numbers, which this ADR keeps to a minimum.
- **The consequence.** A run's error text, and so its log and the row in the state schema, can hold part of a cell value when the server put it there. `docs/reference/operating-a-sqlserver-source.md` says so. Scoot's own refusals, a decoder's or the encoder's, still name the column and the kind of fault and never the value.
- **Two more quote a key's values** (added 29 December 2026): error 2627, a duplicate key under a unique constraint, and error 2601, the same under a unique index. Scoot puts neither on a target; somebody else may. They are passed on and recorded whole like the other two, which `TestSQLServersMessageOfADuplicateKeyIsRecordedAsItWasSent` holds. The ruling is unchanged.
- **`godebug x509negativeserial=1` stays in `go.mod`,** decided the same day: a SQL Server 2017 whose self-made certificate has a negative serial number is reached as it was through the extension.

## Amendment: the driver's reason for a lost connection goes to the debug log

*Added 26 December 2026, decided with the owner (#312).*

- **A connection lost under a statement is still worded by scoot, without the driver's reason,** for the reasons above. The reason is now written to the debug log, in a line that ends `the driver's reason:` and the driver's text. Before, it was kept nowhere, and a load that lost its connection once could not be explained.
- **Oracle and SQL Server alike,** the control transaction's keep-alive included. An SSAS source's error already gives it.
- **At `debug` only,** where the SQL statements are too. Passwords are redacted there as everywhere.

## Amendment: what a file source matches on text

*Added 28 December 2026, decided with the owner (#394).*

The libraries that reach and read data files give four failures no exported type and no code, so scoot matches each on a part of its text:

| Text | From | What rests on it | Held by |
|---|---|---|---|
| `unable to authenticate` | Go's SSH library, for an `sftp` source | That a login was refused, and so is not asked again in the run. Unrecognised, a wrong password would be sent once for each attempt and each pipeline, which can lock the account | `TestALoginTheSSHLibrarySaysWasRefusedIsRecognisedByItsText` |
| `checksum did not match` | The AWS SDK, for an `s3` source | That a fetch whose bytes are not the ones the store has a checksum of is tried again | `TestTheSDKsChecksumFailureIsRecognisedByItsText` |
| `TLS handshake timeout` | Go's HTTP client, for an `s3` source | The message alone: that the store did not answer in time | `TestTheHTTPClientsHandshakeTimeoutIsRecognisedByItsText` |
| `Unsupported converted type (20)` | DuckDB, for a Parquet file | The message alone: that the file has a BSON column | `TestAFileWithABSONColumnFailsByName` |

- **Its bounds.** Each is looked for in one place, and the rest of the text is quoted or left out, never read. No failure passes for a success by one of them.
- **What breaks one** is a library that words it another way. These are ordinary modules and not copies held in the repo (ADR 0019), so any upgrade may. Each test has the library itself produce the failure, with no server but one in the test's own process, and fails where scoot no longer recognises it.
- **No other place may match on an error's text.** `TestNoFailureIsRecognisedByItsTextOutsideTheNamedPlaces` walks the source and holds a list of the places that do, these, the SQL Server ones above, and two marks of scoot's own, which its conversion of an Oracle and of an SSAS value puts into an error and reads back out of what DuckDB wraps it in. One text on the list is held less well: `failed to parse certificate`, the SQL Server driver's, by a test that supplies the text and not by the driver. A new one needs a line there, a test of its kind and a line here.

## Amendment: SQL Server's 18452 is a refused login

*Added 1 January 2027, decided with the owner (#519).*

- **SQL Server's list is 18456 and 18452.** 18452 is its answer to a Windows account it could not check, a wrong password among the reasons.
