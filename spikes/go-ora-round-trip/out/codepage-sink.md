# go-ora against oracle_scanner: codepage-sink

Written by `spikes/go-ora-round-trip`. Connected with host, port, service name, user and password only, through `go_ora.BuildUrl`.

| what | value |
|---|---|
| go-ora | github.com/sijms/go-ora/v3 v3.0.2-0.20261219212846-827975e1f242 |
| go-ora URL options on every connection | `FAST LOGIN=FALSE`, without which v3 does not connect to this server |
| oracle_scanner | 0.9.0 |
| Oracle release | 23.26.4.0.0 |
| database character set | WE8MSWIN1252 |
| national character set | AL16UTF16 |
| DBTIMEZONE | +00:00 |
| SESSIONTIMEZONE (go-ora session) | +00:00 |
| SYSTIMESTAMP offset (the server's clock) | +00:00 |

## The session each path gets

| parameter | extension | go-ora, untouched |  |
|---|---|---|---|
| NLS_CALENDAR | GREGORIAN | GREGORIAN |  |
| NLS_COMP | BINARY | BINARY |  |
| NLS_CURRENCY | $ | $ |  |
| NLS_DATE_FORMAT | DD-MON-RR | DD-MON-RR |  |
| NLS_DATE_LANGUAGE | AMERICAN | AMERICAN |  |
| NLS_DUAL_CURRENCY | $ | $ |  |
| NLS_ISO_CURRENCY | AMERICA | AMERICA |  |
| NLS_LANGUAGE | AMERICAN | AMERICAN |  |
| NLS_LENGTH_SEMANTICS | BYTE | BYTE |  |
| NLS_NCHAR_CONV_EXCP | FALSE | FALSE |  |
| NLS_NUMERIC_CHARACTERS | ., | ., |  |
| NLS_SORT | BINARY | BINARY |  |
| NLS_TERRITORY | AMERICA | AMERICA |  |
| NLS_TIMESTAMP_FORMAT | DD-MON-RR HH.MI.SSXFF AM | DD-MON-RR HH.MI.SSXFF AM |  |
| NLS_TIMESTAMP_TZ_FORMAT | DD-MON-RR HH.MI.SSXFF AM TZR | DD-MON-RR HH.MI.SSXFF AM TZR |  |
| NLS_TIME_FORMAT | HH.MI.SSXFF AM | HH.MI.SSXFF AM |  |
| NLS_TIME_TZ_FORMAT | HH.MI.SSXFF AM TZR | HH.MI.SSXFF AM TZR |  |
| SESSIONTIMEZONE | +00:00 | +10:00 | differs |

This machine's offset is +36000 seconds; go-ora sets the session time zone to it at login.


## Tables, read as a `table` pipeline reads them

Each table is read with the generated SELECT through `oracle_query`, staged and put through the check before writing (which relabels the dates), and read through go-ora with `SERVER LOCATION=UTC`, each column cast in DuckDB to the type the extension staged it as, and put through the same check. `XMLTYPE` is read through `XMLSERIALIZE` on both; `JSON` is read as it is by the extension and through `JSON_SERIALIZE(col RETURNING CLOB)` by go-ora.

### Table MAIN

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), CLOB, NCLOB, XMLTYPE, JSON, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)

### Table FLT

Columns: FLOAT, FLOAT(1), FLOAT(10), FLOAT(38), FLOAT(39), FLOAT(126).

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 60 cells compared with the extension's, 0 differ.


### Table EMPTY

Columns: BLOB, CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table MAINNC

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), NCLOB, JSON, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
  - 444 cells compared with the extension's, 0 differ.


### Table LONG

Columns: LONG.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table LRAW

Columns: LONG RAW.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table EMOJI1

Columns: CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table EMOJI2

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table EMOJI3

Columns: NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read ended on an unpaired UTF-16 surrogate
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: fails: go-ora read: column NCL, row 1: UTF-16 text with an unpaired surrogate (1 of 3 items fail when selected alone: `"NCL" AS "NCL"`: column NCL, row 1: UTF-16 text with an unpaired surrogate)

### Table EMOJI4

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table EMOJI5

Columns: NCLOB.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX1

Columns: NUMBER.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX2

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: N: the cast to  fails: Conversion Error: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10) when casting from source column N
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table NUMX3

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: N: the cast to  fails: Conversion Error: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10) when casting from source column N
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table NUMX4

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: N: the cast to  fails: Conversion Error: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10) when casting from source column N
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Checks against Oracle's own answer

Empty LOBs through go-ora, beside the length Oracle gives (NULL length means a NULL LOB):

| ID | BLOB length | go value | CLOB length | go value | NCLOB length | go value |
|---|---|---|---|---|---|---|
| 1 | 0 | <nil> | 0 | <nil> | 0 | <nil> |
| 2 | 1 | []byte{0x0} | 1 | "x" | 1 | "x" |
| 3 | <nil> | <nil> | <nil> | <nil> | <nil> | <nil> |

CLOBs through go-ora against Oracle's own length and hashes (the hashes are of the database character set's bytes, so they mean little in a database that is not UTF-8):

| table | column | ID | length in UTF-16 units: Oracle | first 1000 | last 1000 | in go-ora's value |
|---|---|---|---|---|---|---|
| MAIN | CL | 1 | 7, go-ora 7: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | CL | 2 | 20005, go-ora 20005: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | NCL | 1 | 2, go-ora 2: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | NCL | 2 | 2000, go-ora 2000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI1 | CL | 1 | 9, go-ora 9: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI1 | NCL | 1 | 11, go-ora 11: same | n/a | n/a | 0 U+FFFD, 2 of U+1F600 |
| EMOJI2 | CL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI2 | CL | 2 | 40000, go-ora 40000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI3 | NCL |  | fails: column NCL, row 1: UTF-16 text with an unpaired surrogate |  |  |
| EMOJI4 | CL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI4 | CL | 2 | 40001, go-ora 40001: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI5 | NCL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 4500 of U+1F600 |
| EMOJI5 | NCL | 2 | 40001, go-ora 40001: same | n/a | n/a | 0 U+FFFD, 20000 of U+1F600 |

`ROWID` through go-ora against `ROWIDTOCHAR` read as text: 11 of 11 the same (go type string).

## Closing the empty LOB, and the NUMBER that does not fit

Row 1 holds empty LOBs, row 2 one byte or character, row 3 NULLs.

- as they come (`LOB FETCH=INLINE`, the default): ID 1: <nil>, <nil>, <nil>; ID 2: []byte{0x0}, "x", "x"; ID 3: <nil>, <nil>, <nil>
- `LOB FETCH=STREAM`: ID 1: <nil>, <nil>, <nil>; ID 2: []byte{0x0}, "x", "x"; ID 3: "&{{{[] 0}} {0x1e5f27186420 <nil> 0} <nil>}", "&{{{[] 0} 0x1e5f26fe20c0 false} {0x1e5f271864d0 <nil> 0}}", "&{{{[] 0} 0x1e5f26fe2120 false} {0x1e5f27186580 <nil> 0}}"
- with a hidden column `NVL2(col, 0, 1)` beside each (1 says NULL): ID 1: <nil>, "0", <nil>, "0", <nil>, "0"; ID 2: []byte{0x0}, "0", "x", "0", "x", "0"; ID 3: <nil>, "1", <nil>, "1", <nil>, "1"

