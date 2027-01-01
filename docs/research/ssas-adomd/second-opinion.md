Nothing here was run. (doc) marks Microsoft's public pages, to be confirmed on the runner.

## 1. The read

**Driver:** start the clock before `AdomdConnection.Open()`. Then `ExecuteReader()`, `Read()` to the end, and `GetValue(i)` on every cell, because the driver may convert lazily. Fold each value's type and non-null count into a counter, with no formatting. Stop when `Read()` returns false; time `Close` apart. Mark open, `ExecuteReader` returned and first row.

**scoot:** the client alone, rows dropped, same marks, touching every `Value`. Not the extract: the driver lands nothing.

What is unfair:

- **JIT and assembly loading** in a fresh process: report open-to-end and statement-to-end, plus a second read in the same process, outside the ratio.
- **Printed text:** scoot's text reader keeps it for undeclared cells; the binary decoder does not, which flatters binary. Time one variant that prints those cells.
- **Login:** the driver uses SSPI as the process's account, scoot NTLM. Use the same account and default protection for all timings.

## 2. Arms and figures

Six arms: scoot 0.3.2 from the tag; compressed text; binary; compressed binary; the driver on .NET 8; the driver on .NET Framework. Use #550's run-copying decompressor in both compressed arms. Driver settings stay at their defaults.

Statements: Tabular grid (1,000,000 rows) and sparse; `benchmd` dense and sparse (2,000,000 each); the sample cube's sparse one; then DAX fact at 400,000 rows, and wide.

One uncounted read an arm, then five rounds, moving on by one and reversing direction on even rounds, so neighbours vary.

Headline: each scoot arm over the .NET 8 driver, paired by round, as middle, least and most. Beside it, each over 0.3.2.

Server CPU: `msmdsrv` processor time before and after each read, waiting for it to settle, less an idle baseline; fail if it reads zero. Two complete runs on separate runners, a third if they disagree on who wins.

## 3. Framework, .NET and Linux

One source, one pinned package, two x64 targets, default runtime settings. Never average them.

Linux: TCP is documented as Windows only (doc), so expect a refusal. Test it twice:

- On `ubuntu-latest`, against a local listener: does it throw before opening a socket?
- In WSL 1 on the Windows runner, which shares its network, against the real server: integrated login, then `User ID`/`Password`. scoot's Linux binary in the same WSL is the control.

## 4. Bytes

Count them in a relay, in separate uncounted reads, never timed ones. Put scoot through the same relay: its own socket count must match.

## 5. Values

One JSON line a cell: statement, row, ordinal, name, `GetFieldType`, the value's runtime type, and its raw form:

- double and float: bits in hex, never widened;
- decimal: `GetBits`, so scale survives;
- date: ticks and `Kind`;
- string: UTF-16 units in hex;
- `null` and `DBNull` kept apart; an exception recorded as the cell's result.

scoot dumps both readings likewise. Join on position and compare with an expected value held in code. Fail on any difference not listed beforehand; #572's test only printed.

Special care: negative zero; whether a real arrives as `Single`; U+0001, where scoot's text reading has no value; a date in a string column (`DateTime` or string, and does text change under a second culture?); undeclared MDX cells (`GetFieldType` against the real type); date rounding of 1/300 s. Read the driver with `Protocol Format=XML` too: that separates format from driver. Large results: a digest per column.

## 6. The wire

**Start with protection on.** DIME headers sit outside the seal, and sealed frames state their lengths in clear. So OPTIONS, TYPE, record sizes and message lengths can be read with nothing changed.

For contents, in order:

1. Client `Protection Level=Connect`, server untouched: record the refusal.
2. Server `Security\DataProtection\RequiredProtectionLevel` = 0 (default 1), restart, client `Connect`. Not `None`, which is anonymous (doc).
3. `Pkt Integrity`, with server value 2 if needed: signed but readable.

Do this after the timings, in a separate job.

**Same behaviour:** match the two traces message by message: order, direction, OPTIONS, TYPE, unsealed length. That is stronger than timings; give both.

The relay listens on a local port, accepts several connections (a cancel may open another), writes raw bytes with times, and parses nothing live.

Scenarios: open and close; MDX and DAX, small and large; types; empty; fault; late fault; `Cancel()` before the first row and mid-rows; reader closed halfway; `CommandTimeout`; `Close(true)` and `Close(false)`. For cancels, watch from an administrator's connection whether the server's command stops.

Analyse offline with #572's strict decoder: token counts, name declarations and flushes by offset, record sizes, and a diff against scoot's reply.

## 7. Would a property help scoot?

Take the driver's list. Add one property or header at a time to scoot's request, then all together, under compressed text and compressed binary. First compare unsealed bytes and decoded cells. Then time, with server CPU, any that changes bytes or could affect server work, and the full set, beside an unchanged arm run twice to show noise. Reject one that changes values or column names. `Content=Data` would remove the schema scoot needs.

## 8. Upload, and what is not shown

Upload every read's JSON line, machine and server settings, package hash, cell dumps, relay dumps, parsed traces and the comparison's output. Replace login tokens with their lengths. For huge replies keep the compressed form and a hash. Commit the reports, since artifacts expire.

Not shown: a network, other server versions, Kerberos, production data, a finished binary reader, decimals past four places. Mark each driver behaviour seen or inferred.

## 9. Else

Run a small trial first and upload after each step. Refuse to open the assemblies in any tool, to time through the relay or with protection lowered, to quote one ratio for all statements, or to recommend building anything: #551 decides.
