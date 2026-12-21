# go-ora beside oracle_scanner, value for value

A throwaway prototype for ticket #162 (map #152). It answers: does go-ora connect the way production does, and load, for every mapped type, exactly the value scoot loads today?

**Answer.** It connects with host, port, service name, user and password and nothing else. Read with today's read expressions and no relabel, it loads the same value in every cell compared, on XE 21 and on the code-page Oracle, except an empty LOB. Four more differences do not show in those cells and each needs a guard: the session time zone, the server's clock, the twelve leap days, and dates before year 1 in the check's message. Each is listed below with what closes it. Nothing was decided here: the choices are at the end.

## The raw sink, for ticket #192

Run on 21 December 2026 on the compose XE 21 (21.3, `AL32UTF8`) and the `oracle-codepage` service (23.26.4, `WE8MSWIN1252`), from branch `prototype/raw-sink-round-trip`, which is the fork branch of ticket #188 (`prototype/go-ora-fork-read`) with this program brought in. With `-sink` every statement the program reads through go-ora goes through the go-ora copy's raw sink (`spikes/read-rate/go-ora-v3/raw_sink.go`) and scoot's own decoders (`decode.go`) in place of the driver's values; `sink.go` holds the collector and the sections added. Reports: `out/xe21-sink.md` and `out/codepage-sink.md`. Values were compared, not speed: another session was benchmarking.

```
go run . -sink -name xe21-sink
SCOOT_TEST_ORACLE_PORT=11522 SCOOT_TEST_ORACLE_SERVICE=FREEPDB1 go run . -sink -fast-login-off -name codepage-sink
```

**Answer.** Scoot's decoders on the sink's bytes land the extension's value in every cell compared on both databases: 456 cells of the main table on XE 21 and 444 on the code-page Oracle, the floats, the long and emoji LOBs, the empty LOBs, the 258 code-page bytes, the repeated values and the `NUMBER` edges. No cell of a `table` pipeline differs. Three cells of a `query` pipeline differ, all a `TIMESTAMP WITH TIME ZONE` around or before 1582-10-15 at an offset other than zero, where the sink gives what Oracle prints and today's read does not. Nothing was decided here.

### What each part of the ticket found