- `NUMBER` 1E-130, -1E-130: go-ora gives the text `0.0000000000000000000000000000…` (132 bytes, sha b189107733bae8c3); cast to `DECIMAL(38,10)` in DuckDB: casts to 0.0000000000, 0.0000000000
- `NUMBER` 12345678901234567890123456789: go-ora gives the text `12345678901234567890123456789`; cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10) when casting from source column N
- `NUMBER` 1E125: go-ora gives the text `100000000000000000000000000000…` (126 bytes, sha d62225c4d0b0956c); cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10) when casting from source column N
- `NUMBER` 9999999999999999999999999999.99999999995: go-ora gives the text `9999999999999999999999999999.99999999995`; cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10) when casting from source column N

## Dates

Every date is in five columns: `DATE`, `TIMESTAMP(6)`, `TIMESTAMP(9)`, and `TIMESTAMP(6)` and `(9) WITH LOCAL TIME ZONE` stored at +00:00. "Oracle prints" is `TO_CHAR` of the column (of `SYS_EXTRACT_UTC` of it for a local time zone), read as text. A path is right when what it would load is what Oracle prints. `SERVER LOCATION=Australia/Sydney` stands in for a server whose clock is at Sydney time: go-ora uses that option in place of the offset of `SYSTIMESTAMP`.

**This run is the raw sink**: `DATE` and `TIMESTAMP(0-6)` columns are read as binary (a local time zone column through `SYS_EXTRACT_UTC`) and decoded by scoot from the bytes the go-ora copy's sink hands over; a value the target cannot hold goes to a companion text column as Oracle prints it, shown as `[caught]`. `TIMESTAMP(7-9)` is read as text, as today.

Paths: **ext** is today's. The go-ora paths are named `<dates>/<SERVER LOCATION>`: `asis` binary values with no relabel; `asis+relabel` the same with ADR 0003's relabel run on them; `A` every date read as `TO_CHAR` text and parsed as today's `TIMESTAMP(7-9)` is; `B` binary values and a hidden `CASE WHEN col < 1582-10-15 THEN TO_CHAR(col) END` column; `ltzraw` as `asis` with a local time zone column read without `SYS_EXTRACT_UTC`; `fields` as `asis` with each `time.Time` rebuilt from its fields in UTC before staging. `TIMESTAMP(9)` columns are read as text on every path, as today.

### Table DATES

With the session time zone left as go-ora sets it (this machine's offset), `SYS_EXTRACT_UTC(TL)` fails on these rows, read one at a time: 9999-12-31 23:59:59 (ORA-01841: (full) year must be between -4713 and +9999, and not be 0).

The check before writing, per path:

| path | violations |
|---|---|
| ext | none |
| sink/no option | none |
| sink/Sydney | none |
| sink/UTC | none |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, sink/no option, sink/Sydney, sink/UTC.

(none)

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, sink/no option, sink/Sydney, sink/UTC.

(none)

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, sink/no option, sink/Sydney, sink/UTC.

(none)

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, sink/no option, sink/Sydney, sink/UTC.

(none)

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, sink/no option, sink/Sydney, sink/UTC.

(none)

### Table UNLOADABLE

The check before writing, per path:

| path | violations |
|---|---|
| ext | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00 +00:00; -0044-03-15 12:00:00 +00:00; -4712-01-02 00:00:00 +00:00; 0100-02-29 00:00:00 +00:00; 0200-02-29 12:34:56 +00:00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| sink/no option | T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>D: hidden text column caught 15 rows<br>T6: hidden text column caught 15 rows<br>TL: hidden text column caught 15 rows |
| sink/Sydney | T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>D: hidden text column caught 15 rows<br>T6: hidden text column caught 15 rows<br>TL: hidden text column caught 15 rows |
| sink/UTC | T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>D: hidden text column caught 15 rows<br>T6: hidden text column caught 15 rows<br>TL: hidden text column caught 15 rows |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | sink/no option | sink/Sydney | sink/UTC |
|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [caught]  0100-02-29 00:00:00 | [caught]  0100-02-29 00:00:00 | [caught]  0100-02-29 00:00:00 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [caught]  0200-02-29 12:34:56 | [caught]  0200-02-29 12:34:56 | [caught]  0200-02-29 12:34:56 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught]  0300-02-29 00:00:00 | [caught]  0300-02-29 00:00:00 | [caught]  0300-02-29 00:00:00 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [caught]  0500-02-29 00:00:00 | [caught]  0500-02-29 00:00:00 | [caught]  0500-02-29 00:00:00 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [caught]  0600-02-29 00:00:00 | [caught]  0600-02-29 00:00:00 | [caught]  0600-02-29 00:00:00 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [caught]  0700-02-29 00:00:00 | [caught]  0700-02-29 00:00:00 | [caught]  0700-02-29 00:00:00 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [caught]  0900-02-29 00:00:00 | [caught]  0900-02-29 00:00:00 | [caught]  0900-02-29 00:00:00 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [caught]  1000-02-29 00:00:00 | [caught]  1000-02-29 00:00:00 | [caught]  1000-02-29 00:00:00 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [caught]  1100-02-29 00:00:00 | [caught]  1100-02-29 00:00:00 | [caught]  1100-02-29 00:00:00 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [caught]  1300-02-29 00:00:00 | [caught]  1300-02-29 00:00:00 | [caught]  1300-02-29 00:00:00 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [caught]  1400-02-29 00:00:00 | [caught]  1400-02-29 00:00:00 | [caught]  1400-02-29 00:00:00 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [caught]  1500-02-29 23:59:59 | [caught]  1500-02-29 23:59:59 | [caught]  1500-02-29 23:59:59 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [caught] -0001-12-31 00:00:00 | [caught] -0001-12-31 00:00:00 | [caught] -0001-12-31 00:00:00 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [caught] -0044-03-15 12:00:00 | [caught] -0044-03-15 12:00:00 | [caught] -0044-03-15 12:00:00 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [caught] -4712-01-01 00:00:00 | [caught] -4712-01-01 00:00:00 | [caught] -4712-01-01 00:00:00 |

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | sink/no option | sink/Sydney | sink/UTC |
|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [caught]  0100-02-29 00:00:00.000000000 | [caught]  0100-02-29 00:00:00.000000000 | [caught]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [caught]  0200-02-29 12:34:56.000000000 | [caught]  0200-02-29 12:34:56.000000000 | [caught]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught]  0300-02-29 00:00:00.000000000 | [caught]  0300-02-29 00:00:00.000000000 | [caught]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [caught]  0500-02-29 00:00:00.000000000 | [caught]  0500-02-29 00:00:00.000000000 | [caught]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [caught]  0600-02-29 00:00:00.000000000 | [caught]  0600-02-29 00:00:00.000000000 | [caught]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [caught]  0700-02-29 00:00:00.000000000 | [caught]  0700-02-29 00:00:00.000000000 | [caught]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [caught]  0900-02-29 00:00:00.000000000 | [caught]  0900-02-29 00:00:00.000000000 | [caught]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [caught]  1000-02-29 00:00:00.000000000 | [caught]  1000-02-29 00:00:00.000000000 | [caught]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [caught]  1100-02-29 00:00:00.000000000 | [caught]  1100-02-29 00:00:00.000000000 | [caught]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [caught]  1300-02-29 00:00:00.000000000 | [caught]  1300-02-29 00:00:00.000000000 | [caught]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [caught]  1400-02-29 00:00:00.000000000 | [caught]  1400-02-29 00:00:00.000000000 | [caught]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [caught]  1500-02-29 23:59:59.000000000 | [caught]  1500-02-29 23:59:59.000000000 | [caught]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [caught] -0001-12-31 00:00:00.000000000 | [caught] -0001-12-31 00:00:00.000000000 | [caught] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [caught] -0044-03-15 12:00:00.000000000 | [caught] -0044-03-15 12:00:00.000000000 | [caught] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [caught] -4712-01-01 00:00:00.000000000 | [caught] -4712-01-01 00:00:00.000000000 | [caught] -4712-01-01 00:00:00.000000000 |

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | sink/no option | sink/Sydney | sink/UTC |
|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | sink/no option | sink/Sydney | sink/UTC |
|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [caught]  0100-02-29 00:00:00.000000000 | [caught]  0100-02-29 00:00:00.000000000 | [caught]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [caught]  0200-02-29 12:34:56.000000000 | [caught]  0200-02-29 12:34:56.000000000 | [caught]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught]  0300-02-29 00:00:00.000000000 | [caught]  0300-02-29 00:00:00.000000000 | [caught]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [caught]  0500-02-29 00:00:00.000000000 | [caught]  0500-02-29 00:00:00.000000000 | [caught]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [caught]  0600-02-29 00:00:00.000000000 | [caught]  0600-02-29 00:00:00.000000000 | [caught]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [caught]  0700-02-29 00:00:00.000000000 | [caught]  0700-02-29 00:00:00.000000000 | [caught]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [caught]  0900-02-29 00:00:00.000000000 | [caught]  0900-02-29 00:00:00.000000000 | [caught]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [caught]  1000-02-29 00:00:00.000000000 | [caught]  1000-02-29 00:00:00.000000000 | [caught]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [caught]  1100-02-29 00:00:00.000000000 | [caught]  1100-02-29 00:00:00.000000000 | [caught]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [caught]  1300-02-29 00:00:00.000000000 | [caught]  1300-02-29 00:00:00.000000000 | [caught]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [caught]  1400-02-29 00:00:00.000000000 | [caught]  1400-02-29 00:00:00.000000000 | [caught]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [caught]  1500-02-29 23:59:59.000000000 | [caught]  1500-02-29 23:59:59.000000000 | [caught]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [caught] -0001-12-31 00:00:00.000000000 | [caught] -0001-12-31 00:00:00.000000000 | [caught] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [caught] -0044-03-15 12:00:00.000000000 | [caught] -0044-03-15 12:00:00.000000000 | [caught] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [caught] -4712-01-01 00:00:00.000000000 | [caught] -4712-01-01 00:00:00.000000000 | [caught] -4712-01-01 00:00:00.000000000 |

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | sink/no option | sink/Sydney | sink/UTC |
|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

