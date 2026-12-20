# What go-ora returns for each Oracle type scoot maps

**Question** ([#153](https://github.com/druarnfield/scoot/issues/153), on map [#152](https://github.com/druarnfield/scoot/issues/152)): for every Oracle type the step 1 spec maps, what Go value does `sijms/go-ora` hand back, at what precision and range, and is it enough to load the value scoot loads today through `oracle_query`? Which of ADR 0008's Oracle read expressions does the driver still need? And how does it describe columns, fetch, take LOBs, cancel, follow redirects, encrypt and get maintained?

**Method.** I read the source of go-ora at commit `827975e` (master, 2026-12-20), mostly the `v2/` module. I checked anything that matters against the last v2 release, `v2.9.0`. I also read the GitHub releases and issues, the Go standard library and `duckdb-go` source in the module cache (Go 1.27.5, `duckdb-go/v2` v2.20001.0), Oracle's 19c documentation, and this repo's ADRs, spec and spikes. **Nothing was run against a database.** Each claim carries one of three tags:

- **[source]**: read in source code, cited by file and line. Paths without a prefix are under go-ora's `v2/` at `827975e`.
- **[docs]**: read in documentation or an issue.
- **[inference]**: my own reasoning, still to be checked live (#162).

Some facts are about today's extension path. Those come from the spikes on their branches, which were run against Oracle 26ai Free. They are cited as `spike/<name>`.

## Answer

go-ora can load the same values, but not as a drop-in. Three things change, one more needs a decision, and the driver's release state is itself a risk.

1. **Dates carry Oracle's printed date, not the day.** go-ora builds each `DATE` and `TIMESTAMP` from the year, month and day fields Oracle sends. The extension carries the day number instead. So with go-ora, ADR 0003's relabel must not run: the value already has the label Oracle prints, and relabelling would shift it a second time. [source + docs + inference, below]
2. **The twelve Julian-only 29 Februaries slip to 1 March, silently.** Go's `time.Date` normalises 0100-02-29 to 0100-03-01, and nothing downstream can tell it from a real 1 March. Today the check catches these dates and fails the run. To keep that, `DATE` and every `TIMESTAMP` need a new read expression, or at least a guard. This is the main new requirement. [source]
3. **`DATE` and `TIMESTAMP` come back stamped with the database server's UTC offset.** `duckdb-go` writes a `time.Time` as its instant (`UnixMicro`), so a server that is not on UTC would shift every value by its offset. Scoot must set the connection option `SERVER LOCATION=UTC`, or rebuild each value from its fields. [source]
4. **Every `NUMBER` and `FLOAT` arrives as exact decimal text** (a Go `string`). That is lossless. DuckDB casts the text to the target type, as it already does for `FLOAT` today. [source]
5. **Query pipelines cannot be described exactly as today from v2's column metadata.** The released v2 reports `FLOAT(126)` and an unconstrained `NUMBER` identically, and it truncates a negative scale to a byte. The v3 master code fixes both, but that fix is unreleased. [source]
6. **Release state.** The last v2 release is `v2.9.0` (2025-06-09). Fixes that matter here, among them a CLOB character fix observed on 19.3 and a fix for a `NUMBER` described with zero length, exist only on master. Scoot should pin a master commit rather than `v2.9.0`. [source + docs]

On the read expressions: **keep `SYS_EXTRACT_UTC` and `XMLSERIALIZE`. `TO_CHAR(… FF9)` could be dropped for range and digits, but it is the simplest correct fix for problem 2**, so the decision belongs to the spec (see "Read expressions").

## Versions and maintenance

- **Releases** [docs, `gh release list`]: v2.9.0 on 2025-06-09; v3.0.0 (pre-release) on 2026-07-22; v3.0.1 ("Latest") on 2026-07-24. No v2 release has been tagged since v2.9.0.
- **Unreleased work** [source, `git log`]: 91 commits touch `v2/` and 69 touch `v3/` since their last tags. The repository was last pushed on 2026-12-19 and is active: several fixes landed between 12 and 20 December 2026.
- **Open items** [docs, GitHub API, 2026-12-20]: 62 open issues and 10 open pull requests. Those that name 19c:
  - [#724](https://github.com/sijms/go-ora/issues/724): "Bad TTC Packet Detected" on 19c RAC/PDB with v2.9.0. Open. Queries fail with misleading ORA-00942.
  - [#697](https://github.com/sijms/go-ora/issues/697): intermittent ORA-03137 / ORA-03146 on 19.27 with v2.9.0. Open. The reporter ties it to reusing a pooled connection after a timeout.
  - [#805](https://github.com/sijms/go-ora/issues/805): a `NUMBER` described with max length 0 breaks parsing. Fixed on master by `ae9faa1` (`parameter.go:524-528`); not in v2.9.0.
  - [#811](https://github.com/sijms/go-ora/issues/811): a NULL `XMLTYPE` fails on 19.33. Fixed on master by `9773b94`.
  - [#795](https://github.com/sijms/go-ora/issues/795): v3 fails to connect to a 19c that v2 reaches. Open.
- **Differences between v2.9.0 and master that matter here** [source, `git diff v2.9.0 HEAD -- v2`]: the decoding of every type below is the same, except for three changes:
  - the zero-length `NUMBER` fix;
  - CLOBs fetched as AL16UTF16 (`command.go:261-272`). The comment there reports surrogate pairs turning into two U+FFFD on 19.3 without it; v2.9.0 lacks this.
  - the `XMLTYPE` changes (see `XMLTYPE` below).
- **v3** is a rewrite with the same wire decoding for the types here (`v3/types/date.go:168-228`, `v3/types/number.go:470-482`). Its master code gives better column metadata (see "Describing a query"). It has one patch release and an open 19c connection issue.

[inference] Pin go-ora v2 at a master commit (a Go pseudo-version) no older than `827975e`, and re-read the diff before each bump. v3 is the line to revisit once it has a release carrying its metadata work and #795 is closed.

## Per type

How a value reaches scoot: go-ora decodes each column into a Go value in `decodePrimValue` (`parameter.go:426-706`). After LOB post-processing in `decodePrim` (`command.go:2089-2143`), `Rows.Next` hands that value out as the `driver.Value` (`command.go:865`, `result_set.go:315-325`). Nothing else converts it.

| Oracle type | go-ora gives | Precision and range | Same load as today? |
|---|---|---|---|
| `NUMBER(p,s)`, `NUMBER`, `INTEGER`, `NUMBER(*,s)`, negative scale | `string`, exact decimal, no exponent (`parameter.go:560-565`, `number.go:174-308`) | Every digit Oracle holds | Yes, if DuckDB casts the text to the target type. Same text, cast in DuckDB, as the extension does under `oracle_unconstrained_number` [inference] |
| `FLOAT`, `FLOAT(p)` | `string`, exact decimal (the same `NUMBER` path; FLOAT is a `NUMBER` on the wire, `parameter.go:178-186`) | Exact | Yes: `CAST(… AS DOUBLE)` of the exact text, as today (`internal/oracle/stage.go`) |
| `BINARY_FLOAT` | `float32` (`other_types.go:41-59`) | Bit-exact | Yes |
| `BINARY_DOUBLE` | `float64` (`other_types.go:79-97`) | Bit-exact; NaN, ±Inf and −0 kept | Yes |
| `DATE` | `time.Time` from Oracle's printed fields (`type_conversion.go:1187-1207`), in the server's zone (`parameter.go:566-578`) | Seconds; −4712 to 9999 | Needs `SERVER LOCATION=UTC` and no relabel; the 12 leap days slip (below) |
| `TIMESTAMP(0–9)` | `time.Time`, nanoseconds from 4 bytes (`type_conversion.go:1196-1198`), in the server's zone | Full 9 digits, full range | As `DATE`; cut to microseconds on the way into DuckDB (below) |
| `TIMESTAMP WITH LOCAL TIME ZONE` | `time.Time` from the fields, placed in the zone go-ora believes is DBTIMEZONE (`parameter.go:585-594`) | Full | Keep `SYS_EXTRACT_UTC` (below) |
| `TIMESTAMP WITH TIME ZONE` | `time.Time` in the value's region or offset (`type_conversion.go:1209-1246`, `parameter.go:579-584`) | Full | Refused for a `table`; differs for a query (below) |
| `INTERVAL YEAR TO MONTH` | `string` `+YY-MM` (`other_types.go:100-116`) | Exact | Refused for a `table`; a query must keep refusing it (below) |
| `INTERVAL DAY TO SECOND` | `string` `+DD HH:MI:SS.ffffff` (`other_types.go:118-147`) | Cut to microseconds | As above |
| `CHAR`, `VARCHAR2` | `string` decoded from the database character set in Go (`parameter.go:550-555`) | Exact for mapped bytes; `CHAR` keeps its padding as sent | Yes [inference]; non-UTF8 notes below |
| `NCHAR`, `NVARCHAR2` | `string` from UTF-16 (`string_conversion.go:169-182`) | Exact | Yes |
| `CLOB`, `NCLOB` | `string`. The default LOB mode fetches the whole value inline (`command.go:247-273`, `parameter.go:712-783`) | Up to 0x3FFFFFFF bytes per value (`command.go:126-127, 251`) | Yes, but an empty LOB may become NULL (below) |
| `BLOB` | `[]byte`, inline | As above | As above |
| `LONG` | `string` (`parameter.go:550`) | Exact | Yes [inference] |
| `RAW`, `LONG RAW` | `[]byte` (`parameter.go:558-559`) | Exact | Yes |
| `ROWID`, `UROWID` | `string` of 18 characters, rebuilt from the binary ROWID (`parameter.go:497-516`, `rowid.go:51-81`) | Extended ROWID text | Yes, if it equals `ROWIDTOCHAR` (check live) [inference] |
| `XMLTYPE` | Read as it is: see below. Through `XMLSERIALIZE(… AS CLOB)`: `string` | | Keep `XMLSERIALIZE` |
| `JSON` (21c+, not in 19c) | No case in v2's decoder. With the JSON flag it is not fetched inline (`command.go:250`), so it most likely arrives as BLOB bytes in Oracle's binary OSON form, not as text | | No: production 19c has no `JSON` type; XE 21 does (below) |
| `BOOLEAN` (23ai+) | `bool` (`parameter.go:556-557`) | | Not on 19c or XE 21 |

### Numbers

- [source] `Number.String` (`number.go:278-308`) writes the base-100 mantissa out in full as plain decimal digits: no exponent, leading and trailing zeros trimmed, a leading `0` before a bare point, `-` for negatives. `1E-130` therefore arrives as `0.` followed by 129 zeros and a `1`. Oracle's legacy infinities arrive as `Infinity` and `-Infinity` (`number.go:190-194`).
- [inference] Every `NUMBER` scoot maps becomes a DuckDB cast of that text: `BIGINT` for `NUMBER(p,0)` with p ≤ 18, `DECIMAL(p,s)` otherwise, `DECIMAL(38,10)` for an unconstrained `NUMBER`, and `DOUBLE` for `FLOAT`.
  - The cast to `DOUBLE` gives the double nearest the exact value, whatever the text's format, so `FLOAT` stays bit-identical to `TO_BINARY_DOUBLE`.
  - The extension's `decimal(38,10)` failure (`Could not convert string … to DECIMAL(38,10)`, spike/type-round-trip) is itself a DuckDB cast message, so the extension also casts text in DuckDB. The same cast of the same digits should round and fail the same way. #162 should still probe the long-text case (`1E-130`, 28 and 29 integer digits) on the driver path. Today the read fails in DuckDB without naming the column; with the driver, scoot's cast can name it.
- [source] go-ora never converts a `NUMBER` to `float64` or `int64` on its own. The `ScanType` it reports (`result_set.go:155-160`: `float64` for any precision, else `int64`) only suggests a type for `Scan`. Scoot should read the `driver.Value` as it is and not `Scan` into numeric types.

### Dates and timestamps

- [docs] Oracle's `DATE` on the wire is 7 bytes: century and year in excess-100, then month, day, and hour, minute and second in excess-1. "Dates Before Common Era (BCE) are less than 100. The era begins on 01-JAN-4712 BCE … the century byte is 53, and the year byte is 88" ([OCI 19c, Data Types, DATE](https://docs.oracle.com/en/database/oracle/oracle-database/19/lnoci/data-types.html)). These are the fields Oracle prints. Before 1582-10-15 they are a Julian-calendar label (ADR 0003; spike/oracle-early-dates showed Oracle's Julian day number equals DuckDB's on every day from 0001 to 1600).
- [source] `DecodeDate` (`type_conversion.go:1187-1207`) passes those fields straight to `time.Date(year, month, day, h, m, s, ns, …)`. Year is `(c−100)·100 + (y−100)`, so Oracle's `-4712` becomes Go year −4712. The nanoseconds are the four big-endian bytes 7–10, so all nine digits survive.
- [inference] **Consequence 1: no relabel.** Go's calendar is the proleptic Gregorian. Copying the fields keeps the label Oracle prints, so Oracle `0001-01-01` arrives as Go `0001-01-01` and `1000-01-01` stays `1000-01-01`. This is the result ADR 0003 asks for. The extension gets there by carrying the day and relabelling in DuckDB. go-ora gets there directly, so the relabel macro must not run on a driver-read value; it would move the date a second time. The check before writing then needs a new test for BC values, Go year < 1, which nothing in Oracle can print as year 0. Printing an unloadable value as Oracle prints it becomes simple (the Go year is Oracle's `SYYYY`), but `oracle_printed_date` no longer applies as it is.
- [source] **Consequence 2: the twelve leap days slip silently.** Go's `time.Date` documents: "The month, day, hour, min, sec, and nsec values may be outside their usual ranges and will be normalized during the conversion. For example, October 32 converts to November 1" (`$GOROOT/src/time/time.go:1722-1724`, Go 1.27.5). Year 100 is not a Gregorian leap year, so Oracle `0100-02-29` becomes Go `0100-03-01`. The original fields exist only inside the driver; database/sql hands out the `time.Time`. Today, `DATE` and `TIMESTAMP(0–6)` reach the relabel, which returns NULL for these dates; the check then fails the run (ADR 0003, spec §7). Through the driver as it is, they would load as 1 March. **This is a loss of data that nothing catches**, so the driver path needs a read expression or a guard for every `DATE` and `TIMESTAMP` column (see "Read expressions").
- [source] **Consequence 3: the server's offset.**
  - For `DATE` and `TIMESTAMP`, go-ora re-stamps the fields in `conn.dbServerTimeZone` when that zone is not UTC (`parameter.go:572-577`). By default the zone is taken from `SELECT SYSTIMESTAMP FROM DUAL` at login (`connection.go:598-620`), unless the URL option `SERVER LOCATION` names a zone (`configurations/connect_config.go:330`; `connection.go:600-605`, present in v2.9.0 too).
  - `duckdb-go` writes a `time.Time` into a `TIMESTAMP` as `ti.UnixMicro()`, the instant (`duckdb-go/v2@v2.20001.0/types.go:800-826`).
  - So on a server whose OS clock is at +10:00, `2020-01-01 00:00` would land as `2019-12-31 14:00`.
  - [inference] Fix: pass `SERVER LOCATION=UTC`, which loads `time.UTC` and skips the re-stamp. Scoot should also build every value it stages from its fields (`time.Date(t.Year(), …, time.UTC)`), so that a zone with daylight saving cannot move a wall-clock time inside the driver either.
- [source] **Cutting to microseconds comes free.** `UnixMicro` is `t.unixSec()*1e6 + int64(t.nsec())/1e3` (`time.go:1450-1452`). `nsec` is never negative, so this cuts and does not round, before 1970 as after it, which matches ADR 0008. `duckdb-go` accepts years −290307 to 294246 for `TIMESTAMP` (`types.go:814-818`), so `TIMESTAMP(7–9)` keeps its full range with no text step. [inference] This covers the two reasons ADR 0008 gives for `TO_CHAR(… FF9)`: the 1677–2262 limit and the rounding.
- [source] **`TIMESTAMP WITH LOCAL TIME ZONE` as it is.** go-ora re-stamps the fields in `conn.dbTimeZone` (`parameter.go:585-594`). That zone comes from data-type negotiation as a fixed offset (`data_type_nego.go:500-512`), or else from `SELECT DBTIMEZONE` parsed with `"%03d:%02d"` (`connection.go:622-638`). If neither works, the code falls back to UTC with only a trace line (`connection.go:1425-1433`). [inference] A DBTIMEZONE set to a region name rather than an offset would fail that parse, and every LTZ value would then be read as UTC, which is wrong. And even with the right offset, converting a pre-1582 Julian label to UTC with Gregorian arithmetic can land on a different day than Oracle's own conversion when the shift crosses a Julian-only 29 February. `SYS_EXTRACT_UTC(col)` avoids both: Oracle does the conversion and sends a plain `TIMESTAMP`, which spike/generated-query-round-trip observed through the extension.
- [source] **`TIMESTAMP WITH TIME ZONE`** is decoded with its region (looked up in go-ora's own table and loaded with `time.LoadLocation`) or its offset (`type_conversion.go:1209-1246`). Scoot refuses it for a `table`. In a query result today it arrives as text and lands as `nvarchar(4000)` with a warning (spec §5). [inference] To land the same text, scoot would have to print the `time.Time` exactly as the extension's text does. That format is not recorded anywhere in the repo, so #162 must capture it. Otherwise the spec must decide whether a change here is acceptable.

### Strings and character sets

- [source] go-ora negotiates the server's own character set for the session (`data_type_nego.go`, `write`: "client remote in/out" = `ServerCharset`) and decodes in Go:
  - the database character set by table lookup for 1-byte sets, including WE8MSWIN1252 (178) and WE8ISO8859P1 (31);
  - AL32UTF8 and UTF8 (873, 871) as bytes taken as they are;
  - AL16UTF16 (2000) as UTF-16BE (`converters/string_conversion_new.go`, `string_conversion.go:154-359`).
- [source] An unsupported database or national character set fails the connection: "the server use charset with id: %d which is not supported by the driver" (`connection.go:1468-1480`). That is loud.
- [source] In a 1-byte set, a byte with no Unicode mapping becomes the set's replacement character (`string_conversion.go:343-358`, `dReplace`), silently. [inference] Oracle's own conversion to a Unicode client (the extension, through OCI) also replaces unmappable bytes. Whether the two replace with the same character is for #162 to probe on a WE8MSWIN1252 database with bytes 0x81, 0x8D, 0x8F, 0x90 and 0x9D, which have no mapping in that set.
- [source] Text in an AL32UTF8 database is not validated (`BytesToString`, `string_conversion.go:368-370`). [inference] Bytes stored there that are not valid UTF-8 would reach DuckDB as an invalid string. What DuckDB then does is untested; today OCI would have converted them.
- [source] `getStrConv` falls back to the database character set's converter for any charset id it does not recognise (`connection.go:381-398`).
- [source] `CHAR` and `NCHAR` come back as the server sends them, padded. [inference] The `CHAR(n BYTE)` padding note in spec §5 is unchanged.

### LOBs, LONG and RAW

- [source] **Default mode `LOB FETCH=INLINE`** (`configurations/connect_config.go:308-316`). When a result has a LOB:
  - go-ora parses the statement without fetching, then re-defines each `CLOB`/`NCLOB` as `LONG` text and each `BLOB` as `LONG RAW`, and fetches whole values in the row data (`command.go:2069-2078`, `237-291`).
  - A CLOB is fetched in the national set when that set is AL16UTF16 (`command.go:261-272`, master only).
  - The fetch size is computed with 2 bytes per LONG column (`command.go:625-641`), so a fetch can hold many large LOBs in memory at once.
- [source] **`LOB FETCH=STREAM`** returns locators and then reads each LOB with its own round trips in `decodePrim` (`command.go:2110-2129`). [inference] That is slow for a bulk read; scoot should use INLINE.
- [source + inference] **Empty LOBs may become NULL.** `GetClr` returns `nil` for a zero-length value (`network/session.go:1486-1490`), and a `nil` `BValue` leaves the value NULL (`parameter.go:545-547`). Under INLINE an `EMPTY_BLOB()` or `EMPTY_CLOB()` is sent as a zero-length LONG value. I could not tell from the source whether that differs on the wire from a NULL; if it does not, an empty LOB loads as NULL. Today `EMPTY_BLOB()` lands as an empty `varbinary` (spike/type-round-trip). #162 must probe `EMPTY_BLOB()` and `EMPTY_CLOB()`. If they become NULL, the read expression needs a fix (for example `NVL2(col, …)` or a length column), or the spec must decide whether the change is acceptable.
- [inference] A value over 0x3FFFFFFF bytes (about 1 GiB) cannot travel inline; what happens then is unknown.

### XMLTYPE

- [source] go-ora decodes an `XMLTYPE` image into text (`utils.go:466` onward; tests in `xmltype_image_test.go`). In v2.9.0 a plain `XMLTYPE` column reads as text; [#811](https://github.com/sijms/go-ora/issues/811) reports `<a>1</a>\n`, with a trailing newline, from 19.33. [docs]
- [source] On master, commit `4f26be0` (fix for #810) restored a check that refuses any `XMLType` column without a registered custom type (`parameter.go:462-464`). The type name `XMLTYPE` itself is never registered (`parameter.go:282-293`). [inference] So on master a plain `XMLTYPE` column most likely fails with "unregister custom type: XMLTYPE. call RegisterType first". Either way, as it is, it does not give the compact text scoot loads today.
- **Verdict: keep `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)`.** It returns a CLOB, which takes the CLOB path above. For a query pipeline selecting `XMLTYPE`, scoot should refuse the column by its described type, as the extension's error does today (spec §6).

### JSON, INTERVAL, ROWID

- [source] `JSON` (type 119) has no case in v2's `decodePrimValue`; the default case returns "unable to decode oracle type … to its primitive value" (`parameter.go:702-703`). A column flagged JSON is kept as a LOB (`command.go:250`). [inference] It most likely arrives as BLOB bytes in Oracle's binary OSON form. Production 19c has no `JSON` type, but the compose database (XE 21) does. If the spec keeps the `JSON` row, read it as `JSON_SERIALIZE(col RETURNING CLOB)`. Today's text equals `JSON_SERIALIZE` (spike/type-round-trip); whether that holds byte for byte through the driver goes to #162.
- [source] `INTERVAL` arrives as text (`other_types.go:100-147`). Scoot refuses it for a `table`. For a query, today's extension gives a DuckDB `INTERVAL` for YEAR TO MONTH and scoot refuses it (spec §5). With the driver it would be a string, so scoot must refuse it by its described type (`IntervalYM_DTY`, `IntervalDS_DTY`) rather than let it land as `nvarchar(4000)`.
- [source] `ROWID` is rebuilt as base-64 text from object, file, block and row numbers (`rowid.go:51-81`), 6+3+6+3 = 18 characters. That fits `varchar(18)`. [inference] It should equal `ROWIDTOCHAR`; #162 compares them.

## Read expressions

| ADR 0008 expression | Driver needs it? | Why |
|---|---|---|
| `SYS_EXTRACT_UTC(col)` for `TIMESTAMP WITH LOCAL TIME ZONE` | **Still needed** | Leaves the conversion to Oracle. Without it, go-ora relies on its own guess of DBTIMEZONE, falls back to UTC with no error, and converts pre-1582 labels with Gregorian arithmetic [source + inference] |
| `XMLSERIALIZE(CONTENT col AS CLOB NO INDENT)` | **Still needed** | `XMLTYPE` as it is reads as stored text in v2.9.0 and most likely errors on master [source + docs] |
| `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')` for `TIMESTAMP(7–9)` (and around `SYS_EXTRACT_UTC` for LTZ 7–9) | **Could drop for its stated reasons; keeping it fixes the leap days** | go-ora keeps all 9 digits and the full range, and `UnixMicro` cuts to microseconds [source]. But a text read is also what keeps a Julian-only 29 February unparseable, and so caught |
| New: something for `DATE` and `TIMESTAMP(0–6)` | **Needed** | The twelve leap days otherwise load as 1 March with no error [source] |
| New, if the spec keeps `JSON`: `JSON_SERIALIZE(col RETURNING CLOB)` | Needed on 21c+ | v2 does not decode JSON into text [source + inference] |

Options for the leap-day guard ([inference]; #161 measures the cost, the spec chooses):

- **A. Read every `DATE` and `TIMESTAMP` as `TO_CHAR(col, 'SYYYY-MM-DD HH24:MI:SS.FF9')`** (with `SYS_EXTRACT_UTC` inside for LTZ) and parse the text in Go. One rule for every date column. The printed text is exactly ADR 0003's meaning, and every unloadable value is visible as Oracle prints it. The cost is more bytes on the wire and a parse per value.
- **B. Read the binary value plus a text twin only where it matters:** `CASE WHEN col < DATE '1582-10-15' THEN TO_CHAR(col, …) END` as a hidden extra column. The text is used when it is not NULL. This is cheap for modern data, but it adds hidden columns and a rule to the generated SELECT.
- **C. Decode the raw bytes in scoot.** Not possible on v2, which decodes inside the driver. v3 advertises pluggable decoders (`v3/README.md`, "Custom Type Coders": `go_ora.AddParameterCoder`). Whether that can replace the decoder of a result column was not read.

A `query` pipeline gets no read expressions (ADR 0008). Through the driver, a query selecting a `DATE` with a Julian-only 29 February would load 1 March silently. Today that date is caught for `DATE` and `TIMESTAMP` columns (the relabel applies to query results too, spec §7). That is a change for query pipelines that only A-style expressions written by the author, or option C, can avoid. The spec must say which.

## Describing a query's columns (for `plan`)

- [source] go-ora has no describe-only call; nothing in v2 sends a describe without executing. Column descriptions arrive with the execute reply, before the first row, and `QueryContext` returns once they have arrived (`command.go:2017-2028`, `2043-2087`). Scoot can keep today's form, `SELECT * FROM (<query>) WHERE 1 = 0`, so that nothing is fetched. ADR 0010's order (types known before the DuckDB statement starts) holds: Go runs the query, reads `ColumnTypes`, then starts `CREATE TABLE … AS SELECT … FROM <function>`.
- [source] What v2's `database/sql` metadata gives (`result_set.go:123-192`):
  - `DatabaseTypeName` is the TNS type code's Go name. It is `NCHAR` for both `VARCHAR2` and `NVARCHAR2` (type 1) and `CHAR` for both `CHAR` and `NCHAR` (type 96). Under INLINE, a LOB's type has already been re-defined to `LongVarChar` or `LongRaw` by the time rows exist (`command.go:254-260`).
  - `Length` is given only for type 1 and 96 (`MaxCharLen`).
  - `DecimalSize` is given only for `NUMBER`, as `uint8` values: an unconstrained `NUMBER` is (38, 255), `FLOAT(p)` is (⌈p·0.30103⌉, 255) (`parameter.go:178-198`), and a negative scale wraps (`NUMBER(5,-1)` gives scale 255).
  - So **`FLOAT(126)` and `NUMBER` cannot be told apart**, nor `FLOAT(14–16)` from `NUMBER(5,-1)`.
  - Timestamp digits are not exposed. Nullability is.
- [source] v3 master fixes this: it gives canonical names (`VARCHAR2`, `NVARCHAR2`, `NCLOB`, `FLOAT`, `XMLTYPE`, `JSON`), a signed scale, and `math.MaxInt64` for an unconstrained `NUMBER` (`v3/result_set.go:225-290`). None of this is in v3.0.1 (`git show v3.0.1:v3/result_set.go`).
- [inference] What this means for scoot:
  - A `table` pipeline is unaffected, because its definition comes from `ALL_TAB_COLUMNS`.
  - A query pipeline's definition today comes from the extension's DuckDB types (spec §5). To reproduce it exactly from v2 metadata, scoot must map go-ora's description to the type the extension would have chosen.
  - The FLOAT/NUMBER collision breaks that for `FLOAT(126)` (today: text, `nvarchar(4000)` with a warning; it would be described like an unconstrained `NUMBER`, `decimal(38,10)`).
  - Ways out: describe on the server with `DBMS_SQL.DESCRIBE_COLUMNS3`, which returns the signed scale and the character set form, at one more round trip; or take go-ora at a v3 release that carries its metadata work.
  - Which DuckDB type the extension gives for each Oracle type in a query result (negative scale and `CHAR` included) should be captured once, through the extension, as part of #162.

## Fetch size and LOB settings

- [source] `PREFETCH_ROWS` defaults to 25 (`configurations/connect_config.go:88`, `283-287`). The execute round trip asks for that many rows (`command.go:105-107`, `1970`). On the first `fetch`, if the value is still exactly 25, go-ora replaces it with `0x20000 / maxRowSize + 1`: about 128 KiB of row buffer, where each column counts its described `MaxLen`, 86 for a LOB and 2 for a LONG (`command.go:625-641`). Any other value is used as given.
- [source] The session and transport data unit sizes are both set to 0x200000 (`configurations/connect_config.go:94-95`); the server negotiates them down.
- [source] Rows of a fetch are buffered as `[]driver.Value` (`result_set.go:15-25`). Each value is already a Go string, slice or `time.Time`, one allocation per string and LOB.
- [inference] Things #161 should vary: `PREFETCH_ROWS` (the default, 1000, 10000), INLINE against STREAM on a LOB table, and `Rows.Next` through database/sql against the driver's `driver.Rows` through `Conn.Raw`, which skips database/sql's conversion of each value.

## Cancelling by context

- [source] `QueryContext`, `ExecContext`, `Ping` and connect start a watcher. When the context ends during the call, it sends a break, as out-of-band data if negotiated or else an interrupt marker (`network/session.go:197-233`, `463-490`; `command.go:2017-2028`, `1255-1262`; `connection.go:359-369`, `523`).
- [source] **Fetches are not watched.** `Rows.Next` → `fetch` → `_fetch` never calls `StartContext` (`command.go:624-703`; `StartContext` appears only at `bfile.go:133`, `connection.go:363,523,1221`, `command.go:1262,2025`, `lob.go:120`). [inference] database/sql's own watcher closes the rows when the context ends, but it waits for the lock a running `Next` holds. A fetch blocked on a slow server is therefore not interrupted; the cancel takes effect when the fetch returns.
- [source] Connect accepts a custom dialer (`configurations/session_info.go:31`, `RegisterDial`). [inference] Scoot can keep the `net.Conn` and close it on cancel, which ends a blocked read at once. After any cancel or error, scoot should throw the connection away rather than reuse it: #697 reports malformed packets on connections reused after a timeout.
- [docs] v2.9.0 made the default read timeout 0, meaning none ([release notes](https://github.com/sijms/go-ora/releases/tag/v2.9.0)), and added a connect timeout that defaults to 1 minute.

## Listener redirect

- [source] Followed. A REDIRECT packet replaces the server list with the address it names, takes `SERVICE_NAME` or `SID` from the reconnect data, and connects again (`network/session.go:617-625`; `configurations/database_info.go:155-190`). For TLS it keeps verifying against the original host name (`database_info.go:160-175`, merged in #766). [inference] The address the listener sends must be reachable and resolvable from scoot's host.

## Native network encryption

- [source] Negotiated, through Oracle's advanced negotiation:
  - Encryption: the client offers RC4 (40, 56, 128, 256), DES56 and AES128/192/256 (`advanced_nego/encrypt_service.go:20-30`). It implements every one of them except 3DES, and `3DES112`/`3DES168` are refused (`encrypt_service.go:75-110`).
  - Integrity: MD5, SHA1, SHA256, SHA384 and SHA512 (`advanced_nego/data_integrity_service.go:25-35`, `140-160`).
  - The levels are set with the URL options `ENCRYPTION` and `DATA INTEGRITY` (`ACCEPTED`, the default, `REJECTED`, `REQUESTED`, `REQUIRED`; `configurations/connect_config.go:205-230`).
- [inference] With the default `ACCEPTED`, a 19c server set to `REQUESTED` or `REQUIRED` with AES gets encryption with no setting in scoot. A server that allows only 3DES would be refused. #159 or the dev 19c should record its `sqlnet.ora` settings.

## Other things found

- [source] `command.go:916` prints `query ID: <n>` to stdout with `fmt.Println` whenever the server returns a query ID in a return-parameters message. The line has been there since 2021 and is in v2.9.0. [inference] No issue reports it, so 19c probably rarely sends one, but scoot's stdout carries JSON (ADR 0007), so #162 should watch stdout. A guard, such as a fork or a wrapper that redirects stdout, may be needed.
- [source] The connection string is a URL (`BuildUrl`, `connection_string.go:98`). The host, port, service name, user and password scoot already has are enough: no TNS, wallet or new setting.

## For the other tickets

- **#162 (live round trip, XE 21 and 19c):**
  - The twelve leap days through `DATE`, `TIMESTAMP` and LTZ, with each guard option.
  - BC dates and `-4712-01-01`.
  - A server whose `SYSTIMESTAMP` is not at UTC, with and without `SERVER LOCATION=UTC`.
  - A region-named DBTIMEZONE.
  - `EMPTY_BLOB()` and `EMPTY_CLOB()`.
  - CLOB with emoji on 19c (the 19.3 surrogate split), comparing v2.9.0 with the pinned commit.
  - `XMLTYPE` as it is, on v2.9.0 and master.
  - `JSON` on XE 21.
  - `ROWID` against `ROWIDTOCHAR`.
  - The text the extension gives for `TIMESTAMP WITH TIME ZONE` and `FLOAT` in a query result.
  - Unmappable WE8MSWIN1252 bytes, if a non-UTF8 database is available.
  - The extension's DuckDB type for each Oracle type in a query result.
  - Stdout, for the `query ID` print.
- **#161 (read rates):** One driver stream with the default fetch size against larger `PREFETCH_ROWS`. INLINE LOBs. database/sql `Scan` against the raw `driver.Rows`. The cost of option A (every date as text) against binary dates.
- **#165 (common source interface):**
  - A source must hand the engine typed values plus a flag for "no Gregorian label", or text it can parse; a bare `time.Time` cannot carry the twelve leap days.
  - Describing a query is "run it under `WHERE 1 = 0` and read the descriptions"; there is no describe-only call.
  - Cancel must be able to close the socket.
  - One connection per extract, discarded after a cancel or an error.
- **#159 (standing up a 19c):** It should have a non-UTC OS time zone (to catch the `SYSTIMESTAMP` stamping), a DBTIMEZONE set to a region name if practicable, and recorded `sqlnet.ora` encryption settings. Ideally it would also have a non-UTF8 database character set, which XE 21 and the dev servers lack. The open 19c RAC issue (#724) cannot be reproduced on a single instance.

## Sources

- go-ora: https://github.com/sijms/go-ora, commit `827975e`, tags `v2.9.0`, `v3.0.1`; releases https://github.com/sijms/go-ora/releases; issues #697, #724, #795, #805, #810, #811.
- Go standard library 1.27.5: `src/time/time.go` (`Date`, `UnixMicro`).
- duckdb-go v2.20001.0: `types.go` (`getTSTicks`).
- Oracle 19c OCI Programmer's Guide, Data Types: https://docs.oracle.com/en/database/oracle/oracle-database/19/lnoci/data-types.html
- Oracle 19c SQL Language Reference, SYS_EXTRACT_UTC: https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_EXTRACT_UTC.html
- This repo: ADRs 0003, 0008, 0010; `docs/specs/step-1-engine-cli.md` §5–7; `internal/oracle/`, `internal/source/oracle.go`; spikes `type-round-trip`, `generated-query-round-trip`, `oracle-early-dates` on their branches.
