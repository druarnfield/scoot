# What SSAS sends when something fails: wire facts

Throwaway probe for map #96. The question: can a pure-Go XMLA client tell a connection failure from a statement failure by error code or element, without matching message text? Everything below was observed against the SSAS test VM (SQL Server 2022 Analysis Services: Tabular default instance with `awtab`, Multidimensional named instance with `awmd`). Each run is over the native TCP binding with NTLM sealing, using the same administrator account. Raw replies are in `logs/`. In those logs the host, the account, the password and the local address are replaced by `<scrubbed>`, and the `xmlns:ddlNNN` lists are left as sent.

"Observed" means it is in a log. "Inferred" is marked.

## Summary table

| # | Case | Mode | What arrived | Code (hex / decimal) | Message text | Socket after | Next statement |
|---|------|------|--------------|----------------------|--------------|--------------|----------------|
| 1a | made-up SessionId (random GUID) | Tab | `soap:Fault` | 0xC10C000A / 3238789130 | The '<id>' session ID cannot be found. Either the session does not exist or it has already expired. | open | works (real session id) |
| 1a | made-up SessionId | MD | `soap:Fault` | 0xC10C000A / 3238789130 | same, prefixed "XML for Analysis parser: " | open | works |
| 1b | EndSession, then reuse the id | Tab | EndSession: empty `ExecuteResponse`; reuse: `soap:Fault` | 0xC10C000A / 3238789130 | same as 1a | open | works (BeginSession) |
| 1b | same | MD | same | 0xC10C000A / 3238789130 | same as 1a, with the MD prefix | open | works |
| 1c | SessionId "not-a-guid" | Tab, MD | `soap:Fault` | 0xC10C000A / 3238789130 | same, quoting 'not-a-guid' | open | works |
| 2a | BeginSession and an unknown Catalog in one request | Tab, MD | `soap:Fault` **with a `soap:Header/Session SessionId=...`** | 0xC1180001 / 3239575553 | Either the user, '<account>', does not have access to the 'nosuchdb' database, or the database does not exist. | open | works. The session returned with the fault also works, with a good Catalog |
| 2b | existing session, unknown Catalog | Tab, MD | `soap:Fault` | 0xC1180001 / 3239575553 | same | open | works, same session |
| 2c | no session header, unknown Catalog | Tab, MD | `soap:Fault` | 0xC1180001 / 3239575553 | same | open | works |
| 3 | DAX unknown table | Tab, MD | `soap:Fault` + `Error/Location` | 0xC13A002D / 3241803821 | Query (1, 10) Failed to resolve name 'NoSuchTable'. It is not a valid table, variable, or function name. | open | works |
| 3 | DAX syntax error | Tab | `soap:Fault` + `Location` | 0xC10E0002 / 3238920194 | Query (1, 22) The syntax for ')' is incorrect. (...) | open | works |
| 3 | MDX syntax error | MD | `soap:Fault` + `Location` | 0xC10E0002 / 3238920194 | Query (1, 46) Parser: The syntax for 'ON' is incorrect. (...) | open | works |
| 3 | MDX unknown cube | MD | `soap:Fault`, no `Location` | 0xC10A0004 / 3238658052 | The No Such Cube cube does not exist. | open | works |
| 3 | DAX error after 199,998 rows | Tab | rows, then `<Exception/>` + `<Messages><Error>` + `Location` inside `root`, closed normally | 0xC13A0162 / 3241804130 | Query (1, 74) boom at the end | open | works |
| 4a | Cancel from B while A computes (table-backed DAX) | Tab | `soap:Fault`, 3 s in, 10 ms after B's Cancel | 0xC11C000A / 3239837706 | The operation was cancelled by the user. | open | **fails**: first retry in the same session gets the same 0xC11C000A fault; the next gets 0xC10C000A (session gone). A BeginSession or no-session statement works |
| 4a | same, pure formula-engine loop (`SUMX` over `CROSSJOIN(GENERATESERIES(1,40000)...)`) | Tab | **nothing**: B's Cancel acknowledged, A received no byte for 40 s (one earlier run: ~300 s) | none | none | open, mid-response | unusable: the reply never ended |
| 4a | Cancel from B while A computes (MDX `COUNT(CROSSJOIN(...))`) | MD | **not a fault**: `ExecuteResponse` with the rowset schema, then `<Exception/>` + `<Messages>` with **two** `Error`s | 0xC11C000A / 3239837706, then 0xC1000007 / 3238002695 | "Server: The operation was cancelled by the user." / "Internal error: The operation terminated unsuccessfully." | open | fails in the old session (first 0xC11C000A fault, then 0xC10C000A). A new session works |
| 4b | Cancel while A's stream is paused at 64 KB (3M-row DAX) | Tab | **all 3,000,000 rows**, then `<Exception/>` + `<Messages><Error>` | 0xC11C000A / 3239837706 | The operation was cancelled by the user. | open | fails in the old session (0xC11C000A fault, then 0xC10C000A). A new session works |
| 4b | same (370k-row MDX) | MD | 1,279 rows, then `<Exception/>` + `<Messages><Error>` | 0xC11C000A / 3239837706 | Server: The operation was cancelled by the user. | open | fails in the old session: 0xC10C000A straight away. A new session works |
| 5 | TMSL `refresh full` of `awtab` | Tab | `soap:Fault` to the refreshing connection, with ten `Error`s | faultcode 0xC1120088 / 3239182472; details alternate 0xC1180020 / 3239575584 and 0xC1120088 | "A connection could not be made to the data source with the Name of 'Adventure Works DB from SQL'." / "...contains an ImpersonationMode that is not supported for processing operations." | open | works. The full refresh cannot run on this VM (no data source) |
| 5 | `refresh calculate` while A streams and reads at full speed | Tab | to A: **all 3,000,000 rows**, then `<Exception/>` + `<Messages><Error>`. The refresh returned only after A's stream ended (92 s) | 0xC11C0009 / 3239837705 | " The operation was cancelled because of locking conflicts." (leading space as sent) | open | **works in the same session** |
| 5 | `refresh calculate` while A's stream is paused (server blocked on send) | Tab | to A: **TCP reset** mid-stream, after 494 KB, when the refresh committed at 60 s. No XML error | none. Go: `read: connection reset by peer`, `errors.Is(err, syscall.ECONNRESET)` | none | closed (later reads: `io.EOF`; writes: `broken pipe`) | impossible |
| 5 | `refresh calculate` while A sends medium queries back to back | Tab | nothing unusual: the refresh (0.7 s) waited for A's query and committed; both of A's queries succeeded | none | none | open | works |
| 6 | wrong password | Tab | no reply to AUTHENTICATE; the server resets | none. Go: `reading DIME header: read tcp ...: read: connection reset by peer`; `errors.Is(ECONNRESET)=true`, `errors.Is(io.EOF)=false` | none | closed (the next read is `io.EOF`) | impossible |
| 6 | unknown user | Tab | identical to the wrong password | identical | none | closed | impossible |
| 7 | DISCOVER_INSTANCES for an unknown instance on 2382 (sent in the clear) | lookup | `DiscoverResponse` with a rowset schema and **zero rows**, no fault | none | none | open | n/a. The known instance gets one row |
| 8 | `Messages` holding only a `Warning` | | skipped: no cheap way to provoke one | | | | |