## Every day from 0001-01-01 to 1600-01-01, through the sink

Each day as a `DATE`, a `TIMESTAMP` and a `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is (session time zone +00:00), decoded by scoot from the raw bytes, beside the date Oracle prints. No `SERVER LOCATION` option. Nothing is created on the server.

- `DATE`: 584025 days read. Not the date Oracle prints: 0 . Given to the companion column, with Oracle's own text: 12 (0100-02-29, 0200-02-29, 0300-02-29, 0500-02-29, 0600-02-29, 0700-02-29, 0900-02-29, 1000-02-29, 1100-02-29, 1300-02-29, 1400-02-29, 1500-02-29).
- `TIMESTAMP`: 584025 days read. Not the date Oracle prints: 0 . Given to the companion column, with Oracle's own text: 12 (0100-02-29, 0200-02-29, 0300-02-29, 0500-02-29, 0600-02-29, 0700-02-29, 0900-02-29, 1000-02-29, 1100-02-29, 1300-02-29, 1400-02-29, 1500-02-29).
- `TIMESTAMP WITH LOCAL TIME ZONE, as it is`: 584025 days read. Not the date Oracle prints: 0 . Given to the companion column, with Oracle's own text: 12 (0100-02-29, 0200-02-29, 0300-02-29, 0500-02-29, 0600-02-29, 0700-02-29, 0900-02-29, 1000-02-29, 1100-02-29, 1300-02-29, 1400-02-29, 1500-02-29).

## Bytes the character set has no character for

Every byte from 0x80 to 0xFF, stored with `UTL_RAW.CAST_TO_VARCHAR2` in a `WE8MSWIN1252` database: row ID is byte − 0x7F, so 0x81 is ID 2, 0x8D ID 14, 0x8F ID 16, 0x90 ID 17, 0x9D ID 30.

### Table BYTES

Columns: VARCHAR2(10), CHAR(2).

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 258 cells compared with the extension's, 0 differ.


The extension's `VC` as UTF-8 bytes in hex, by ID (first 40): 1:E282AC 2:C281 3:E2809A 4:C692 5:E2809E 6:E280A6 7:E280A0 8:E280A1 9:CB86 10:E280B0 11:C5A0 12:E280B9 13:C592 14:C28D 15:C5BD 16:C28F 17:C290 18:E28098 19:E28099 20:E2809C 21:E2809D 22:E280A2 23:E28093 24:E28094 25:CB9C 26:E284A2 27:C5A1 28:E280BA 29:C593 30:C29D 31:C5BE 32:C5B8 33:C2A0 34:C2A1 35:C2A2 36:C2A3 37:C2A4 38:C2A5 39:C2A6 40:C2A7

go-ora's `VC` as bytes in hex, by ID (first 40): 1:E282AC 2:C281 3:E2809A 4:C692 5:E2809E 6:E280A6 7:E280A0 8:E280A1 9:CB86 10:E280B0 11:C5A0 12:E280B9 13:C592 14:C28D 15:C5BD 16:C28F 17:C290 18:E28098 19:E28099 20:E2809C 21:E2809D 22:E280A2 23:E28093 24:E28094 25:CB9C 26:E284A2 27:C5A1 28:E280BA 29:C593 30:C29D 31:C5BE 32:C5B8 33:C2A0 34:C2A1 35:C2A2 36:C2A3 37:C2A4 38:C2A5 39:C2A6 40:C2A7

### Table BYTESCL

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

Through go-ora, the CLOB of a byte against the VARCHAR2 of the same byte: 0 of 128 differ.

## A `query` pipeline, column by column

Each column is selected on its own, `SELECT ID, col FROM t`, with no read expression. The extension's side is `QueryColumns` and `StageQuery`; go-ora's is `ColumnTypes` and the values as the driver gives them. "Same values" casts go-ora's value to the extension's DuckDB type and compares, before any relabel.

| column | Oracle type | extension: DuckDB type | target today | go-ora: type name and sizes | go-ora: Go type | same values |
|---|---|---|---|---|---|---|
| VC_B | VARCHAR2(20 BYTE) | VARCHAR | nvarchar(4000) | VARCHAR2 (type code 1, precision 0, scale 0, length 20, character set 178 form 1) | string | yes (12) |
| VC_C | VARCHAR2(5 CHAR) | VARCHAR | nvarchar(4000) | VARCHAR2 (type code 1, precision 0, scale 0, length 5, character set 178 form 1) | string | yes (12) |
| VC_4K | VARCHAR2(4000 BYTE) | VARCHAR | nvarchar(4000) | VARCHAR2 (type code 1, precision 0, scale 0, length 4000, character set 178 form 1) | string | yes (12) |
| NVC | NVARCHAR2(10) | VARCHAR | nvarchar(4000) | NVARCHAR2 (type code 1, precision 0, scale 0, length 20, character set 2000 form 2) | string | yes (12) |
| CH | CHAR(10 BYTE) | VARCHAR | nvarchar(4000) | CHAR (type code 96, precision 0, scale 0, length 10, character set 178 form 1) | string | yes (12) |
| CH_C | CHAR(5 CHAR) | VARCHAR | nvarchar(4000) | CHAR (type code 96, precision 0, scale 0, length 5, character set 178 form 1) | string | yes (12) |
| NCH | NCHAR(5) | VARCHAR | nvarchar(4000) | NCHAR (type code 96, precision 0, scale 0, length 10, character set 2000 form 2) | string | yes (12) |
| CL | CLOB | fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE |  | NCLOB (type code 94, precision 0, scale 0, length 4000, character set 2000 form 2) | string |  |
| NCL | NCLOB | VARCHAR | nvarchar(4000) | NCLOB (type code 94, precision 0, scale 0, length 4000, character set 2000 form 2) | string | yes (12) |
| XML | XMLTYPE | fails: Not implemented Error: Oracle column "XML" cannot be read: Oracle type 109 has no mapping in this version |  | fails: column XML: XMLTYPE is refused when the query is opened, before any row is read |  |  |
| JS | JSON | JSON | nvarchar(max) | JSON (type code 119, precision 0, scale 0, length 8200, character set 0 form 0) | string | yes (12) |
| I10 | NUMBER(10) | BIGINT | bigint | NUMBER (type code 2, precision 10, scale 0, length 22, character set 0 form 0) | string | yes (12) |
| I18 | NUMBER(18) | BIGINT | bigint | NUMBER (type code 2, precision 18, scale 0, length 22, character set 0 form 0) | string | yes (12) |
| I19 | NUMBER(19) | DECIMAL(19,0) | decimal(19,0) | NUMBER (type code 2, precision 19, scale 0, length 22, character set 0 form 0) | string | yes (12) |
| I38 | NUMBER(38) | DECIMAL(38,0) | decimal(38,0) | NUMBER (type code 2, precision 38, scale 0, length 22, character set 0 form 0) | string | yes (12) |
| INTG | INTEGER | DECIMAL(38,0) | decimal(38,0) | NUMBER (type code 2, precision 38, scale 0, length 22, character set 0 form 0) | string | yes (12) |
| N9_2 | NUMBER(9,2) | DECIMAL(9,2) | decimal(9,2) | NUMBER (type code 2, precision 9, scale 2, length 22, character set 0 form 0) | string | yes (12) |
| N38_38 | NUMBER(38,38) | DECIMAL(38,38) | decimal(38,38) | NUMBER (type code 2, precision 38, scale 38, length 22, character set 0 form 0) | string | yes (12) |
| N3_5 | NUMBER(3,5) | DECIMAL(5,5) | decimal(5,5) | NUMBER (type code 2, precision 3, scale 5, length 22, character set 0 form 0) | string | yes (12) |
| NNEG | NUMBER(10,-2) | BIGINT | bigint | NUMBER (type code 2, precision 10, scale -2, length 22, character set 0 form 0) | string | yes (12) |
| NNEG_W | NUMBER(20,-2) | DECIMAL(22,0) | decimal(22,0) | NUMBER (type code 2, precision 20, scale -2, length 22, character set 0 form 0) | string | yes (12) |
| NSTAR | NUMBER(*,3) | DECIMAL(38,3) | decimal(38,3) | NUMBER (type code 2, precision 38, scale 3, length 22, character set 0 form 0) | string | yes (12) |
| N | NUMBER | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (12) |
| BF | BINARY_FLOAT | FLOAT | real | BINARY_FLOAT (type code 100, precision 0, scale 0, length 4, character set 0 form 0) | float32 | yes (12) |
| BD | BINARY_DOUBLE | DOUBLE | float | BINARY_DOUBLE (type code 101, precision 0, scale 0, length 8, character set 0 form 0) | float64 | yes (12) |
| D | DATE | TIMESTAMP | datetime2(6) | DATE (type code 12, precision 0, scale 0, length 11, character set 0 form 0) | time.Time | NO: 2 of 12 differ |
| T0 | TIMESTAMP(0) | TIMESTAMP | datetime2(6) | TIMESTAMP (type code 180, precision 0, scale 0, length 7, character set 0 form 0) | time.Time | NO: 1 of 12 differ |
| T3 | TIMESTAMP(3) | TIMESTAMP | datetime2(6) | TIMESTAMP (type code 180, precision 0, scale 3, length 11, character set 0 form 0) | time.Time | NO: 1 of 12 differ |
| T6 | TIMESTAMP(6) | TIMESTAMP | datetime2(6) | TIMESTAMP (type code 180, precision 0, scale 6, length 11, character set 0 form 0) | time.Time | NO: 3 of 12 differ |
| T7 | TIMESTAMP(7) | fails: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |  | TIMESTAMP (type code 180, precision 0, scale 7, length 11, character set 0 form 0) | time.Time |  |
| T9 | TIMESTAMP(9) | fails: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999999 is outside the nanosecond range DuckDB can represent |  | TIMESTAMP (type code 180, precision 0, scale 9, length 11, character set 0 form 0) | time.Time |  |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | TIMESTAMP WITH TIME ZONE | datetimeoffset(6) | TIMESTAMP WITH LOCAL TIME ZONE (type code 231, precision 0, scale 6, length 11, character set 0 form 0) | time.Time | NO: 3 of 12 differ |
| TL0 | TIMESTAMP(0) WITH LOCAL TIME ZONE | TIMESTAMP WITH TIME ZONE | datetimeoffset(6) | TIMESTAMP WITH LOCAL TIME ZONE (type code 231, precision 0, scale 0, length 7, character set 0 form 0) | time.Time | yes (12) |
| TL7 | TIMESTAMP(7) WITH LOCAL TIME ZONE | fails: Conversion Error: Oracle column "TL7" carries sub-microsecond precision its declared scale 7 does not allow |  | TIMESTAMP WITH LOCAL TIME ZONE (type code 231, precision 0, scale 7, length 11, character set 0 form 0) | time.Time |  |
| TL9 | TIMESTAMP(9) WITH LOCAL TIME ZONE | fails: Conversion Error: Oracle column "TL9" carries sub-microsecond precision its declared scale 9 does not allow |  | TIMESTAMP WITH LOCAL TIME ZONE (type code 231, precision 0, scale 9, length 11, character set 0 form 0) | time.Time |  |
| BL | BLOB | BLOB | varbinary(max) | BLOB (type code 24, precision 0, scale 0, length 4000, character set 0 form 0) | []uint8 | NO: 1 of 12 differ |
| R | RAW(16) | BLOB | varbinary(max) | RAW (type code 23, precision 0, scale 0, length 16, character set 0 form 0) | []uint8 | yes (12) |
| RID | ROWID | VARCHAR | nvarchar(4000) | ROWID (type code 11, precision 0, scale 0, length 128, character set 0 form 0) | string | NO: 1 of 12 differ |
| B | BOOLEAN | BOOLEAN | bit | BOOLEAN (type code 252, precision 0, scale 0, length 1, character set 0 form 0) | bool | yes (12) |
| F | FLOAT | VARCHAR | nvarchar(4000) | FLOAT (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (10) |
| F10 | FLOAT(10) | VARCHAR | nvarchar(4000) | FLOAT (type code 2, precision 4, scale -1, length 22, character set 0 form 0) | string | yes (10) |
| F126 | FLOAT(126) | VARCHAR | nvarchar(4000) | FLOAT (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (10) |
| TZ | TIMESTAMP(6) WITH TIME ZONE | VARCHAR | nvarchar(4000) | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 6, length 13, character set 0 form 0) | string | yes (6) |
| TZR | TIMESTAMP(6) WITH TIME ZONE | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported |  | fails: column TZR, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f0c01010000000085c4 |  |  |
| TZ9 | TIMESTAMP(9) WITH TIME ZONE | VARCHAR | nvarchar(4000) | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 9, length 13, character set 0 form 0) | string | yes (6) |
| TZ0 | TIMESTAMP(0) WITH TIME ZONE | VARCHAR | nvarchar(4000) | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 0, length 13, character set 0 form 0) | string | yes (6) |
| IYM | INTERVAL YEAR TO MONTH | INTERVAL | refused | fails: column IYM: INTERVAL YEAR TO MONTH is refused when the query is opened, before any row is read |  |  |
| IDS | INTERVAL DAY TO SECOND | INTERVAL | refused | fails: column IDS: INTERVAL DAY TO SECOND is refused when the query is opened, before any row is read |  |  |
| URID | UROWID | VARCHAR | nvarchar(4000) | UROWID (type code 208, precision 0, scale 0, length 4000, character set 0 form 0) | string | NO: 1 of 6 differ |
| N5_NEG1 | NUMBER(5,-1) | BIGINT | bigint | NUMBER (type code 2, precision 5, scale -1, length 22, character set 0 form 0) | string | yes (6) |
| F15 | FLOAT(15) | VARCHAR | nvarchar(4000) | FLOAT (type code 2, precision 5, scale -1, length 22, character set 0 form 0) | string | yes (6) |
| L | LONG | VARCHAR | nvarchar(4000) | LONG (type code 8, precision 0, scale 0, length 0, character set 178 form 1) | string | yes (3) |
| LR | LONG RAW | BLOB | varbinary(max) | LONG RAW (type code 24, precision 0, scale 0, length 0, character set 0 form 0) | []uint8 | yes (3) |
| COUNT(*) | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (1) |
| SUM(I10) | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (1) |
| AVG(N9_2) | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (1) |
| 1/3 | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 21, character set 0 form 0) | string | yes (1) |
| 2/3 | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 21, character set 0 form 0) | string | yes (1) |
| CAST(D AS TIMESTAMP WITH TIME ZONE) | expression | VARCHAR | nvarchar(4000) | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 6, length 13, character set 0 form 0) | string | yes (1) |
| SYSDATE | expression | TIMESTAMP | datetime2(6) | DATE (type code 12, precision 0, scale 0, length 11, character set 0 form 0) | time.Time | yes (1) |
| TO_CHAR(D, 'YYYY') | expression | VARCHAR | nvarchar(4000) | VARCHAR2 (type code 1, precision 0, scale 0, length 4, character set 178 form 1) | string | yes (1) |
| D - 1 | expression | TIMESTAMP | datetime2(6) | DATE (type code 12, precision 0, scale 0, length 11, character set 0 form 0) | time.Time | yes (1) |
| I10 + 0.5 | expression | DECIMAL(38,10) | decimal(38,10) | NUMBER (type code 2, precision 38, scale -1, length 22, character set 0 form 0) | string | yes (1) |
| CAST(I10 AS NUMBER(12,2)) | expression | DECIMAL(12,2) | decimal(12,2) | NUMBER (type code 2, precision 12, scale 2, length 22, character set 0 form 0) | string | yes (1) |
| TO_BINARY_DOUBLE(I10) | expression | DOUBLE | float | BINARY_DOUBLE (type code 101, precision 0, scale 0, length 8, character set 0 form 0) | float64 | yes (1) |
| SYSTIMESTAMP | expression | VARCHAR | nvarchar(4000) | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 6, length 13, character set 0 form 0) | string | NO: 1 of 1 differ |

Values, as text, for the differing cells and for the types whose text matters:

| column | ID | extension | go-ora |
|---|---|---|---|
| JS (value) | 1 | `{"a":1,"b":[1,2.5,"é"]}` | `{"a":1,"b":[1,2.5,"é"]}` |
| JS (value) | 2 | `[]` | `[]` |
| N (value) | 1 | `1.5000000000` | `1.5` |
| N (value) | 2 | `0.0000000001` | `0.00000000005` |
| D | 5 | `0001-12-30 (BC) 13:14:15` | `0001-01-01 13:14:15` |
| D | 6 | `1582-10-14 23:59:59` | `1582-10-04 23:59:59` |
| D (value) | 1 | `2020-02-29 12:34:56` | `2020-02-29 12:34:56 +00:00 UTC (location UTC)` |
| D (value) | 2 | `9999-12-31 23:59:59` | `9999-12-31 23:59:59 +00:00 UTC (location UTC)` |
| T0 | 3 | `0100-02-28 00:00:00` | `0100-03-01 00:00:00` |
| T3 | 3 | `1000-01-06 00:00:00.001` | `1000-01-01 00:00:00.001` |
| T6 | 4 | `0001-12-30 (BC) 00:00:00.000001` | `0001-01-01 00:00:00.000001` |
| T6 | 5 | `1500-03-11 12:00:00.999999` | `1500-03-01 12:00:00.999999` |
| T6 | 6 | `0400-03-01 00:00:00` | `0400-02-29 00:00:00` |
| TL | 5 | `0001-12-30 (BC) 00:00:00+00` | `0001-01-01 00:00:00+00` |
| TL | 6 | `1500-03-11 12:00:00.999999+00` | `1500-03-01 12:00:00.999999+00` |
| TL | 7 | `1000-01-05 22:00:00+00` | `0999-12-31 22:00:00+00` |
| TL (value) | 1 | `2020-01-01 22:04:05.123456+00` | `2020-01-01 22:04:05.123456 +00:00 UTC (location UTC)` |
| TL (value) | 2 | `9999-12-31 23:59:59.999999+00` | `9999-12-31 23:59:59.999999 +00:00 UTC (location UTC)` |
| TL0 (value) | 1 | `2020-01-02 14:04:05+00` | `2020-01-02 14:04:05 +00:00 UTC (location UTC)` |
| TL7 (value) | 1 | `-` | `2020-06-15 01:02:03.123456 +00:00 UTC (location UTC)` |
| TL7 (value) | 2 | `-` | `9999-12-31 23:59:59.999999 +00:00 UTC (location UTC)` |
| TL9 (value) | 1 | `-` | `2020-06-15 01:02:03.123456 +00:00 UTC (location UTC)` |
| TL9 (value) | 2 | `-` | `9999-12-31 23:59:59.999999 +00:00 UTC (location UTC)` |
| BL | 3 | (empty) | NULL |
| RID | 12 | NULL | `AAAAAAAAAAAAAAAAAA` |
| RID (value) | 1 | `AAASJRAAAAAAAMNAAA` | `AAASJRAAAAAAAMNAAA` |
| RID (value) | 2 | `AAASJRAAAAAAAMOAAA` | `AAASJRAAAAAAAMOAAA` |
| B (value) | 1 | `true` | `true` |
| B (value) | 2 | `false` | `false` |
| F (value) | 1 | `1.5` | `1.5` |
| F (value) | 2 | `0.33333333333333333333333333333333333333` | `0.33333333333333333333333333333333333333` |
| F10 (value) | 1 | `1.5` | `1.5` |
| F10 (value) | 2 | `0.3333` | `0.3333` |
| F126 (value) | 1 | `1.5` | `1.5` |
| F126 (value) | 2 | `0.33333333333333333333333333333333333333` | `0.33333333333333333333333333333333333333` |
| TZ (value) | 1 | `2020-01-02 03:04:05.123456000+05:00` | `2020-01-02 03:04:05.123456000+05:00` |
| TZ (value) | 2 | `2020-01-02 03:04:05-08:00` | `2020-01-02 03:04:05-08:00` |
| TZ9 (value) | 1 | `2020-01-02 03:04:05.123456789+05:30` | `2020-01-02 03:04:05.123456789+05:30` |
| TZ0 (value) | 1 | `2020-01-02 03:04:05+05:00` | `2020-01-02 03:04:05+05:00` |
| URID | 6 | NULL | (empty) |
| URID (value) | 1 | `AAASKTAAAAAAAr1AAA` | `AAASKTAAAAAAAr1AAA` |
| URID (value) | 2 | `AAASKTAAAAAAAr1AAB` | `AAASKTAAAAAAAr1AAB` |
| F15 (value) | 1 | `1.5` | `1.5` |
| F15 (value) | 2 | `0.33333` | `0.33333` |
| COUNT(*) (value) | 1 | `4.0000000000` | `4` |
| SUM(I10) (value) | 1 | `1.0000000000` | `1` |
| AVG(N9_2) (value) | 1 | `0.0000000000` | `0` |
| 1/3 (value) | 1 | `0.3333333333` | `0.3333333333333333333333333333333333333333` |
| 2/3 (value) | 1 | `0.6666666667` | `0.6666666666666666666666666666666666666667` |
| CAST(D AS TIMESTAMP WITH TIME ZONE) (value) | 1 | `2020-02-29 12:34:56+00:00` | `2020-02-29 12:34:56+00:00` |
| SYSDATE (value) | 1 | `2026-12-21 13:40:12` | `2026-12-21 13:40:12 +00:00 UTC (location UTC)` |
| TO_CHAR(D, 'YYYY') (value) | 1 | `2020` | `2020` |
| D - 1 (value) | 1 | `2020-02-28 12:34:56` | `2020-02-28 12:34:56 +00:00 UTC (location UTC)` |
| I10 + 0.5 (value) | 1 | `9999999999.5000000000` | `9999999999.5` |
| CAST(I10 AS NUMBER(12,2)) (value) | 1 | `9999999999.00` | `9999999999` |
| TO_BINARY_DOUBLE(I10) (value) | 1 | `9999999999.0` | `9.999999999e+09` |
| SYSTIMESTAMP | 1 | `2026-12-21 13:40:14.925225000+00:00` | `2026-12-21 13:40:15.068230000+00:00` |
| SYSTIMESTAMP (value) | 1 | `2026-12-21 13:40:14.925225000+00:00` | `2026-12-21 13:40:15.068230000+00:00` |

## Cases added for the sink

### A value the server does not resend

Rows in the order `ORDER BY ID` gives, with each column holding a value twice running, then NULL twice, then another value, then the first again. The counts say how many values the sink was told to take from the previous row.

### Table REPEAT

Columns: VARCHAR2(20), NVARCHAR2(10), CHAR(5), NUMBER, NUMBER(10), FLOAT, BINARY_FLOAT, BINARY_DOUBLE, DATE, DATE, TIMESTAMP(6), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, RAW(16), CLOB, BLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: fails: Binder Error: No function matches the given name and argument types 'isnan(VARCHAR)'. You might need to add explicit type casts.

In those reads: 171 values as raw bytes, 50 more not resent by the server (the previous row's), 0 through the driver's own coder; 15 NUMBERs decoded by both number decoders, 0 disagree; 11 strings also converted by go-ora's converter, 0 disagree.

### Table REPEAT2

Columns: VARCHAR2(20), NVARCHAR2(10), CHAR(5), NUMBER, NUMBER(10), FLOAT, BINARY_FLOAT, BINARY_DOUBLE, DATE, DATE, TIMESTAMP(6), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, RAW(16).

- **extension (today)**: check before writing: DX: oracle_date, 5 rows (0100-02-29 00:00:00)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: DX: the companion column holds  0100-02-29 00:00:00;  0100-02-29 00:00:00;  0100-02-29 00:00:00;  0100-02-29 00:00:00;  0100-02-29 00:00:00
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: DX: hidden text column caught 5 rows
  - 5 cells stop the run on both paths: the extension's check before writing refuses the date, and the sink gave it to the companion column.
  - 126 cells compared with the extension's, 0 differ.


In those reads: 135 values as raw bytes, 42 more not resent by the server (the previous row's), 0 through the driver's own coder; 15 NUMBERs decoded by both number decoders, 0 disagree; 6 strings also converted by go-ora's converter, 0 disagree.

### `NUMBER` at its edges

### Table NUMX5

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "999999999999999999999999999999999999990000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10)
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: N: the cast to  fails: Conversion Error: Could not convert string "999999999999999999999999999999999999990000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10) when casting from source column N
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none

### Table NUMX6

Columns: FLOAT.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 5 cells compared with the extension's, 0 differ.


### Table NUMX7

Columns: NUMBER.

- **extension (today)**: fails: IO Error: oracle_query could not convert an Oracle value: Oracle NUMBER contains an invalid base-100 digit
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: fails: go-ora read: column N, row 1: a NUMBER that is infinity: ff65 (1 of 2 items fail when selected alone: `"N" AS "N"`: column N, row 1: a NUMBER that is infinity: ff65)

### Table NUMX8

Columns: NUMBER.

- **extension (today)**: fails: IO Error: oracle_query could not convert an Oracle value: Oracle NUMBER exponent or mantissa is invalid
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: fails: go-ora read: column N, row 1: a NUMBER that is infinity: 00 (1 of 2 items fail when selected alone: `"N" AS "N"`: column N, row 1: a NUMBER that is infinity: 00)

### Table NUMX9

Columns: FLOAT.

- **extension (today)**: fails: IO Error: oracle_query could not convert an Oracle value: Oracle NUMBER contains an invalid base-100 digit
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: fails: go-ora read: column F, row 1: a NUMBER that is infinity: ff65 (1 of 2 items fail when selected alone: `"F" AS "F"`: column F, row 1: a NUMBER that is infinity: ff65)

### Table NUMX10

Columns: NUMBER(38), NUMBER(18,9), NUMBER(18,18), NUMBER(1), NUMBER(*,0), NUMBER.

- **extension (today)**: check before writing: none
- **sink (scoot's decoders on the raw bytes, no SERVER LOCATION)**: check before writing: none
  - 42 cells compared with the extension's, 0 differ.


- NUMX7 row 1: Oracle prints `~`, bytes `FF65`.
- NUMX8 row 1: Oracle prints `-~`, bytes `00`.

### NULL `ROWID`, `UROWID`, `RAW` and LOBs through the sink

## Added for v3

A row with values (ID 1), a row of NULLs (ID 2) and a row with an empty BLOB (ID 3), each value as the driver gives it (`%#v`):