| Asked | Found |
|---|---|
| A character set that is not UTF-8 | The sink's string bytes are in the column's own character set, which `RawColumns` (added to the copy) names for each column. `Connection.GetStringCoder(id, form)` gives go-ora's converter for it. All 128 high bytes of `WE8MSWIN1252`, in `VARCHAR2` and `CHAR`, are the extension's: 258 cells, none differ. `NCHAR`, `NVARCHAR2` and every `CLOB` and `NCLOB` arrive as big-endian UTF-16 whatever the database character set. A UTF-8 database's bytes are taken as they are; go-ora's converter gave the same string for each of 584,805 strings. |
| The twelve leap days and a date before year 1 | In `DATE`, `TIMESTAMP(6)` and a local-time-zone column through `SYS_EXTRACT_UTC`, all fifteen go to the companion column with the text Oracle prints, and the value column is NULL. The extension's check stops the run on the same fifteen. `TIMESTAMP(7-9)` is read as text, as today, and its check is unchanged. |
| All 584,025 days from 0001-01-01 to 1600-01-01 | Read as `DATE`, as `TIMESTAMP` and as `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is: every day is the date Oracle prints, bar the twelve, which go to the companion column. |
| A server clock not at UTC, no `SERVER LOCATION` | Every sink read here has no `SERVER LOCATION` option. With `SERVER LOCATION=Australia/Sydney`, which is how go-ora is told of such a clock, nothing changes: the decoders make no `time.Time` from the driver. A server whose own clock is off UTC was not run. |
| `NUMBER` | Unconstrained, `FLOAT` at every precision, 38 digits, negative scale, `1E-130`, 38 nines at `E88`: the extension's value in every cell, and where the extension's read fails because the value does not fit `decimal(38,10)`, the same DuckDB cast fails on the sink's text. Infinity (`UTL_RAW.CAST_TO_NUMBER` of `FF65` and `00`, printed `~` and `-~`) fails the read on both paths, with different words. The int64 decoder and the text decoder agreed on all 1,704 values both could take. |
| Types with no decoder | `BINARY_FLOAT`, `NCHAR`, `NVARCHAR2`, `LONG`, `LONG RAW` and `BOOLEAN` (23) now have one and match. `ROWID` and `UROWID` are not sent as plain bytes: read as they are they go through the driver's own coder (`RawDriverSink`, added to the copy) and keep v3's NULL fault (`AAAAAAAAAAAAAAAAAA`, an empty string); read as `ROWIDTOCHAR(col)` they are a `VARCHAR2` the sink takes raw, NULL as NULL, equal to today's in every cell. Intervals have no decoder: the column description names them, so they are refused before any row is read, as ticket #181 decided. |
| NULLs, and the value the server does not resend | A NULL of every type is an empty value to the sink and lands NULL. In a table of fourteen types with each value repeated down the rows, the sink was told 42 times to take the previous row's value (50 with the two LOB columns) and every cell is the extension's, the leap day's companion text included. |
| A table with a LOB column | It goes through the sink whole. With go-ora's default `LOB FETCH=INLINE` the server sends a `CLOB` or `NCLOB` as a long character value in UTF-16 and a `BLOB` as a long raw one, complete, in the row: 40,001 characters of emoji arrive whole. The sink takes them raw like any other column. An empty LOB and a NULL one are both empty to the sink, so the hidden `NVL2(col, 0, 1)` column is still what tells them apart: with it the empty LOBs land as today's. |
| Cancel during a fetch | A sink that returns the context's error ends the read within 2 ms of the cancel. A sink that ignores it is not interrupted by `DrainRaw`: the read ran to its last row, 5 and 9 seconds later. `DrainRawContext` (added to the copy, 7 lines) puts go-ora's own interrupt around the drain: the read ended 3 and 8 ms after the cancel with `ORA-01013`. In all three the connection answered the next statement, closed, and its session was gone from `V$SESSION` at once. One run of each on each database. |
| Ticket #181, point 7 | A `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is, session time zone +00:00, decodes to what `TO_CHAR(SYS_EXTRACT_UTC(col))` prints in all 41 probe rows and all 584,025 days, and the twelve leap days and the three dates before year 1 go to the companion column. `DBTIMEZONE` was +00:00 on both databases; a region-named `DBTIMEZONE` was not run. |
| Ticket #181, point 6 | A region-named `TIMESTAMP WITH TIME ZONE` is told from an offset by the high bit of the value's twelfth byte. Six region-named values (`Europe/London` in summer and winter, `UTC`, `Australia/Sydney`, `America/St_Johns`, `Etc/GMT+5`) fail the read, as today; eighteen values with offsets from -12:00 to +14:00 land as today's text. XE 21 sends the wall clock at the value's offset and marks it with a bit; release 23 sent the region-named value as UTC without the mark. The decoder reads both. |

### Differences, and what closes each

