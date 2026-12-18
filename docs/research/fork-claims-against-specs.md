# Where do the fork's wire-format claims disagree with the published specs?

Research for [issue #110](https://github.com/druarnfield/scoot/issues/110), a ticket on the map in [issue #96](https://github.com/druarnfield/scoot/issues/96). Researched 2026-12-19.

I listed every wire-format claim the fork makes and checked each one against the published specification that owns it. Nothing here was run against a server. Decompiled Microsoft code was not opened (ticket #99's provenance rule).

**Verdicts**

- **confirmed**: the spec says the same thing.
- **contradicted**: the spec says something else. The table gives what it says instead.
- **not covered**: no spec I read speaks to it, so it rests on the fork's own observation.
- **unchecked**: I could not fetch the source. No claim in this file is marked unchecked.

Where an earlier ticket already settled a claim, the row points there and does not repeat the work.

## Sources

- **The fork.** `druarnfield/xmla-extension`, branch `claude/chunked-execute` at `cdef590`. Files read: `ARCHITECTURE.md`; `specs/001-xmla-tcp-binding/{spec,research,data-model,plan,tasks}.md`; `.specify/memory/constitution.md`; `src/include/xmla/*.hpp`; the comments in `src/xmla/*.cpp`. Below, "research Dn" means `specs/001-xmla-tcp-binding/research.md` and "FR-n" means `spec.md`.
- **[MS-SSAS]** v37.0, 25 May 2026. The DOCX is linked from <https://learn.microsoft.com/en-us/openspecs/sql_server_protocols/ms-ssas/>. Section numbers below are computed from the DOCX heading levels. They agree with the numbers the earlier tickets used (2.1.3 Encryption, 2.1.4 Compression, 3.2.2, 3.2.5).
- **[MS-NLMP]** v. 10 Nov 2026. The DOCX is linked from <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/>.
- **DIME**: `draft-nielsen-dime-02` (June 2002), <https://www.ietf.org/archive/id/draft-nielsen-dime-02.txt>.
- **XMLA documentation on Microsoft Learn:**
  - "Rowset Data Type (XMLA)": <https://learn.microsoft.com/en-us/analysis-services/xmla/xml-data-types/rowset-data-type-xmla>
  - "Handling Errors and Warnings (XMLA)": <https://learn.microsoft.com/en-us/analysis-services/multidimensional-models-scripting-language-assl-xmla/handling-errors-and-warnings-xmla>
  - "Supported XMLA Properties": <https://learn.microsoft.com/en-us/analysis-services/xmla/xml-elements-properties/propertylist-element-supported-xmla-properties>
  - "Cancel Element (XMLA)": <https://learn.microsoft.com/en-us/analysis-services/xmla/xml-elements-commands/cancel-element-xmla>
  - "Managing Connections and Sessions (XMLA)": <https://learn.microsoft.com/en-us/analysis-services/multidimensional-models-scripting-language-assl-xmla/managing-connections-and-sessions-xmla>
- **Earlier findings on this map.** `docs/research/kerberos-seam.md` (#100), `docs/research/xmla-response-compression.md` (#108) and `docs/research/pure-go-ntlm-sealing.md` (#98), each on its own `research/*` branch.

**About [MS-SSAS] section 4.1.** It is a byte-level trace of a full TCP session: two `Authenticate` legs, `BeginSession`, `DBSCHEMA_CATALOGS` and `EndSession`, every message with its DIME header decoded. It is an informative example, not normative text. Where a verdict rests on it, the row says so.

## Answer

60 claims: **39 confirmed, 11 contradicted, 10 not covered.**

The DIME layer, the content-type negotiation, the `Authenticate` loop and its namespace, the sealed-frame layout and the NTLM token all hold up. The contradictions are in five places:

1. **Errors that arrive mid-stream.**
   - The fork's streaming cursor looks for a fault only in the first part of the response. Its stated reason is "a SOAP Fault REPLACES the body, so it is in the prefix or it is not there".
   - [MS-SSAS] 2.2.4.1.5.1 says an `xmla-x:Exception` "can be returned at any point within a response", and there may be more than one. The rowset type carries `Exception` and `Messages` after its rows (2.2.4.1.3). Learn says the server emits one "at the point of the error", then closes the open elements, so the document stays well formed.
   - So a query that fails after some rows have streamed can come back through the fork's cursor as a short, apparently successful rowset.
   - **The Go client must watch for `Exception` and `Messages/Error` across the whole stream, not only the prefix.**
2. **Nulls.**
   - The fork reads a missing element as null and an empty element as the empty string. That is half the rule.
   - Learn's "Expressing a Null Value" gives two forms: a missing element, or `xsi:nil='true'`. The fork reads `<X xsi:nil="true"/>` as the empty string.
   - **The Go client must map `xsi:nil="true"` to NULL.**
3. **Sessions.**
   - The fork never sends `EndSession`. [MS-SSAS] 3.1.3.1 says "To end the session, the client MUST send the EndSession header", and 4.1.5 shows it.
   - The fork says a stale session id is "silently fatal". The spec says that for an invalid or timed-out session id "the server MUST return a SOAP fault".
   - **The Go client should send `EndSession` on an orderly close, and treat an invalid-session fault as recoverable by starting a new session.**
4. **Cancel.**
   - The fork cancels a stopped query by sending `Cancel` with that query's `SessionID` from a second session.
   - Learn says cancelling commands on "connections or sessions other than the currently active session" is for administrators: database Administer role members, or server administrators.
   - **The Go client cannot count on that path for a read-only account.** This matters for the map's open "Time limits, cancel" item.
5. **Named instances.**
   - The fork says the redirector on TCP 2382 "has no public specification".
   - [MS-SSAS] product-behaviour note <395> to section 3.2.1 documents it: the client "connects to the SQL Browser service on port 2382, gets the list of named instances on the computer by sending a DISCOVER_INSTANCES request, and then examines the response to determine the TCP port number". `DISCOVER_INSTANCES` (3.1.4.2.2.1.3.14) returns `INSTANCE_NAME`, `INSTANCE_PORT_NUMBER` and `INSTANCE_STATE`. The note also gives 2383 as the default instance's port.
   - **A pinned port is still a fine first cut, but instance lookup is now specifiable.**

The other contradictions change nothing the client sends:

- The fork says unconditionally that every message after the handshake is sealed. The spec makes sealing negotiated.
- The default of `Format` is `Native`, not `Multidimensional`.
- Three were already found by earlier tickets: the sealed frame is documented, the SPN form, and the Kerberos token layout.

Of the 10 not-covered claims, four matter most for the Go client:

- the UTF-8 BOM sealed as **its own** frame;
- the reference client's 2888-byte chunk size;
- the claim that a wrong `NEGO` bit is "silently fatal";
- the `xsi:type` widening rule for MDX measures in a flattened rowset.

The prototype (#102) can settle the first three. Each depends on what a real server accepts.

## The claims

"Go client impact" says whether the verdict changes what the Go client should **send** or **accept**. "None" means build it as the fork does.

### DIME framing

| # | Claim | Where the fork states it | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 1 | TCP messages MUST be DIME | `dime.hpp` header; research D1; FR-001 | confirmed | [MS-SSAS] 2.1.1 | "the client and server MUST compose messages by using Direct Internet Message Encapsulation [DIME]". None. |
| 2 | 12-byte header: VERSION 5 bits, MB, ME, CF, TYPE_T 4 bits, RESERVED 4 bits, OPTIONS_LENGTH 16, ID_LENGTH 16, TYPE_LENGTH 16, DATA_LENGTH 32 | `dime.hpp` | confirmed | [MS-SSAS] 2.1.1 table; DIME §3 Figure 3; [MS-SSAS] 4.1.2 hex (`0E 10 00 04 …`) | None. |
| 3 | DIME header integers are big-endian; the sealed-frame sizes are little-endian | `dime.cpp` ("All DIME header integers are big-endian"); `sealing.cpp` | confirmed | [MS-SSAS] 2.1: "Unless otherwise specified, this protocol uses network byte order (big-endian)"; 2.1.3 marks DATA_SIZE and TOKEN_SIZE "little-endian" | None. |
| 4 | VERSION MUST be 1 | `dime.cpp` (quotes [MS-SSAS]) | confirmed | [MS-SSAS] 2.1.1 "This value MUST be set to 1"; DIME §3.2.1 "A DIME parser … MUST verify that the VERSION field has a value of 0x01" | None. |
| 5 | OPTIONS, ID, TYPE and DATA are each padded separately to 4 bytes, and the declared lengths exclude the padding | `dime.hpp`; ARCHITECTURE "dime"; FR-001 | confirmed | [MS-SSAS] 2.1.1 "excluding any necessary padding (up to 3 bytes)"; DIME §3.2.11–3.2.14, each field "MUST be a multiple of 4 octets" | None. |
| 6 | Padding is written as zeros (`AppendField`) and skipped unread on receive | `dime.cpp` | confirmed | DIME §3.2.11/13/14: "the generator MUST pad the value with all zero octets … A DIME parser MUST ignore the padding octets" | **Accept:** never check pad bytes. The [MS-SSAS] 4.1 trace shows `CC CC CC` after a DATA field. Whether that is a server artefact or an editing one, a strict reader would choke on it. |
| 7 | MB on the first record, ME on the last, CF on every chunked record but the last; a chunked sequence never spans messages | `dime.hpp` (quotes the spec); ARCHITECTURE "How messages get split" | confirmed | [MS-SSAS] 2.1.1: "Every chunked sequence is required to be encapsulated entirely within one DIME message"; DIME §2.1.3 | None. |
| 8 | TYPE_T = 1, with TYPE `text/xml` (the fork only ever sends single-record messages) | `dime.hpp` (`type_t = 1`) | confirmed | [MS-SSAS] 2.1.1: TYPE_T "MUST be set to 1 for every DIME record that is beginning a new DIME message and MUST be set to 0 for all consecutive DIME records"; DIME §2.1.3: middle and terminating chunks have TYPE_LENGTH and ID_LENGTH 0 and TYPE_T 0x00 | **Send:** if the Go client ever splits a request into several records, records after the first carry TYPE_T 0 and no TYPE. The fork's `Record` would wrongly repeat TYPE_T 1 and the TYPE, but never sends more than one record. **Accept:** read the content type from the first record only, as the fork does. |
| 9 | A message's payload is the DATA of all its records joined; ME, not CF, ends it | `dime.cpp` `DecodeMessageAt` | confirmed | [MS-SSAS] 3.2.4 (parse): "Combine all the DIME records into a single data block" | None. |
| 10 | The server does split large messages across records | ARCHITECTURE; edge cases in `spec.md` | confirmed | [MS-SSAS] note <1>: "Analysis Services does break down DIME messages into multiple records" | None. |

### Content-type negotiation

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 11 | OPTIONS is 4 bytes, only the first is used and the rest are zero. Bits from the LSB: NEGO 0x01, REQ_SX 0x02, REQ_XPRESS 0x04, RESP_SX 0x08, RESP_XPRESS 0x10 | `dime.hpp` | confirmed | [MS-SSAS] 2.1.1: "The OPTIONS field consists of 4 bytes of which only the first byte is used. The last three bytes are reserved and MUST be set to zero" | None. This use of OPTIONS is SSAS's own. It is not DIME's option-element format (DIME §3.2.11, `ELEMENT_T`/`ELEMENT_LENGTH`), so a generic DIME library would misread it. |
| 12 | The four TYPE strings and their lengths | `dime.cpp` constants | confirmed | [MS-SSAS] 2.1.1 table: 8 `text/xml`, 14 `application/sx`, 22 `application/xml+xpress`, 21 `application/sx+xpress` | None. |
| 13 | NEGO is clear on the first record of a connection and set on every later one | `dime.hpp`; `client.cpp` `SendAuthenticate`; FR-024 | confirmed | [MS-SSAS] 3.2.3: "The client SHOULD set this flag to 0 in the first request and set it to 1 in all subsequent requests"; the 4.1 trace does exactly this | None. |
| 14 | A wrong NEGO bit, or NEGO set on the first record, is "silently fatal": the server closes with no error | FR-024; `client.cpp` `Open`; `data-model.md` "Session" | not covered | [MS-SSAS] 3.2.3 makes it a SHOULD and says nothing about how the server reacts | Follow the rule; the consequence is the fork's observation. |
| 15 | Binary XML and XPRESS are optional and negotiated, so asking for neither yields `text/xml` | research D2; FR-007 | confirmed | [MS-SSAS] 2.1.1, 3.2.3: "The client uses the RESP_SX and RESP_XPRESS flags to inform the server whether it supports responses with binary XML and compression" | None. The server default is `application/sx+xpress` (note <3>), but only when the client says it supports it. |
| 16 | Setting RESP_XPRESS gets back compressed XML, and the reference client sets it | ARCHITECTURE "sealing"; `dime.hpp`; FR-008 | confirmed | Settled in #108 from [MS-SSAS] 3.2.3, note <3> and Learn ("AMO and ADOMD.NET … accept responses in binary or compressed format") | See #108. |
| 17 | A reply whose OPTIONS has any REQ_*/RESP_* bit set, or whose TYPE is not `text/xml`, is refused | `dime.cpp` `CheckNegotiated`; FR-009 | not covered (REQ_* part) | [MS-SSAS] 3.2.3 defines what the **server's** RESP_* bits mean. It does not say what REQ_* in a response means. In every 4.1 response NEGO is 0 | **Accept:** key the decision on the TYPE and RESP_* bits. Never require the server to echo NEGO=1. |

### The sealed frame and the BOM

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 18 | Frame is `uint16 dataSize LE · uint16 tokenSize LE · ciphertext · token`, ciphertext first | `sealing.hpp`; research D3; FR-016 | confirmed | [MS-SSAS] 2.1.3 table: DATA_SIZE, TOKEN_SIZE, DATA ("Encrypted data"), TOKEN | None. |
| 19 | "[MS-SSAS] does not document this layer at all" | ARCHITECTURE "sealing"; `sealing.hpp`; research D3; plan.md | **contradicted** (found earlier) | [MS-SSAS] 2.1.3, as #99, #100 and #108 found | The Go client cites 2.1.3 instead of the decompiled-type finding. |
| 20 | The `Authenticate` exchange is sent unsealed; sealing starts after it | ARCHITECTURE "The layers"; `client.cpp` | confirmed | [MS-SSAS] 3.2.4: "After the connection has been established and authentication … has been completed, the client and server know whether encryption … [is] enabled"; the 4.1.2 trace is clear text | None. |
| 21 | **Every** message after the handshake is sealed, and the server drops an unsealed one | ARCHITECTURE "sealing"; FR-016; `client.cpp` `Open` ("The server enforces it") | **contradicted** as an unconditional rule | [MS-SSAS] 2.1.3: the client and server "SHOULD choose to encrypt or hash messages … This is negotiated at the time of authentication", and the frame applies "If encryption or hashing is being used". In the 4.1 trace the client's NTLM NEGOTIATE flags are `0xa208b207` (no SIGN, no SEAL), and the `BeginSession`, `Discover` and `EndSession` that follow are clear text | **Send:** no change. The Go client requests SEAL and refuses a context without confidentiality (#98). The rule is "seal when sealing was negotiated". [MS-SSAS] also allows a sign-only ("hashing") mode, which the Go client refuses. |
| 22 | A sealed block can span DIME records, so the unsealer buffers across records | `sealing.hpp` `Unsealer` | confirmed | [MS-SSAS] 2.1.3: "an encryption data block can span multiple DIME records" | None. |
| 23 | A long payload becomes several sealed frames | `sealing.hpp`; FR-019 | confirmed | [MS-SSAS] 2.1.3: "the message can be composed of one or more encryption data blocks"; 3.2.4 | None. |
| 24 | 65535 is a hard ceiling on either size | `sealing.hpp`; FR-020 | confirmed | [MS-SSAS] 2.1.3: both fields are 16 bits | None. |
| 25 | The ciphertext is as long as the plaintext, and the frame has no field for an unpadded length, so a mechanism that pads must be refused | `seal_provider.hpp`; FR-021 | confirmed | [MS-SSAS] 2.1.3 has no such field. [MS-NLMP] 3.4.3: `Set Sealed message to RC4(Handle, Message)`, an RC4 stream that keeps the length | None. |
| 26 | Chunk size is the reference client's: 2888 for NTLM, or `min(cbMaxToken, 65535)` | `seal_provider.hpp`; `gss_context.cpp` | not covered | [MS-SSAS] sets only the 16-bit limit | Any size up to 65535 minus the token is within spec. 2888 is an ADOMD habit. |
| 27 | Each client message starts with a UTF-8 BOM, including the unsealed `Authenticate` | `client.cpp` `SendAuthenticate`; `sealing.hpp` | confirmed by example | [MS-SSAS] 4.1: every client DATA starts `EF BB BF`. 2.1: data "is encoded by using UTF-8" | None. |
| 28 | The BOM is sealed as **its own** frame before the body | ARCHITECTURE; `sealing.hpp`; research D3; FR-018 | not covered | The 4.1 trace has no sealing, so it cannot show this. `sealing.hpp` itself says "whether the server REQUIRES it has not been tested independently" | Copy the fork. A one-frame variant is a prototype question (#102). |
| 29 | A sealed response starts with a BOM in its own frame, and the unsealer strips it | `sealing.cpp` `Unsealer::Append` | not covered | Every server response in 4.1 starts `<soap:Envelope` with **no** BOM | **Accept:** a leading BOM or none, as the fork does. |
| 30 | The NTLM token is 16 bytes: version, 8-byte checksum, 4-byte sequence number | research D4 | confirmed | [MS-NLMP] 2.2.2.9.2: Version "MUST be 0x00000001", Checksum 8 bytes, SeqNum 4 bytes | None. #98 has the known-answer test. |
| 31 | Sequence numbers belong to the mechanism and start at 0 | research D6 | confirmed | [MS-NLMP] 3.4.4: "In the case of connection-oriented authentication, the SeqNum parameter MUST start at 0 and is incremented by one for each message sent" | Every sealed frame, the BOM frame included, uses up one number per direction. That is inference from "each message sent" with one frame as one message. #98 tested exactly this. |
| 32 | The frame order is "the inverse of GSS ordering" | `sealing.hpp`; ARCHITECTURE | not covered | RFC 2743 leaves the token layout to the mechanism. [MS-NLMP] 3.4.6 `GSS_WrapEx` returns `data` and `signature` as separate outputs. "Signature first" is how `gss-ntlmssp` lays out `gss_wrap` (#98) | None. The Go seal returns the two halves separately. |
| 33 | Kerberos: the token is HEADER‖TRAILER as `gss_wrap_iov` gives it (60 bytes for AES-SHA1) | ARCHITECTURE "Current status"; research D5 | **contradicted** (found earlier, as inference) | #100: [MS-KILE] 3.4.5.4.1 says EC 16, RRC 28, rotated by 44, which makes a 76-byte token | Out of scope (NTLM only); see #100. |
| 34 | Kerberos SPN: the default is portless; ADOMD builds `MSOLAPSvc.3/<host>:<port>` | research D8; `data-model.md` | **contradicted** (found earlier) | #100: Learn, "SPN registration": the suffix is the instance name, "you never specify a port number" | Out of scope; see #100. |

### The `Authenticate` loop

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 35 | Tokens travel in `Authenticate`/`AuthenticateResponse` until GSS reports completion; one loop serves every mechanism | `auth.hpp` (quotes the spec); FR-010, FR-013 | confirmed | [MS-SSAS] 3.2.2: "This exchange of security tokens continues back and forth until GSS-API reports completion or error" | None. |
| 36 | `Authenticate` is in `http://schemas.microsoft.com/analysisservices/2003/ext`, not the XMLA namespace | ARCHITECTURE "auth"; `envelopes.hpp`; research D7; FR-011 | confirmed | [MS-SSAS] 3.1.4.1.2.1 and 3.1.4.1.2.2 examples; 3.1.4.1.1.1 SOAP action is that URI; 4.1.2 trace | None. The WSDL message part in 3.1.4.1.1.1 says `element="xmla:Authenticate"`, and 2.2.1 binds `xmla` to the XMLA namespace. That contradicts the spec's own examples. The live server sides with the examples (research D7). |
| 37 | The request element is `SspiHandshake`; the response token is at `return/SspiHandshake`; both base64 | `envelopes.cpp`; `auth.cpp` `ExtractToken` | confirmed | [MS-SSAS] 3.1.4.1.2.1–2: `type="xsd:base64Binary"` | None. |
| 38 | For NTLM the client is done once it sends its third token, but that last reply must still be fault-checked | ARCHITECTURE "auth"; `auth.cpp`; FR-012 | confirmed in shape; fault part not covered | [MS-SSAS] 4.1.2: after the client's AUTHENTICATE the server answers `<return><SspiHandshake/></return>`, an empty token. The spec does not show a failed logon | **Accept:** an empty `SspiHandshake` in the last reply, even though the schema says `minOccurs="1" nillable="false"`. Keep the fault check. |
| 39 | Raw NTLMSSP tokens are accepted, not only SPNEGO | `gss_context.hpp` (mechanism `ntlm`); research D12 | confirmed by example | [MS-SSAS] 3.2.2 cites RFC 4178 (SPNEGO), but the 4.1.2 trace carries raw NTLMSSP (`TlRMTVNTUAAB…` = `NTLMSSP\0` type 1) | None. Raw NTLM is what the spec's own trace does. |

### Sessions and cancel

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 40 | `BeginSession` on the first request; capture `SessionId` from the `Session` header of the reply; send `Session … mustUnderstand="1" SessionId=…` on every later request | `envelopes.hpp`; `client.cpp` `CaptureSessionId` (cites [MS-SSAS]); FR-023 | confirmed | [MS-SSAS] 3.1.3.1: "For each subsequent request, the client MUST include the session ID that is provided by the server"; 4.1.3 | None. |
| 41 | The attribute is spelled `SessionId` | `envelopes.cpp`; `client.cpp` | confirmed | Every example in [MS-SSAS] 3.1.3.1 and 4.1, and in Learn, uses `SessionId`. The attribute table in 3.1.3.1 spells it `SessionID`, a spec inconsistency | Send and match `SessionId`, which is what the server emits. |
| 42 | A session ends when the connection closes; the fork sends no `EndSession` | implied: `envelopes.hpp` has no `EndSession` builder and `client.cpp` `Close` only closes the socket | **contradicted** | [MS-SSAS] 3.1.3.1: "To end the session, the client MUST send the EndSession header that contains the related session ID value to the server"; 4.1.5 shows it and an `xmla-e:root` reply. Note <126>: idle sessions time out after `MinIdleSessionTimeout` | **Send:** an `EndSession` on an orderly close. After an abandoned stream it cannot be sent on that connection (it is mid-message), so the server's idle timeout cleans up. |
| 43 | A stale session id on a reconnect is "silently fatal": the server closes with no error | FR-024; `data-model.md` "Session"; `client.cpp` `Open` | **contradicted** | [MS-SSAS] 3.1.3.1: "If the session ID that is specified in the Session or EndSession SOAP header is not valid or has timed out, then the server MUST return a SOAP fault". Learn ("Managing Connections and Sessions"): "all subsequent method calls from the client on a session ID fail with an error signaling a session that is not valid" | **Accept:** treat an invalid-session fault as its own error kind, retryable by starting a new session. This bears on "Errors and retries". The silently-fatal half of FR-024 is about the NEGO bit (row 14). |
| 44 | `Cancel` with a `SessionID`, sent from another session of the same account, stops the first session's query | `envelopes.hpp` `Cancel`; `chunking.hpp` `cancel_on_timeout` | **contradicted** for a non-admin account | [MS-SSAS] 3.1.4.3.2.1.1.12: with no ConnectionID, SessionID or SPID, "the current session is canceled". Learn, "Cancel Element": "The Cancel command can also be used by administrators to cancel commands executing on connections or sessions other than the currently active session". It names database Administer role members and server administrators | **Send:** do not build time limits on cross-session cancel for a read-only account. Closing the connection, as the fork does by default, remains the documented-safe stop. The namespace is confirmed by analogy: commands are in `…/2003/engine` (2.2.1 `eng`; the `BeginTransaction` example in 4.x). |

### Faults

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 45 | A failed call comes back as a SOAP `Fault` with `faultcode`/`faultstring` | `rowset.cpp` `FindFault` | confirmed | Learn, "Handling Errors and Warnings": a SOAP fault when "The XMLA method did not run"; the fault code is `XMLForAnalysis.0x…`, and `detail` holds an `Error` with `ErrorCode`/`Description` | None. `detail/Error/@ErrorCode` is more useful for classifying than `faultstring` text. |
| 46 | An error can also come inside a normal response as `<root …:empty><Exception/><Messages><Error ErrorCode Description/></Messages></root>` | `rowset.cpp` `FindFault` | confirmed | [MS-SSAS] 2.2.4.1.2 (`emptyresult` has `Exception`, `Messages`); 2.2.4.1.5.1–2.2.4.1.5.2.2 (`ErrorCode` is `xsd:long`) | None. |
| 47 | Faults need checking only in the response's prefix, because "A SOAP Fault REPLACES the body, so it is in the prefix or it is not there" | `client.cpp` `RowCursor::CheckHead`. This is the path the table scan uses | **contradicted** for the exception form | [MS-SSAS] 2.2.4.1.5.1: "An Exception element of type xmla-x:Exception can be returned at any point within a response … a response might contain more than one xmla-x:Exception element". 2.2.4.1.3: the rowset sequence is Schema, row*, Exception, Messages. Learn: "If an error occurs after the … instance has already begun serializing the output … [it] returns an Exception element … at the point of the error … then closes all open elements" | **Accept:** the streaming parser must treat `Exception`, or `Messages` holding an `Error`, anywhere in the document as a failure of the whole result, even after rows have been handed on. `Messages` with only `Warning` is not a failure. **This is the most consequential finding for correctness: a run could otherwise record a short chunk as complete.** |

### Rowsets and types

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 48 | A tabular result is `<root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset">` with `<row>` elements whose children are the columns | `rowset.hpp` | confirmed | [MS-SSAS] 2.2.1 (`xmla-rs`), 2.2.4.1.3, 2.2.4.1.3.1; Learn "Rowset Data Type" | None. |
| 49 | A schema block comes before the rows, names every column in the server's order with its type, and is there by default | `rowset.hpp` `columns`, `column_declared`; `rowset.cpp` `DeclareColumn` | confirmed | [MS-SSAS] 2.2.4.1.3: the Schema is optional and "depends on the value of the Content server property". The `Content` default is "SchemaData" (3.1.4.2.2.1.2.1 table; Learn properties). Learn's example declares `<xsd:complexType name="row"><xsd:choice …><xsd:element name=… type=… sql:field=…/>` | **Accept:** `xsd:choice` as well as `xsd:sequence` (the fork's comment names `sequence`; its code is depth-based, so it copes). Do not set `Content=Data`. |
| 50 | A null column is left out of the row; absence means null | ARCHITECTURE "rowset"; `rowset.hpp` | confirmed, but incomplete | Learn, "Expressing a Null Value": "A missing column element implies that the column is null." | See row 51. |
| 51 | A self-closing child of `<row>` is the empty string, distinct from null | `rowset.hpp` `RowView::Find` ("XMLA sends `<D/>` for the empty string"); `rowset.cpp` | **contradicted** | Learn, same section: "The column element may use the `xsi:nil='true'` attribute to indicate that it has a null value", with the example `<Store_name xsi:nil='true'/>`. The fork has no `nil` handling, so this reads as "" | **Accept:** `xsi:nil="true"` means NULL. Only a self-closing or empty element **without** it is the empty string. Nothing in the spec says that last part outright, but it follows from the two null forms. |
| 52 | Column names that are not valid XML names are escaped as `_xHHHH_` | `rowset.cpp` `DecodeXmlName`; ARCHITECTURE (`_x005B_ProductKey_x005D_`) | confirmed | Learn, "Rowset Data Type" Remarks: "escaped as \_xHHHH\_, where HHHH stands for the four-digit hexadecimal UCS-2 code"; the schema's `sql:field` attribute carries the unencoded name | None. `sql:field` offers a second source for the real name. |
| 53 | Column types are the `type` of the schema's `xsd:element` (`xsd:string`, `xsd:double`, …) | `rowset.hpp` `column_types` | confirmed | [MS-SSAS] 2.2.4.1.3.1: the Schema gives "a dictionary of elements that will appear within each row, and the types of the elements"; Learn example | None. #103 should map the XSD type set in [MS-SSAS] 2.1.5's left column; it lists every atomic type the protocol uses. |
| 54 | A column the schema leaves untyped (an MDX measure) takes its cells' `xsi:type`, widened across cells (integers to `long`, numbers to `double`, else `string`) | `rowset.hpp` `column_types`; `rowset.cpp` `Widen` | not covered | `xsi:type` on values appears only in `mddataset` cell examples (for instance [MS-SSAS] 4.13.2: `<Value xsi:type="xsd:decimal">`). Nothing documents it for a `Format=Tabular` flattened rowset. The widening rule is the fork's own | The prototype should capture an MDX `Format=Tabular` result's shape (names only). Widening `decimal` to `double` loses precision, which bears on "numbers match a Windows client". |
| 55 | The default `Format` for `Execute` is `Multidimensional`, so MDX comes back as `mddataset` unless `Format=Tabular` is sent | `envelopes.cpp` `Execute` | **contradicted** (wording only) | [MS-SSAS] 3.1.4.2.2.1.2.1 table: Format default "Native". Learn: "Native: No format is explicitly specified. Analysis Services returns the appropriate format for the command" | **Send:** no change. Keep `Format=Tabular`. The observed behaviour (MDX → `mddataset` by default) fits `Native`. |
| 56 | `Format=Tabular` flattens an MDX cellset into a rowset | `envelopes.cpp`; `client.cpp` | confirmed | [MS-SSAS] 3.1.4.2.2.1.2.1: "Tabular - Returns a result set using the Rowset data type"; 3.1.4.3.2.1.1.2: a Statement returns "either the xmla-ds:mddataset complex type or the xmla-rs:rowset complex type" | None. |
| 57 | `EVALUATE 'T'` names its columns `T[c]` (encoded); an aliased projection returns `[alias]` | ARCHITECTURE "rowset"; research D13 | not covered | No spec defines DAX result column naming | Observation; keep the fork's three-form matching. |
| 58 | `DBSCHEMA_COLUMNS` reports `DATA_TYPE = 130` (DBTYPE_WSTR) for every tabular column; `TMSCHEMA_COLUMNS` needs administrator rights | research D14; ARCHITECTURE | not covered | [MS-SSAS] 3.1.4.2.2.1.3.3 defines the columns but not what a tabular model reports. `TMSCHEMA_*` is in [MS-SSAS-T], not read here | Observation. For the Go client the Execute result's own schema (row 53) is the type source, not `DBSCHEMA_COLUMNS`. |
| 59 | Rows are flat: a column's value is its element's text | `rowset.cpp` (text of a direct child of `<row>`) | not covered as a claim, and incomplete | [MS-SSAS] 2.2.4.1.3.1.1: rows may hold a nested rowset, one level deep. Learn ("Handling Errors"): inline `error`/`warning` elements can sit "within the appropriate Cell or row element" | **Accept:** reject a column element that has child elements (nested rowset or inline error) rather than read its text as "". DAX `EVALUATE` results do not nest. |

### Addressing

| # | Claim | Where | Verdict | Spec | What the spec says / Go client impact |
|---|---|---|---|---|---|
| 60 | The named-instance redirector on TCP 2382 "has no public specification", so a port must be pinned | ARCHITECTURE "Addressing"; research D9; FR-026; `client.cpp` | **contradicted** | [MS-SSAS] note <395> to 3.2.1: "The default TCP port number for the default instance is 2383. To connect to a named instance, the client first connects to the SQL Browser service on port 2382, gets the list of named instances on the computer by sending a DISCOVER_INSTANCES request, and then examines the response to determine the TCP port number corresponding to the desired named instance." 3.1.4.2.2.1.3.14 defines the rowset: `INSTANCE_NAME` (restriction), `INSTANCE_PORT_NUMBER` `xsd:int`, `INSTANCE_STATE` | **Send:** a pinned port remains valid. An optional instance-name lookup can now be specified as a `Discover DISCOVER_INSTANCES` to port 2382. The fork's finding that 2382 is not [MC-SQLR] is consistent with this. The note does not say whether that `Discover` needs the `Authenticate` loop or sealing first (not covered). It is a prototype question. |

## Tally

| Verdict | Count | Rows |
|---|---|---|
| confirmed | 39 | 1–13, 15, 16, 18, 20, 22–25, 27, 30, 31, 35–41, 45, 46, 48–50, 52, 53, 56 |
| contradicted | 11 | 19, 21, 33, 34, 42, 43, 44, 47, 51, 55, 60 |
| not covered | 10 | 14, 17, 26, 28, 29, 32, 54, 57, 58, 59 |

Three rows have a part that no spec covers, though each is counted under its main verdict:

- row 38: what the server sends on a failed logon;
- row 50: how the empty string is written;
- row 60: whether the lookup on 2382 needs authentication.

Rows 27, 38 and 39 rest on the [MS-SSAS] 4.1 trace, which is informative. Rows 33 and 34 repeat #100, and row 19 repeats #99, #100 and #108.

## What the Go client should do differently from the fork

1. **Scan the whole response stream for `xmla-x:Exception` and `Messages/Error`** (row 47). Fail the result even if rows have already gone to the caller, and say which chunk.
2. **Treat `xsi:nil="true"` as NULL** (row 51). Reject a column element that has child elements (row 59).
3. **Send `EndSession` on an orderly close** (row 42). Classify an invalid-session fault as retryable with a fresh `BeginSession` (row 43).
4. **Stop a query by closing its connection, not by cross-session `Cancel`**, unless the account is known to be an administrator (row 44).
5. **Do not check DIME pad bytes, and do not require NEGO=1 from the server** (rows 6, 17).
6. If a request is ever split across DIME records, give the later records TYPE_T 0 and an empty TYPE (row 8).
7. Cite [MS-SSAS] 2.1.3 for the frame, and [MS-SSAS] note <395> plus `DISCOVER_INSTANCES` if named instances are wanted (rows 19, 60).

Everything else can be ported as the fork has it.

## Open questions for the prototype (#102)

These are the not-covered rows that a real server can settle:

- Row 28: does SSAS accept the BOM in the same sealed frame as the body?
- Row 14: what happens if NEGO is set on the first record?
- Row 54: what does a `Format=Tabular` MDX result declare for measures: a typed schema element or per-cell `xsi:type`? Capture names and types only, no values (map privacy rule).
- Row 47: what does a failure after the first rows look like? For example, a DAX `ERROR()` hit partway through a large `EVALUATE`.
- Row 60: does `DISCOVER_INSTANCES` on 2382 need the `Authenticate` loop and sealing?
- Row 42: what does the `EndSession` reply look like on a sealed connection?
