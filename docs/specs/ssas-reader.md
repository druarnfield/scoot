# SSAS reader spec: compressed binary XML replies, the response encoding key and the SSAS read floor

Assembled on 2 January 2027 from the closed tickets of [the map](https://github.com/druarnfield/scoot/issues/544), ADR 0030 and the glossary. It is written as an addition to the [SSAS source spec](https://github.com/druarnfield/scoot/issues/123) and the specs built since: anything this document does not mention behaves as they say. It states the final rule only: where a later decision amended an earlier one, the amended rule is written here. Words in the glossary (`GLOSSARY.md`) are used as defined there. Facts about today's code are read from `main` at `96c62ef`.

It is one spec for three things the owner tied together: SSAS replies read as compressed binary XML with the text reader kept, the **response encoding** key, and the SSAS read floor. The mark of the floor is not safely met without the binary reader, and the floor's job is what proves the reader.

The reasons for each rule, and what was turned down, are in ADR 0030 and the tickets, and are not repeated. Where this document and the ADR disagree, the ADR is right and this document has a fault.

**Where each rule comes from.**

| Ticket | What it settled or showed |
|---|---|
| #551, its resolution and the owner's eight later decisions | The floor, that binary XML is built and the text reader kept, the key, the rulings on values, the gate |
| #549 | What a compressed reply from real SSAS is |
| #550 | Compression across a network on Azure and on `localhost`, the larger cube, the floor's statements |
| #572 | Binary XML from a capture: its values, its dialect, a throwaway decoder |
| #573 | Microsoft's .NET driver beside scoot, and on the wire |
| #578 | Microsoft's native provider as a witness that reads binary XML, and each thing the real reader needs, tried |
| #579 | The build order, the names, the floor's job and the tests, settled with the owner on 2 January 2027 |

**How to read the markings.**

| Mark | Meaning |
|---|---|
| **Run** | Run on a throwaway branch against SSAS 2022 on a GitHub runner, or on Azure where it says so. Never against the product, which has none of this yet |
| **Not run** | Agreed in conversation or read from source and documents. Nothing was run |
| **Not established** | Nobody knows. The build shows it in the slice named, or declares it untested |
| **Set in the build** | A figure this spec leaves open on purpose, with who fixes it and when |

Every figure for the binary reader in this document is the throwaway reader's. The finished reader's speed is **not established** until slice 6.

## Problem Statement

Scoot reads an SSAS server's replies as plain text XML. Every statement the owner's pipelines send is MDX, half to Tabular models and half to Multidimensional ones, and the scheduled pulls cross a link between two cities that is to be taken as 100 Mbit/s.

- **The stream is large.** Scoot receives about eight times the bytes a result holds as text. On `localhost` that costs nothing. Held to 100 Mbit/s, one Tabular result of a million rows took 66 s as text and 13 s compressed.
- **Text XML is costly for the server to write.** On a large MDX result the server spent 16 to 33 s of CPU on a read as text XML and 7 to 10 s on the same read as compressed binary XML (**run**, #573: its two dense statements, two runs each).
- **The older tools were ahead where it counts.** They receive compressed binary XML through Microsoft's native provider. On a large Tabular MDX result scoot's reader took 1.5 times the old reader's time on `localhost`.
- **Nothing holds the reader's speed.** The Oracle, SQL Server, CSV and Excel readers each have a floor. The SSAS reader has benchmarks against a fake server and no floor.

## Solution

Scoot asks the SSAS server to compress every reply and to send a statement's rows as binary XML, and reads both.

- **Compression is always asked for.** It has no key. A server with compression switched off answers without it, and scoot reads what comes.
- **One key on the SSAS source chooses the response encoding:** `response_encoding: binary | text`. From the slice that finishes the reader the default is `binary`. `text` is the way back to the text reader, and how the two readers are read against each other.
- **The text reader is kept for good.** A server can have binary XML switched off, and some statements need the server's printed text, which binary XML does not carry.
- **The two readers hand on the same values,** but for two differences this spec names. One differential test against real SSAS, in both server modes, is the gate.
- **Scoot says what it got.** When the server answers in another encoding than was asked, `doctor` and one line of a run's log say so, and nothing is refused.
- **The reader is held to a floor:** each of four MDX statements lands in no more than 0.75 of the time the 0.3.2 release's reader takes, on a hosted Windows runner, and the mark is tightened once the finished reader has been measured.

## User Stories

1. As an operator whose runs cross a slow link, I want scoot to ask for compressed replies without my setting anything, so that a pull is not bound by the size of text XML.
2. As an operator, I want a server that has compression switched off to be read all the same, so that a server setting I do not control never stops a run.
3. As an SSAS administrator, I want scoot's reads to cost the server less CPU than they did, so that a scheduled pull weighs less on a server people are querying.
4. As a pipeline author, I want to write nothing new for my pipelines to be read the faster way, so that an upgrade is the whole of the change.
5. As a pipeline author, I want one key on the source that sends every statement back to the text reader, so that I have a way out if a value is read wrongly.
6. As a pipeline author, I want both readers to land the same values, so that the key changes speed and never data.
7. As a pipeline author, I want the places where the two readers may differ written down, so that I know what the key can change.
8. As a pipeline author whose pipeline overrides an undeclared MDX column to text, I want `plan` to tell me the statement is read as text and name the column, so that I know why it is not the faster read.
9. As a pipeline author, I want chunk values to be the same whatever the response encoding, so that `group_replace` never replaces a different group because of a key on the source.
10. As an on-call engineer, I want a value the binary reader cannot read to fail the run by name, with the declared type, the type sent and the key that reads the source as text, so that I am never told the connection was lost when it was not.
11. As an on-call engineer, I want `doctor` to say which response encoding the server answered in, so that I can see a server with binary XML switched off before a run.
12. As an on-call engineer, I want one line of a run's log when the server answers in another encoding than was asked, so that a slower run has its cause beside it.
13. As an on-call engineer, I want a fault the server raises among the rows to carry the same kind, code and words in either encoding, so that a runbook written for one holds for the other.
14. As a maintainer, I want a floor's job that times the new reader beside the 0.3.2 reader on one machine, so that a change that slows the reader is seen as a ratio that does not move with the runner's processor.
15. As a maintainer, I want the job to report a read held to 100 Mbit/s, Microsoft's .NET driver, DAX, memory and the server's CPU, so that I can see what a change did beyond the mark.
16. As a maintainer, I want the differential test to fail on any cell that differs outside the named differences, so that either reader can be changed without a silent change in values.
17. As a maintainer, I want the decoder tested by cases made from Microsoft's documents alone, by someone who has not seen it, so that a misreading shared by the reader and its fake server does not pass unseen.
18. As a maintainer, I want each slice to be a pull request with a named proof, so that a half-built reader never becomes the default.
19. As a reader of the docs, I want what was never tried (another server version, real data, a real network) declared untested, so that I do not take a runner's figure for production's.

## Implementation Decisions

### 1. Scope, and what stands

- **In.** Compression asked for and decoded. A reader of binary XML rowsets beside the text reader. The key `response_encoding`. The rulings on values, which change what the text reader lands in one case. What `plan`, `doctor` and a run's log say. The SSAS read floor, its job and its workflow. The differential test.
- **Only replies.** Scoot's own requests stay plain `text/xml`, never binary and never compressed, as Microsoft's native provider's are (**run**, #578).
- **Only rowsets.** Scoot never asks for a cellset.
- **Everything else stands:** the login over NTLM, the session, the sealing of frames, the time limit, cancelling by closing the socket, retries, chunks, the table function (ADRs 0010, 0011, 0012, 0015), the types an SSAS source lands (`docs/reference/ssas-types.md`) and every code not named in section 10.
- **Prior work, none of it merged or to be merged as it stands:** branches `research/ssas-compressed-capture` (the decode stage), `research/ssas-binxml` (the binary decoder, about 1,000 lines), `ssas-readers/550`, `ssas-readers/573` and `ssas-readers/578` (harnesses, a relay, reports).

### 2. The build order and its checkpoints

Settled by the owner. Each slice is at least one ticket, cut from this spec afterwards. **Each is a checkpoint: a pull request the owner reads, with its named proof, before the next slice starts.**

| | Slice | Proof the pull request carries |
|---|---|---|
| 1 | **Compression.** Asked for from the first record and decoded; the text reader untouched. The floor's job and workflow, which report and hold nothing yet, with every line of section 11 that does not need the binary reader. It may go out in a release by itself, and may be cut into two tickets, compression and then the job, both before slice 2 | The live suite passes in both modes with every reply compressed. The decoder agrees with a second decoder on every block of the captured replies and is fuzzed. The floor's job has run twice, and its figures are in the pull request. The independent harness's result for the decompressor (Testing Decisions) |
| 2 | **The text reader's rulings** of section 6: a 4-byte real widened, a plain NaN, negative zero as `0`. This changes what the text reader lands | A table of cases for the three rulings, and the text of the release note |
| 3 | **The binary decoder, alone,** as a package behind one interface, and the fake server's binary writer | Every reply the fake server can write, read back to the same tree as its text twin. A reply cut at every byte. Hand-made lengths. Fuzzed. The independent harness's result for the decoder (Testing Decisions) |
| 4 | **The binary rowset reader** behind the one `Rows`, the refusal by name of a type pair with no entry, and the key `response_encoding`, whose default is still `text`. `doctor`'s statement follows the key from here. The floor's job gains its lines under `binary`, and reports the server's CPU under `binary` over 0.3.2's and beside the .NET driver's. The differential test first runs here | The differential test passes in both modes by value over the whole type coverage, with the statements that need slice 5 (a typed value in a string column) skipped by name in the test, and fails with the rulings switched off. The Linux trial of the Testing Decisions |
| 5 | **What the rulings need:** the entries and the printing for a typed value in a string column, which slice 4 refuses, the statement read as text with its `plan` warning, the values statement | Every skip of slice 4 removed from the differential test, and its landed half. A statement read as text and the next as binary on one connection. The refusal shown by a type pair the fake server makes, with its words |
| 6 | **The default becomes `binary`.** What `doctor` and the log say, the docs, the release note. The floor is held at 0.75 from here. The server's CPU is held at 0.75 on the four statements from here too | The floor's two attempts, under 0.75 on all four statements. A server with binary XML switched off, and one with compression switched off, read, and named by `doctor` and the log; against the one with compression switched off, the differential test's whole type coverage once, which is the test of plain binary. On the runner the two are `Network\Responses\EnableBinaryXML` and `EnableCompression` set to 0 in `msmdsrv.ini`, one at a time and both, as #578 set them |
| 7 | **Tightening.** The owner sets the mark once, by hand (section 11), and with it the mark for the server's CPU | The two attempts it is set from, recorded in the maintainers' benchmarks page |

- **The key arrives in slice 4,** with both its values, and its default is `text` until slice 6. Before slice 4 there is no such key, and `validate` refuses it as it refuses any key it does not know.
- **The floor's job only reports until slice 6.** Compressed text, landed on `localhost`, sits at 0.57 to 0.74 of 0.3.2 (**run**, #578, one run), with the mostly empty Tabular statement at 0.74: held from slice 1 the mark would fail on noise for a reader it was not set for.
- **Each slice adds its lines to the user docs it touches:** the SSAS source's keys, its types, the codes, `doctor`'s checks, and what is tested.

### 3. What scoot asks for

The OPTIONS byte of a record carries two bits that ask for a reply's form: `0x10` for compression and `0x08` for binary XML. The server answers each bit by itself, echoes it in its own OPTIONS byte, and names the reply's form in its TYPE (**run**, #549, #578):

| Asked | The reply's TYPE |
|---|---|
| neither | `text/xml` |
| compression | `application/xml+xpress` |
| binary XML | `application/sx` |
| both | `application/sx+xpress` |

- **Compression is asked for on every record from the first,** the login's included. With it asked, the first login reply is still `text/xml` and the later ones are compressed (**run**).
- **Binary XML is asked for only on the message that carries a statement:** a pipeline's, and `doctor`'s fixed one. Never on the login, nor on the message that begins or ends the session. So the login reads no binary XML and the session's close is unchanged. (Asked for on the message that ends a session, that reply is binary too: **run**, #573.)
- **The server keeps no state between messages:** one connection asked for a different form before each of ten statements and got each as asked (**run**, one-row statements; that it holds for any statement is inferred). So the response encoding is chosen for each statement, within one session.
- **Scoot reads each reply as what its TYPE says, never as what was asked.** This is the whole of how a server with binary XML or compression switched off is read: it does not refuse, it answers in what it still has, and the TYPE says which (**run**, all sixteen combinations of what is asked and what is switched off, one-row statements).
- **Scoot never asks for binary XML without compression.** Plain `application/sx` is read if a server sends it, since a server with compression switched off will, and it is larger on the wire than compressed text.
- **Nothing else is sent with a statement.** None of the properties Microsoft's provider or .NET driver sends changed a reply's bytes or its time (**run**, #573, #578).

### 4. Compression

What a compressed reply is, as real SSAS 2022 sends it (**run**, #549, two runs that agree byte for byte, walked again by an observer's own decoder):

- A message is a run of blocks. Each holds at most 65,535 bytes of original data; the last holds the remainder. Blocks do not line up with sealed frames or DIME records.
- A block whose compressed size equals its original size is stored: its bytes are the plain bytes.
- The unused bits of a block's last flag word are ones. When the last flag word is used up exactly, four more bytes `ff ff ff ff` follow inside the compressed size. So the next block is found by the compressed size, not by where the decoder stopped.
- Decompressed, a compressed reply is the uncompressed reply byte for byte, in text and in binary.

The decode stage sits where the client already chooses by a message's TYPE (the SSAS source spec's compression seam). The decoder copies a match in runs and not byte by byte: on a client of two cores that took a further 0.19 and 0.21 off the ratio on the larger cube's two statements, 0.76 to 0.57 and 0.69 to 0.48 (**run**, #550, on Azure). It adds no dependency.

A block of equal sizes is always read as stored: the decoder cannot tell another case, and none was seen. **Not established:** a block with a compressed size above its original; an empty block; any compression level but the installer's 9. The decoder reads a block with a compressed size above its original as compressed data, by the algorithm of [MS-SSAS] 3.2.5, as the documents have it: one was never seen from a server. (The owner's ruling of 2 January 2027 on the documents' cases, which replaces "refuses it, naming the block, and does not guess".)

The decoder also refuses a block for its size and for what is left in it, each the owner's ruling of 2 January 2027:

- **Its size.** A block of more than 16 MiB of original data, or of more than twice that compressed, is refused by its number. The figure is **set in the build**.
- **What is left in it.** A compressed block with data left after its original size is reached is refused by its number, but for exactly four bytes after a flag word that is used up. Otherwise a block that said too low an original size would be read short, with no error.

### 5. The binary reader

Binary XML ([MS-BINXML], with [MS-SSAS] 2.1.5) as SSAS 2022 sends it (**run**, #572: two decoders written apart read 96 statements, 47 on Multidimensional and 49 on Tabular, and #578: Microsoft's native provider handed over the same cells from the same bytes, but for dates, which the provider rounds to the millisecond).

- **As documented.** Version 1, UTF-16, an XML declaration first. No extension token, nested document, CDATA or unpaired surrogate was met. One row of Microsoft's table is the wrong way round against the wire: `xsd:double` is `SQL-FLOAT`, 8 bytes, and `xsd:float` is `SQL-REAL`.
- **Column names are ordinal.** A cell's element is `C0`, `C1` and so on, and the schema block's `name` says the same. The number is padded with zeros to as many digits as the number of columns has: `C0` to `C8` for nine columns, `C00` to `C09` for ten. (The owner's ruling of 2 January 2027, which records it. The names were read from captures for 1, 3, 4, 5, 6, 7, 10, 12, 19, 29, 30 and 44 columns (**run**, #572's). No reply of nine columns was seen.) `sql:field` holds the real name, so the columns a caller sees are the text reply's.
- **The schema block arrives as in text,** element for element, with the same declared types.
- **A cell carries no `xsi:type`.** The value's own type says what the attribute says in text.
- **A null is an absent element, an empty string an element with no value, an empty result the schema block with no rows,** all as in text.
- **A fault is the same SOAP fault,** before the first row or after rows have begun, with the text reply's kind, code and words (**run** under compression, in both encodings, from a DAX statement). A fault after rows in plain binary was seen once, on the throwaway decoder, from a DAX statement (**run**, #572). **Not established:** a fault after rows from an MDX statement.
- **An error cell** is absent on Multidimensional, and the row reads; on Tabular the statement fails whole. The same in both encodings.

**The reader is strict.** It refuses any byte outside the grammar, a nested document and a DOCTYPE, naming where. The reader of a reply's rows also refuses an extension token by name, which the documents have a parser read past: what is inside an extension's length is not read, so one could hide rows with no error (the owner's ruling of 2 January 2027). It accepts a name declared anywhere in a reply: in the rowsets read, every column's name came at the start, but a cellset reply declared one 85 MB in, and a fault after 299,998 rows declares its own names (`Exception`, `Messages` and the rest) after those rows, so a late declaration happens on this server, in a rowset too, for a fault's names (**run**: the last definition is at byte 4,507,730 of that reply's 4,507,750, which #578's reader counts as 4,507,736, and #591's writer, which declares them there, gives the reply #572's length). It is **not established** for a column's name; slice 3 proves that from the fake server. (The owner's ruling of 2 January 2027, which replaces "not established for a rowset".)

**It is one `Rows`.** The binary rowset reader, the head of a reply and the reading of faults and messages among rows sit behind the `Rows` the text reader gives, with the text reader's error kinds, its time limit and its cancelling. A caller cannot tell which reader it has but by the two differences of section 6.

**Limits.** No length read from the wire is trusted for an allocation ahead of the bytes that have arrived. A name is bounded at 1 MiB, as the text reader bounds a tag. A reply defines at most 65,536 names and qnames together between two flushes, and the names are at most 16 MiB together, in the bytes the reply stores them in (the owner's rulings of 2 January 2027). A value has no bound: an element's text has none in text either, and an attribute's value has none here, where the text reader bounds it with its tag (the owner's ruling of 2 January 2027). Elements nest at most 256 deep. The figures are **set in the build,** in slice 3, and said in its pull request. (**Run** on the throwaway reader: one bound, on a string's length. Hand-made bytes were not tried.)

**The type pairs the reader has an entry for.** A pair is a column's declared type and the type a cell of it was sent as. These are the pairs a statement was seen to return (**run**, #572, #578):

| Declared | Sent as |
|---|---|
| `xsd:long` | `SQL-BIGINT` |
| `xsd:int` | `SQL-INT` |
| `xsd:short` | `SQL-SMALLINT` |
| `xsd:unsignedByte` | `XSD-BYTE` |
| `xsd:unsignedShort` | `XSD-UNSIGNEDSHORT` |
| `xsd:unsignedInt` | `XSD-UNSIGNEDINT` |
| `xsd:double` | `SQL-FLOAT` |
| `xsd:float` | `SQL-REAL` |
| `xsd:decimal` | `SQL-MONEY` |
| `xsd:dateTime` | `SQL-DATETIME` |
| `xsd:boolean` | `XSD-BOOLEAN` |
| `xsd:string` | `SQL-NVARCHAR`; and, for a member's key, value or property, `SQL-DATETIME`, `SQL-BIGINT`, `SQL-INT`, `SQL-SMALLINT`, `XSD-BYTE`, `SQL-FLOAT`, `SQL-MONEY` |
| none (an undeclared MDX cell) | the value's own type, any of the above |

- A pair is exact: a declared type with a sent type of another row has no entry. (`xsd:unsignedLong` sent as `SQL-BIGINT`, seen in one of the server's own rowsets, is such a pair.)
- On Tabular only `SQL-BIGINT` was seen in a string column; a double or a currency there was seen on Multidimensional only.
- **A pair with no entry is refused** (section 10). It is not read again as text by itself, and it is never reported as a lost connection, as the throwaway reader reported it (#578's observer).

### 6. Values: what both readers hand on

The owner's rulings. The value each reader hands on is the value after these are applied.

| Case | Ruling |
|---|---|
| Negative zero | Both readers hand on `0`. The binary reader drops the sign |
| NaN | Both hand on a plain NaN. The bits are not kept, and any NaN equals any other |
| A 4-byte real (`xsd:float`) | Both hand on the real itself, widened to a double. **This changes the text reader,** which today parses the nine printed digits as a double and so lands a different value. The release notes say so |
| A number in an `xsd:float` cell past the range of a 4-byte real | The read fails with `extract_failed`, naming the column and the row (the owner's ruling of 2 January 2027): not clamped to infinity, not read as a double |
| A date | Both hand on the server's tick of 1/300 s rounded to the microsecond, as the text reply prints it (`.003333`) |
| A date in a column declared a string | Both hand on the string the text reply prints. The declared type rules |
| An integer or a currency in a column declared a string | The same: the string the text reply prints. A currency prints with no trailing zeros (`2`, `1.5`, `1234.5`) |
| A boolean in a column declared a string | Refused by name (section 10), until a pipeline's statement is seen to return one. It was seen only in the server's own rowsets, and how the text reply spells it is not recorded |
| A double in a column declared a string | The binary reader prints the shortest spelling that gives back the same value, in the server's own form: a point after the first digit, `E` and the exponent left out when it is zero, zero as `0` (`2.29`, `2.E-2`). **The second allowed difference,** below |
| A string with a character XML cannot carry | The binary reader reads it. The text reader goes on refusing the cell. **The first allowed difference.** But for an unpaired surrogate: the binary reader refuses it, and what the text reader does with one is **not established** |
| An undeclared MDX cell | Its own type and value, the same from both, except under an override that needs the server's printed text (section 7) |

**The two allowed differences** in the values handed on, and there are no others. A refusal (section 10) is not one of them: where the binary reader has no entry for a type pair that the text reader reads, the read fails by name with its way out, and no value is handed on.

1. **A string holding a character XML cannot carry** (U+0001, say). The text reply is then not well-formed XML and the text reader refuses the cell; binary carries the string and the binary reader reads it. A string with an unpaired surrogate is refused by the binary reader, and what the text reader does with one is **not established** (the owner's ruling of 2 January 2027).
2. **The spelling of a double in a column declared a string.** The value is exact in both. The server's own last digit is sometimes not the shortest spelling's: in a made sample of 15.7 million doubles about 7% differed, each reading back to the same bits (**run**, #578; the rate is the sample's, not a rate for doubles in general, and no double that needs 17 digits was seen in a string column).

**Carried as it is today, in both readers:** an undeclared currency cell with no override passes through a double and can lose digits, as `docs/reference/ssas-types.md` says. A decimal with more than four places fails the text read; the server rounded to four places before either encoding in every case tried, so that failure may never be met, and what binary does with such a value is **not established**.

**Not established,** to be shown in slice 5 or declared untested: a date off midnight in a column declared a string (every one seen was a midnight, so how its fraction prints is untried).

### 7. A statement read as text

With `response_encoding: binary`, two kinds of statement are still read as text, each for itself, on the same connection as the others.

- **A pipeline's statement with an undeclared MDX column overridden to a type that reads the cell as the server printed it:** `nvarchar(n)`, and any other type not listed in the table of overrides in `docs/reference/ssas-types.md`. Binary XML does not carry the server's printed text of a number. `plan` gives the warning `read_as_text`, naming the column and its override (section 10). For a chunked pipeline this is every chunk's statement.
- **An override to a decimal or integer type, to `float` or `real`, or to a date type does not.** Binary carries a currency, an integer, a double and a date exactly, so those statements are read as binary. No pipeline of the owner's overrides an undeclared column to text today.
- **A values statement, always.** A chunk value is an identity: the groups a `group_replace` replaces are named by it. A double in a string column may be spelled differently in binary (the second allowed difference), and a chunk value must not change with a key on the source. A values statement is one small column.

`doctor`'s fixed statement is read in the source's response encoding from slice 4, as any statement is; what `doctor` says of the answer (section 9) arrives in slice 6.

**`plan`'s read of a statement's columns always asks for text.** It hands on no cell, and the schema block is the same in both response encodings.

### 8. The key

```yaml
# sources/sales_cube.yaml
type: ssas
host: {env: SSAS_HOST}
database: Sales
user: {env: SSAS_USER}
password: {env: SSAS_PASSWORD}
response_encoding: text      # optional; binary (the default from slice 6) or text
```

- **`response_encoding: binary | text`,** on an SSAS source, optional. It says which response encoding scoot asks for on a statement.
- **`validate` refuses** the key on a source that is not SSAS, and any value but `binary` or `text`.
- **It is not a setting for compression.** `text` is compressed text. Compression has no key.
- **It sets what is asked, not what is read.** Scoot reads what the server sends (section 3) and says when that is not what was asked (section 9).

### 9. What `doctor` and a run say

- **`doctor`.** `source_connects` for an SSAS source says the response encoding its fixed statement was answered in, and whether it was compressed: "replies are compressed binary XML". When that is not what was asked, it says which server setting is the likely cause: "replies are compressed text XML: binary XML is switched off on the server". It is not a failure.
- **A run.** One warning event, `response_not_as_asked`, once for a pipeline run, with the fields of section 10, when a statement of the run is answered in another response encoding, or without the compression, that was asked. Not once a chunk.
- **Nothing is refused** for it.
- **A statement read as text by section 7** is not this: it was asked as text. `plan` says so ahead of the run.

### 10. The engine interface: codes and fields

The names below become a contract once released (ADR 0007).

| Name | Kind | What it is |
|---|---|---|
| `response_encoding` | a key of an SSAS source file | Section 8. In the source file's JSON Schema |
| `read_as_text` | `plan` warning | A pipeline's statement is read as text although the source asks for binary, because an undeclared MDX column is overridden to a type that reads each cell as the server printed it. It names the column and the override. The way out: nothing to do, or override the column to a number or a date type |
| `response_not_as_asked` | event, a warning | Section 9. Fields: `asked` and `answered`, each `binary` or `text`; `asked_compressed` and `answered_compressed`, each true or false |
| `extract_failed` | failure, unchanged | A cell of a type pair the binary reader has no entry for. No new code. The message has fixed words: "column X is declared `xsd:…` and a cell of it was sent as `…`, which scoot does not read from binary XML: set `response_encoding: text` on the source to read it as text". It never holds the cell's value |

- **The words of `doctor`, the event and the refusal may be tuned** in the pull requests of slices 5 and 6, which the owner reads.
- **The refusal of a type pair is an error of the client's `Response` kind,** as a cell that does not fit is today, so that it is never retried as a lost connection and never worded as one.
- **The event also reports a reply sent without the compression asked,** which is why its name does not say "encoding": compression is not a response encoding.

### 11. The SSAS read floor

**The floor.** Each of four MDX statements lands in no more than 0.75 of the time the 0.3.2 release's reader takes to land it, on a hosted Windows runner, with the server on `localhost`.

**Where and how it is measured.**

- By the workflow `SSAS read floor`, on a `windows-2022` runner, two jobs for each server mode, one for the four statements of the floor and one for what is reported, started by hand (`gh workflow run "SSAS read floor"`) or by a push to a branch named `ssas-floor/<name>`. No pull request runs it. The measurement is run by `make test-ssas-floor`. It is recorded in `docs/maintainers/benchmarks.md`, as the other floors are.
- **A slow processor ends a job at once.** Before SSAS is installed, a job that drew a processor on the repository's list of slow ones (`scripts/ssas-runner/floor-processor.sh`) stops, having measured nothing, and is started again. The workflow's input `any_processor` switches the check off for one run. (The owner's idea, 2 January 2027.)
- The measuring of a job stops itself after 45 minutes and names the line and the read it was in, because GitHub keeps no log of a job that it forces to end inside a step. (The owner's ruling of 2 January 2027.)
- No self-hosted runner and no Azure machine. Both sides are scoot builds on one machine in one job, and the ratios across a network on Azure were close to those on `localhost` (**run**, #550).
- **The 0.3.2 side** is built in the job from the tag `v0.3.2`, with the floor's small harness program laid over that checkout. Not the released `scoot.exe`, which cannot stop at the extract stage. The Linux binaries of both sides are built in a job of their own (the owner's ruling of 2 January 2027).
- **What is timed** is the extract stage on scoot's default path: a process for each read, the clock from opening the connection to the last row landed in the extract table. Process start and opening DuckDB are left out, for every arm alike.
- **Rounds.** For each statement, one read by each arm that is not counted, then five counted rounds, the arms moving on by one each round. A statement's figure is the middle of its five rounds' ratios, the new build's time over 0.3.2's.
- **Values.** On the read that is not counted, the extract tables of the arms must give the same digest, or the job fails whatever the times.

**The four statements and their data,** all generated. They are not written out here: the statements and the generators of both databases are under `_readers/` on branches `ssas-readers/550` (at `3b19e92`) and `ssas-readers/578` (at `c8f56c8`), which are kept until slice 1 carries them into the repo.

| Mode | Data | Statement | Rows |
|---|---|---|---|
| Tabular | Database `bench`: a fact table of 5,000,000 rows | **Dense:** the grid (not the grid by channel) | 1,000,000, 5 columns |
| Tabular | The same | **Mostly empty:** measures that are blank for three customers in four | 1,000,000 |
| Multidimensional | The larger cube: cube `Bench` in database `benchmd`, four dimensions and three measures over a fact table of 2,000,000 rows, one partition | **Dense:** customers by days, empty rows left out | 2,000,000, 5 columns |
| Multidimensional | The same | **Mostly empty:** products by channels by days, empty rows kept, three in four empty | 2,000,000, 6 columns |

**How the larger cube reaches the runner.** It is built in the job each time: a SQL Server Express installed on the runner, the generated fact table, the cube defined by a script and processed (about 6 s, **run**, #550). Nothing is stored in the repo or in a release.

**Failing.** One job is one attempt, and ends red when any statement's figure is over the mark. The floor is judged as the other floors are, on two attempts: a statement fails the floor when it is over the mark in both. An arm that changes nothing moved by 0.03 to 0.04 between rounds (**run**, #550), so one attempt within that of the mark decides nothing.

**When it holds.** The job reports and holds nothing until slice 6. From slice 6 it holds 0.75.

**Tightening.** After the finished reader's first two attempts the owner tightens the mark once, by hand: the worst statement's middle ratio over both attempts, plus 0.10, one mark for all four statements, and never looser than 0.75. On the one run so far (**run**, #578, the throwaway reader: 0.46, 0.61, 0.38, 0.39) that gives 0.71, set by the mostly empty Tabular statement. The price is on the larger cube: from 0.38 its read could lose much of its speed before the floor fails.

**The server's CPU.** It joins the floor in steps, on the four statements alone (the owner's ruling of 2 January 2027):

- From slice 4 the job reports, for each of the four, the server's CPU under `binary` over 0.3.2's, and beside the .NET driver's.
- From slice 6 it holds a mark of 0.75 on that CPU over 0.3.2's, judged as the time is: one job is one attempt, and a statement fails when it is over the mark in both of two.
- At slice 7 the owner tightens it once, by the same rule as the time's mark.

**Reported in the same workflow and held to nothing.** Three counted rounds each. Slice 1's job carries every line below that does not need the binary reader, which is all of them but the lines under `binary`; slice 4 adds those.

- The four statements under each value of the key the build accepts. From slice 4 that is `binary` and `text`, so the finished reader's first landed figures exist before it becomes the default; after slice 6 the line is `text`, the way back.
- **A read held to 100 Mbit/s:** the dense statement of each mode, the default path against 0.3.2, both read through a small relay on the runner that holds what it forwards to the rate. Neither build has a hook in its sockets. It holds bandwidth only: no latency, no loss.
- **Microsoft's .NET driver** (ADOMD.NET on .NET 8, through a data reader) on the four statements. It reads every cell to its typed value and drops it, while scoot lands its rows, and the summary says so. It reads compressed text: it never asked for binary XML in any setting tried (**run**, #573). It pays about 1.2 s once a process, so it is not timed on a small statement.
- **DAX:** the fact table of `bench` in Tabular and the customers table in Multidimensional.
- **The sample cube's two statements,** on the Adventure Works database `awmd` that `scripts/ssas-runner/setup.ps1` already restores on the runner. Most of their time is the server working out the statement, which no response encoding shortens: on the mostly empty one compressed binary took 0.83 to 0.87 of the text reader's time, rows dropped (**run**, #572, #573).
- **Peak memory** of each arm's process, which takes in DuckDB's table.
- **The server's CPU** over each read, as `msmdsrv` used it. The probe stops the timing if it cannot read the figure: a silent `0.00` was once taken for a reading. On the four statements it is held from slice 6, as above.
- **The Linux binary's ratio,** on the dense statement of each mode, under WSL 2 on the same runner. If WSL cannot reach the runner's server, the line says it was not measured and the job does not fail. (**Run**, #578: the Linux build logged in and read one and three rows on Tabular this way. Nothing large.)
- The summary names each job's processor. The two modes have drawn different processors in every run so far.

**A reason to measure it again:** a change to the client, to either reader, to the decoder or to the table function, or a move of Go or DuckDB.

### 12. Where today's code stands

Read from `main` at `96c62ef`.

- `internal/xmla` asks for neither compression nor binary XML, chooses the decode stage by each message's TYPE, and refuses anything but `text/xml`. The OPTIONS byte is one internal setting; it becomes a choice for each message.
- The row reader (`rows.go`), the head of a reply (`query.go`) and the faults among rows (`faults.go`) each gain a binary twin behind the one `Rows`.
- `Value.Text`, a cell's printed text, is set for a cell of an undeclared column only (`rows.go`). `internal/ssas/reading.go` lands it under an override to text, and reads a decimal override from a decimal or integer cell. Section 7 follows from this.
- A values statement's column must be declared an integer, a string or a date (`internal/ssas/valuesstatement.go`).
- `parseValue` reads `xsd:float` as a 64-bit double (`value.go`): the ruling on a 4-byte real changes it.
- The fake server `xmlatest` writes text XML only, and the 29 recorded replies are text.
- `doctor` logs in and runs one fixed statement, `EVALUATE ROW("ok", 1)` (`docs/reference/doctor-checks.md`).
- The live suite runs on `windows-2022` in both modes for a change that touches the SSAS code, weekly, and on demand (`.github/workflows/ssas.yml`); `make test-ssas` runs it against the SSAS VM by hand.

## Testing Decisions

A good test here checks what a caller can observe: the value a reader hands on, the rows in an extract table, a `plan` warning, a log line's fields, the words of an error. It does not check which bytes were asked for except where section 3 makes that the behaviour.

**The differential test is the gate.** It is in the live suite, against real SSAS, in both server modes.

- **By value.** Every statement of the type coverage is read with `response_encoding: text` and with `binary`, and each cell the two readers hand on is compared by type and value after the rulings of section 6, NaN equal to NaN. It fails on any cell that differs outside the two allowed differences.
- **As landed,** from slice 5. A second, smaller check: for the statements that can be landed, the rows in the extract table are compared, DuckDB's column types included. Either check failing fails the job.
- **The two allowed differences are asserted, not skipped.** For the string XML cannot carry: the text read of the statement fails, naming the cell, and the binary read gives the string. For a double in a string column: the two strings parse to the same double.
- **It must be able to fail.** Slice 4 shows it failing with the rulings switched off, by a switch that only a test can reach, as the first cut had one in the readers, over at least negative zero and the 4-byte real, which are what the first cut failed on; the product gains no key or flag for it (**run** on the first cut: 6 differences in each mode with them off, none with them on, over 40,104 and 83,924 cells).
- **The type coverage** is the statements of #572 and #578, on branches `research/ssas-binxml` (at `158bba4`) and `ssas-readers/578` (at `c8f56c8`), which are kept until slice 4 carries them into the repo: integers at their limits, doubles with the infinities and NaN, negative zero, 4-byte reals at their limits, currency ending in zeros, dates at one, two and 299 ticks, booleans, strings (empty, with spaces, non-ASCII, beyond the BMP, at the lengths where a length's encoding grows), nulls, member keys, values and properties of several types, undeclared MDX cells of each type and a column whose cells change type down the rows, in DAX and MDX. Slice 5 adds an undeclared currency cell under a decimal override.
- **What the first cut did not cover and the built test must:** the landed check failing the job (it only reported); NaN under its ruling; a double in a string column.
- **The string XML cannot carry is asserted by value only.** No statement tried could land one: the MDX cell is a string in an undeclared column, which both readers refuse when landed, and DAX will not make one (#578's observer). As landed it is declared untested, unless slice 5 finds a statement that lands one.

**Where it runs.**

- **In CI,** on the `windows-2022` runner in both modes, on every change that touches the SSAS code, weekly and on demand, as the live suite does today.
- **From Linux.** Slice 4's pull request tries the whole differential test under WSL 2 on the runner, in both modes. If every statement reads there, it becomes a job in CI from that slice on, and a hand run against the SSAS VM (`make test-ssas`) is kept only for once before the release. If it does not, the pull request says what failed, and the test is run from Linux by hand against the SSAS VM at the checkpoints of slices 4 and 6 and before the release. The owner makes the call on reading that pull request. Starting the VM needs the owner's yes each time (`docs/agents/ssas-vm.md`).

**The independent harness.** The fake server's binary writer and the decoder are written by the same hand, so a misreading of Microsoft's documents would pass on both sides. A second writer, made from the documents alone, is the check for that. The owner expects it may not work and wants it tried.

- **What it covers:** the binary XML decoder (bytes in, a document tree out) and the decompressor (compressed blocks in, bytes out). Not the rowset reader, the rulings of section 6 or the printing: the documents do not say them, and the differential test against a real server proves those.
- **Who writes it:** a fresh agent, never the agent building the slice. It has two tickets of its own, cut with this spec's others: one for the decompressor beside slice 1, one for the decoder beside slice 3.
- **What it is given,** and nothing else of scoot: the Go interface, a description of the tree the decoder returns, and links to Microsoft's published documents ([MS-BINXML], [MS-SSAS], [MS-XCA]), which it fetches and which are never committed.
- **It is kept from the code by what it is handed, not by instruction.** It works in a directory that holds only its own module, the interface, the tree's description and the links. It has no checkout of scoot, and sees no ticket and no wire dump.
- **The interface and the tree's description come first.** The slice's builder writes them as the slice's first commit, before any decoder exists, and the harness agent starts from that commit. A later change to either goes through the orchestrator to both agents. For the decompressor the interface is bytes in, bytes out.
- **The tree holds typed values in the documents' own terms:** an element's name, its attributes, and each value as its documented type and value. Not raw tokens: the harness tests that a value is decoded right, not only that the bytes parse.
- **What it makes:** its own writer of binary XML and its own compressor, in a Go module of its own, `harness/ssas-documents/` at the repo's root, with its own `go.mod` that imports nothing of scoot's. That program generates the cases, which are committed under `internal/xmla/testdata/documents/`, each a pair of files: the bytes, and the expected tree as JSON (for the decompressor, the expected bytes).
- **The slice's builder writes scoot's test that reads the cases.** The orchestrator runs it and hands the harness agent each failure: the case's name, what was expected and what came out. The agent works a failure out from the documents.
- **What it owns and reports.** It owns its module and its case files and nothing else; the orchestrator commits them to the slice's branch. Its report is the list of cases, which passed, each failure with the section of the document it rests on, and each thing it raised.
- **A failure the documents do not settle is raised** to the orchestrator and the owner. The owner rules one of three ways:
  - **scoot is wrong,** and is fixed;
  - **the server departs from the published protocol.** Scoot reads the server. The first is already known: Microsoft's table has `xsd:double` and `xsd:float` the wrong way round against the wire (section 5);
  - **refused by design.** The documents allow it and scoot refuses it on purpose, as it does a nested document and a DOCTYPE (section 5). The case's expected result becomes a refusal.
- **Every ruling of the second and third kind is recorded** in `docs/maintainers/where-ssas-departs-from-its-documents.md`, with the document's section, the reason, and for a departure the capture that shows what the server does. The case is marked and kept, never deleted.
- **It is part of the proof of slices 1 and 3.** Each failure is fixed or ruled on before the slice merges. If the owner, reading either slice's pull request, judges the harness is not working, the pull request says why and that slice's other proofs stand alone.

**Without a server.**

| Seam | Covers |
|---|---|
| **The binary decoder's one interface** | Every reply the fake server can write, read to the same tree as its text twin; a reply cut at every byte; hand-made lengths and nesting past the limits; a name declared late; fuzzing |
| **The fake server,** which gains a binary writer and compression | The text reader's tests of queries, faults, undeclared columns, cuts and splits, each run in both encodings through one differential helper, not written twice. A fault before the first row and after rows. A type pair with no entry. A reply in another encoding than asked. A statement read as text and the next as binary on one connection |
| **The decode stage** | Blocks captured again in slice 1 and committed as small fixtures, since the artifacts of #549's runs expire: a stored block, each position of the last flag word, the extra word; agreement with a second decoder, `klauspost/compress/xpress`, which agreed with the research's decoder on every block of #549 and is a test's dependency only; fuzzing |
| **The pure modules** | The table of cases of the rulings; the printing of each typed value in a string column; `validate` for the key; the `plan` warning as a golden file |
| **The engine interface** | `plan` gives `read_as_text`; a run's log gives `response_not_as_asked` once; the refusal is `extract_failed` with its words; a values statement's chunk values are the same under both values of the key |

The allocation ceilings of `internal/xmla/alloc_test.go` gain the binary reader's workloads.

**Contract tests** pin the new key in the source file's JSON Schema, the warning and the event with their fields, and the words of the refusal.

**Declared untested,** on the what-is-tested page, from the slice that ships the reader:

- any server version but SSAS 2022, at any settings but the installer's but for the two switches of section 3;
- real data: every large result is generated and regular, and compresses 12 to 24 times;
- a real network: a rate held by a relay has no latency and no loss, and every floor figure is `localhost`'s;
- a decimal with more than four places, and `xsi:nil`: the server would make neither;
- plain binary XML without compression on a large result. It is tested to the extent of slice 6's proof: the type coverage read once from a server with compression switched off. Scoot never asks for it (section 3).
- Power BI and Azure Analysis Services;
- Kerberos, and the owner's real domain.

**Not established, each to be shown in the slice named or added to that list:**

| What | Slice |
|---|---|
| A fault after rows from an MDX statement | 4; if the server will not make one, untested |
| A column's name declared late in a rowset (a fault's names are established: section 5) | 3, from the fake server only |
| A date off midnight in a column declared a string | 5 |
| A large result read from Linux | 4 or 6 |
| The finished reader's speed, landed, and what printing costs it | 6 |
| That the response encoding can change between statements of any size | 5 |
| What the text reader does with a string that holds an unpaired surrogate, which the binary reader refuses (the owner's ruling of 2 January 2027) | 5; if no statement can make one, untested |

**Prior art.** The CSV read floor and its workflow are the model for section 11; the Oracle floor for a ratio against another reader in one job. The Excel format reader's tests (a tokenizer and `encoding/xml` that must agree, cut at every byte) are the model for the binary decoder's. The harnesses of `ssas-readers/550` and `ssas-readers/578` hold the floor's statements, the arms, the relay and the server's CPU probe.

## Out of Scope

- **Cancelling a statement through a second connection, and a time limit given to the server** (#577).
- **Windows authentication to SSAS, and the local values query:** specs of their own.
- **Kerberos from Linux.**
- **Compressed or binary requests.**
- **A key for compression,** and a compression level.
- **A cellset.**
- **A floor against the old reader or against Microsoft's .NET driver.** The old reader's time followed the processor, and the driver's ratio moved with it too. The reference program of #548 stays on its throwaway branch.
- **A floor for DAX or for memory.** They are reported.
- **A self-hosted runner in Azure.**
- **Reading a statement again as text by itself** after the binary reader refuses a cell.

## Further Notes

**Settled by the owner for this document, 2 January 2027** (on #579)

1. Compression is slice 1, a pull request of its own that may go out in a release by itself.
2. The seven slices of section 2, each a checkpoint, with the proofs named there, slice 6's being two attempts under 0.75 on all four statements.
3. The floor's job reports until slice 6 and holds 0.75 from then.
4. One job is one attempt; a statement fails the floor when over the mark in both of two.
5. The tightened mark is the worst middle ratio over both attempts plus 0.10, one mark, never looser than 0.75.
6. Only an override that reads a cell as the server printed it sends a statement to the text reader.
7. A values statement is always read as text.
8. A double printed from binary takes the server's own form.
9. A date is the server's tick rounded to the microsecond in both readers.
10. The refusal of a type pair is `extract_failed` with fixed words, and no new code.
11. The `plan` warning is `read_as_text`.
12. `doctor` says the response encoding in `source_connects`, and a run gives one warning event, once for a pipeline run.
13. The 0.3.2 side is built in the job from the tag; the 100 Mbit/s line goes through a relay; the larger cube is built in the job; the .NET driver drops its rows and the summary says so; the Linux line runs under WSL 2 and may say "not measured".
14. The differential test from Linux runs under WSL 2 in CI if slice 4 shows it working, and otherwise by hand against the SSAS VM.
15. Binary XML is asked for on statements only.
16. The limits of section 5, with figures set in slice 3.
17. What else the job reports: the four statements under the other value of the key (as text, and from slice 4 under each value: note 26), the sample cube's two, DAX in both modes; three rounds for a reported line, five for a held statement.
18. What the build must show or declare untested, by slice: the table at the end of the Testing Decisions.
19. ADR 0030 and the glossary's **Response encoding**, added with this document; the workflow `SSAS read floor`, the target `make test-ssas-floor` and the branch `ssas-floor/<name>`; that `validate` refuses the key on another source kind and any other value; the spec issue's title and label.

**Settled by the owner after the observer's cold read of this document, 2 January 2027** (on #579)

20. A boolean in a column declared a string is refused until a pipeline's statement returns one.
21. A refusal is not an allowed difference: the count of two is of values handed on.
22. The statements, generators and type coverage stay on their branches until slices 1 and 4 carry them in; slice 1 captures the compressed blocks again as fixtures.
23. A fault in plain binary was seen once on the throwaway decoder, and is untested for the finished reader.
24. Slice 4's differential test skips by name the statements that need slice 5.
25. `plan`'s read of a statement asks for text.
26. From slice 4 the floor's job reports the four statements under each value of the key.
27. The shapes of section 10, with their words open to tuning in slices 5 and 6.
28. The event is `response_not_as_asked`; "content type" stands in the glossary's avoid list with its note.
29. The five points below stand.

30. The independent harness of the Testing Decisions: a writer and a compressor made from Microsoft's documents alone, by an agent that has seen nothing else of scoot, as part of the proof of slices 1 and 3, with the owner ruling on each failure the documents do not settle.

**Settled by the owner after the second review of this document, 2 January 2027** (on #579)

31. A harness case the documents allow and scoot refuses on purpose gets a third ruling, refused by design.
32. The harness agent is kept from the code by what it is handed; the orchestrator runs scoot's test and hands back the failures. This replaces "it may run the test" of note 30.
33. Slice 1's other proofs stand alone if the harness is judged not to be working there, as slice 3's do.
34. The harness has two tickets of its own, owns its module and case files, and reports its cases, failures and what it raised.
35. The slice's builder writes the interface and the tree's description first; the tree holds typed values.
36. The harness's module, its cases, scoot's test, the documents and the page of departures live where the Testing Decisions say.
37. Slice 6 reads the whole type coverage from a server with compression switched off, and that is the test of plain binary.
38. Slice 1's floor job carries every reported line that does not need the binary reader.
39. The refusal of a type pair is the binary reader's from slice 4; slice 5 adds the entries and the printing for string columns.
40. `doctor`'s statement follows the key from slice 4; what `doctor` says arrives in slice 6.

**Decided while assembling, and agreed by the owner.** No ticket says these; each follows from a rule that is settled.

- The event `response_not_as_asked` covers a reply sent without the compression asked, not only one in another response encoding.
- The type pairs seen only in the server's own rowsets, and never from a pipeline's statement, get no entry: a GUID, an unsigned 64-bit integer, a boolean in a string column, a string in an integer column, `xsd:unsignedLong` sent as `SQL-BIGINT`. A GUID column is already refused by `plan` (`refused_type`). Slice 5 may add an entry where it adds a case to the differential test.
- The refusal of a type pair is of the client's `Response` kind.
- The values check of the floor's job (equal digests on the uncounted read) fails the job.
- The .NET driver is left off statements under about 4 s.

**Where two sources disagreed**

- The resolution of #551 says the job fails when any statement is over 0.75; the owner's sixth later decision says a statement fails the floor when over in both of two attempts. Both are written in section 11: the first is one attempt's verdict, the second the floor's.
- The resolution says a fault after rows in a compressed stream had not been seen. It had (#572, #578); the owner's later comment corrects it. Still unseen: one from an MDX statement.
- The resolution says the mark cannot be met without the binary reader. Compression alone gave 0.57 to 0.74 landed on `localhost`; the resolution's own reason is the safer wording, that it does not safely reach 0.75 on Tabular MDX.
- #578's answer says every unseen type was taught to the throwaway reader; its observer found one pair still refused, and reported as a lost connection. Section 5 follows the observer.

- Whether a fault in plain binary has been seen. #572 saw one after rows; the owner's later comment on #551 says none was. The owner ruled on #579: seen once on the throwaway decoder, from a DAX statement, and untested for the finished reader, which never asks for plain binary.

**What not to take from the tickets.** The observers' lists on #550, #572, #573 and #578 and the cold read on #551 stand behind the **not established** marks above. In one place: not that 0.75 is safe on Tabular with compression alone; not a ratio for DAX across a network; not production's ratios or times; not that scoot beats the old reader in general; not "binary halves the server's load" beyond the generated cube; not a single size of gain from binary (0.14 to 0.92 of the .NET driver); not that any typed value prints as the text reply does, only the list seen; not "one double in fourteen"; not that names all come at the start; not a limit policy from one bound; not Linux parity beyond a login and three rows; not the first cut of the gate as covering landing, NaN or a double in a string column.

**Docs.** The SSAS source's reference page gains the key; the types page the rulings and the two allowed differences; the codes page the warning and the event; `doctor`'s checks what `source_connects` says; the operations page what to do when a server answers in another encoding, and the way back; the what-is-tested page the lists above; the maintainers' benchmarks page the floor.
