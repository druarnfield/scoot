# Which of the fork's designs the Go XMLA client should not carry over

Research for issue #111 (map #96). Researched 2026-12-19.

**Question.** The Go XMLA client ports the fork's logic, but the fork inherited upstream's design, and upstream's parsing had real defects. Read the fork critically, the rowset parser and transport above all, and say which designs a fresh Go client should avoid or do differently, and which are worth keeping.

**What was read.** `druarnfield/xmla-extension`, branch `claude/chunked-execute` at `cdef5907bf7f`, cloned outside this repo. Every file under `src/xmla/`, `src/xmla_functions.cpp`, `src/xmla_connection.cpp`, the headers under `src/include/xmla/`, and `test/cpp/`. The fork's 12 commits on top of upstream `hugr-lab/xmla-extention` `main` (`8d3450266533`, merge base `c6112da659a7`), with `git show` on the three that fix defects: `3157422` (linear-time reads), `2d06379` (limits and timeout), `9e70fea` (errors inside a response). Scoot's `docs/project-foundations.md` section 3.4 and ADRs 0004 and 0009.

**How claims are labelled.**

- **[source]** read in the fork's code at `cdef5907bf7f`, with file and function.
- **[tested]** measured by the benchmark in [`fork-designs-to-avoid-bench/`](fork-designs-to-avoid-bench/) on the dev machine (Go 1.27.5, 16-core AMD EPYC, one goroutine, synthetic data).
- **[judgement]** my recommendation, not observed.

Nothing here was run against SSAS. No real server, database, cube, column or measure names appear; the benchmark's document is generated.

---

## 1. Answer

The defects upstream had, and the fork patched, share one root: **the response is a byte string that is copied, searched and re-sliced, not a stream that is read once.** The fork's fixes bound the damage (decode one DIME record at a time, feed the parser 64 KiB slices) without changing that shape, and the shape is still visible in every layer. Go's `io.Reader` composition removes it outright.

**Designs to avoid, most important first.**

1. **Whole-message buffering and reassembly.** The path `xmla_execute` uses reassembles the whole DIME message, unseals it into a second buffer, copies that into a `std::string`, then parses it into an in-memory row store. Go should stack `io.Reader`s (socket, `bufio`, DIME records, sealed frames, optional decompression, rowset decoder) and never hold a whole response.
2. **Fault detection by substring over the whole text, or over the first 64 KiB.** The whole-message path finds errors by `text.find("xml-analysis:exception")` and `text.find("Fault")`; the streaming cursor checks only the first 64 KiB, so an error that arrives after that point is missed there. Go should recognise `Fault`, `Exception` and `Messages/Error` **as elements, wherever they occur in the stream**, and fail the statement at the end even if rows were already yielded. ADR 0004's load table makes that safe.
3. **The buffer that compacts before every row.** `RowStreamParser::Next` erases the consumed prefix of its buffer before every row. That was upstream's quadratic cost; the fork only bounded it by feeding 64 KiB slices on one path. `bufio.Reader` slides its window only on refill.
4. **Values kept as strings until DuckDB casts them.** Every value is a `std::string`; typing happens later through a VARCHAR staging chunk and DuckDB's `TryCast`. Chunk values are strings too, sorted lexically. Go should parse each value once, by the column's declared XSD type, into a Go type, and take chunk values as typed values in the caller's order.
5. **One login per call, no `EndSession`, and a session id fetched only when a time limit is set.** Each DuckDB bind logs in again; nothing ends the server session. Go should have a long-lived session that is reused across statements, learns its id at open, and ends it on close, with one session per parallel worker.
6. **Time limits and cancel by polling an atomic flag in 250 ms slices.** Go has `context.Context` and `net.Conn` deadlines: a `context.AfterFunc` that sets an immediate deadline or closes the connection stops a blocked read at once.
7. **Policy inside the client.** Chunk splitting on timeout, retry-once on a dropped connection, skip-on-error, the global run-log registry and DAX/MDX statement rewriting all live in the client's `chunking.cpp`. Most of them exist because DuckDB's table-function model left nowhere else for them. In Go they belong to scoot's chunk layer (#106), above a client that runs one statement.
8. **Limits fixed in code, and limits that exist only because of buffering.** 64 KiB head, 64 MiB cursor buffer (not tied to the configurable response limit), 30 s connect cap, 16 parallel chunks, 64 kept run logs, 86,400 s timeout ceiling. With nothing buffered, the 1 GiB response cap is not needed; what is needed is a cap on one token, one value and one row.

