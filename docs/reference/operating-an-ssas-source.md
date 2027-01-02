# Operating an SSAS source

For the operator: the time limit, the retries, the log lines, the failures and the trace of an SSAS source.

- **Time limit.** `time_limit_minutes` (default 30 minutes, on the source or the pipeline) bounds each statement from the moment it is sent until its last row is read, including time spent waiting on DuckDB. It applies to each chunk's statement, to `plan`'s statement and to a values statement. Reaching it closes that connection's socket; nothing is sent to the server, so the query may keep running there.
- **Retries.** A chunk, or an unchunked extract, is read in up to three attempts, each on a new connection with no wait between attempts.
- Only a connection failure and a lock conflict from a processing commit (`0xC11C0009`) are retried.
- A refused login, a bad response, any other server error (permission errors included), a cancel and the time limit are never retried, and a values statement is tried once.
- A login the source refuses is tried once in a run: the pipelines that read the same source after it fail with the same error and do not connect, so a wrong password is one bad login and does not lock the account.
- A source that could not be reached is tried again for each pipeline.
- When a chunk's attempts are spent, the chunks in flight are cancelled and the extract fails naming the chunk value.
- **Log lines.** Each finished chunk logs `chunk_finished` (its value, rows and seconds).
- Each failed attempt that will be retried logs `attempt_retried`, a warning with that attempt's cause.
- **A failed extract** is `extract_failed`. Its error carries the chunk value, the server's code in hex and its message, how many rows had arrived for a late error, the host and port and "after 3 attempts" for a connection failure, and the account and a hint for a refused login. For `0xC1180001` it says the database does not exist or the account has no role on it. It never holds the statement, a cell's value or the password.
- The server's message and a chunk value can hold real model names, so never paste scoot's output into the tracker.
- **`doctor`** reports one of five failures for an SSAS source, and a run that fails at the same step uses the same words: the SQL Server Browser on port 2382 cannot be reached ("cannot reach the SQL Server Browser"); the instance is unknown ("knows no Analysis Services instance named"); the instance is known but stopped ("is known to the SQL Server Browser but refused the connection"); the login is refused ("closed the connection during login"); the database cannot be opened ("could not be opened", code `0xC1180001`). It makes one attempt and retries nothing.
- **Compression.** Scoot asks the server to compress every reply, from the login on. There is no key for it, and scoot's own requests are never compressed.
- A server with compression switched off answers without it, and is read all the same. Nothing in a run's output says whether a reply came compressed.
- A compressed reply that cannot be decompressed fails the read as a bad response, naming the compression block by its number, and is not retried. A block that says it holds more than 16 MiB, or more than twice that compressed, is refused the same way.
- No key gets round such a failure, and the next run can be expected to fail as this one did. There are two ways out:
  - The server stops compressing. Its administrator sets `Network\Responses\EnableCompression` to 0 in `msmdsrv.ini` and restarts it. That is the server's setting, so it holds for every client.
  - You go back to a release up to 0.3, which does not ask for compression. An older release refuses a state schema that a newer one has migrated: [When a run and a migration meet](state-schema.md#when-a-run-and-a-migration-meet).
- Compressed replies were read from SSAS 2022 in both server modes. With compression switched off on the server, a trial build read one row from SSAS 2022 in each server mode, and scoot itself has read only a stand-in for the server: [what is tested](what-is-tested.md#an-ssas-source).
- **A reply that is too long before the first statement.** The replies to the login and to `BeginSession`, and the SQL Server Browser's, are each read up to 1 MiB of text, compressed or not. A longer one is refused as a bad response and is not retried. A statement's reply has no such limit. The errors say:
  - "the server's reply to the login is more than 1 MiB as text, and is not read"
  - "the server's reply to BeginSession is more than 1 MiB as text, and is not read"
  - "the SQL Server Browser's reply is more than 1 MiB as text, and is not read"
- **The trace.** `SCOOT_XMLA_TRACE=/path` appends the plaintext of everything sent to and received from the server to that file, for run, plan and doctor. A compressed reply is written as the text it decompresses to. A compression block that did not arrive whole, or that cannot be decompressed, is not in the file; for the second, the error gives its number. Scoot logs a warning at start: the file holds real names and data, including the statement and every cell. Never attach it to an issue. A file that cannot be opened fails the source. A slow disk slows the statement and counts against its time limit.
- **`plan` and a values statement.** A pipeline whose chunk values come from a values statement is not free for `plan`: it runs that statement to its end to get a first chunk value, under the time limit. The header of such a plan names the pipeline and says that no other source row was read, and the JSON document has `values_statement_ran: true` on it.
- **A pipeline run is retried whole.** There is no resume by chunk: a retry under a run key reads every chunk again.