- as they are:

| ID | RID | URID | R | BL |
|---|---|---|---|---|
| "1" | "AAAACVAAAAAAAShAAA" | "AAAACVAAAAAAAShAAA" | []byte{0x0, 0xff} | []byte{0x0} |
| "2" | "AAAAAAAAAAAAAAAAAA" | "" | <nil> | <nil> |
| "3" | "AAAAAAAAAAAAAAAAAA" | "" | <nil> | <nil> |

- `ROWIDTOCHAR(col)` for the two row ids:

| ID | RID | URID |
|---|---|---|
| "1" | "AAAACVAAAAAAAShAAA" | "AAAACVAAAAAAAShAAA" |
| "2" | <nil> | <nil> |
| "3" | <nil> | <nil> |

- a hidden `NVL2(col, 0, 1)` beside each (1 says NULL):

| ID | RID | RID_N | URID | URID_N | R | R_N | BL | BL_N |
|---|---|---|---|---|---|---|---|---|
| "1" | "AAAACVAAAAAAAShAAA" | "0" | "AAAACVAAAAAAAShAAA" | "0" | []byte{0x0, 0xff} | "0" | []byte{0x0} | "0" |
| "2" | "AAAAAAAAAAAAAAAAAA" | "1" | "" | "1" | <nil> | "1" | <nil> | "1" |
| "3" | "AAAAAAAAAAAAAAAAAA" | "1" | "" | "1" | <nil> | "1" | <nil> | "0" |