**On the tokenizer: hand-rolled versus `encoding/xml`.** `encoding/xml` parses an XMLA-shaped rowset at **about 27 to 31 MiB/s on one core**, against **130 to 500 MiB/s** for a narrow `bufio` scanner [tested]. 27 MiB/s is faster than the one real query's wire rate (about 8 MB/s), so overlapped with the network on its own goroutine it would not have been the bottleneck for that query. But a result of several GB costs about 35 s of CPU per GB, one core per parallel chunk, and ADR 0009 assumed scoot's Go code does no heavy computation. **Recommendation [judgement]: a narrow, hand-written row tokenizer over `bufio.Reader`, fuzzed with Go's native fuzzing, with `encoding/xml` as its differential oracle; `encoding/xml` itself for everything that is not rows (handshake, envelope header, schema block, faults).** The fork's scanner was not wrong to be hand-written; it was wrong in how it buffered and how it found errors.

**Worth keeping.** The layering (channel, DIME, sealing, envelopes, rowset, session) and its byte-level fake server that splits each layer independently; the "every split agrees" tests; the error categories chosen by what the operator must do; the schema block as the source of column order and type; null as absent versus empty as self-closing; `_xHHHH_` name decoding; `Format=Tabular` and the cellset check; fault-checking the last `Authenticate` reply; the NEGO bit rules; refusing binary XML and compression loudly; the read-only guard before connecting; scrubbing server text; refusing oversize seal frames; never reusing a connection left mid-message; and back-pressure that bounds memory by chunks in flight. Section 4 lists them with sources.

**The fuzz target is not real.** `rowset.hpp` calls the scanner "a fuzz target (T-063)", but `specs/001-xmla-tcp-binding/tasks.md` marks T-063 as partly done: CodeQL only, "ClusterFuzzLite still to add" [source]. There is no fuzz harness in the repo. The asset is the split-at-every-byte test suite, which Go's `go test -fuzz` can extend cheaply.

---

## 2. What the fork already fixed, and how

The three defect-fixing commits, read with `git show`:

| Commit | Defect | Fix | What the fix says about the design |
|---|---|---|---|
| `3157422` | `MessageStream::ReceiveMessage` decoded the whole buffer from byte 0 after every 64 KiB read; `ParseRowset` handed the whole document to `RowStreamParser`, whose `Next()` compacts before every row. Both quadratic. Measured: 40 MB message 11.9 s to 0.05 s; 106 MB rowset 30.1 s to 0.26 s. | `ReceiveRecord` decodes one record at a time; `ParseRowset` feeds the parser in 64 KiB slices "as the streaming path does". | The per-row compaction stayed. It is bounded by the slice on this path and by the DIME record size on the cursor path. A buffer that shifts before every row is the weakness; the slice is a patch over it. |
| `2d06379` | Fixed 64 MiB response cap and 30 s read timeout. | `max_response_mb` (default 1024) and a 600 s timeout; connect capped separately at 30 s; `XMLA_DEBUG_SHAPE` env var dumps the response shape. | A response cap exists only because the whole response is held. The env-var hook writes to a file from inside the protocol layer. |
| `9e70fea` | A failed statement answered with a normal envelope holding `Exception` and `Messages/Error`, no SOAP Fault, was read as zero rows. | `FindFault` first checks `text.find("xml-analysis:exception")`, then `FindAttribute(text, "Error", "Description")`. | Still a substring test over the whole text, and the cursor path only sees the first 64 KiB (section 3.4). |

---

## 3. Designs to avoid, area by area

### 3.1 Hand-rolled XML scanning versus a real tokenizer