Only the Tabular account was tried for case 6 (one attempt each), to stay clear of account lockout. MD shares the same Windows authentication, so the same reset is expected there (inferred).

## The questions asked

**Is `faultcode` always `XMLAnalysisError.0x<8 lowercase hex>`?** Yes, in every `soap:Fault` seen (28 over both modes). Faults never carry a `faultactor`. `detail` holds one or more `Error` elements with exactly the attributes `ErrorCode` (unsigned decimal), `Description`, `Source="Microsoft Analysis Services"` and `HelpFile=""`. Some also have a child `Location` (in the engine namespace) with `Start/Line,Column`, `End/Line,Column`, `LineOffset` and `TextLength`. No fault carried a `Warning`.

**Does the hex equal `ErrorCode`?** Yes, when there is one `Error`. When there are several (the failed full refresh), `faultcode` and `faultstring` equal the **last** `Error`, not the first. A client that keys on `detail/Error[1]/@ErrorCode` gets 0xC1180020 for that refresh, while `faultcode` says 0xC1120088.

**Are the same failures the same codes on both modes?** Yes: session-not-found 0xC10C000A, unknown database 0xC1180001, syntax 0xC10E0002, DAX name resolution 0xC13A002D and user cancel 0xC11C000A are identical. Only the text differs: MD prefixes "XML for Analysis parser: " (session) and "Server: " (cancel).

**Is the made-up id the same code as the ended id?** Yes, 0xC10C000A for a random GUID, an ended session and a non-GUID string alike. The server does not tell "never existed" from "ended" from "malformed".

**Do the connection/session codes share a prefix distinct from the statement codes?** Not as one prefix. The codes fall into groups by their second byte (that byte reading as a facility is inferred, not documented here):

