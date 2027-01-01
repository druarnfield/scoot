Ready for the observer

## Answer

**Beside Microsoft's native provider, a client that does read binary XML, scoot's throwaway binary reader is right: run over the very bytes the provider was sent, it gives what the provider handed over on every cell but dates, where the provider rounds to the millisecond. Each thing a production reader needs worked when tried, on the throwaway reader, in both server modes. Three things were found that the spec would otherwise have guessed wrong: any typed value, not only a date, can arrive in a column declared a string; the server's spelling of a double cannot be reproduced for about one double in fourteen; and the provider, called through .NET's OLE DB, sends an MDX statement twice. With rows landed, compressed binary takes 0.38 to 0.61 of the 0.3.2 reader's time on the four floor statements.**

Everything ran on `windows-2022` and `ubuntu-latest` runners against SSAS 16.0.42.209 on the runner itself. No Azure machine was started or touched. Nothing of Microsoft's was decompiled or disassembled: the provider (`msolap.dll` 2022.0160.0042.209, the one SSAS setup installs) was run and watched through the relay of #573. Branch [`ssas-readers/578`](https://github.com/druarnfield/scoot/tree/ssas-readers/578) (no pull request); `docs/research/ssas-native/README.md` says what is where.

| run | what it gives |
|---|---|
| [53143320092](https://github.com/druarnfield/scoot/actions/runs/53143320092) | values, the gate's first cut, the needs, the provider on the wire in both modes, the switched-off server, Linux under WSL. Its speed step failed on the script, not on a reader |
| [53147061540](https://github.com/druarnfield/scoot/actions/runs/53147061540) | the same again with what the first taught (below), and the speed comparison |

A first run (53143036320) did not build. Each run's artifacts hold every cell of every reading (`values-*`), the reports of the trials (`needs-*`), the raw results (`timings-*`), the relay's dumps byte for byte (`wire-*`, `switched-*`), and the reports made again from them on Linux (`reports`).

Every item below is **seen** (in an uploaded dump, cell file or results file) unless it says inferred.

## The native provider on the wire

Driven through .NET's `System.Data.OleDb` on .NET Framework 4.8 and .NET 8, and once through ADO. The one server setting #573 changed was changed here too (`Security\DataProtection\RequiredProtectionLevel` 1 to 0), and the provider asked for `Protection Level=Connect` or `Protection Level=Pkt Integrity`. With the server as installed both are refused ("An error was encountered in the transport layer"); the spellings without a space are not recognised at all.

**That it behaves the same with protection on.** The sealed captures on the untouched server, the sealed captures after the change and the `Pkt Integrity` captures have the same messages in the same order with the same OPTIONS and TYPE; the small statement differs by 8 bytes of 34,792 and the long one is 105,461,096 bytes in both sealed captures. Four reads of the long statement took 13.6 to 13.8 s as it comes, 13.6 to 14.1 s at `Connect` and 13.2 to 13.8 s at `Pkt Integrity` (Tabular).

1. **OPTIONS.** `0x18` on its first record and `0x19` on every later one: compression and binary XML asked for from the start. The server sets `0x18` on the first record of each reply and nothing on the rest. The provider's own requests are plain `text/xml`, never binary and never compressed, with no byte order mark.
2. **The login with binary replies.** Two `Authenticate` requests, as scoot sends. The first reply is `text/xml` although `0x18` was asked; the second is `application/sx+xpress`, and in it the login token is a binary value (`SQL-BINARY`), not base64 text. Every reply after it is binary: the session's, the statements', the end of the session.
3. **Before a statement** it sends a `DISCOVER_PROPERTIES` for five properties with no session; `BeginSession` as a header on an `Execute` with an empty `Statement`; and two more `DISCOVER_PROPERTIES` in the session (`Catalog`; then `ServerName`, `ProviderVersion` and four `MdpropMdx…` properties).
4. **With a statement:** `Catalog`, `Timeout` (30 unless the command sets another), `Format`, `Content` (`SchemaData`, with `Format` `Tabular`), `DbpropMsmdFlattened2` (`false`), `DbpropMsmdOptimizeResponse` (9), the three identifiers #573 saw, and `LocaleIdentifier` (1033).
5. **Through OLE DB from .NET it sends an MDX statement twice:** first with `Format` `Native`, which the server answers with a cellset (338 MB decompressed for the larger cube's dense statement), then with `Format` `Tabular`. The reader's first row came only after both replies had arrived whole (19.26 s, the last byte at 19.19 s). Through ADO it sends the statement once, as `Tabular`. A DAX statement is sent once either way.
6. **None of what it sends changes a reply for scoot.** `DbpropMsmdOptimizeResponse` 9 and 1, `DbpropMsmdFlattened2` false and true, `Timeout` 30, and the four together, each added to scoot's statement, three reads after one not counted on all four floor statements in both compressed formats: the bytes received are the same to within 4 (the seal's padding) and the times lie inside each other's ranges.
7. **Its replies hold nothing #572's captures did not,** where they are rowsets. Names are declared once at the start and never again: on the long rowset 42 names and 34 qualified names, the last at byte 2,631 of 107,380,634; no flush, no extension, no nested document. Values are the types #572 saw. Records carry at most 7,288 bytes of data, as scoot's do. The cellset it also receives holds a comment token and unsigned integers; scoot never asks for one.
8. **Cancel** is a second connection that logs in, names the first connection's `SessionId`, and sends `Execute` with `<Cancel xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"/>`. The first connection gets "The operation was cancelled by the user", stays open and ends its session as usual. **A time limit** goes as the `Timeout` property and the server ends the reply. **Closing a reader early** sends nothing: the provider already holds the whole reply. **Ending a session** is an `EndSession` header on an `Execute` with an empty `Statement`; the reply is binary.
9. **`Protocol Format` and `Transport Compression`, each way:**

| | compression unset | `None` | `Compressed` |
|---|---|---|---|
| format unset | `0x18`, `application/sx+xpress` | `0x08`, `application/sx` | `0x18`, `application/sx+xpress` |
| `XML` | `0x10`, `application/xml+xpress` | `0x00`, `text/xml` | `0x10`, `application/xml+xpress` |
| `Binary` | `0x18`, `application/sx+xpress` | `0x08`, `application/sx` | `0x18`, `application/sx+xpress` |

**scoot doing the same.** scoot opened and read a statement asking `0x18`, `0x08` and `0x10` from its first record, in both modes, once the login's and the session's binary replies were turned to the text they stand for (a converter of about 100 lines, checked first against the provider's dumped replies). So both ways of opening work: as the provider does, or scoot's way on #572, asking only once the session has begun.

## Values

86 statements on Multidimensional and 63 on Tabular: #572's type statements with more (the infinities and NaN in both languages, 4-byte reals at their limits, currency ending in zeros, dates at one, two and 299 ticks, member keys, values and properties of several types), each read by scoot's text reader, scoot's binary reader, both again as landed in the extract table, the provider on both runtimes and with `Protocol Format=XML`, and the .NET driver.

**The strongest check: the same bytes, two readers.** The provider read every type statement through the relay; scoot's decoder then read the bytes the relay kept. Against what the provider handed over for those bytes: 10,492 cells on Multidimensional, 13 differ; 6,320 on Tabular, 9 differ. Every one is a date, which the provider rounds to the millisecond (one tick is `.003` from the provider and `.003333` from both of scoot's readers and the .NET driver). Against scoot's own binary reading of the same statements: none differ.

| case | scoot, text | scoot, binary | the provider | the provider, `Protocol Format=XML` |
|---|---|---|---|---|
| negative zero | `0` | the sign kept | the sign kept | `0` |
| NaN | bits `7ff8000000000001` | `fff8000000000000` | `fff8000000000000` | `7fffffffffffffff` |
| the infinities | equal in all | | | |
| a 4-byte real (also at its limits) | a double from nine printed digits | the real, widened | `Single`: the binary reading's value | the same |
| a string XML cannot carry | refused | read | read: `a`, U+0001, `b`, in both modes | refused: "XML parsing failed … Illegal xml character" |
| a date in a column declared a string | the printed string | the same string | a `String`, the same | the same |
| **a number in a column declared a string** | the printed string (`2.29`, `2.E-2`, `2005`) | at first refused; once taught, the same string | a `String`, the same, in the server's spelling | the same |
| an undeclared MDX cell | its own type | the same value | field type `Object`, the cell's own type | the same |
| a null | null | null | `DBNull` | the same |
| `xsi:nil` | not made: no statement or server rowset tried produced one | | | |
| an error cell | Multidimensional: the cell is absent and the row reads. Tabular: the statement fails whole, code `0xC1010000` | the same in both modes | the same | the same |
| currency | four places at most; printed with no trailing zeros (`2`, `1.5`, `1234.5`) | `SQL-MONEY`; printed the same | `Decimal` | the same |
| a decimal past four places | not made: `CDec("123456789012345.123456789")` comes back `123456789012345.1235` in every reading | | | |
| a date at the tick | `.003333`, `.006667`, `.996667` | the same | `.003`, `.007`, `.997` | the same |

So on every case where #573's driver could only speak for text, the provider, reading binary, sides with scoot's binary reader: the zero's sign, the NaN's bits, the 4-byte real, and the string XML cannot carry. Asked for text it sides with the text reader on each.

**The number in a string column is the new case.** A member's key or value (`MEMBER_KEY`, `MEMBER_VALUE`) sits in a column the schema declares `xsd:string`, and in binary arrives as what it is: `SQL-SMALLINT`, `SQL-INT`, `SQL-BIGINT`, `XSD-BYTE`, `SQL-FLOAT`, `SQL-MONEY`, in both modes. #572's reader knew only the date and refused the rest. Taught to print them, it gives the text reply's string on all 110 such cells (Multidimensional) and 80 (Tabular), and the provider's string for the same bytes.

**The types #572 never saw,** found by reading 62 of the server's own rowsets (`$SYSTEM` views) as the administrator: `SQL-UUID`, in columns declared `uuid` and in columns declared `xsd:string`; `XSD-UNSIGNEDLONG`, in columns declared `xsd:unsignedLong` and `xsd:long`; a boolean in a string column; a string in a column declared `xsd:int`; and `SQL-BINARY`, in the login reply alone. The reader was taught each, and the first three rows of each view then read the same as text but for views of the server's own moving state (connections, commands, memory). Three views hold an element inside a cell, which both readers refuse. None of these is a type a pipeline's statement returned.

**By bits, and as landed.** By bits the two readers differ on 8 cells in each mode: two negative zeros, two NaNs, four 4-byte reals. As landed in the extract table, with DuckDB's column type part of the comparison, the same 8 differ and no others (4,530 cells landed by both on Multidimensional, 483 on Tabular): **the two comparisons never gave different verdicts.** With #551's rulings switched on, 2 differ as landed: the NaNs. An undeclared measure lands as `DOUBLE` from both readers, a declared currency as `DECIMAL(19,4)`.

## What the production reader needs, each tried

- **The format chosen for one statement within a session: yes.** One connection, the OPTIONS byte changed before each of ten statements (none, both, compression, binary, and again): each reply came back as asked, with the same cells. The server keeps no state between messages.
- **A server with binary XML or compression switched off** (`Network\Responses\EnableBinaryXML` and `EnableCompression` set to 0 in `msmdsrv.ini`, one at a time and both): it does not refuse. It answers in what it still has, and both the reply's TYPE and the OPTIONS byte it sets say which (asked `0x18` with binary off: `application/xml+xpress` and `0x10`; with both off: `text/xml` and `0x00`). scoot opened and read the statement in all sixteen combinations by reading each reply as what its TYPE says. The provider does likewise.
- **Faults in compressed binary.** A refused statement, and a fault after 299,998 rows, give the same kind, code and words from the binary reader as from the text reader (`0xC10E0002`, `0xC10E0001`, `0xC13A0162`), and the next statement on the same connection reads. This took changing the throwaway reader, which gave no code before.
- **Cancelling part-way by closing the socket.** After 100,000 rows the read ends with scoot's own "the statement was cancelled" (`context.Canceled`) in text, compressed text and compressed binary. The server used 0.00 to 0.03 s of CPU in the next 10 s, against 5 to 11 s for the statement read whole: it stopped. Watching the server's list of commands showed nothing either way: the statement's text was not in it even while it ran.
- **Size limits.** The text reader bounds a tag at 1 MiB and a value not at all. The binary reader was given a bound on a string's length, checked before the string is read: a cell of 16,384 characters is refused at 16,383 and read at 16,384. Hand-made bytes (a length of 2^31, a reply cut at every offset) were not tried.
- **Printing a cell as the server spells it.** 21.5 million cells on Multidimensional and 12.3 million on Tabular, each printed from its binary value and set beside the text reply's own text. Integers, currency, dates, booleans, strings and 4-byte reals (nine digits): every cell the same. **Doubles: 694,755 of 9.9 million differ on Multidimensional and 396,300 of 5.8 million on Tabular, about 7%.** Each is one apart in the last digit, and the server's text reads back to the same bits every time. The rule found covers the rest: the fewest digits that read back the same, a point after the first digit, `E` and the exponent left out when zero, zero as `0`. Where it fails, the server's last digit is sometimes above and sometimes below the correctly rounded one (`5.691938461538461E2` for the server, `…462E2` rounded; `6.653666666666667E1` for the server, `…668E1` by the rule), so no rounding or cutting reproduces it. **A double's text cannot be reproduced exactly; its value can.**
- **A long result, memory watched.** The 5,000,000-row DAX table: the binary reader with rows dropped peaked at 15 MiB of working set and 14 MiB on the 2,000,000-row cube statements, whatever the size. Landed, the process peaks at DuckDB's table (606 MiB for the DAX table, 117 to 127 MiB for the cube), the same as the text reader's. The provider held 1,078 MiB for the DAX table and 253 to 288 MiB for the cube statements.
- **The Linux binary.** Under WSL 2 on the Windows runner, through the relay at the host's address, scoot's Linux build logged in to the runner's server and read two small statements (one and three rows) as text, compressed text, binary and compressed binary, with the same digest of rows as the Windows build each time. A large result was not read from Linux.
- **A first cut of the gate.** Every type statement read as text and as compressed binary with the rulings switched on in the readers, cell by cell by bits: **no difference outside the rulings in either mode** (83,924 cells on Multidimensional, 40,104 on Tabular). The string XML cannot carry is the one allowed difference (text refuses the statement, binary reads it). With the rulings switched off the same test reports the negative zeros and the 4-byte reals, so it can fail. What it could test: negative zero (2 cells a mode), the 4-byte real (4), a date in a string column (3,692 cells, Multidimensional only), the control character (one statement), and, beyond the rulings, a number in a string column. What it could not: the ruling that an undeclared cell overridden to text is read as text, which is `plan`'s to apply and no reader's; and NaN, which has no ruling, so the two NaN cells a mode are reported and not failed.

## A short speed comparison

Run 53147061540, five counted rounds after one not counted, the arms moving on by one, a process a read. scoot's three arms are the extract stage landing rows in the extract table as a run does; the provider reaches every cell and drops it, through ADO in typed blocks (`GetRows`, 25,000 rows at a time), which sends the statement once. Time, and the ratio over 0.3.2 by round: middle (least to most).

| statement | 0.3.2, landed | compressed text, landed | compressed binary, landed | compressed binary, dropped | the provider through ADO, dropped |
|---|---|---|---|---|---|
| Tabular grid, dense, 1,000,000 rows | 11.68 s | 7.68 s, 0.65 (0.65 to 0.66) | 5.41 s, **0.46 (0.44 to 0.48)** | 5.34 s | 7.45 s, 0.64 (0.63 to 0.65) |
| Tabular, mostly empty, 1,000,000 | 10.56 s | 7.80 s, 0.74 (0.73 to 0.75) | 6.42 s, **0.61 (0.59 to 0.64)** | 6.46 s | 8.40 s, 0.80 (0.79 to 0.81) |
| Larger cube, dense, 2,000,000 | 22.80 s | 15.21 s, 0.67 (0.66 to 0.68) | 8.70 s, **0.38 (0.38 to 0.39)** | 8.59 s | 15.29 s, 0.67 (0.66 to 0.69) |
| Larger cube, mostly empty, 2,000,000 | 19.25 s | 10.90 s, 0.57 (0.56 to 0.58) | 7.50 s, **0.39 (0.39 to 0.39)** | 7.18 s | 15.00 s, 0.77 (0.77 to 0.78) |

- **The extract tables are the same rows:** DuckDB's digest of the table is equal across the 0.3.2 reader, compressed text and compressed binary on all four statements.
- **Landing costs little over reading:** 0.0 to 0.3 s on these.
- **The server's CPU** is the same for scoot's binary arm and the provider, which receive the same format: 5.4 s each on the dense grid, 10.7 and 10.6 s on the dense cube; 0.3.2 costs it 11.6 s and 33.5 s.
- **The provider through OLE DB from .NET** took 14.0, 16.8, 36.7 and 27.7 s: the statement sent twice.
- The 5,000,000-row DAX table, once each: 29.2 s for 0.3.2, 18.6 s compressed text, 7.3 s compressed binary, all landed; 28.1 s for the provider through ADO.

Tabular ran on an AMD EPYC 9V45 and Multidimensional on an EPYC 7763. One run: the ratios are not repeated on a second processor.

## What the spec can now state

- The server sends binary XML as the grammar has it to Microsoft's own client too, with names declared once and never flushed, in records of at most 7,288 bytes.
- The reply's format is chosen per message by the OPTIONS byte; it can change between statements of one session; the client learns what it got from the reply's TYPE (and the OPTIONS byte the server sets), and must go by that and not by what it asked.
- Asking for binary from the first record works if the login's second reply and the session's are read as binary, the login token as bytes; asking only on statements works with no change to the login. If binary is asked on the message that ends the session, that reply is binary too.
- A column declared `xsd:string` can hold any typed value in binary, and printing it as the text reply does is reproducible for integers, currency, dates and booleans, and for doubles in value but not always in spelling.
- A fault before or after rows in compressed binary has the text reply's shape, code and words.
- Nothing the provider or the .NET driver sends with a statement changes a reply.
- On these four statements on a hosted runner, compressed binary landed is 0.38 to 0.61 of 0.3.2.

## What it still cannot

- **NaN:** three bit patterns were seen for one value (`7ff8000000000001` from scoot's text reader, `fff8000000000000` in binary, `7fffffffffffffff` from the provider's text path). No ruling.
- **A double in a string column, or in an undeclared cell overridden to text:** the binary path cannot promise the text reply's last digit.
- **A decimal past four places, and `xsi:nil`:** the server would make neither.
- **Hand-made bad input:** lengths, nesting, a reply cut short.
- Any server but SSAS 2022 at its installer's settings; a network; Kerberos; production data; a large result from Linux; a second run of the speed comparison.

## Gathered for the open questions on #551's cold read, and not answered

- *NaN: which bits?* Above: three patterns for one value, and as landed the two readers' NaNs differ by bits while DuckDB shows both as `NaN`.
- *Does the gate compare bits or landed values?* On every cell read here the two comparisons agree.
- *A typed value other than a date in a string column:* it happens, with integers, doubles and currency as member keys and values; the text reply prints it and the provider hands the same string.
- *A type never seen:* a GUID and an unsigned 64-bit integer were seen only in the server's own rowsets, a binary value only in the login.
- *The server answers text when binary was asked:* it does so silently when `EnableBinaryXML` is 0, and the reply says what it is.
- *Is the Linux binary reported?* It reads the runner's server under WSL 2; a floor line from Linux was not tried.
- *Row 5 and every override that reads printed text:* the spelling differs only for doubles.

## Method call

The session's answers were written first (`docs/research/ssas-native/method.md`); a fresh agent that had not seen them wrote `second-opinion.md` beside it. They agreed on the rulings applied in the readers behind a switch, a sweep of the server's rowsets for unseen types, the nine settings, the server's two switches, cancel judged by the server's CPU, and WSL for Linux.

Taken from the second opinion: the bytes the provider was sent read by scoot's own decoder and set beside what it handed over; member keys and values of several types (which found the number in a string column); each ruling's cells counted, and the gate shown to fail with the rulings off; the sealed captures on the untouched server taken first; a fifth arm, binary with rows dropped; the speed comparison run before the protection setting was changed; login tokens left out of the reports.

Not taken:

- a hand-written OLE DB consumer in C++: `System.Data.OleDb` was used, and ADO for the speed figure once the wire showed the double send. So the provider's dates are seen as `DateTime` and not as the 8 bytes it holds;
- hand-made bytes for limits and for `xsi:nil`, and a reply cut at every offset;
- a table of a million seeded doubles across every exponent: a DAX statement of 300,000 rows of derived doubles and the large MDX results stood in;
- undeclared columns landed three times (no override, decimal, text): once, with no override;
- a binary column made in a Tabular model;
- the gate failing on a literal that misses an expected value held in code;
- memory sampled each second: the process's peak only.

Where the session left its own method: the long result was timed once and not in rounds; the provider's statement in each switched-off state was the DAX type statement alone; the first cut of the gate runs in the job and its failure does not stop the job.