**What the fork does [source].** `src/xmla/rowset.cpp`: `NextTag` finds `<` and `>` with `std::string::find`, skipping comments, CDATA, PIs and doctypes; `TextUntilMarkup` takes the text to the next `<` and `DecodeEntities` decodes five entities and numeric references; `AttributeIn` walks `name="value"` pairs. Element names are matched by local name only (`LocalName` drops any prefix; namespaces are never resolved). `RowStreamParser::Next` drives a depth counter, a `row_depth_`, a `schema_depth_` for the `xsd:complexType name="row"` block, and a `pending_field_` for the open cell. Per cell it calls `DecodeXmlName` (allocates when `_x` is present), `ColumnFor` (a linear scan of column names with string compares), `ObserveType` (an attribute walk) and `SetCell` (a linear scan of the row's cells for a repeat). The same `NextTag` also serves `HasElement`, `FindElementText` and `FindAttribute`, each of which re-scans the document from byte 0.

**Why it is a weakness [judgement].** Hand-writing the tokenizer is defensible: XMLA rowsets are machine-written and narrow, and the speed matters (below). What made this one fragile is that it is also the fault detector, the header reader and the session-id finder, each re-scanning the whole text, and that it never checks well-formedness, so a desynchronised or truncated stream can still look like rows. Per-cell linear scans over 30 long column names cost CPU for nothing.

**Speed of Go's options [tested].** `fork-designs-to-avoid-bench/main.go` generates a rowset with a schema block and 30 columns, 10 typed `xsd:double` with `xsi:type`, and counts rows and cells through each reader from a `bytes.Reader`:

| Reader | Long MDX-style names, 12,864 rows, 114 MiB | Short DAX-style names, 100,000 rows, 264 MiB |
|---|---|---|
| `encoding/xml` `Decoder.Token` | 4.0 to 4.2 s, **27 MiB/s**, 197 MiB allocated | 9.8 s, **27 MiB/s**, 888 MiB allocated |
| `encoding/xml` `Decoder.RawToken` | 3.6 to 3.8 s, **30 MiB/s**, 160 MiB allocated | 10.3 s, **26 MiB/s**, 604 MiB allocated |
| narrow `bufio` scanner, counting only | 0.23 s, 500 MiB/s, nothing allocated | 0.80 s, 330 MiB/s |
| narrow `bufio` scanner, every value copied to a string and entity-decoded | 0.35 s, 320 MiB/s, 31 MiB allocated | 2.05 s, 130 MiB/s, 244 MiB allocated |

The narrow scanner does not check well-formedness, resolve namespaces, or handle comments and CDATA, so it is a lower bound, not a finished reader. The fork's own C++ figure for its 106 MB rowset was 0.26 s, the same order as the Go scanner [source: commit `3157422`].

**What Go should do [judgement].**

- Two readers, one per job. `encoding/xml` for the small structured parts: the `Authenticate` reply, the envelope header with the session id, the `xsd:schema` block, `Fault`, `Exception` and `Messages`. A narrow hand-written tokenizer for the `<row>` elements, reading from the same `bufio.Reader`, that knows only start tag, end tag, self-closing tag, text, entities and `xsi:type`, and returns an error on anything else inside `<root>` rather than skipping it.
- Map column names to indexes once, from the schema block, in a `map[string]int` keyed by the raw (still `_xHHHH_`-encoded) element name, so a cell costs one map lookup and no decode.
- Write the tokenizer's inner loops around `bytes.IndexByte` and `bufio.Reader.ReadSlice`, which are function calls. ADR 0009 runs scoot with asynchronous preemption off, and a loop with no calls in it could hold off the garbage collector [inferred from ADR 0009's own consequence].
- If the hand-written reader is not wanted in the first cut, `encoding/xml` on its own goroutine is acceptable for parity: 27 MiB/s is above the measured wire rate. Keep the row reader behind an interface so it can be swapped without touching the session.

### 3.2 Buffering and reassembly

**What the fork does [source].**