| # | Difference | What closes it |
|---|---|---|
| 1 | **A `TIMESTAMP WITH TIME ZONE` whose UTC or local time is before 1582-10-15, at an offset other than zero**, in a query, where the UTC day and the local day fall either side of a day the two calendars disagree on. Three of the seven such probes: `1582-10-15 00:30:00 +01:00` lands today as `1582-10-05 …`, `1500-03-01 00:30:00 +01:00` as `1500-03-02 …`, `1582-10-04 23:30:00 -01:00` as `1582-10-14 …`. The sink gives the text Oracle prints. | Accept it (today's value is not what Oracle prints), or copy the extension's arithmetic into the decoder. |
| 2 | **Wording**, where both paths fail: infinity in a `NUMBER`, a `CLOB` ending on half a surrogate pair, a region-named zone. | The error-wording ticket (#186). |
| 3 | **A `CLOB` ending on half a surrogate pair** fails today. go-ora's converter would load it with U+FFFD in place of the half. Scoot's own UTF-16 decoder (`utf16Text`) refuses it, so it fails as today. | Scoot's own UTF-16 decoder, not go-ora's converter. |
| 4 | **On the code-page Oracle the extension reads no `CLOB`** (ticket #162), so `CLOB` cells there have no extension value to compare. The sink's were held to Oracle's own lengths: all the same. | Nothing to close: the sink reads what today cannot. |

Carried over unchanged from tickets #162 and #174, and seen again: the session time zone must be set to +00:00; an empty LOB needs the hidden column; a query that selects a `ROWID`, `UROWID` or LOB as it is needs ticket #181's wrap.

### What the go-ora copy gained

120 lines on top of ticket #188's 92-line sink (`git diff c46dec6 -- spikes/read-rate/go-ora-v3`):

- `RawColumns`: each result column's type code, type name, precision, scale, length and character set. The decoders cannot be chosen for a query without it.
- LONG, LONG RAW, the zoned timestamp, intervals and `BOOLEAN` handed over raw, with the two numbers that follow a LONG read past.
- `RawDriverSink`: a column that is not plain bytes on the wire (`ROWID`, `UROWID`, `JSON`) is read by the driver's own coder and given to the sink once its fetch is read. No `table` pipeline needs it if `ROWID` is read through `ROWIDTOCHAR` and `JSON` through `JSON_SERIALIZE`; a query selecting one as it is does.
- `DrainRawContext`.

### The owner's choices, 21 December 2026

- **The raw sink is confirmed for the spec.** The fallback, the driver's own decoding with the three small changes, is dropped.
- **A zoned timestamp lands as Oracle prints it.** Difference 1 is accepted: the spec records it beside the `TIMESTAMP(7-9)` limit ticket #181 lifted.
- **Cancel is both:** the sink returns the context's error at each row, and the drain is `DrainRawContext`. The connection is closed after a cancel, not reused.
- **`ROWID`, `UROWID` and `JSON` go through read expressions, and `RawDriverSink` leaves the copy.** A `table` pipeline reads `ROWIDTOCHAR(col)` and `JSON_SERIALIZE(col RETURNING CLOB)`. Ticket #181's wrap of a query puts the same expression in place of such a column, where it would have added a hidden `NVL2` column for `ROWID` and `UROWID`. The expressions were run here on tables; the wrap of a query was not.

### Not run

A 19c. A server whose clock is not at UTC, and a region-named `DBTIMEZONE` (both were run on tickets #162 and #174 by changing the code-page service; not repeated here, by the owner's choice). Invalid bytes in a UTF-8 database (21 refuses to store them). The table with LOB columns and repeated values on the code-page Oracle, where the extension reads no CLOB. Speed. The harness keeps every row's bytes before decoding, because it learns its columns after the first rows arrive; scoot knows its columns before it reads.

## go-ora v3, for ticket #174

Run on 20 December 2026 on the same two databases, from branch `prototype/go-ora-v3-round-trip`. The program is the same with its import changed to `go-ora/v3`; `v3.go` holds what was added, and `connect/` a one-connection probe. Reports are `out/*-v3-master*.md` and `out/*-v3.0.1*.md`. Nothing was decided here.

**Two v3s were run.** The only releases are v3.0.0 and **v3.0.1** (25 July 2026). **v3 at master commit `827975e`** (`v3.0.2-0.20261219212846-827975e1f242`) is the same commit as the v2 pin: v2 and v3 are two directories of one repository, and 69 commits have touched `v3/` since v3.0.1. No release holds them.

### v3 at master `827975e` against v2 at `827975e`

Every difference in the table below is still there and the same thing closes it, on both databases, with the server's clock at +11:00 and with `DBTIMEZONE` at `Europe/London`. What is new or changed:

| | v2 at `827975e` | v3 at `827975e` |
|---|---|---|
| Connecting to the code-page Oracle (release 23) | connects | **hangs until the server drops it after 60 seconds**, with host, port, service name, user and password only. v3 takes up the "fast login" a release 23 server offers and gets no answer. The URL option `FAST LOGIN=FALSE` closes it; every code-page run here has it. XE 21 does not offer fast login and connects without the option. A 19c is not expected to offer it; not tested. |
| A NULL `ROWID` | NULL | **the text `AAAAAAAAAAAAAAAAAA`**, with no error. Closed by reading `ROWIDTOCHAR(col)`, or by a hidden `NVL2(col, 0, 1)` column. |
| A NULL `UROWID` | NULL | **an empty string.** Closed the same way. |
| A NULL `BLOB`, `RAW`, `LONG RAW` | an untyped `nil` | a `[]byte(nil)`, which `database/sql` hands on as it is. Taken as NULL (`-nil-bytes-null`), the main table differs from v2's only in the NULL `ROWID`. An empty BLOB is a `[]byte(nil)` too, so difference 1 stands and the hidden column closes it (`out/*-nil-bytes-null.md`, "Added for v3"). |
| `JSON` as it is (difference 7) | `[]byte` of the text | a `*types.Json`; printed, it is the same text in every cell. `JSON_SERIALIZE` still gives the same text. |
| `XMLTYPE` as it is (difference 8) | fails | reads, as text Oracle has re-indented, with a newline at the end: not what `XMLSERIALIZE(… NO INDENT)` gives. Keep `XMLSERIALIZE`. |
| `BOOLEAN` in a query (23) | the text `1` or `0`, described as a `NUMBER` | a Go `bool`, named `BOOLEAN` |
| Session time zone (2), the server's clock (3), no relabel (4), the leap days (5), dates before year 1 (6), a region-named `DBTIMEZONE` (9) | | the same, cell for cell: the date reports differ from v2's only in their headers |
| A `FLOAT` of `1E-130`; a long `CLOB` of emoji | right | right |
| Stdout | nothing | nothing |

**Column metadata for a query** (`out/xe21-v3-master.md`, "A `query` pipeline" and "Added for v3"):

- `FLOAT` is named `FLOAT` and carries its binary precision: `FLOAT` and `FLOAT(126)` are precision 126, `FLOAT(15)` 15, `FLOAT(10)` 10, all with scale -127. An unconstrained `NUMBER` is named `NUMBER` with precision and scale both `math.MaxInt64`. So the three can be told apart.
- Scale is signed: `NUMBER(10,-2)` is scale -2, `NUMBER(5,-1)` scale -1.
- `VARCHAR2` and `NVARCHAR2` are named apart, with their lengths. `CHAR` and `NCHAR` are named apart but **lose their length**.
- **`CLOB` and `NCLOB` are both named `NCLOB`**, on `AL32UTF8` and on `WE8MSWIN1252`. Today's targets do not tell them apart either.
- **Timestamp digits are still not given**: `TIMESTAMP(0)` to `(9)` are all `TIMESTAMP`, with no precision. The three kinds are named apart.
- `COUNT(*)`, `SUM` and `+` are `NUMBER` precision 0 scale 0; `1/3` is as an unconstrained `NUMBER`. Today all are `decimal(38,10)`.
- `BLOB`, `RAW(16)` with its length, `LONG`, `LONG RAW`, `ROWID`, `UROWID`, `JSON`, `XMLTYPE` and both `INTERVAL`s are named as Oracle names them.

**Option C, decoding the raw bytes, can be done on v3** (`out/*-option-c.md`, run with `-raw-dates`). `go_ora.AddParameterCoder` puts a coder of scoot's own in place of go-ora's for `DATE` and `TIMESTAMP` result columns; the one in `v3.go` is 30 lines and prints Oracle's bytes as `TO_CHAR` would. With it:

- All twelve leap days are caught, in all five column types, and the check prints them as Oracle does.
- All 584,025 days from 0001-01-01 to 1600-01-01 read as Oracle prints them: none differ.
- It is right with no `SERVER LOCATION` option and with the server's clock at +11:00, so it closes difference 3 as well: no `time.Time` is made.
- Dates before year 1 are printed as Oracle prints them (difference 6).
- The session time zone still has to be set (difference 2), and a local time zone column still goes through `SYS_EXTRACT_UTC`.
- The registration is on the driver, so it holds for every connection of the process. A `TIMESTAMP WITH TIME ZONE` was left to go-ora's own coder.
- v3.0.1 has `AddParameterCoder` too. v2 has no such call.

### Released v3.0.1

It has the two faults that ruled out v2.9.0, and more:

- A `FLOAT` or `NUMBER` of `1E-130` arrives as `0`.
- The long `CLOB` of emoji comes back 18 bytes longer, damaged (XE 21, table `EMOJI4`).
- `JSON_SERIALIZE(col RETURNING CLOB)` fails the read, and the main table with it ("TTC error", then errors on the statements that follow). `JSON` as it is arrives as undecoded binary JSON.
- `INTERVAL` columns arrive as a `time.Time` that means nothing (`0001-01-31` for one year and two months).
- `DatabaseTypeName` is empty for every column, and scale wraps as on v2.
- `XMLTYPE` as it is fails.
- It stamps the server's clock on dates, as the two `827975e` builds do and v2.9.0 does not, and `SERVER LOCATION=UTC` closes it.
- The NULL `ROWID`, the NULL `UROWID`, the `[]byte(nil)` and the fast login hang are the same as on v3 at master.

With the `JSON` column left out (`-no-json`, as on a 19c) the main table reads, and differs from v3 at master's in nothing.

### Release state

- v3.0.1 is the newest v3 release, five months old on the day of the run. The fixes for `1E-130`, the CLOB, `JSON`, `INTERVAL`, `XMLTYPE` and the column metadata are on master only. v2's newest release, v2.9.0, is in the same state. Whichever major version is chosen, a commit is pinned.
- sijms/go-ora issue #795, "Error tring to connect to ORACLE 19c from go-ora V3", opened 14 November 2026, **is still open** with no answer from the maintainer. One other user wrote that 3.0.1 failed for them and "the latest master version" works; the reporter's server has native network encryption on. Issue #759, a panic connecting to servers older than 19c, is open too. No 19c could be tested here.
- Not compared: speed, memory, writing, anything but the cells and probes of this program.

### The owner's choice, 20 December 2026

**v3 at master commit `827975e`.** The spec then carries, beyond the guards of the v2 run: `ROWIDTOCHAR` (or a hidden column) for `ROWID` and `UROWID`, a `[]byte(nil)` taken as NULL, `FAST LOGIN=FALSE`, and a first check that v3 connects to the production 19c. Option C joins A and B as a leap-day guard to choose from after the read-rate ticket (#161).

### To check on a 19c, beyond the list further down

- That v3 connects at all (issue #795), with and without `FAST LOGIN=FALSE`.
- The NULL `ROWID`, since it is a silent wrong value.

## What was run

- `main.go` builds probe tables (`GORT_*`, dropped at the end), reads each through `oracle_query` exactly as scoot does today (`TableColumns`, `Stage`, then `pipelinerun.Check`, which relabels) and through go-ora, stages go-ora's rows in DuckDB through a Go table function, casts each column to the type the extension staged it as, runs the same check, and compares cell by cell. Dates are also compared with what Oracle itself prints (`TO_CHAR`, read as text).
- The cells are those of `internal/engine/local/oracle_roundtrip_test.go` (the spikes `type-round-trip` and `generated-query-round-trip`), the dates of `spike/oracle-early-dates`, and the cases listed on the ticket.
- **go-ora version used: v2 at master commit `827975e`** (`v2.9.1-0.20261219212846-827975e1f242`), which is what `research/go-ora-oracle-types` recommends. Every run was repeated on **v2.9.0**. v3 was run later: see the section above.
- Databases: the compose XE 21 (21.3, `AL32UTF8`) and the opt-in `oracle-codepage` (23.26.4, `WE8MSWIN1252`). With the owner's leave, the code-page database was twice changed and put back: its `DBTIMEZONE` set to `Europe/London`, and its container recreated with `TZ=Australia/Sydney` so that `SYSTIMESTAMP` is at +11:00.
- Reports, one per run, are in `out/`. Run it with `SCOOT_EXTENSION_DIR` and the `SCOOT_TEST_ORACLE_*` variables set, from this directory: `go run . -name xe21`. On this branch that is v3 at master; for v3.0.1, `go get github.com/sijms/go-ora/v3@v3.0.1` first and put `go.mod` back after. The v2 program is on branch `prototype/go-ora-round-trip`. Its own output goes to the report and stderr, so stdout holds only what go-ora prints.

## Same on both paths

On XE 21, 456 cells of the main table, and on the code-page Oracle 444 (it has `BOOLEAN`, and lacks the CLOB and `XMLTYPE` columns the extension cannot read there), differ only in the empty BLOB. That covers:

- `VARCHAR2`, `NVARCHAR2`, `CHAR`, `NCHAR` (padding included), `CLOB`, `NCLOB`, `LONG`, with characters outside the basic plane.
- Every `NUMBER` shape, as exact text cast in DuckDB: whole, scaled, negative scale, `NUMBER(*,s)`, no precision (the rounding past 10 places is the same). A `NUMBER` that does not fit `decimal(38,10)` fails the same DuckDB cast with the same text, and now names the column.
- `FLOAT` at every precision; `BINARY_FLOAT` and `BINARY_DOUBLE` with NaN, the infinities, −0 and subnormals.
- `DATE`, `TIMESTAMP(0–9)`, with and without local time zone, including dates before 1582-10-15, **with the relabel off** for go-ora.
- `BLOB`, `RAW`, `LONG RAW`; `ROWID` (equal to `ROWIDTOCHAR`) and `UROWID`.
- `XMLTYPE` through `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)`; `JSON` through `JSON_SERIALIZE(col RETURNING CLOB)` (21 and 23); `BOOLEAN` (23).
- Every byte from 0x80 to 0xFF in `WE8MSWIN1252`, in `VARCHAR2` and `CHAR`: 258 cells, none differ. The five bytes with no character (0x81, 0x8D, 0x8F, 0x90, 0x9D) arrive on both paths as the control characters U+0081, U+008D, U+008F, U+0090 and U+009D.
- Stdout: go-ora printed nothing in any run. The `query ID` line was never met.

## Differences, and what closes each

| # | Difference | Seen | What closes it |
|---|---|---|---|
| 1 | **An empty LOB loads as NULL.** `EMPTY_BLOB()` and `EMPTY_CLOB()` in `BLOB`, `CLOB` and `NCLOB` arrive as `nil`; today they land as empty. | Both databases, both versions | A hidden column `NVL2(col, 0, 1)` beside each LOB column says which are NULL (tested: it reads 0 for the empty LOB and 1 for the NULL). `LOB FETCH=STREAM` does not close it. Or the spec accepts NULL. |
| 2 | **The session time zone is the scoot host's offset.** go-ora sends `ALTER SESSION SET … TIME_ZONE` with this machine's offset at login; the extension's session is at +00:00. On this machine (+10:00) `SYS_EXTRACT_UTC` of a local-time-zone `9999-12-31 23:59:59 +00:00` fails with ORA-01866 or ORA-01841, so the generated SELECT fails. Nothing else in the session differs (all `NLS_SESSION_PARAMETERS` are the same). | Both databases, both versions | `ALTER SESSION SET TIME_ZONE = '+00:00'` on every connection before reading. With it every local-time-zone cell is the same. |
| 3 | **The server's clock offset is stamped on every `DATE` and `TIMESTAMP`.** With `SYSTIMESTAMP` at +11:00 and no option, every value lands 11 hours early (and a date before 1 January of year 1 fails the range test). | The code-page Oracle with its clock at Sydney time; pinned commit only. v2.9.0 does not do it | The URL option `SERVER LOCATION=UTC`: with it every value is right on that server. Rebuilding each value from its fields in Go is not enough by itself: with a Sydney zone, `2020-10-04 02:30:00`, a wall-clock time daylight saving skips, came out as `03:30:00`. |
| 4 | **ADR 0003's relabel must not run.** go-ora returns the date Oracle prints: 584,025 days from 0001-01-01 to 1600-01-01 read as binary `DATE`, and all but twelve have Oracle's own year, month and day. Run on go-ora's values, the relabel moves them a second time (`0001-01-01` to `0001-01-03`, `1000-01-01` to `0999-12-27`, `1582-10-04` to `1582-09-24`) and makes `0300-03-01` unloadable. | Both databases, both versions | Leave the relabel out for values the driver reads as dates. |
| 5 | **The twelve Julian-only 29 Februaries load as 1 March, silently**, in `DATE`, `TIMESTAMP(0–6)` and local-time-zone columns read as binary. Today the check before writing stops the run and prints them. | Both databases, both versions | **Option A**, every date read as `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')` text (no `FF9` for a `DATE`) and parsed as `TIMESTAMP(7–9)` is today: all twelve are caught, in all five column types, and the check prints them as Oracle does. **Option B**, binary plus a hidden `CASE WHEN col < 1582-10-15 THEN TO_CHAR(col, …) END`: all twelve are caught too, but it does nothing for difference 3, so it also needs `SERVER LOCATION=UTC`. **Option C**, decoding the raw bytes, was not run: v2 has no hook for it. `TIMESTAMP(7–9)` is already read as text and is unchanged. |
| 6 | **Dates before year 1 are named differently in the check's message.** They are refused on every path. Read as binary, Oracle's `-0044-03-15` is shown as `0045-03-15 (BC)` by the range test; today's message and option A show `-0044-03-15`. | Both databases, both versions | Option A; or a test of its own for a year below 1 that prints the year as Oracle does (the Go year is Oracle's signed year). |
| 7 | **`JSON` as it is arrives as bytes**, a `[]byte` holding the UTF-8 text, the same text the extension gives. | XE 21 and 23 | Take the bytes as UTF-8 text, or read `JSON_SERIALIZE(col RETURNING CLOB)`, which gave the same text in every cell. |
| 8 | **`XMLTYPE` as it is fails** ("unregister custom type: XMLTYPE" on the pinned commit, a TTC error on v2.9.0). | Both databases | Keep `XMLSERIALIZE`, as today. |
| 9 | **A local-time-zone column read without `SYS_EXTRACT_UTC` is wrong when `DBTIMEZONE` is a region name.** With `Europe/London` every value was wrong: five days out on the pinned commit, an hour out in summer on v2.9.0. With `DBTIMEZONE` at +00:00 it was right. | The code-page Oracle with `DBTIMEZONE` changed | Keep `SYS_EXTRACT_UTC`, as today: with it every value was right under the region name. |

### Query pipelines

A query gets no read expression, so what the driver gives is what lands. Column by column (`out/*.md`, "A `query` pipeline"):

- **Values.** The same for every type a query can load today, once go-ora's value is cast to the DuckDB type the extension gives, bar differences 1 and 7. Before 1582 the extension carries the day and scoot relabels; go-ora gives the printed date (difference 4).
- **The definition cannot be derived from go-ora's column metadata as it is today.**
  - `FLOAT` and `FLOAT(126)` are described exactly as a `NUMBER` with no precision (precision 38, scale 255). Today the first two land as text, `nvarchar(4000)`, and the third as `decimal(38,10)`.
  - `FLOAT(15)` is described as `NUMBER(5,-1)` is (precision 5, scale 255): today text against `bigint`.
  - A negative scale wraps: `NUMBER(10,-2)` is scale 254.
  - `VARCHAR2` and `NVARCHAR2` are both `NCHAR`; `CHAR` and `NCHAR` both `CHAR`; `CLOB` and `NCLOB` both `LongVarChar`; `BLOB` and `LONG RAW` both `LongRaw`. Today's targets do not tell these apart either.
  - Timestamp digits are not given: `TIMESTAMP(0)` to `(9)` are all `TimeStampDTY`.
  - `BOOLEAN` (23) is described as a `NUMBER` and arrives as the text `1` or `0`.
  - **Closes it:** describe on the server (`DBMS_SQL.DESCRIBE_COLUMNS3`, not run here), or take a go-ora whose metadata is fixed (v3 master, not run here).
- **`TIMESTAMP WITH TIME ZONE`.** Today it lands as text in the form `2020-01-02 03:04:05.123456000+05:00`: nine fraction digits when there are any, none when the fraction is zero, then the offset. go-ora gives a `time.Time` at that offset, so the text can be printed in Go. A value with a region name (`Europe/London`) fails today ("named time-zone regions are not supported"); go-ora reads it.
- **`INTERVAL`.** Today a DuckDB `INTERVAL`, which scoot refuses. go-ora gives text (`+01-02`, `+01 02:03:04.567891`): scoot must refuse it by its type name (`IntervalYM_DTY`, `IntervalDS_DTY`), or it would land as a string.
- **`TIMESTAMP(7–9)`.** Today a value outside 1677–2262 fails the query, and a local-time-zone one fails whatever its value. go-ora reads both, with all nine digits. Loading them would be a change, if a welcome one.
- **The leap days.** A query selecting a `DATE` holding one loads 1 March silently, with nothing to guard it unless the spec adds something for queries.

## v2.9.0 against the pinned commit

v2.9.0 loses data silently in two places where the pinned commit does not:

- A `FLOAT` holding `1E-130` arrives as `0`.
- A long `CLOB` of characters outside the basic plane is damaged: of 20,000 emoji in one 40,001-unit value, 18 replacement characters came back. This is on XE 21, in `AL32UTF8`, not only the 19.3 the research cites. `NCLOB` is not affected.

The other way round, difference 3 exists only on the pinned commit. `XMLTYPE` as it is fails on both, with different messages.

## Found on the way, about today's path

These are not go-ora differences; go-ora reads all four.

- **On the code-page Oracle the extension reads no `CLOB` at all**: "a CLOB read returned an odd number of UTF-16 bytes" or "LOB prefetch charset is not verified UTF-16BE". `XMLTYPE`, read through `XMLSERIALIZE … AS CLOB`, fails with it. `NCLOB` is read. Through go-ora, the CLOB of each of the 128 high bytes equals its `VARCHAR2`.
- A LOB that ends on half a surrogate pair (which `RPAD` leaves) fails the extension's read; go-ora loads it with U+FFFD in place of the half.
- The check's message prints Oracle's earliest date, `-4712-01-01`, as `-4712-01-02` when it is read as a day.
- Oracle 21 and 23 refuse to store bytes that are not UTF-8 in an `AL32UTF8` database (ORA-64204), so that case could not be built.

## What could differ on a 19c

Nothing here ran on a 19c. To check on a licensed server:

- Whether 19c stores invalid UTF-8 where 21 refuses, and what each path then gives.
- The CLOB damage of v2.9.0 (reported on 19.3), and that the pinned commit is free of it there too.
- Differences 2, 3 and 9 depend on the server's clock, `DBTIMEZONE` and the host's zone: read `SYSTIMESTAMP` and `DBTIMEZONE` on production.
- `JSON` and `BOOLEAN` do not exist on 19c.
- Native network encryption, if production requires it, and the open go-ora issues that name 19c (#697, #724).
- The `query ID` line on stdout: never met here, but it depends on what the server sends.

## Choices, and what the owner chose on 20 December 2026

1. **Which go-ora.** v2.9.0 is ruled out by these results. The pinned v2 master commit is what was tested. **The owner's choice: repeat these runs on v3 before choosing**, as a ticket of its own.
2. **The leap-day guard** (difference 5): option A or option B. **The owner's choice: decide once the read-rate ticket (#161) has measured what reading every date as text costs.** What a `query` pipeline does about the leap days is still open.
3. **The empty LOB** (difference 1). **The owner's choice: the hidden column**, so an empty LOB keeps loading as empty.

Still open, for the spec:

4. **The query-pipeline definition**: describe on the server, wait for a go-ora with better metadata, or accept changed targets for `FLOAT` in a query.
5. **`TIMESTAMP WITH TIME ZONE` with a region name, and `TIMESTAMP(7–9)` out of range, in a query**: keep failing them as today, or let them load.
6. Whether the extension's failure on a CLOB in a non-UTF8 database is worth a ticket of its own, since production's character set decides whether it bites today.