| High 16 bits | Seen for | Meaning for a client |
|---|---|---|
| 0xC10C | 000A session not found | the session is gone; the socket is fine |
| 0xC118 | 0001 database missing or no access; 0020 data-source impersonation | refused by permission or database |
| 0xC11C | 000A cancelled by user; 0009 cancelled by lock conflict | cancellation |
| 0xC10E | 0002 syntax error (DAX and MDX) | statement |
| 0xC13A | 002D unresolved name; 0162 DAX `ERROR()`; 0004 unknown column | statement (DAX semantics) |
| 0xC10A | 0004 cube does not exist | statement (MDX metadata) |
| 0xC112 | 0088 data source connection failed | processing |
| 0xC100 | 0007 internal error, operation terminated (after the MD cancel) | generic |

A refused login is not a code at all: it is a TCP reset with no reply.

## Observations that matter for the design

1. **Nothing that comes back as XML closes the socket.** Every fault and every late `Messages` error left the connection open and usable. The socket closed only twice: a refused login (reset before any reply), and a reader that had stopped reading when a refresh force-committed (reset mid-stream). So, observed here: transport error means the connection is dead; any XML error means it is alive. The SessionId may still be dead.
2. **Session validity is a separate axis from socket validity.** 0xC10C000A arrives on a healthy socket. After an external `Cancel` naming the SessionID, the session is destroyed. On Tabular the first retry in it gets 0xC11C000A again and the next gets 0xC10C000A; on MD the stream case went straight to 0xC10C000A. A client that pins a session must treat 0xC11C000A from an external cancel as "session lost". A lock-conflict cancel (0xC11C0009) left the session usable.
3. **Cancellation arrives in two shapes.** If the command had not begun its reply, Tabular sends a `soap:Fault`. Otherwise the error comes as an in-band `<Exception/><Messages>` at the end of the rowset. MD sent the in-band shape even for a cancel before any row: the schema, no rows, then two errors. A client must read both shapes, and the code is the same in each.
4. **"Cancelled" does not mean "rows stopped".** On Tabular, a cancel during streaming, and a lock-conflict cancel, both let **all 3,000,000 rows** through before the error. On MD the stream stopped after 1,279 rows. A sink that has taken rows must still treat the trailing error as a failure of the whole result.
5. **Cancel is not always honoured.** A pure formula-engine loop on Tabular (no storage-engine scans) ignored an acknowledged `Cancel` for at least 40 s and, in one run, about 300 s. The same Cancel against a table-backed query took effect in about 10 ms. A client cannot rely on server-side cancel to bound a query. Its own deadline, closing the socket, is the only hard stop. After the client hung up, `DISCOVER_SESSIONS` no longer listed the session.
6. **A fault can carry a session.** BeginSession together with an unknown Catalog returns a `soap:Header/Session` with a new SessionId *and* a fault. The session it names works. A client that ignores the header on a fault leaks that session until it times out.
7. **A forced commit against a blocked reader resets the socket** with no XML: Go sees `ECONNRESET` and nothing explains it. This is the one case where a "statement"-level event (a lock conflict) shows up as a connection failure (observed once, at 60 s; the server's ForceCommitTimeout setting was not read).
8. **A refused login is a reset after AUTHENTICATE**, with no XML: `read: connection reset by peer`, `errors.Is(err, syscall.ECONNRESET)`. It is not `io.EOF`; `io.EOF` appears only on a read after that. Wrong password and unknown user cannot be told apart.
9. **Old sessions linger.** Sessions from earlier probe connections that ended cleanly stayed in `DISCOVER_SESSIONS`, idle, after their sockets closed.

## Skipped

- Case 8 (`Messages` with only a `Warning`): no cheap way to provoke one is known.
- A real full refresh: the restored `awtab` points at a SQL source the VM does not have, so it fails at once (row 5, first line). `refresh calculate` was used instead: it needs no source, changes no definition and still takes the commit lock.
- "A query started just as the refresh commits": a calculate refresh takes 0.7 s and simply waited for A's queries, so there was no window to hit. Not reproduced.
- Login failures on MD: one attempt each on Tabular only.

## How to run

`./run.sh tab|md|lookup -case <session|catalog|statement|cancel|cancelstream|refresh|login|lookup|admin> [flags]`. It reads `~/ssas/connection.env` and prints nothing from it. `REFRESH_TYPE=calculate` and `-refreshvariant paused|reading|loop` select the refresh experiment. `-heavy` overrides the long query used by `-case cancel`. The table-backed one in row 4a was:

```
EVALUATE ROW("n", COUNTROWS(FILTER(CROSSJOIN('Internet Sales', 'Date'), 'Internet Sales'[Sales Amount] * 'Date'[Day Of Month] > 1e12)))
```
