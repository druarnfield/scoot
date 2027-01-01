# SSAS replies are read as binary XML, and the text reader is kept

Scoot read an SSAS server's replies as plain text XML, and the compression research (#108) ruled binary XML out for good: its values were in doubt, its dialect was thought to be undocumented, and its return small. Scoot instead asks for every reply compressed and for a statement's rows as binary XML, reads both, and keeps the text reader beside the binary one for good. Decided with the owner on 1 and 2 January 2027 (#551, #579).

What overturned the "never":

- **The doubts did not hold against a server.** Two decoders written apart read 96 statements in both server modes, and Microsoft's native provider, which reads binary XML, handed over the same cells from the same bytes. A double is 8 bytes on the wire: the doubt came from two rows the wrong way round in Microsoft's table. No dialect outside the documented grammar was met (#572, #578).
- **The statements in use are MDX, and on MDX the text format is the cost.** On a large Tabular MDX result scoot's reader took 1.5 times the old reader's time, and the cause found was the server writing text XML (#548).
- **Compression alone is not enough.** On `localhost` it takes a large MDX read to 0.57 to 0.74 of the 0.3.2 reader's time (#578, one run), and across a network on Azure a mostly empty Tabular result was at 0.80 to 0.82 (#550): at the floor's mark of 0.75 on Tabular and not safely under it. Compressed binary, on a throwaway reader, was 0.38 to 0.61 on the same `localhost` run (#578).
- **The link is slow.** Scheduled pulls cross a link to take as 100 Mbit/s, where the stream's size is what counts. Compressed binary is a quarter to a half of compressed text.

The choices were three. Compression alone is the smaller change and does not safely reach the mark. Binary XML in place of the text reader cannot be had: a server may have binary XML switched off, and binary XML does not carry the server's printed text of a number, which an override to text lands. So scoot takes both readers.

## What scoot does

- **Compression is always asked for and has no key.** Nobody gains by reading a larger stream, and a server with compression switched off answers without it.
- **One key on the SSAS source, `response_encoding: binary | text`, chooses the response encoding.** `binary` is the default once the reader is finished. `text` is the way back, and how the two readers are read against each other.
- **Scoot reads what the server sends, by the reply's own type,** and says in `doctor` and in one line of a run's log when that is not what was asked. Nothing is refused for it.
- **The response encoding is chosen for each statement.** A statement whose undeclared MDX column is overridden to a type that reads each cell as the server printed it is read as text, and `plan` says so. A values statement is always read as text, so that a chunk value never changes with the key.
- **A cell of a declared type and a sent type the binary reader has no entry for fails the read by name,** pointing at the key. It is never read again as text by itself.

## The two readers hand on the same values

Negative zero is `0`, a NaN is a plain NaN, a 4-byte real is the real itself widened, a date is the server's tick rounded to the microsecond, and a date, an integer or a currency in a column declared a string is the string the text reply prints. The ruling on a 4-byte real changes what the text reader landed before.

Two differences are allowed, and no others:

1. A string with a character XML cannot carry is read by the binary reader and refused by the text reader, whose reply is not well-formed XML.
2. A double in a column declared a string is printed by the binary reader as the shortest spelling that gives back the same value, in the server's form. The server's own last digit is sometimes another. The value is the same.

## How it is proved

- **One differential test in the live suite is the gate:** every statement of the type coverage read in both response encodings against real SSAS, in both server modes, failing on any cell that differs outside the two differences, by value and as landed.
- **The SSAS read floor:** each of four MDX statements lands in no more than 0.75 of the time the 0.3.2 release's reader takes, both built and run in one job on a hosted Windows runner, and the mark is tightened once the finished reader is measured.
- **A harness made from Microsoft's documents alone,** by an agent that has seen nothing else of scoot, tests the decoder and the decompressor. Where the documents and the server disagree, scoot reads the server and the departure is written down.

## Consequences

- **Scoot carries two readers for good,** and every change to either runs the differential test.
- **The fake server writes binary XML and compresses,** so that the binary reader is tested without a server.
- **A pipeline's values can depend on the key in the two named cases.**
- **A statement that needs the server's printed text does not get the faster read.**
- **What was tried is SSAS 2022 at its installer's settings, on generated data, on `localhost` and inside one Azure network.** Another server version, real data and a real link are declared untested.