- `transport.cpp` `SocketChannel::Recv` allocates a new `Bytes` per read; `MessageStream::Fill` appends it to `buffer_`; `ReceiveRecord` calls `dime::DecodeRecord`, which throws `IncompleteMessage` when the record is not all there (an exception per partial read, used as control flow), copies each field into a fresh vector, then copies `fields[3]` into `record.data` (a copy, not a move), and `ReceiveRecord` erases the record from the front of `buffer_`.
- `ReceiveMessage` appends records into one payload until ME. `client.cpp` `Session::RoundtripRowset` then unseals it into a second buffer (`sealing::UnsealMessage`; `Unsealer::Append` copies each frame's ciphertext and token into new vectors and appends the plaintext), copies that into a `std::string`, and passes it to `ParseRowset`, which copies 64 KiB slices into the parser's own buffer, which copies each value out again through `substr` and `DecodeEntities`. Peak memory is about two copies of the response plus the parsed rows.
- The streaming `RowCursor` (used only by the `ATTACH` table scan, `catalog/xmla_table_entry.cpp`) avoids the whole-message copy but still copies each record, each frame and each row, and appends the first 64 KiB again into `head_`.

**Why it is a weakness.** Every layer owns a buffer and a copy. The reassembly is what forced a response cap (1 GiB default), and it is why memory per chunk scales with the chunk's response size, not with a row. In C++ inside DuckDB some of this is forced: the table-function bind must return the schema before any scan (see 3.7). [judgement]

**What Go should do [judgement].** Compose readers, each holding at most one unit of its own layer:

```
net.Conn
  -> bufio.Reader                       (one window, refilled in place)
  -> dime.Reader      io.Reader over one message's record payloads, CF and ME handled, 12-byte header read with io.ReadFull
  -> seal.Reader      io.Reader yielding plaintext one sealed frame (<= 64 KiB) at a time, BOM stripped once
  -> (decompress)     the seam #108 asks for
  -> bufio.Reader -> rowset reader
```

Writes are the mirror image, with `io.Writer`s and one `bufio.Writer` flushed per request. No layer needs a byte limit on the whole message; each needs a limit on its own unit (a record header, a frame, a token, a row). `io.LimitReader` or a counting reader gives a whole-response cap if one is still wanted for safety.

### 3.3 Values kept as strings, and the tagged-cell row store

**What the fork does [source].**

- `rowset.hpp`: "Values stay STRINGS. Interpreting them is the DuckDB type mapping's business." A `Rowset` is `std::vector<Cell>` (a `uint32_t column` plus a `std::string value`) and `std::vector<uint32_t> row_starts`; `AppendRow` refuses more than `UINT32_MAX` cells.
- Types come from the schema block (`DeclareColumn`) or, where the schema gives none, from each cell's `xsi:type`, widened across cells (`ObserveType`, `Widen`: signed plus signed is `long`, any two numbers are `double`, anything else is `string`).
- `xmla_functions.cpp` `Scan` writes every value into a VARCHAR staging `DataChunk` (`FillText`) and casts it with DuckDB's `VectorOperations::TryCast`. `TypeForXsd` maps `decimal` to a fixed `DECIMAL(38,10)` and `integer` to `HUGEINT`.
- A chunked run fixes types after its first chunk; any column the schema did not declare and that looks numeric becomes `DOUBLE` (`DescribeRowset`).
- Chunk values are strings end to end: `ChunkingFrom` turns a DuckDB list into `child.ToString()`, `SortAndBound` sorts them in a `std::set<std::string>` and bounds them with string `<` and `>`, and `ParseDate` re-reads dates with `sscanf`.

**Why it is a weakness.** Strings-then-cast is a DuckDB workaround: the cast is DuckDB's, and the extension had no other place to type a value. It costs an allocation per value and a second parse, and it leaves the protocol layer unable to say "this value does not fit its declared type" with the column name until DuckDB does. The tagged-cell store exists only to hold a whole response in memory compactly; with streaming there is nothing to store. Lexical sort of chunk values is wrong for numbers (`"10"` sorts before `"9"`) [source: `SortAndBound`]; in practice the caller passes values in order, but the design invites it. [judgement]

**What Go should do [judgement].**

- The rowset reader yields one row at a time (an iterator or `Next`/`Scan` pair) into caller-owned storage; no client-side row store. How rows then reach DuckDB is #103's question.
- Parse each value once, by the column's declared XSD type: `strconv.ParseInt`, `strconv.ParseFloat`, `time.Parse`, and a decimal kept as its exact text or a scaled integer until #105 says what the target wants. A value that does not parse is an error naming the column and the row number. Keep "read everything as text" as an option, as the fork's `types := 'text'` does.
- Absent element is null, self-closing element is the empty string, as now.
- Chunk values are typed (`string`, `int64`, `time.Time`) and kept in the order the caller gives. Literal rendering per language stays, from typed values, not from re-parsed strings.

### 3.4 Errors and fault detection

**What the fork does [source].**

- `rowset.cpp` `FindFault`: `text.find("xml-analysis:exception")` over the whole text, then `FindAttribute(text, "Error", "Description")`; otherwise a cheap reject on `text.find("Fault")` and `text.find("faultcode")`, then `FindElementText` for `faultcode` and `faultstring`, each walking every tag from byte 0. A data value containing the word `Fault` triggers two full re-scans of a large response.
- `client.cpp` `RowCursor::CheckHead` runs `RaiseForFault` on `head_`, the first 64 KiB only (`HEAD_LIMIT`). The comment says so: "A fault emitted after rows have already streamed is therefore not seen here." The commit that added in-response errors (`9e70fea`) says the server sends them "when a statement fails after it has begun answering". The example it tests has the error in an otherwise empty `root`, which falls inside the first 64 KiB. Whether SSAS can also send one after rows have streamed is not shown either way; if it does, the cursor path reads it as a short, successful result.
- `Session::RaiseForFault` sorts faults into `AuthorizationError` by English substrings in the message (`"does not have access"`, `"permission"`, `"not authorized"`, `"access is denied"`), and truncates detail to 300 characters.
- Errors are a C++ class hierarchy; `chunking.cpp` `RethrowWithPrefix` uses a chain of `dynamic_cast` to rebuild the same class with a prefix, and `xmla_connection.cpp` `RethrowXmlaError` maps each class to a DuckDB exception.
- `Messages/Warning` is not read anywhere.

**Why it is a weakness [judgement].** Errors found by substring are found by luck of position and spelling: too eagerly (the word in data costs a re-scan), too late (only after the whole message), or not at all (after the first 64 KiB on the cursor path). English-text classification breaks on a server with another language.

**What Go should do [judgement].**

- The decoder recognises `Fault`, `Exception` and `Messages` as elements in the envelope structure, before, between or after rows. An error after rows fails the statement at the end, and the caller discards what it had: under ADR 0004 those rows are in a load table that is dropped. Warnings are surfaced, not dropped.
- Classify by `faultcode` and the `ErrorCode` attribute (SSAS sends a numeric code), falling back to a generic server error that keeps both code and text. Text matching only as a last resort, and tested.
- Errors as values: a small set of sentinel errors or one `*Error` type with a `Kind` field, wrapped with `%w`, tested with `errors.Is` and `errors.As`. Prefixing context is `fmt.Errorf("chunk %s: %w", ...)`, not a rebuild.

### 3.5 One login per call, and session handling

**What the fork does [source].**

- `xmla_connection.cpp` `SessionFactory` returns a closure that connects, runs the GSS handshake and returns a new `Session`. `DiscoverBind` and `ExecuteBind` call it once per DuckDB bind and close the session at the end. A chunked run opens one session per worker (`ChunkRunner::Start`, `Reopen`), keeps it across that worker's chunks, and reopens after a dropped connection or a timeout.
- `envelopes.cpp` `SessionHeader` sends `BeginSession` on the first request and `Session SessionId=` afterwards; `Session::CaptureSessionId` takes the id from the first response. Nothing in `src/` sends `EndSession` (a search finds none), so a server session is left to expire.
- To be able to cancel a timed-out query, `ExecuteBind` and `ChunkRunner::RunRange` first send a `DISCOVER_PROPERTIES` request for one property, only when a time limit is set, because "a session has no id until its first answer".
- `RowCursor::~RowCursor` marks the session `FAILED` if the cursor is abandoned mid-message; `MessageStream::AbandonMessage` makes the stream refuse further reads.

**Why it is a weakness.** Login per call is a DuckDB workaround: a table function has no lifetime longer than a statement to hang a session on. In Go the client is a value scoot owns for a whole pipeline run. Not ending server sessions leaves them on the server until its idle timeout. Fetching the id only under a time limit is a special case for something every session needs. [judgement]

**What Go should do [judgement].**

- `Open(ctx, ...)` connects, authenticates and starts the XMLA session (a minimal request that carries `BeginSession`), so every session has its id before its first real statement. `Close` sends `EndSession` when the connection is healthy, then closes. Whether SSAS ends the session on its own when the TCP connection drops is unverified; the prototype (#102) can check.
- A session runs one request at a time (the binding is request and response on one connection); parallel chunks use one session each, from a small pool sized to the parallelism, reused across chunks and across statements in a run.
- A session whose stream was abandoned mid-response is closed, never returned to the pool, as the fork does.

### 3.6 Timeouts and cancel

**What the fork does [source].**

- `transport.cpp` `SocketChannel` makes the socket non-blocking to bound `connect` (shared deadline across resolved addresses, capped at `CONNECT_CAP_SECONDS` = 30), then back to blocking with `SO_RCVTIMEO` and `SO_SNDTIMEO`. `Recv` loops on `poll` in 250 ms slices so it can check three things: the whole-exchange deadline (`SetDeadline`), an idle limit, and a shared `std::atomic<bool>` abort flag. On the deadline it closes the socket and throws `TimeoutError`.
- `chunking.cpp` `ChunkRunner::Next` waits on a condition variable in 200 ms slices and calls a `poll` callback that checks DuckDB's `context.IsInterrupted()`; `before_chunk` checks it before each chunk.
- On a timeout the runner opens a new session and sends `Cancel` for the old session id; section 3.4 of scoot's foundations records that the server refused this for an ordinary account.
- Time values are `double` seconds throughout.

**Why it is a weakness.** Polling slices are how C++ gets cancellable blocking I/O without an event loop; they add up to 250 ms of latency and a wake-up every slice per connection. [judgement]

**What Go should do [judgement].**

- Every call takes a `context.Context`. `net.Dialer.DialContext` bounds the connect (it already shares one deadline across addresses). A `context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })` wakes a blocked read at once on cancel or deadline; the session is then marked broken and closed.
- An idle limit, if wanted, is a `SetReadDeadline` renewed before each read by the bottom reader, separate from the context's overall deadline.
- `Cancel` by session id stays a best-effort extra that the caller may ask for, recorded but never relied on. Closing the connection is the stop.
- `time.Duration`, not `float64` seconds.

### 3.7 Chunking's structure

**What the fork does [source].** `chunking.cpp`:

- `ChunkRunner` owns a `std::deque<Range>` queue, a results deque capped at `cap_` (back-pressure, so memory follows chunks in flight), worker `std::thread`s, a mutex, a condition variable and an atomic abort flag shared by every session in the run. One chunk's failure, unless `skip_failed`, stops every other chunk.
- `RunRange` holds the policy: a `TimeoutError` on a multi-value chunk splits it in two and pushes both halves to the front of the queue; a single-value chunk fails. A `ConnectionError` is retried once on a new session unless `no_retry_after_seconds` has passed. `skip_failed` records and carries on.
- `RunLog` is a process-global registry (`Registry()`, `KEPT_RUNS` = 64) that `xmla_run_log(run_id)` reads from a second DuckDB connection.
- `BuildChunkStatement` either replaces `{{chunk}}` in the statement or rewrites it: `WrapDax` lexes the DAX to find exactly one top-level `EVALUATE` and wraps its table expression in `CALCULATETABLE(..., col IN {...})`, stopping at `ORDER` or `START`; `WrapMdx` finds the first top-level `FROM` and replaces the cube with a subselect. `DiscoverChunkValues` finds values with `EVALUATE VALUES(...)` or `MDSCHEMA_MEMBERS` when none are given.
- `xmla_functions.cpp` `ExecuteBind` runs the first chunk at bind time (`Prime`) to learn the columns, and a re-execution of the same bound statement starts the whole run again (`stream->make`).

**Why it is a weakness.** Almost all of this is DuckDB shape: the run log needed a global because a table function cannot return progress, the bind-time prime existed because DuckDB needs columns before the scan, and the policy had to live in the extension because there was no caller above it. Rewriting a statement by lexing two query languages is the riskiest piece: it is a partial parser of DAX and MDX that decides where a filter goes. [judgement]

**What Go should do [judgement].**

- The XMLA client runs one statement on one session and streams its rows. It knows nothing of chunks.
- Scoot's chunk layer (#106) owns the queue, the parallelism (`errgroup` with a limit, or a fixed set of worker goroutines reading a channel), the retry and split policy, skip-or-fail, and progress, reported into scoot's own run log rather than a process-global registry.
- Columns come from the schema block before the first row, so nothing is primed.
- Back-pressure is a bounded channel between workers and the writer; memory then follows chunks in flight, as the fork measured.
- Prefer a placeholder the author writes (`{{chunk}}` or scoot's own) over rewriting the statement. If rewriting is kept, port it with its tests and treat it as the part most likely to be wrong on a statement nobody tried.

### 3.8 Limits fixed in code

[source] Values compiled in, with where they live:

| Limit | Value | Where | Note |
|---|---|---|---|
| Response size | 1 GiB default, 64 GiB max | `client.hpp` `DEFAULT_MAX_MESSAGE_BYTES`, `xmla_connection.cpp` `kMaxResponseMb` | Needed only because the response is held whole |
| Cursor parser buffer | 64 MiB | `client.hpp` `RowCursor::DEFAULT_PARSER_LIMIT` | Not tied to `max_response_mb`; the table scan never passes one |
| Head inspected for faults and session id | 64 KiB | `client.hpp` `HEAD_LIMIT` | The source of the missed late error (3.4) |
| Read timeout | 600 s | `client.hpp` `DEFAULT_TIMEOUT_SECONDS` | |
| Timeout ceiling | 86,400 s | `xmla_connection.cpp` `kMaxTimeoutSeconds` | |
| Connect cap | 30 s | `transport.hpp` `CONNECT_CAP_SECONDS` | |
| Read size | 64 KiB | `MessageStream::Fill` | |
| Parse slice | 64 KiB | `ParseRowset` `SLICE` | The patch from `3157422` |
| Parallel chunks | 1 to 16 | `ChunkingFrom` | |
| Kept run logs | 64 | `chunking.hpp` `KEPT_RUNS` | |
| Decimal type | `DECIMAL(38,10)` | `TypeForXsd` | A scale fixed for every decimal |
| Cells per response | `UINT32_MAX` | `Rowset::AppendRow` | An artefact of the row store |

**What Go should do [judgement].** One `Options` struct with documented defaults for the limits that remain (connect timeout, idle timeout, largest single token, largest value, largest row, largest record header and frame), passed at `Open`. The response-size, parser-buffer, head, slice and cell-count limits have no reason to exist.

### 3.9 Smaller points

- **Debug hooks by environment variable** (`XMLA_DEBUG_SHAPE` writes to a file from `RoundtripRowset`; `XMLA_DEBUG` prints to stderr in `SessionFactory`) [source]. Keep the idea of a values-stripped shape dump, which is useful when sealing makes packet captures useless, but as an explicit option or a `slog` hook. [judgement]
- **Short column names** (`ShortColumnNames`) shorten `[Dim].[Hier].[Level]` and `Table[Column]` and resolve collisions [source]. Useful, but naming is scoot's decision (#104, #105); the client should give the server's names and let the caller shorten. [judgement]
- **Text-match guards** (`RejectIfMutating`, `RejectStatementBatch`) are lexers over DAX and MDX for a safety property [source]. Keep them (section 4), but they are not a substitute for a read-only account, as the fork's own comment says.

---

## 4. Worth keeping

All [source] unless marked.

- **The layering.** `transport` (channel, DIME message stream), `dime`, `sealing`, `envelopes`, `rowset`, `auth`, `client` (session), with chunking above. Each layer is testable over bytes. Go keeps the same packages, joined by `io.Reader`.
- **The fake server** (`test/cpp/fake_server.hpp`, `fake_provider.hpp`, `BytesChannel`): builds what an instance would send for a document and varies sealed-frame size, DIME record size and TCP read size independently and together. Its header says why: "getting the composition wrong corrupts large rowsets specifically". This is the base of #107's answer.
- **Split-everywhere tests** (`test_rowset.cpp` "streamed and whole-document parsing agree at EVERY split", "types and schema order survive EVERY split"). In Go, with `iotest.OneByteReader` and `go test -fuzz` on the DIME decoder, the unsealer and the row reader, with `encoding/xml` as the oracle for the last. [judgement]
- **Error categories by operator action** (`errors.hpp`): connection, authentication, authorization, server, negotiation, protocol, timeout as a kind of connection error ("do not retry it, make the query smaller").
- **The schema block** as the source of column order and declared types, ahead of anything inferred from cells.
- **Null is absent, empty is self-closing**, and `_xHHHH_` decoding of element names, leaving surrogates and malformed escapes intact.
- **`Format=Tabular` on every `Execute`**, and the check that an empty result is not really a cellset (`LooksLikeCellset`), and that unsealed text starts with `<` (`LooksLikeXmla`). An empty result must be a real empty result.
- **Fault-checking every `Authenticate` reply, including the last** (`Session::SendAuthenticate`), since NTLM completes on the client side before the server has said yes.
- **NEGO rules and per-connection reset** (`Session::Open`): the first record clear, every later one negotiated, state reset on reconnect, because wrong bits make the server close silently.
- **Refusing binary XML and compression loudly** (`dime::CheckNegotiated`, `NegotiationError`), until #108's decompressor lands.
- **The read-only guard before connecting** (`ExecuteBind` calls `RejectIfMutating` first), batch rejection, and restriction names validated rather than escaped.
- **Scrubbing server text** (`redact.cpp` `Scrubber`): host, principal, SPNs, SIDs, IPs and connection-string fragments, with word-bounded literal replacement; statements are never echoed into errors.
- **Refusing a seal frame over 64 KiB** rather than truncating it (`SealFrame`), and the strict DIME checks: version 1, MB on the first record, padding not yet arrived treated as incomplete, not as the next header.
- **A connection left mid-message is never reused** (`AbandonMessage`, `RowCursor::~RowCursor`).
- **Back-pressure by chunks in flight** (`ChunkRunner::Work` waits while `results_.size() >= cap_`), which is why memory followed the chunks in flight, not the run.
- **Locale-free ASCII folding** everywhere a keyword or marker is compared. Go's `strings.EqualFold` and byte comparisons are locale-free already, so this comes for free. [judgement]

---

## 5. Effect on other tickets [judgement]

- **#103 (rows into DuckDB).** The client should yield typed rows one at a time with columns known before the first row; nothing in the fork's whole-rowset shape needs to survive. The choice of sink (appender, Arrow, a file) is free of any client-side row store.
- **#105 (types).** The fork's `decimal` to `DECIMAL(38,10)` and "undeclared numeric becomes `DOUBLE`" were DuckDB-side choices made after one chunk; with the schema block read first, #105 can decide per declared XSD type.
- **#106 (chunking).** Retry, split-on-timeout, skip, parallelism and progress belong there, not in the client. Statement rewriting by lexing DAX and MDX is the piece to question first.
- **#107 (testing without a server).** Port the fake server and the split-everywhere tests; add Go fuzzing with `encoding/xml` as the oracle. The fork's "fuzz target" was never built.
- **#102 (prototype).** Worth checking two things while it has a server: whether a statement that fails after rows have started sends `Exception`/`Messages` after the rows, and whether dropping the TCP connection ends the XMLA session or `EndSession` is needed.
- **ADR 0009.** Its consequence says scoot's Go code does no heavy computation. Parsing several GB of XML in Go is heavy computation. The row reader's loops should call functions, and a test with GC running during a large parse would confirm that pauses stay short with preemption off.
- **Map note "Time limits, cancel and connection reuse".** This review supports: one session per worker reused across statements, id learned at open, `EndSession` on close, cancel by context and connection close, `Cancel` by id as best effort only.

---

## 6. The benchmark

`fork-designs-to-avoid-bench/main.go` (its own module, standard library only). Run with `go run . 12864` (long MDX-style names) or `go run . 100000 short` (short DAX-style names). Each reader parses the same in-memory document once; figures are one run each, two runs for the long-name case, on a shared 16-core machine, so read them as orders of magnitude. The narrow scanner is a lower bound: it skips well-formedness, namespaces, comments and CDATA, which a real reader must handle or reject.