Column metadata for the date types, `DatabaseTypeName`, `Length`, `DecimalSize`, `ScanType`:

| column | as the go-ora copy's RawColumns describes it |
|---|---|
| D | DATE (type code 12, precision 0, scale 0, length 11, character set 0 form 0) |
| T0 | TIMESTAMP (type code 180, precision 0, scale 0, length 7, character set 0 form 0) |
| T3 | TIMESTAMP (type code 180, precision 0, scale 3, length 11, character set 0 form 0) |
| T9 | TIMESTAMP (type code 180, precision 0, scale 9, length 11, character set 0 form 0) |
| TZ3 | TIMESTAMP WITH TIME ZONE (type code 181, precision 0, scale 3, length 13, character set 0 form 0) |
| TL9 | TIMESTAMP WITH LOCAL TIME ZONE (type code 231, precision 0, scale 9, length 11, character set 0 form 0) |
| CL | NCLOB (type code 94, precision 0, scale 0, length 4000, character set 2000 form 2) |
| NCL | NCLOB (type code 94, precision 0, scale 0, length 4000, character set 2000 form 2) |
| CH | CHAR (type code 96, precision 0, scale 0, length 7, character set 178 form 1) |
| NCH | NCHAR (type code 96, precision 0, scale 0, length 14, character set 2000 form 2) |

