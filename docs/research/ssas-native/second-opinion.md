# Second opinion on the method for #578

Written from the tickets and the branches of #573 and #550, without sight of the session's own method. Nothing was run; "expect" marks a guess.

## 1. Driving the provider

Write a small C++ OLE DB consumer and build it with the runner's Visual Studio: `IDBInitialize`, `ICommandText::Execute` for `IRowset`, `IAccessor`, `GetNextRows`, `GetData`. Bind declared columns to their native type and undeclared ones to `DBTYPE_VARIANT`; read each cell's status and length. Strings by reference, freed. Modes: values, read-and-drop, cancel from a second thread, release early, close.

Why: it keeps the raw bits (a date's 8-byte double, currency's 64-bit integer, NaN's payload), and nothing of ours sits between provider and cell.

Not chosen: `System.Data.OleDb` is cheapest, but boxes each cell and turns dates into `DateTime`, losing ticks. It is the fallback if the C++ has not read a typed row in two hours. ADO through COM adds a cursor layer; `GetString` measures text conversion (#548). ADOMD.NET never asks for binary.

## 2. The wire

Scenarios, both modes: those of #573's wire script, with two statements in one session.

Settings, on MDX types: `Protocol Format` {absent, XML, Binary} by `Transport Compression` {absent, None, Compressed}, all nine. Repeat absent/absent and Binary/None on the long grid, for names and flushes.

Extend the dump reader to print OPTIONS, TYPE and size for every record, and a token histogram with each name declaration's offset. Then replay from scoot: the provider's opening order, and each of its properties singly, comparing the decompressed reply byte for byte.

Same behaviour: OPTIONS and TYPE are readable even when the body is sealed. So capture every scenario sealed on the untouched server first, change the one setting, then capture sealed and readable again. Compare message order, OPTIONS, TYPE and sizes. Three timed reads a level are enough beside that.

## 3. Values

Add to the ticket's list: reals at their limits; `-0.0` in MDX; NaN and infinities in both languages; mixed-type columns; ticks 1, 2 and 299; currency with 0 to 4 places.

Types not yet seen:

- **Sweep first:** read every `$SYSTEM` rowset in binary and count tokens against declared types. Expect a filled GUID in `DISCOVER_SCHEMA_ROWSETS` (the cube rowset's were all null) and unsigned 64-bit in `TMSCHEMA_*`. Scoot's text reader treats `xsd:unsignedLong` as "other".
- **Binary:** a Tabular table from an M partition with a binary column; it needs no outside source.
- **A number in a string column:** `MEMBER_KEY` and `MEMBER_VALUE` of attributes keyed by integer, double, currency and boolean.
- **Error cell:** the statement behind `tabular-mdx-cell-error.xml`.
- **`xsi:nil`:** if the sweep finds none, feed hand-made bytes and label them so.

Comparing:

- **By bits:** token type, then float bits, currency units, raw date ticks, UTF-16 units. Every row, not the first 200.
- **As landed:** both readers go through the real extract stage; read the DuckDB table back by driver, comparing float bits as well as SQL equality. Undeclared columns land three times: no override, decimal, `nvarchar`.

Report one table: case, bits equal, landed equal, provider's value; then the rows where the first two disagree.

The strongest check: decode the provider's own captured reply with scoot's decoder and compare with what the provider handed over. Same bytes, two readers.

## 4. The gate

Apply the rulings in the readers, behind a switch, and compare strictly. Tolerance in the comparison would hide a reader that ignores them.

It fails on: any differing cell, name, type or row count; one reader erring alone, or with another code; a literal case missing its expected value (both could be wrong alike); nothing read. The control-character case must be refused by text and read by binary, or it fails.

Unruled cases (NaN, numbers in string columns, unseen types) go on a named list by statement and column: printed, counted, never called passes. Give the verdict with NaN equal and with NaN by bits. Anything unlisted fails.

For each ruling print cells met, by mode. Zero cells means "not tested". Then undo each ruling in turn and show the gate goes red.

## 5. What the production reader needs

- **Format per statement:** one session, text, binary, compressed binary, text, with a fault between. Check TYPE and cells each time.
- **Switched off:** set `Network\Responses\EnableBinaryXML` and `EnableCompression` to 0, singly and together, restarting; ask all four ways. Tell from the reply's TYPE, never from what was asked. Restore the file after.
- **Faults:** bad statement, late fault, failed cell, in compressed binary. Pass when code, message, kind and row equal the text reader's, and the next statement behaves as after text.
- **Cancel:** close the socket before rows and among them. From an administrator's connection poll `DISCOVER_COMMANDS` for that session, and sample the server's CPU for 10 s. Control: an uncancelled read.
- **Limits:** the text reader bounds a tag at 1 MiB, not a value. Feed hand-made lengths of 2^31-1, endless names, deep nesting and bad block sizes; allocation must follow bytes received. Cut a reply at every offset: never a clean end.
- **Printed text:** write the server's rules, then test on a table of a million seeded doubles across all exponents, plus reals, dates and currency. Compare with the text reply's spelling; report mismatches by class, and whether each parses back to the same bits.
- **Long results:** client and extract modes, memory sampled each second, at a tenth and at full size. It should stay flat in client mode.
- **Linux:** try WSL 1, which shares the host's network, with a plain TCP connect as control; one hour. Otherwise decode the recorded replies on Ubuntu, compare digests, and say no server was read.

## 6. Speed

Five arms: 0.3.2, compressed text and compressed binary, each landed; compressed binary dropped; the provider dropped. Landed means rows in DuckDB's extract table by the real stage, clock from before connecting to the stage's return, with digests equal across arms in an uncounted read.

Before the protection change, a process a read, one uncounted then five rounds, order moving on by one. The figure is the middle of the rounds' ratios to 0.3.2, with least and most; also server CPU and peak memory. Within 0.04 of 0.75 is undecided.

The provider gets no landed ratio; set it only beside binary dropped.

## 7. Uploads and refusals

Upload after each step: raw dumps, unsealed replies, every cell, landed tables, `results.jsonl`, both settings files, versions, statements, failures. Commit small reports, without login tokens or machine names.

Refuse: disassembly; a public tunnel to reach Linux; editing a ruling to turn the gate green; reporting hand-made bytes as the server's; answering the owner's open questions.
