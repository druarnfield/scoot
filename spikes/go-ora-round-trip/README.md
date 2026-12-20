# go-ora beside oracle_scanner, value for value

A throwaway prototype for ticket #162 (map #152). It answers: does go-ora connect the way production does, and load, for every mapped type, exactly the value scoot loads today?

**Answer.** It connects with host, port, service name, user and password and nothing else. Read with today's read expressions and no relabel, it loads the same value in every cell compared, on XE 21 and on the code-page Oracle, except an empty LOB. Four more differences do not show in those cells and each needs a guard: the session time zone, the server's clock, the twelve leap days, and dates before year 1 in the check's message. Each is listed below with what closes it. Nothing was decided here: the choices are at the end.

## What was run

- `main.go` builds probe tables (`GORT_*`, dropped at the end), reads each through `oracle_query` exactly as scoot does today (`TableColumns`, `Stage`, then `pipelinerun.Check`, which relabels) and through go-ora, stages go-ora's rows in DuckDB through a Go table function, casts each column to the type the extension staged it as, runs the same check, and compares cell by cell. Dates are also compared with what Oracle itself prints (`TO_CHAR`, read as text).
- The cells are those of `internal/engine/local/oracle_roundtrip_test.go` (the spikes `type-round-trip` and `generated-query-round-trip`), the dates of `spike/oracle-early-dates`, and the cases listed on the ticket.
- **go-ora version used: v2 at master commit `827975e`** (`v2.9.1-0.20261219212846-827975e1f242`), which is what `research/go-ora-oracle-types` recommends. Every run was repeated on **v2.9.0**. **v3 was not run.**
- Databases: the compose XE 21 (21.3, `AL32UTF8`) and the opt-in `oracle-codepage` (23.26.4, `WE8MSWIN1252`). With the owner's leave, the code-page database was twice changed and put back: its `DBTIMEZONE` set to `Europe/London`, and its container recreated with `TZ=Australia/Sydney` so that `SYSTIMESTAMP` is at +11:00.
- Reports, one per run, are in `out/`. Run it with `SCOOT_EXTENSION_DIR` and the `SCOOT_TEST_ORACLE_*` variables set, from this directory: `go run . -name xe21`. Its own output goes to the report and stderr, so stdout holds only what go-ora prints.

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