### `TIMESTAMP WITH LOCAL TIME ZONE` selected as it is, and a region-named `TIMESTAMP WITH TIME ZONE`

Ticket #181, points 6 and 7. A local-time-zone column read with no `SYS_EXTRACT_UTC`, session time zone +00:00, decoded from its raw bytes, against `TO_CHAR(SYS_EXTRACT_UTC(col))` read as text.

- `DATES.TL`: 25 rows, 25 as Oracle prints (to six digits), 0 of them given to the companion column as unloadable. Different: 0 
- `DATES.TL9`: 25 rows, 25 as Oracle prints (to six digits), 0 of them given to the companion column as unloadable. Different: 0 
- `UNLOADABLE.TL`: 16 rows, 16 as Oracle prints (to six digits), 15 of them given to the companion column as unloadable. Different: 0 
- `UNLOADABLE.TL9`: 16 rows, 16 as Oracle prints (to six digits), 15 of them given to the companion column as unloadable. Different: 0 

A `TIMESTAMP WITH TIME ZONE` whose zone is a region name, selected as it is. The decoder recognises a region by the high bit of the twelfth byte and fails the read; an offset decodes.

| ID | stored | Oracle prints (and its zone name) | extension (today) | sink |  |
|---|---|---|---|---|---|
| 1 | '2020-06-15 12:00:00 Europe/London' | 2020-06-15 12:00:00.000000000+01:00 / EUROPE/LONDON | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f0c01010000000085c4 | same |
| 2 | '2020-01-15 12:00:00 Europe/London' | 2020-01-15 12:00:00.000000000+00:00 / EUROPE/LONDON | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878010f0d01010000000085c4 | same |
| 3 | '2020-06-15 12:00:00 UTC' | 2020-06-15 12:00:00.000000000+00:00 / UTC | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f0d010100000000d004 | same |
| 4 | '2020-06-15 12:00:00 Australia/Sydney' | 2020-06-15 12:00:00.000000000+10:00 / AUSTRALIA/SYDNEY | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f030101000000008580 | same |
| 5 | '2020-06-15 12:00:00 America/St_Johns' | 2020-06-15 12:00:00.000000000-02:30 / AMERICA/ST_JOHNS | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f0f1f010000000081d8 | same |
| 6 | '2020-06-15 12:00:00 Etc/GMT+5' | 2020-06-15 12:00:00.000000000-05:00 / ETC/GMT+5 | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported | fails: column TZ, row 1: a TIMESTAMP WITH TIME ZONE whose time zone is a region name: 7878060f120101000000008050 | same |
| 7 | '2020-01-02 03:04:05.123456 +05:00' | 2020-01-02 03:04:05.123456000+05:00 / +05:00 | 2020-01-02 03:04:05.123456000+05:00 | 2020-01-02 03:04:05.123456000+05:00 | same |
| 8 | '2020-01-02 03:04:05 -08:00' | 2020-01-02 03:04:05.000000000-08:00 / -08:00 | 2020-01-02 03:04:05-08:00 | 2020-01-02 03:04:05-08:00 | same |
| 9 | '2020-01-02 03:04:05.5 -03:30' | 2020-01-02 03:04:05.500000000-03:30 / -03:30 | 2020-01-02 03:04:05.500000000-03:30 | 2020-01-02 03:04:05.500000000-03:30 | same |
| 10 | '2020-01-02 03:04:05 +14:00' | 2020-01-02 03:04:05.000000000+14:00 / +14:00 | 2020-01-02 03:04:05+14:00 | 2020-01-02 03:04:05+14:00 | same |
| 11 | '2020-01-02 03:04:05 -12:00' | 2020-01-02 03:04:05.000000000-12:00 / -12:00 | 2020-01-02 03:04:05-12:00 | 2020-01-02 03:04:05-12:00 | same |
| 12 | '2020-01-02 03:04:05 -00:30' | 2020-01-02 03:04:05.000000000-00:30 / -00:30 | 2020-01-02 03:04:05-00:30 | 2020-01-02 03:04:05-00:30 | same |
| 13 | '2020-01-01 00:30:00 +05:45' | 2020-01-01 00:30:00.000000000+05:45 / +05:45 | 2020-01-01 00:30:00+05:45 | 2020-01-01 00:30:00+05:45 | same |
| 14 | '2019-12-31 23:30:00 -05:45' | 2019-12-31 23:30:00.000000000-05:45 / -05:45 | 2019-12-31 23:30:00-05:45 | 2019-12-31 23:30:00-05:45 | same |
| 15 | '2020-03-01 00:00:00 +01:00' | 2020-03-01 00:00:00.000000000+01:00 / +01:00 | 2020-03-01 00:00:00+01:00 | 2020-03-01 00:00:00+01:00 | same |
| 16 | '2100-03-01 00:00:00 +01:00' | 2100-03-01 00:00:00.000000000+01:00 / +01:00 | 2100-03-01 00:00:00+01:00 | 2100-03-01 00:00:00+01:00 | same |
| 17 | '1582-10-15 00:30:00 +01:00' | 1582-10-15 00:30:00.000000000+01:00 / +01:00 | 1582-10-05 00:30:00+01:00 | 1582-10-15 00:30:00+01:00 | DIFFERENT |
| 18 | '1500-03-01 00:30:00 +01:00' | 1500-03-01 00:30:00.000000000+01:00 / +01:00 | 1500-03-02 00:30:00+01:00 | 1500-03-01 00:30:00+01:00 | DIFFERENT |
| 19 | '0001-01-01 00:00:00 +00:00' | 0001-01-01 00:00:00.000000000+00:00 / +00:00 | 0001-01-01 00:00:00+00:00 | 0001-01-01 00:00:00+00:00 | same |
| 20 | '9999-12-31 23:59:59.999999 -00:00' | 9999-12-31 23:59:59.999999000+00:00 / +00:00 | 9999-12-31 23:59:59.999999000+00:00 | 9999-12-31 23:59:59.999999000+00:00 | same |
| 21 | '2020-01-02 03:04:05 +00:00' | 2020-01-02 03:04:05.000000000+00:00 / +00:00 | 2020-01-02 03:04:05+00:00 | 2020-01-02 03:04:05+00:00 | same |
| 22 | '1500-06-01 00:30:00 +01:00' | 1500-06-01 00:30:00.000000000+01:00 / +01:00 | 1500-06-01 00:30:00+01:00 | 1500-06-01 00:30:00+01:00 | same |
| 23 | '1500-06-01 12:00:00 +05:00' | 1500-06-01 12:00:00.000000000+05:00 / +05:00 | 1500-06-01 12:00:00+05:00 | 1500-06-01 12:00:00+05:00 | same |
| 24 | '1000-02-28 23:30:00 -01:00' | 1000-02-28 23:30:00.000000000-01:00 / -01:00 | 1000-02-28 23:30:00-01:00 | 1000-02-28 23:30:00-01:00 | same |
| 25 | '1000-03-01 12:00:00 +05:00' | 1000-03-01 12:00:00.000000000+05:00 / +05:00 | 1000-03-01 12:00:00+05:00 | 1000-03-01 12:00:00+05:00 | same |
| 26 | '1582-10-04 23:30:00 -01:00' | 1582-10-04 23:30:00.000000000-01:00 / -01:00 | 1582-10-14 23:30:00-01:00 | 1582-10-04 23:30:00-01:00 | DIFFERENT |
| 27 | '1582-10-16 12:00:00 +05:00' | 1582-10-16 12:00:00.000000000+05:00 / +05:00 | 1582-10-16 12:00:00+05:00 | 1582-10-16 12:00:00+05:00 | same |

