Ready for the observer

## Answer

**Microsoft's .NET driver (ADOMD.NET 19.120.4) does not read binary XML. It asks the server for compression alone and parses compressed text XML, on .NET 8 and on .NET Framework, in every setting tried. On the same statements scoot's reader asking for compression is level with it on Tabular MDX and ahead on the larger Multidimensional cube; scoot as released (0.3.2) is behind it on Tabular MDX; the throwaway binary reader of #572 is ahead of it everywhere. The wire taught nothing new about binary XML, because the driver never receives any, and nothing it sends with a statement would shrink or speed a reply for scoot.**

**What this rests on, today:** one complete run, a trial of one counted round ([53124181034](https://github.com/druarnfield/scoot/actions/runs/53124181034)), for the values, the wire, the protection setting and the first timings. The full size (five rounds for MDX, three for DAX) is running twice as this is written, [53130145090](https://github.com/druarnfield/scoot/actions/runs/53130145090) and [53131517475](https://github.com/druarnfield/scoot/actions/runs/53131517475); their figures below are the owner's reading of the second one's live log, not yet a results file. A further comment will give both runs' tables when they end. The owner asked for the answer now: nothing in the two runs is expected to change what the ticket feeds to #551, and that expectation is mine.

Everything ran on `windows-2022` and `ubuntu-latest` runners against SSAS 16.0.42.209 on the runner itself. No Azure machine was used. Nothing of Microsoft's was decompiled or disassembled: the driver was run, timed and watched through a relay. Branch [`ssas-readers/573`](https://github.com/druarnfield/scoot/tree/ssas-readers/573) (no pull request); `docs/research/ssas-adomd/README.md` says what is where, and the trial's reports are under `docs/research/ssas-adomd/runs/53124181034/`. The run's artifacts hold the raw results (`timings-*`), every cell of every reading (`values-*`) and the relay's dumps byte for byte (`wire-*`, 0.8 GB and more).

## The benchmark

A process a read, rows dropped on both sides: the driver opens, calls `ExecuteReader` and `GetValue` on every cell; scoot's client reads every cell to its `Value`. The clock runs from before the connection opens to the last row. Six arms, moving on by one each round.

**The trial, one counted round** (Tabular on an AMD EPYC 9V74, Multidimensional on an EPYC 9V45; 4 cores each). Time, and in brackets the time over the driver on .NET 8; then the server's CPU over the read.

| statement | rows | driver, .NET 8 | driver, .NET Framework | scoot 0.3.2, text | scoot, compressed text | scoot, binary | scoot, compressed binary |
|---|---|---|---|---|---|---|---|
| Tabular MDX, dense grid | 1,000,000 | 10.98 s | 14.98 s (1.36) | 15.79 s (1.44) | 10.35 s (0.94) | 7.64 s (0.70) | 7.13 s (0.65) |
| server's CPU | | 10.3 s | 11.0 s | 16.1 s | 11.7 s | 8.0 s | 7.2 s |
| Tabular MDX, mostly empty | 1,000,000 | 10.47 s | 12.06 s (1.15) | 13.57 s (1.30) | 10.16 s (0.97) | 8.51 s (0.81) | 8.28 s (0.79) |
| server's CPU | | 10.3 s | 10.6 s | 13.6 s | 10.7 s | 9.3 s | 8.3 s |
| Larger cube of #550, dense | 2,000,000 | 12.87 s | 21.39 s (1.66) | 12.30 s (0.96) | 8.02 s (0.62) | 5.36 s (0.42) | 5.34 s (0.41) |
| server's CPU | | 11.1 s | 10.6 s | 17.6 s | 13.4 s | 6.9 s | 6.6 s |
| Sample cube, sales | 60,391 | 2.71 s | 2.08 s (0.77) | 1.65 s (0.61) | 1.34 s (0.49) | 1.14 s (0.42) | 1.14 s (0.42) |
| Tabular DAX, fact table | 5,000,000 | 53.41 s | 110.14 s (2.06) | 38.16 s (0.71) | 27.01 s (0.51) | 12.17 s (0.23) | 9.07 s (0.17) |
| server's CPU | | 28.4 s | 28.3 s | 39.9 s | 27.2 s | 12.4 s | 9.2 s |
| Tabular DAX, wide table | 2,000,000 | 64.86 s | 130.68 s (2.01) | 53.60 s (0.83) | 39.31 s (0.61) | 19.27 s (0.30) | 17.08 s (0.26) |
| Multidimensional DAX, customers | 18,484 | 1.71 s | 1.47 s (0.86) | 0.77 s (0.45) | 0.42 s (0.25) | 0.24 s (0.14) | 0.21 s (0.12) |

The trial's rows for the two mostly empty Multidimensional statements (the larger cube's and the sample cube's) are not given: both were written under one name in that run's results, a mistake of the script since put right.

**The second full run, five rounds, as the owner read it from the live log** (a slower processor; the least and most of the five):

| statement | driver, .NET 8 | driver, .NET Framework | scoot 0.3.2, text | scoot, compressed text | scoot, binary | scoot, compressed binary |
|---|---|---|---|---|---|---|
| Tabular MDX, dense grid | 13.7 to 14.1 s | 20.5 to 21.2 s | 23.7 to 24.3 s | 13.9 to 14.4 s | 9.4 to 9.8 s | 8.7 to 9.0 s |
| server's CPU | 13.1 to 13.6 s | 14.2 to 14.7 s | 25.8 to 27.0 s | 14.4 to 16.6 s | 9.8 to 11.2 s | 8.9 to 10.9 s |
| Tabular MDX, mostly empty (four rounds seen) | 13.2 to 13.4 s | 16.5 to 16.9 s | 19.7 to 19.9 s | 13.4 to 13.5 s | 10.95 to 10.96 s | 10.4 to 10.5 s |
| Larger cube, dense | 19.6 to 20.2 s | 31.6 to 32.0 s | 20.1 to 20.7 s | 13.0 to 13.2 s | 8.3 to 8.5 s | 8.0 to 8.2 s |
| server's CPU | 18.6 to 19.0 s | 18.1 to 18.7 s | 28.6 to 29.5 s | 20.8 to 22.0 s | 10.6 to 10.8 s | 9.8 to 10.0 s |

What the two agree on:

- **Scoot 0.3.2 against the driver:** behind on Tabular MDX (1.3 to 1.7 times its time), level on the larger cube, ahead on DAX.
- **Scoot asking for compression:** level with the driver on Tabular MDX (0.94 to 1.01), ahead on the larger cube (0.62 and about 0.66) and on DAX (0.51 to 0.61). It receives the driver's bytes to within 0.02% (54,380,220 against 54,388,860 on the grid).
- **The binary reader:** 0.63 to 0.70 of the driver's time on the dense Tabular grid, 0.79 to 0.82 on the mostly empty one, about 0.41 on the larger cube, 0.17 to 0.30 on the DAX tables. It costs the server the least CPU of any arm.
- **.NET Framework is the slower runtime** on every large result, by 1.15 to 2.1 times.
- **The driver's time is its own CPU.** On the DAX fact table it used 53.5 s of CPU in a 53.4 s read, with the server at 28.4 s; scoot's compressed-text arm used 22.6 s.

Beside the rounds (trial, .NET 8):

- **The driver's settings.** `Protocol Format=XML` changes nothing (10.92 s against 10.98 s on the grid): it is what the driver does already. `Transport Compression=None` costs it 4 s on the grid (15.2 s) and the server 4 s of CPU.
- **A fresh process costs the driver little.** A second read in the same process took 10.07 s against 10.78 s on the grid, and 52.9 s against 53.4 s on the fact table. Outside its own clock the process takes 0.15 to 0.25 s to start and end, against scoot's 0.01 s. On the sample cube's small statements that start is a larger share.
- **Memory:** the driver's peak working set was 60 MiB on .NET 8 and 37 MiB on .NET Framework, whatever the result's size; scoot's client 14 to 15 MiB.
- **Printing an undeclared cell** (second full run, live log): the binary arm made to give each MDX measure cell a printed text as well took 8.76 to 8.86 s against 8.80 to 8.88 s on the Tabular grid, and 8.02 to 8.11 s against 8.02 to 8.17 s on the larger cube. No cost is seen on statements of three measures. The text is Go's spelling, not the server's.

**Bytes** were counted by the relay, one read an arm; scoot's own socket count equals the relay's to the byte on every read. The times of those reads are not timings: the driver takes about 2 s to connect to the relay's address.

**On Linux the .NET 8 build does not run against this server.** On an `ubuntu-latest` runner, pointed at a listener, it fails in 39 ms with `System.NotSupportedException: This feature is supported for a .NET Core client only on Windows systems`, with no credentials and with a name and password in the connection string, and the listener received no connection. Under WSL on the Windows runner it said the same; the control there (a plain TCP connection from WSL to the relay) was refused, so the WSL try shows no more than the runner does. So there is no login to name.

## Values, as a third witness

The 44 type statements of #572 on Tabular and 45 on Multidimensional, read by scoot's text reader, by the binary reader, and by the driver on both runtimes as it comes and with `Protocol Format=XML`: 6,153 and 7,321 cells. The driver's four readings are the same cell for cell. Against scoot:

| case | scoot, text | scoot, binary | the driver |
|---|---|---|---|
| negative zero (DAX `-0.0`) | `0` | `-0`, the sign kept | `Double` `0`: as text |
| a 4-byte real (MDX `CSng(0.1)`) | a double of bits `3fb999999de51c94`, from nine printed digits | bits `3fb99999a0000000`, the real widened | `Single` `0.1` (bits `3dcccccd`): the binary reading's value |
| a string with U+0001 (MDX `Chr(1)`) | refused: not XML | read | refused: `AdomdUnknownResponseException`, "'\u0001' … is an invalid character" |
| a date in a column declared `xsd:string` (a member property, 200 cells compared) | the printed string `2005-01-01T00:00:00` | the same string | `DateTime` |
| an MDX cell with no declared type | the cell's own type, with its printed text | the same value | field type `Object`; the value's type is the cell's: `Int16`, `Int32`, `Int64`, `Byte`, `Double`, `Single`, `Decimal`, `String`, `DateTime`, `Boolean` |
| a null | null | null | `null` for an absent cell (not `DBNull`) |
| a decimal (currency) | its printed text, four places | the same | `Decimal`, scale 4; 1.23456789 made a currency is 1.2346 in all six |

Every other cell is the same in all six readings: integers at their limits, doubles bit for bit, dates to the tick of 1/300 s, strings by length and digest. So the driver sides with scoot's text reader on negative zero and on the string XML cannot carry, which is what a reader of text XML would do, and with the binary reader on the 4-byte real, where it keeps the server's type and scoot's text path reads printed digits. The one thing it does that neither of scoot's readers does: it hands a typed date where the schema says string.

## The wire

**What was changed to read it.** The driver seals its stream. With the server as installed, asking the driver for less (`Protection Level=Pkt Integrity`, `Connect`, `None` in the connection string) fails to connect. One setting was then changed on the runner's own server, in `msmdsrv.ini`: `Security\DataProtection\RequiredProtectionLevel` from `1` to `0`, and the service restarted; nothing else. After that `Pkt Integrity` and `Connect` both connect and can be read; `None` still fails. Both modes the same (`protection-*.md`).

**That the driver behaves the same with protection on.** The long reply under the driver's default and under `Pkt Integrity` is the same 17,216 records and the same 125,464,634 bytes, frame for frame, in Multidimensional; every scenario captured at both levels has the same count of messages, the same OPTIONS and types, and byte counts that differ by 4 or 8 bytes at most. In Multidimensional, six reads of the dense statement on the larger cube took 12.1 to 13.8 s at the default, 12.4 to 13.9 s at `Pkt Integrity` and 12.1 to 13.8 s at `Connect`, with the same server CPU. All taken after the setting was changed; the counted rounds above were taken before it.

What the driver does that scoot does not. All seen on the wire, in both modes and on both runtimes, unless marked.

1. **The OPTIONS byte is `0x10` on its first record and `0x11` after: compression asked for, from the first record, and never binary XML.** The server answers `application/xml+xpress` from the second login reply on. With `Transport Compression=None` the byte is `0x00` and every reply is `text/xml`. `Protocol Format=XML` and `Transport Compression=Compressed;Compression Level=9` change nothing on the wire, and `Protocol Format=Binary;Transport Compression=None` gives `0x00` and text XML: nothing tried made it set `RESP_SX`. (`Protocol Format=Binary` alone and with compression are in the full runs.)
2. **Requests are plain text XML**, with a byte order mark and indentation, in one DIME record; never compressed, never binary.
3. **So the question of opening a session on binary replies does not arise for it.** Its login is the same `Authenticate` and `SspiHandshake` exchange scoot uses, and it reads compressed login replies as scoot's decode stage does (#549).
4. **Before a statement it sends three requests scoot does not:** a `DISCOVER_PROPERTIES` with no session; `BeginSession` as a header on an `Execute` with an empty `Statement` (scoot's own way), with a `Version` header and a `NamespaceCompatibility` header; and a `DISCOVER_PROPERTIES` restricted to `DBMSVersion`. About 25 ms in all on localhost; a network would pay three round trips.
5. **With a statement it sends** `Catalog`, `LocaleIdentifier` (127), `Format` (`Tabular`), `Content` (`SchemaData`), and three identifiers, `DbpropMsmdActivityID`, `DbpropMsmdRequestID` and `DbpropMsmdCurrentActivityID`; and `Timeout` when the command has one. scoot sends `Catalog` and `Format`. `ExecuteCellSet` sends `Format` `Multidimensional` with `AxisFormat` `TupleFormat`.
6. **None of these helps scoot** (second full run, live log, three rounds after one not counted, compressed text and compressed binary): `Content` and the three identifiers change neither the time nor the server's CPU; `LocaleIdentifier` added to a statement is refused by the server, "The 'LocaleIdentifier' property is not overwritable", since scoot's session began without it.
7. **A time limit is the server's:** `CommandTimeout` of 2 s goes as `<Timeout>2</Timeout>`, and the server ends the reply itself with "The XML for Analysis request timed out". scoot has no such property and closes its socket.
8. **A cancel is a second connection.** It logs in, names the first connection's `SessionId` in a `Session` header, and sends `Execute` with `<Cancel xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"/>` as its command. The first connection's rowset then ends with a fault after its rows ("The operation was cancelled by the user", after 912,639 rows in one capture), the connection stays open and usable, and it ends its session as usual. scoot cancels by closing the socket.
9. **Closing a reader early drains the reply.** `Close` on the reader after 1,000 rows read the other 125 MB, 5 s, before returning; nothing was sent to stop the statement.
10. **A close** sends `EndSession` as scoot does; `Close(false)` sends nothing and leaves the session.
11. **Replies arrive in DIME records of at most 7,288 bytes of data**, 17,168 of them for the larger cube's dense statement, each record one sealed frame when protection is on; only the first record of a message carries OPTIONS and TYPE. This is the server's doing and is what scoot receives too (inferred for scoot from #549's 7,268-byte frames; scoot through the same relay is in the full runs).

**How the replies differ from #572's captures:** they are not binary XML at all, so there are no tokens, name declarations or flushes to compare. Decompressed, the long reply is the text XML scoot's compressed-text arm reads (1,465,170,060 bytes for the larger cube's dense statement).

## What is not shown

- **The full size as a results file.** The trial is one round; the five-round figures here were read from a live log. The server's CPU in two complete runs, which the ticket asks for, waits for the two runs in flight.
- **A network.** Everything is `localhost`.
- **Rows landed.** Both sides drop what they read.
- **A finished binary reader.** The arm is #572's throwaway, without cancelling, limits, error kinds or the server's spelling of a printed cell.
- **Why the driver costs the server a little less CPU than scoot's compressed-text arm for the same bytes** (10.3 s against 11.7 s on the Tabular grid, 11.1 s against 13.4 s on the larger cube). The visible differences are the login (the driver's by SSPI as its own account, scoot's by NTLM with a password) and the properties, which item 6 rules out. Not run down.
- **Any other Microsoft client.** MSOLAP, the native provider the older tools use, does receive compressed binary XML (#548); this ticket says nothing of it. Nor of another version of ADOMD.NET, another server version, Power BI or Azure Analysis Services.
- **Kerberos, a domain account, production data.** The large results are generated and regular.
- **The cancel seen from the server's side:** that the statement stops is inferred from the fault on the first connection, not watched from an administrator's connection.

## Method call

The session's answers were written first (`docs/research/ssas-adomd/method.md`); a fresh agent that had not seen them wrote `second-opinion.md` beside it. They agreed on the read (rows dropped on both sides, the clock from before the connection opens), the six arms with the run-copying decompressor, the relay for bytes in reads that are not timed, each cell written in a form that loses nothing, and the driver read with `Protocol Format=XML` as well.

Taken from the second opinion:

- a second read in the same process, for what a fresh process costs;
- the count of each .NET type handed over, and `null` kept apart from `DBNull`;
- protection tried on the client first and the server changed only if that failed, and `None` not used for reading;
- the same-behaviour check made by matching the two traces, not by times alone;
- a cancel before the first row and among the rows, a reader closed early, a command time limit, and a close that keeps the session;
- the driver on a Linux runner against a listener, to see whether it opens a socket;
- a variant that prints undeclared cells (first declined, then added when the owner asked what it costs).

Not taken:

- the arms reversing direction on even rounds: they move on by one, as the ticket says;
- the server's CPU less an idle baseline, and a wait for it to settle;
- the DAX fact table cut to 400,000 rows: it is read whole, at 5,000,000;
- a comparison that fails on any difference not listed beforehand: the comparison prints every difference and fails nothing;
- login tokens replaced by their lengths in the dumps: they are raw, of accounts that lived an hour on a runner;
- watching the server's commands from an administrator's connection during a cancel;
- a digest per column of the large results: the arms' row counts are compared, the values on the type statements only.

Where the session left its own method: the scenarios through `ExecuteNonQuery` were not run; the driver's settings were read on .NET 8 only; the protection timings are six rounds of one statement a mode, not three rounds of two; and this answer is posted before the two full runs have ended.