## Cancel during a fetch through the sink

The statement returns 3,000,000 rows of about 200 bytes. The context is cancelled once the sink has taken 200,000 rows.

- **the sink returns the context's error at the end of the next row**: the read returned 2ms after the cancel (418ms after it began), with 200000 rows taken and the error `context canceled`.
  - Sessions of this connection on the server straight after: 1.
  - The next statement on the same connection, with a 15 s limit: `usable` `<nil>`.
  - Closing the connection returned.
  - Its session on the server after the close: gone within 0 ms.
- **the sink ignores the context, `DrainRaw`**: the read returned 9.358s after the cancel (9.855s after it began), with 3000000 rows taken and the error `<nil>`.
  - Sessions of this connection on the server straight after: 1.
  - The next statement on the same connection, with a 15 s limit: `usable` `<nil>`.
  - Closing the connection returned.
  - Its session on the server after the close: gone within 0 ms.
- **the sink ignores the context, `DrainRawContext` (the driver's own interrupt)**: the read returned 8ms after the cancel (565ms after it began), with 200000 rows taken and the error `ORA-01013: User requested cancel of current operation.
 error occur at position: 0`.
  - Sessions of this connection on the server straight after: 1.
  - The next statement on the same connection, with a 15 s limit: `usable` `<nil>`.
  - Closing the connection returned.
  - Its session on the server after the close: gone within 0 ms.

## What the sink reads of this run did

2341847 values as raw bytes, 988 more not resent by the server (the previous row's), 62 through the driver's own coder; 1704 NUMBERs decoded by both number decoders, 0 disagree; 342 strings also converted by go-ora's converter, 0 disagree.

