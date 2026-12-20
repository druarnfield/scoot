# go-ora against oracle_scanner: codepage-v3.0.1

Written by `spikes/go-ora-round-trip`. Connected with host, port, service name, user and password only, through `go_ora.BuildUrl`.

| what | value |
|---|---|
| go-ora | github.com/sijms/go-ora/v3 v3.0.1 |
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
- **go-ora, dates as they come, no relabel**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
- **go-ora, option A (every date as text)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)

### Table FLT

Columns: FLOAT, FLOAT(1), FLOAT(10), FLOAT(38), FLOAT(39), FLOAT(126).

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 60 cells compared with the extension's, 6 differ.

| column | ID | extension (today) | go-ora, dates as they come, no relabel |
|---|---|---|---|
| F | 4 | `1e-130` | `0.0` |
| F1 | 4 | `1e-130` | `0.0` |
| F10 | 4 | `1e-130` | `0.0` |
| F38 | 4 | `1e-130` | `0.0` |
| F39 | 4 | `1e-130` | `0.0` |
| F126 | 4 | `1e-130` | `0.0` |

- **go-ora, option A (every date as text)**: check before writing: none
  - 60 cells compared with the extension's, 6 differ.

| column | ID | extension (today) | go-ora, option A (every date as text) |
|---|---|---|---|
| F | 4 | `1e-130` | `0.0` |
| F1 | 4 | `1e-130` | `0.0` |
| F10 | 4 | `1e-130` | `0.0` |
| F38 | 4 | `1e-130` | `0.0` |
| F39 | 4 | `1e-130` | `0.0` |
| F126 | 4 | `1e-130` | `0.0` |


### Table EMPTY

Columns: BLOB, CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table MAINNC

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), NCLOB, JSON, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
- **go-ora, dates as they come, no relabel**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
  - 444 cells compared with the extension's, 20 differ.

| column | ID | extension (today) | go-ora, dates as they come, no relabel |
|---|---|---|---|
| BL | 4 | NULL | (empty) |
| BL | 5 | NULL | (empty) |
| BL | 6 | NULL | (empty) |
| BL | 7 | NULL | (empty) |
| BL | 8 | NULL | (empty) |
| BL | 9 | NULL | (empty) |
| BL | 10 | NULL | (empty) |
| BL | 11 | NULL | (empty) |
| BL | 12 | NULL | (empty) |
| R | 3 | NULL | (empty) |
| R | 4 | NULL | (empty) |
| R | 5 | NULL | (empty) |
| R | 6 | NULL | (empty) |
| R | 7 | NULL | (empty) |
| R | 8 | NULL | (empty) |
| R | 9 | NULL | (empty) |
| R | 10 | NULL | (empty) |
| R | 11 | NULL | (empty) |
| R | 12 | NULL | (empty) |
| RID | 12 | NULL | `AAAAAAAAAAAAAAAAAA` |

- **go-ora, option A (every date as text)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
  - 444 cells compared with the extension's, 20 differ.

| column | ID | extension (today) | go-ora, option A (every date as text) |
|---|---|---|---|
| BL | 4 | NULL | (empty) |
| BL | 5 | NULL | (empty) |
| BL | 6 | NULL | (empty) |
| BL | 7 | NULL | (empty) |
| BL | 8 | NULL | (empty) |
| BL | 9 | NULL | (empty) |
| BL | 10 | NULL | (empty) |
| BL | 11 | NULL | (empty) |
| BL | 12 | NULL | (empty) |
| R | 3 | NULL | (empty) |
| R | 4 | NULL | (empty) |
| R | 5 | NULL | (empty) |
| R | 6 | NULL | (empty) |
| R | 7 | NULL | (empty) |
| R | 8 | NULL | (empty) |
| R | 9 | NULL | (empty) |
| R | 10 | NULL | (empty) |
| R | 11 | NULL | (empty) |
| R | 12 | NULL | (empty) |
| RID | 12 | NULL | `AAAAAAAAAAAAAAAAAA` |


### Table LONG

Columns: LONG.

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.

- **go-ora, option A (every date as text)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table LRAW

Columns: LONG RAW.

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 3 cells compared with the extension's, 1 differ.

| column | ID | extension (today) | go-ora, dates as they come, no relabel |
|---|---|---|---|
| LR | 3 | NULL | (empty) |

- **go-ora, option A (every date as text)**: check before writing: none
  - 3 cells compared with the extension's, 1 differ.

| column | ID | extension (today) | go-ora, option A (every date as text) |
|---|---|---|---|
| LR | 3 | NULL | (empty) |


### Table EMOJI1

Columns: CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table EMOJI2

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table EMOJI3

Columns: NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read ended on an unpaired UTF-16 surrogate
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table EMOJI4

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table EMOJI5

Columns: NCLOB.

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.

- **go-ora, option A (every date as text)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX1

Columns: NUMBER.

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.

- **go-ora, option A (every date as text)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX2

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10)
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table NUMX3

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10)
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Table NUMX4

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10)
- **go-ora, dates as they come, no relabel**: check before writing: none
- **go-ora, option A (every date as text)**: check before writing: none

### Checks against Oracle's own answer

Empty LOBs through go-ora, beside the length Oracle gives (NULL length means a NULL LOB):

| ID | BLOB length | go value | CLOB length | go value | NCLOB length | go value |
|---|---|---|---|---|---|---|
| 1 | 0 | []byte(nil) | 0 | <nil> | 0 | <nil> |
| 2 | 1 | []byte{0x0} | 1 | "x" | 1 | "x" |
| 3 | <nil> | []byte(nil) | <nil> | <nil> | <nil> | <nil> |

CLOBs through go-ora against Oracle's own length and hashes (the hashes are of the database character set's bytes, so they mean little in a database that is not UTF-8):

| table | column | ID | length in UTF-16 units: Oracle | first 1000 | last 1000 | in go-ora's value |
|---|---|---|---|---|---|---|
| MAIN | CL | 1 | 7, go-ora 7: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | CL | 2 | 20006, go-ora 20006: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | NCL | 1 | 2, go-ora 2: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| MAIN | NCL | 2 | 2000, go-ora 2000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI1 | CL | 1 | 9, go-ora 9: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI1 | NCL | 1 | 11, go-ora 11: same | n/a | n/a | 0 U+FFFD, 2 of U+1F600 |
| EMOJI2 | CL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI2 | CL | 2 | 40000, go-ora 40000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI3 | NCL | 1 | 9000, go-ora 9000: same | n/a | n/a | 1 U+FFFD, 3000 of U+1F600 |
| EMOJI3 | NCL | 2 | 40000, go-ora 40000: same | n/a | n/a | 1 U+FFFD, 19999 of U+1F600 |
| EMOJI4 | CL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI4 | CL | 2 | 40001, go-ora 40001: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
| EMOJI5 | NCL | 1 | 9000, go-ora 9000: same | n/a | n/a | 0 U+FFFD, 4500 of U+1F600 |
| EMOJI5 | NCL | 2 | 40001, go-ora 40001: same | n/a | n/a | 0 U+FFFD, 20000 of U+1F600 |

`ROWID` through go-ora against `ROWIDTOCHAR` read as text: 11 of 11 the same (go type string).

## Closing the empty LOB, and the NUMBER that does not fit

Row 1 holds empty LOBs, row 2 one byte or character, row 3 NULLs.

- as they come (`LOB FETCH=INLINE`, the default): ID 1: []byte(nil), <nil>, <nil>; ID 2: []byte{0x0}, "x", "x"; ID 3: []byte(nil), <nil>, <nil>
- `LOB FETCH=STREAM`: ID 1: []byte(nil), <nil>, <nil>; ID 2: []byte{0x0}, "x", "x"; ID 3: &types.Blob{Raw:types.Raw{Basic:types.Basic{bValue:[]uint8(nil), dataType:0x0}}, lobBase:types.lobBase{stream:(*go_ora.LobStream)(0x18f4f592a50), UploadCtx:context.Context(nil)}, UploadCtx:context.Context(nil)}, &types.Clob{String:types.String{Basic:types.Basic{bValue:[]uint8(nil), dataType:0x0}, Conv:(*converters.StringConverter)(0x18f4f5503c0), UseNCharset:false}, lobBase:types.lobBase{stream:(*go_ora.LobStream)(0x18f4f592b00), UploadCtx:context.Context(nil)}}, &types.Clob{String:types.String{Basic:types.Basic{bValue:[]uint8(nil), dataType:0x0}, Conv:(*converters.StringConverter)(0x18f4f550420), UseNCharset:false}, lobBase:types.lobBase{stream:(*go_ora.LobStream)(0x18f4f592bb0), UploadCtx:context.Context(nil)}}
- with a hidden column `NVL2(col, 0, 1)` beside each (1 says NULL): ID 1: []byte(nil), "0", <nil>, "0", <nil>, "0"; ID 2: []byte{0x0}, "0", "x", "0", "x", "0"; ID 3: []byte(nil), "1", <nil>, "1", <nil>, "1"

- `NUMBER` 1E-130, -1E-130: go-ora gives the text `0`; cast to `DECIMAL(38,10)` in DuckDB: casts to 0.0000000000, 0.0000000000
- `NUMBER` 12345678901234567890123456789: go-ora gives the text `12345678901234567890123456789`; cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10) when casting from source column N
- `NUMBER` 1E125: go-ora gives the text `100000000000000000000000000000…` (126 bytes, sha d62225c4d0b0956c); cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10) when casting from source column N
- `NUMBER` 9999999999999999999999999999.99999999995: go-ora gives the text `9999999999999999999999999999.99999999995`; cast to `DECIMAL(38,10)` in DuckDB: the cast fails: Conversion Error: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10) when casting from source column N

## Dates

Every date is in five columns: `DATE`, `TIMESTAMP(6)`, `TIMESTAMP(9)`, and `TIMESTAMP(6)` and `(9) WITH LOCAL TIME ZONE` stored at +00:00. "Oracle prints" is `TO_CHAR` of the column (of `SYS_EXTRACT_UTC` of it for a local time zone), read as text. A path is right when what it would load is what Oracle prints. `SERVER LOCATION=Australia/Sydney` stands in for a server whose clock is at Sydney time: go-ora uses that option in place of the offset of `SYSTIMESTAMP`.

Paths: **ext** is today's. The go-ora paths are named `<dates>/<SERVER LOCATION>`: `asis` binary values with no relabel; `asis+relabel` the same with ADR 0003's relabel run on them; `A` every date read as `TO_CHAR` text and parsed as today's `TIMESTAMP(7-9)` is; `B` binary values and a hidden `CASE WHEN col < 1582-10-15 THEN TO_CHAR(col) END` column; `ltzraw` as `asis` with a local time zone column read without `SYS_EXTRACT_UTC`; `fields` as `asis` with each `time.Time` rebuilt from its fields in UTC before staging. `TIMESTAMP(9)` columns are read as text on every path, as today.

### Table DATES

With the session time zone left as go-ora sets it (this machine's offset), `SYS_EXTRACT_UTC(TL)` fails on these rows, read one at a time: 9999-12-31 23:59:59 (ORA-01841: (full) year must be between -4713 and +9999, and not be 0).

The check before writing, per path:

| path | violations |
|---|---|
| ext | none |
| asis/UTC | none |
| asis+relabel/UTC | none |
| A/UTC | none |
| B/UTC | none |
| ltzraw/UTC | none |
| asis/no option | none |
| ltzraw/no option | none |
| asis/Sydney | D: range, 1 rows (0001-12-31 (BC) 13:55:08)<br>T6: range, 1 rows (0001-12-31 (BC) 13:55:08)<br>TL: range, 1 rows (0001-12-31 (BC) 13:55:08+00) |
| fields/Sydney | none |
| A/Sydney | none |
| asis/UTC, session zone left | FAILS: go-ora read: ORA-01841: (full) year must be between -4713 and +9999, and not be 0 |
| B/Sydney | none |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, asis/UTC, A/UTC, B/UTC, ltzraw/UTC, asis/no option, ltzraw/no option, A/Sydney.

| ID | Oracle prints | asis+relabel/UTC | asis/Sydney | fields/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|
| 1 | 0001-01-01 00:00:00.000000 | 0001-01-03 00:00:00.000000 | [check stops the run] 0000-12-31 13:55:08.000000 | = | - | = |
| 2 | 0001-01-02 00:00:00.000000 | 0001-01-04 00:00:00.000000 | [check stops the run] 0001-01-01 13:55:08.000000 | = | - | = |
| 3 | 0001-01-03 00:00:00.000000 | 0001-01-05 00:00:00.000000 | [check stops the run] 0001-01-02 13:55:08.000000 | = | - | = |
| 4 | 0001-01-01 13:14:15.000000 | 0001-01-03 13:14:15.000000 | [check stops the run] 0001-01-01 03:09:23.000000 | = | - | = |
| 5 | 0001-12-31 00:00:00.000000 | 0002-01-02 00:00:00.000000 | [check stops the run] 0001-12-30 13:55:08.000000 | = | - | = |
| 6 | 0100-02-28 00:00:00.000000 | 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-27 13:55:08.000000 | = | - | = |
| 7 | 0100-03-01 00:00:00.000000 | 0100-03-02 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | = | - | = |
| 8 | 0200-03-01 00:00:00.000000 | = | [check stops the run] 0200-02-28 13:55:08.000000 | = | - | = |
| 9 | 0300-03-01 00:00:00.000000 | NULL | [check stops the run] 0300-02-28 13:55:08.000000 | = | - | = |
| 10 | 0400-02-29 00:00:00.000000 | 0400-02-28 00:00:00.000000 | [check stops the run] 0400-02-28 13:55:08.000000 | = | - | = |
| 11 | 1000-01-01 00:00:00.000000 | 0999-12-27 00:00:00.000000 | [check stops the run] 0999-12-31 13:55:08.000000 | = | - | = |
| 12 | 1500-03-01 00:00:00.000000 | 1500-02-20 00:00:00.000000 | [check stops the run] 1500-02-28 13:55:08.000000 | = | - | = |
| 13 | 1582-10-04 23:59:59.000000 | 1582-09-24 23:59:59.000000 | [check stops the run] 1582-10-04 13:55:07.000000 | = | - | = |
| 14 | 1582-10-15 00:00:00.000000 | = | [check stops the run] 1582-10-14 13:55:08.000000 | = | - | 1582-10-14 13:55:08.000000 |
| 15 | 1582-10-16 00:00:00.000000 | = | [check stops the run] 1582-10-15 13:55:08.000000 | = | - | 1582-10-15 13:55:08.000000 |
| 16 | 1752-12-31 00:00:00.000000 | = | [check stops the run] 1752-12-30 13:55:08.000000 | = | - | 1752-12-30 13:55:08.000000 |
| 17 | 1753-01-01 00:00:00.000000 | = | [check stops the run] 1752-12-31 13:55:08.000000 | = | - | 1752-12-31 13:55:08.000000 |
| 18 | 1900-01-01 00:00:00.000000 | = | [check stops the run] 1899-12-31 14:00:00.000000 | = | - | 1899-12-31 14:00:00.000000 |
| 19 | 1900-03-01 00:00:00.000000 | = | [check stops the run] 1900-02-28 14:00:00.000000 | = | - | 1900-02-28 14:00:00.000000 |
| 20 | 1969-12-31 23:59:59.000000 | = | [check stops the run] 1969-12-31 13:59:59.000000 | = | - | 1969-12-31 13:59:59.000000 |
| 21 | 2020-10-04 02:30:00.000000 | = | [check stops the run] 2020-10-03 16:30:00.000000 | 2020-10-04 03:30:00.000000 | - | 2020-10-03 16:30:00.000000 |
| 22 | 2020-04-05 02:30:00.000000 | = | [check stops the run] 2020-04-04 16:30:00.000000 | = | - | 2020-04-04 16:30:00.000000 |
| 23 | 2026-12-17 13:14:15.000000 | = | [check stops the run] 2026-12-17 02:14:15.000000 | = | - | 2026-12-17 02:14:15.000000 |
| 24 | 9999-12-31 23:59:59.000000 | = | [check stops the run] 9999-12-31 12:59:59.000000 | = | - | 9999-12-31 12:59:59.000000 |

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, asis/UTC, A/UTC, B/UTC, ltzraw/UTC, asis/no option, ltzraw/no option, A/Sydney.

| ID | Oracle prints | asis+relabel/UTC | asis/Sydney | fields/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|
| 1 | 0001-01-01 00:00:00.000000 | 0001-01-03 00:00:00.000000 | [check stops the run] 0000-12-31 13:55:08.000000 | = | - | = |
| 2 | 0001-01-02 00:00:00.000000 | 0001-01-04 00:00:00.000000 | [check stops the run] 0001-01-01 13:55:08.000000 | = | - | = |
| 3 | 0001-01-03 00:00:00.000000 | 0001-01-05 00:00:00.000000 | [check stops the run] 0001-01-02 13:55:08.000000 | = | - | = |
| 4 | 0001-01-01 13:14:15.000000 | 0001-01-03 13:14:15.000000 | [check stops the run] 0001-01-01 03:09:23.000000 | = | - | = |
| 5 | 0001-12-31 00:00:00.000000 | 0002-01-02 00:00:00.000000 | [check stops the run] 0001-12-30 13:55:08.000000 | = | - | = |
| 6 | 0100-02-28 00:00:00.000000 | 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-27 13:55:08.000000 | = | - | = |
| 7 | 0100-03-01 00:00:00.000000 | 0100-03-02 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | = | - | = |
| 8 | 0200-03-01 00:00:00.000000 | = | [check stops the run] 0200-02-28 13:55:08.000000 | = | - | = |
| 9 | 0300-03-01 00:00:00.000000 | NULL | [check stops the run] 0300-02-28 13:55:08.000000 | = | - | = |
| 10 | 0400-02-29 00:00:00.000000 | 0400-02-28 00:00:00.000000 | [check stops the run] 0400-02-28 13:55:08.000000 | = | - | = |
| 11 | 1000-01-01 00:00:00.000000 | 0999-12-27 00:00:00.000000 | [check stops the run] 0999-12-31 13:55:08.000000 | = | - | = |
| 12 | 1500-03-01 00:00:00.000000 | 1500-02-20 00:00:00.000000 | [check stops the run] 1500-02-28 13:55:08.000000 | = | - | = |
| 13 | 1582-10-04 23:59:59.000000 | 1582-09-24 23:59:59.000000 | [check stops the run] 1582-10-04 13:55:07.000000 | = | - | = |
| 14 | 1582-10-15 00:00:00.000000 | = | [check stops the run] 1582-10-14 13:55:08.000000 | = | - | 1582-10-14 13:55:08.000000 |
| 15 | 1582-10-16 00:00:00.000000 | = | [check stops the run] 1582-10-15 13:55:08.000000 | = | - | 1582-10-15 13:55:08.000000 |
| 16 | 1752-12-31 00:00:00.000000 | = | [check stops the run] 1752-12-30 13:55:08.000000 | = | - | 1752-12-30 13:55:08.000000 |
| 17 | 1753-01-01 00:00:00.000000 | = | [check stops the run] 1752-12-31 13:55:08.000000 | = | - | 1752-12-31 13:55:08.000000 |
| 18 | 1900-01-01 00:00:00.000000 | = | [check stops the run] 1899-12-31 14:00:00.000000 | = | - | 1899-12-31 14:00:00.000000 |
| 19 | 1900-03-01 00:00:00.000000 | = | [check stops the run] 1900-02-28 14:00:00.000000 | = | - | 1900-02-28 14:00:00.000000 |
| 20 | 1969-12-31 23:59:59.000000 | = | [check stops the run] 1969-12-31 13:59:59.000000 | = | - | 1969-12-31 13:59:59.000000 |
| 21 | 2020-10-04 02:30:00.000000 | = | [check stops the run] 2020-10-03 16:30:00.000000 | 2020-10-04 03:30:00.000000 | - | 2020-10-03 16:30:00.000000 |
| 22 | 2020-04-05 02:30:00.000000 | = | [check stops the run] 2020-04-04 16:30:00.000000 | = | - | 2020-04-04 16:30:00.000000 |
| 23 | 2026-12-17 13:14:15.000000 | = | [check stops the run] 2026-12-17 02:14:15.000000 | = | - | 2026-12-17 02:14:15.000000 |
| 24 | 9999-12-31 23:59:59.000000 | = | [check stops the run] 9999-12-31 12:59:59.000000 | = | - | 9999-12-31 12:59:59.000000 |

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, asis/UTC, asis+relabel/UTC, A/UTC, B/UTC, ltzraw/UTC, asis/no option, ltzraw/no option, asis/Sydney, fields/Sydney, A/Sydney, B/Sydney.

(none)

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, asis/UTC, A/UTC, B/UTC, ltzraw/UTC, asis/no option, ltzraw/no option, A/Sydney.

| ID | Oracle prints | asis+relabel/UTC | asis/Sydney | fields/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|
| 1 | 0001-01-01 00:00:00.000000 | 0001-01-03 00:00:00.000000 | [check stops the run] 0000-12-31 13:55:08.000000 | = | - | = |
| 2 | 0001-01-02 00:00:00.000000 | 0001-01-04 00:00:00.000000 | [check stops the run] 0001-01-01 13:55:08.000000 | = | - | = |
| 3 | 0001-01-03 00:00:00.000000 | 0001-01-05 00:00:00.000000 | [check stops the run] 0001-01-02 13:55:08.000000 | = | - | = |
| 4 | 0001-01-01 13:14:15.000000 | 0001-01-03 13:14:15.000000 | [check stops the run] 0001-01-01 03:09:23.000000 | = | - | = |
| 5 | 0001-12-31 00:00:00.000000 | 0002-01-02 00:00:00.000000 | [check stops the run] 0001-12-30 13:55:08.000000 | = | - | = |
| 6 | 0100-02-28 00:00:00.000000 | 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-27 13:55:08.000000 | = | - | = |
| 7 | 0100-03-01 00:00:00.000000 | 0100-03-02 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | = | - | = |
| 8 | 0200-03-01 00:00:00.000000 | = | [check stops the run] 0200-02-28 13:55:08.000000 | = | - | = |
| 9 | 0300-03-01 00:00:00.000000 | NULL | [check stops the run] 0300-02-28 13:55:08.000000 | = | - | = |
| 10 | 0400-02-29 00:00:00.000000 | 0400-02-28 00:00:00.000000 | [check stops the run] 0400-02-28 13:55:08.000000 | = | - | = |
| 11 | 1000-01-01 00:00:00.000000 | 0999-12-27 00:00:00.000000 | [check stops the run] 0999-12-31 13:55:08.000000 | = | - | = |
| 12 | 1500-03-01 00:00:00.000000 | 1500-02-20 00:00:00.000000 | [check stops the run] 1500-02-28 13:55:08.000000 | = | - | = |
| 13 | 1582-10-04 23:59:59.000000 | 1582-09-24 23:59:59.000000 | [check stops the run] 1582-10-04 13:55:07.000000 | = | - | = |
| 14 | 1582-10-15 00:00:00.000000 | = | [check stops the run] 1582-10-14 13:55:08.000000 | = | - | 1582-10-14 13:55:08.000000 |
| 15 | 1582-10-16 00:00:00.000000 | = | [check stops the run] 1582-10-15 13:55:08.000000 | = | - | 1582-10-15 13:55:08.000000 |
| 16 | 1752-12-31 00:00:00.000000 | = | [check stops the run] 1752-12-30 13:55:08.000000 | = | - | 1752-12-30 13:55:08.000000 |
| 17 | 1753-01-01 00:00:00.000000 | = | [check stops the run] 1752-12-31 13:55:08.000000 | = | - | 1752-12-31 13:55:08.000000 |
| 18 | 1900-01-01 00:00:00.000000 | = | [check stops the run] 1899-12-31 14:00:00.000000 | = | - | 1899-12-31 14:00:00.000000 |
| 19 | 1900-03-01 00:00:00.000000 | = | [check stops the run] 1900-02-28 14:00:00.000000 | = | - | 1900-02-28 14:00:00.000000 |
| 20 | 1969-12-31 23:59:59.000000 | = | [check stops the run] 1969-12-31 13:59:59.000000 | = | - | 1969-12-31 13:59:59.000000 |
| 21 | 2020-10-04 02:30:00.000000 | = | [check stops the run] 2020-10-03 16:30:00.000000 | 2020-10-04 03:30:00.000000 | - | 2020-10-03 16:30:00.000000 |
| 22 | 2020-04-05 02:30:00.000000 | = | [check stops the run] 2020-04-04 16:30:00.000000 | = | - | 2020-04-04 16:30:00.000000 |
| 23 | 2026-12-17 13:14:15.000000 | = | [check stops the run] 2026-12-17 02:14:15.000000 | = | - | 2026-12-17 02:14:15.000000 |
| 24 | 9999-12-31 23:59:59.000000 | = | [check stops the run] 9999-12-31 12:59:59.000000 | = | - | 9999-12-31 12:59:59.000000 |

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, asis/UTC, asis+relabel/UTC, A/UTC, B/UTC, ltzraw/UTC, asis/no option, ltzraw/no option, asis/Sydney, fields/Sydney, A/Sydney, B/Sydney.

(none)

### Table UNLOADABLE

The check before writing, per path:

| path | violations |
|---|---|
| ext | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00 +00:00; -0044-03-15 12:00:00 +00:00; -4712-01-02 00:00:00 +00:00; 0100-02-29 00:00:00 +00:00; 0200-02-29 12:34:56 +00:00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| asis/UTC | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| asis+relabel/UTC | D: range, 3 rows (0001-01-02 (BC) 00:00:00; 0045-03-17 (BC) 12:00:00; 4713-02-08 (BC) 00:00:00)<br>T6: range, 3 rows (0001-01-02 (BC) 00:00:00; 0045-03-17 (BC) 12:00:00; 4713-02-08 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0001-01-02 (BC) 00:00:00+00; 0045-03-17 (BC) 12:00:00+00; 4713-02-08 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| A/UTC | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| B/UTC | T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>D: hidden text column caught 15 rows<br>T6: hidden text column caught 15 rows<br>TL: hidden text column caught 15 rows |
| ltzraw/UTC | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| asis/no option | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| ltzraw/no option | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| asis/Sydney | D: range, 3 rows (0002-12-30 (BC) 13:55:08; 0045-03-15 (BC) 01:55:08; 4714-12-31 (BC) 13:55:08)<br>T6: range, 3 rows (0002-12-30 (BC) 13:55:08; 0045-03-15 (BC) 01:55:08; 4714-12-31 (BC) 13:55:08)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-30 (BC) 13:55:08+00; 0045-03-15 (BC) 01:55:08+00; 4714-12-31 (BC) 13:55:08+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| fields/Sydney | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| A/Sydney | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| asis/UTC, session zone left | D: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T6: range, 3 rows (0002-12-31 (BC) 00:00:00; 0045-03-15 (BC) 12:00:00; 4713-01-01 (BC) 00:00:00)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: range, 3 rows (0002-12-31 (BC) 00:00:00+00; 0045-03-15 (BC) 12:00:00+00; 4713-01-01 (BC) 00:00:00+00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| B/Sydney | T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>D: hidden text column caught 15 rows<br>T6: hidden text column caught 15 rows<br>TL: hidden text column caught 15 rows |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | asis/UTC | asis+relabel/UTC | A/UTC | B/UTC | ltzraw/UTC | asis/no option | ltzraw/no option | asis/Sydney | fields/Sydney | A/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-02 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00 | [caught] | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00 | [check stops the run] 0100-03-01 00:00:00.000000 | [caught] |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56 | [caught] | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 02:30:04.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56 | [check stops the run] 0200-03-01 12:34:56.000000 | [caught] |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | NULL | [check stops the run] [text]  0300-02-29 00:00:00 | [caught] | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-02-28 13:55:08.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught] |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00 | [caught] | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 13:55:08.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00 | [check stops the run] 0500-03-01 00:00:00.000000 | [caught] |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-27 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00 | [caught] | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-28 13:55:08.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00 | [check stops the run] 0600-03-01 00:00:00.000000 | [caught] |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-26 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00 | [caught] | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-28 13:55:08.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00 | [check stops the run] 0700-03-01 00:00:00.000000 | [caught] |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-25 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00 | [caught] | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-28 13:55:08.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00 | [check stops the run] 0900-03-01 00:00:00.000000 | [caught] |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-24 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00 | [caught] | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-28 13:55:08.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00 | [check stops the run] 1000-03-01 00:00:00.000000 | [caught] |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-23 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00 | [caught] | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-28 13:55:08.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00 | [check stops the run] 1100-03-01 00:00:00.000000 | [caught] |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-22 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00 | [caught] | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-28 13:55:08.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00 | [check stops the run] 1300-03-01 00:00:00.000000 | [caught] |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-21 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00 | [caught] | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-28 13:55:08.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00 | [check stops the run] 1400-03-01 00:00:00.000000 | [caught] |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-02-20 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59 | [caught] | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 13:55:07.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59 | [check stops the run] 1500-03-01 23:59:59.000000 | [caught] |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] 0000-01-02 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00 | [caught] | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-30 13:55:08.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00 | [check stops the run] -1-12-31 00:00:00.000000 | [caught] |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-17 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00 | [caught] | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 01:55:08.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00 | [check stops the run] -44-03-15 12:00:00.000000 | [caught] |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-02-08 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00 | [caught] | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4713-12-31 13:55:08.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00 | [check stops the run] -4712-01-01 00:00:00.000000 | [caught] |
| 16 | NULL | = | = | = | = | [caught] | = | = | = | = | = | = | = | [caught] |

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | asis/UTC | asis+relabel/UTC | A/UTC | B/UTC | ltzraw/UTC | asis/no option | ltzraw/no option | asis/Sydney | fields/Sydney | A/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-02 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [caught] |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [caught] | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 02:30:04.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [caught] |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | NULL | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-02-28 13:55:08.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught] |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 13:55:08.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [caught] |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-27 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-28 13:55:08.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [caught] |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-26 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-28 13:55:08.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [caught] |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-25 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-28 13:55:08.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [caught] |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-24 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-28 13:55:08.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [caught] |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-23 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-28 13:55:08.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [caught] |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-22 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-28 13:55:08.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [caught] |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-21 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-28 13:55:08.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [caught] |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-02-20 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [caught] | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 13:55:07.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [caught] |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] 0000-01-02 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [caught] | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-30 13:55:08.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] -1-12-31 00:00:00.000000 | [caught] |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-17 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [caught] | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 01:55:08.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] -44-03-15 12:00:00.000000 | [caught] |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-02-08 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [caught] | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4713-12-31 13:55:08.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [caught] |
| 16 | NULL | = | = | = | = | [caught] | = | = | = | = | = | = | = | [caught] |

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | asis/UTC | asis+relabel/UTC | A/UTC | B/UTC | ltzraw/UTC | asis/no option | ltzraw/no option | asis/Sydney | fields/Sydney | A/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | asis/UTC | asis+relabel/UTC | A/UTC | B/UTC | ltzraw/UTC | asis/no option | ltzraw/no option | asis/Sydney | fields/Sydney | A/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-02 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] 0100-02-28 13:55:08.000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] 0100-03-01 00:00:00.000000 | [caught] |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [caught] | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] 0200-03-01 02:30:04.000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] 0200-03-01 12:34:56.000000 | [caught] |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | NULL | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] 0300-02-28 13:55:08.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [caught] |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] 0500-02-28 13:55:08.000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] 0500-03-01 00:00:00.000000 | [caught] |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-27 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] 0600-02-28 13:55:08.000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] 0600-03-01 00:00:00.000000 | [caught] |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-26 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] 0700-02-28 13:55:08.000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] 0700-03-01 00:00:00.000000 | [caught] |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-25 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [caught] | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] 0900-02-28 13:55:08.000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] 0900-03-01 00:00:00.000000 | [caught] |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-24 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] 1000-02-28 13:55:08.000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] 1000-03-01 00:00:00.000000 | [caught] |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-23 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] 1100-02-28 13:55:08.000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] 1100-03-01 00:00:00.000000 | [caught] |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-22 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] 1300-02-28 13:55:08.000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] 1300-03-01 00:00:00.000000 | [caught] |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-21 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [caught] | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] 1400-02-28 13:55:08.000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] 1400-03-01 00:00:00.000000 | [caught] |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-02-20 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [caught] | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] 1500-03-01 13:55:07.000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] 1500-03-01 23:59:59.000000 | [caught] |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] 0000-01-02 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [caught] | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] -1-12-30 13:55:08.000000 | [check stops the run] -1-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] -1-12-31 00:00:00.000000 | [caught] |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-17 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [caught] | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] -44-03-15 01:55:08.000000 | [check stops the run] -44-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] -44-03-15 12:00:00.000000 | [caught] |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-02-08 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [caught] | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] -4713-12-31 13:55:08.000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] -4712-01-01 00:00:00.000000 | [caught] |
| 16 | NULL | = | = | = | = | [caught] | = | = | = | = | = | = | = | [caught] |

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | asis/UTC | asis+relabel/UTC | A/UTC | B/UTC | ltzraw/UTC | asis/no option | ltzraw/no option | asis/Sydney | fields/Sydney | A/Sydney | asis/UTC, session zone left | B/Sydney |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

## Every day from 0001-01-01 to 1600-01-01, binary through go-ora

- SERVER LOCATION=UTC: 584025 days read. The `time.Time`'s own year, month and day differ from Oracle's printed date on 12: 0100-02-29→0100-03-01, 0200-02-29→0200-03-01, 0300-02-29→0300-03-01, 0500-02-29→0500-03-01, 0600-02-29→0600-03-01, 0700-02-29→0700-03-01, 0900-02-29→0900-03-01, 1000-02-29→1000-03-01, 1100-02-29→1100-03-01, 1300-02-29→1300-03-01, 1400-02-29→1400-03-01, 1500-02-29→1500-03-01. The instant, which is what duckdb-go writes, is on another date than Oracle prints on 12 days.
- SERVER LOCATION=Australia/Sydney: 584025 days read. The `time.Time`'s own year, month and day differ from Oracle's printed date on 12: 0100-02-29→0100-03-01, 0200-02-29→0200-03-01, 0300-02-29→0300-03-01, 0500-02-29→0500-03-01, 0600-02-29→0600-03-01, 0700-02-29→0700-03-01, 0900-02-29→0900-03-01, 1000-02-29→1000-03-01, 1100-02-29→1100-03-01, 1300-02-29→1300-03-01, 1400-02-29→1400-03-01, 1500-02-29→1500-03-01. The instant, which is what duckdb-go writes, is on another date than Oracle prints on 584025 days.

## Bytes the character set has no character for

Every byte from 0x80 to 0xFF, stored with `UTL_RAW.CAST_TO_VARCHAR2` in a `WE8MSWIN1252` database: row ID is byte − 0x7F, so 0x81 is ID 2, 0x8D ID 14, 0x8F ID 16, 0x90 ID 17, 0x9D ID 30.

### Table BYTES

Columns: VARCHAR2(10), CHAR(2).

- **extension (today)**: check before writing: none
- **go-ora, dates as they come, no relabel**: check before writing: none
  - 258 cells compared with the extension's, 0 differ.


The extension's `VC` as UTF-8 bytes in hex, by ID (first 40): 1:E282AC 2:C281 3:E2809A 4:C692 5:E2809E 6:E280A6 7:E280A0 8:E280A1 9:CB86 10:E280B0 11:C5A0 12:E280B9 13:C592 14:C28D 15:C5BD 16:C28F 17:C290 18:E28098 19:E28099 20:E2809C 21:E2809D 22:E280A2 23:E28093 24:E28094 25:CB9C 26:E284A2 27:C5A1 28:E280BA 29:C593 30:C29D 31:C5BE 32:C5B8 33:C2A0 34:C2A1 35:C2A2 36:C2A3 37:C2A4 38:C2A5 39:C2A6 40:C2A7

go-ora's `VC` as bytes in hex, by ID (first 40): 1:E282AC 2:C281 3:E2809A 4:C692 5:E2809E 6:E280A6 7:E280A0 8:E280A1 9:CB86 10:E280B0 11:C5A0 12:E280B9 13:C592 14:C28D 15:C5BD 16:C28F 17:C290 18:E28098 19:E28099 20:E2809C 21:E2809D 22:E280A2 23:E28093 24:E28094 25:CB9C 26:E284A2 27:C5A1 28:E280BA 29:C593 30:C29D 31:C5BE 32:C5B8 33:C2A0 34:C2A1 35:C2A2 36:C2A3 37:C2A4 38:C2A5 39:C2A6 40:C2A7

### Table BYTESCL

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **go-ora, dates as they come, no relabel**: check before writing: none

Through go-ora, the CLOB of a byte against the VARCHAR2 of the same byte: 0 of 128 differ.

## A `query` pipeline, column by column

Each column is selected on its own, `SELECT ID, col FROM t`, with no read expression. The extension's side is `QueryColumns` and `StageQuery`; go-ora's is `ColumnTypes` and the values as the driver gives them. "Same values" casts go-ora's value to the extension's DuckDB type and compares, before any relabel.

| column | Oracle type | extension: DuckDB type | target today | go-ora: type name and sizes | go-ora: Go type | same values |
|---|---|---|---|---|---|---|
| VC_B | VARCHAR2(20 BYTE) | VARCHAR | nvarchar(4000) |  length 20 | string | yes (12) |
| VC_C | VARCHAR2(5 CHAR) | VARCHAR | nvarchar(4000) |  length 5 | string | yes (12) |
| VC_4K | VARCHAR2(4000 BYTE) | VARCHAR | nvarchar(4000) |  length 4000 | string | yes (12) |
| NVC | NVARCHAR2(10) | VARCHAR | nvarchar(4000) |  length 10 | string | yes (12) |
| CH | CHAR(10 BYTE) | VARCHAR | nvarchar(4000) |  length 10 | string | yes (12) |
| CH_C | CHAR(5 CHAR) | VARCHAR | nvarchar(4000) |  length 5 | string | yes (12) |
| NCH | NCHAR(5) | VARCHAR | nvarchar(4000) |  length 5 | string | yes (12) |
| CL | CLOB | fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE |  |  | string |  |
| NCL | NCLOB | VARCHAR | nvarchar(4000) |  | string | yes (12) |
| XML | XMLTYPE | fails: Not implemented Error: Oracle column "XML" cannot be read: Oracle type 109 has no mapping in this version |  | fails: no parameter coder registered for name XMLTYPE |  |  |
| JS | JSON | JSON | nvarchar(max) |  | *types.Json | NO: 12 of 12 differ |
| I10 | NUMBER(10) | BIGINT | bigint |  precision 10 scale 0 | string | yes (12) |
| I18 | NUMBER(18) | BIGINT | bigint |  precision 18 scale 0 | string | yes (12) |
| I19 | NUMBER(19) | DECIMAL(19,0) | decimal(19,0) |  precision 19 scale 0 | string | yes (12) |
| I38 | NUMBER(38) | DECIMAL(38,0) | decimal(38,0) |  precision 38 scale 0 | string | yes (12) |
| INTG | INTEGER | DECIMAL(38,0) | decimal(38,0) |  precision 38 scale 0 | string | yes (12) |
| N9_2 | NUMBER(9,2) | DECIMAL(9,2) | decimal(9,2) |  precision 9 scale 2 | string | yes (12) |
| N38_38 | NUMBER(38,38) | DECIMAL(38,38) | decimal(38,38) |  precision 38 scale 38 | string | yes (12) |
| N3_5 | NUMBER(3,5) | DECIMAL(5,5) | decimal(5,5) |  precision 3 scale 5 | string | yes (12) |
| NNEG | NUMBER(10,-2) | BIGINT | bigint |  precision 10 scale 254 | string | yes (12) |
| NNEG_W | NUMBER(20,-2) | DECIMAL(22,0) | decimal(22,0) |  precision 20 scale 254 | string | yes (12) |
| NSTAR | NUMBER(*,3) | DECIMAL(38,3) | decimal(38,3) |  precision 38 scale 3 | string | yes (12) |
| N | NUMBER | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (12) |
| BF | BINARY_FLOAT | FLOAT | real |  | float32 | yes (12) |
| BD | BINARY_DOUBLE | DOUBLE | float |  | float64 | yes (12) |
| D | DATE | TIMESTAMP | datetime2(6) |  | time.Time | NO: 2 of 12 differ |
| T0 | TIMESTAMP(0) | TIMESTAMP | datetime2(6) |  | time.Time | NO: 1 of 12 differ |
| T3 | TIMESTAMP(3) | TIMESTAMP | datetime2(6) |  | time.Time | NO: 1 of 12 differ |
| T6 | TIMESTAMP(6) | TIMESTAMP | datetime2(6) |  | time.Time | NO: 3 of 12 differ |
| T7 | TIMESTAMP(7) | fails: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |  |  | time.Time |  |
| T9 | TIMESTAMP(9) | fails: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999999 is outside the nanosecond range DuckDB can represent |  |  | time.Time |  |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | TIMESTAMP WITH TIME ZONE | datetimeoffset(6) |  | time.Time | NO: 3 of 12 differ |
| TL0 | TIMESTAMP(0) WITH LOCAL TIME ZONE | TIMESTAMP WITH TIME ZONE | datetimeoffset(6) |  | time.Time | yes (12) |
| TL7 | TIMESTAMP(7) WITH LOCAL TIME ZONE | fails: Conversion Error: Oracle column "TL7" carries sub-microsecond precision its declared scale 7 does not allow |  |  | time.Time |  |
| TL9 | TIMESTAMP(9) WITH LOCAL TIME ZONE | fails: Conversion Error: Oracle column "TL9" carries sub-microsecond precision its declared scale 9 does not allow |  |  | time.Time |  |
| BL | BLOB | BLOB | varbinary(max) |  | []uint8 | NO: 9 of 12 differ |
| R | RAW(16) | BLOB | varbinary(max) |  | []uint8 | NO: 10 of 12 differ |
| RID | ROWID | VARCHAR | nvarchar(4000) |  | string | NO: 1 of 12 differ |
| B | BOOLEAN | BOOLEAN | bit |  | bool | yes (12) |
| F | FLOAT | VARCHAR | nvarchar(4000) |  precision 38 scale 255 | string | NO: 1 of 10 differ |
| F10 | FLOAT(10) | VARCHAR | nvarchar(4000) |  precision 4 scale 255 | string | NO: 1 of 10 differ |
| F126 | FLOAT(126) | VARCHAR | nvarchar(4000) |  precision 38 scale 255 | string | NO: 1 of 10 differ |
| TZ | TIMESTAMP(6) WITH TIME ZONE | VARCHAR | nvarchar(4000) |  | time.Time | NO: 5 of 6 differ |
| TZR | TIMESTAMP(6) WITH TIME ZONE | fails: Not implemented Error: oracle_query could not convert an Oracle value: Oracle named time-zone regions are not supported |  |  | time.Time |  |
| TZ9 | TIMESTAMP(9) WITH TIME ZONE | VARCHAR | nvarchar(4000) |  | time.Time | NO: 1 of 6 differ |
| TZ0 | TIMESTAMP(0) WITH TIME ZONE | VARCHAR | nvarchar(4000) |  | time.Time | NO: 1 of 6 differ |
| IYM | INTERVAL YEAR TO MONTH | INTERVAL | refused |  | time.Time | cast to INTERVAL fails: Conversion Error: Unimplemented type for cast (TIMESTAMP -> INTERVAL) when casting from source column IYM |
| IDS | INTERVAL DAY TO SECOND | INTERVAL | refused |  | time.Time | cast to INTERVAL fails: Conversion Error: Unimplemented type for cast (TIMESTAMP -> INTERVAL) when casting from source column IDS |
| URID | UROWID | VARCHAR | nvarchar(4000) |  | string | NO: 1 of 6 differ |
| N5_NEG1 | NUMBER(5,-1) | BIGINT | bigint |  precision 5 scale 255 | string | yes (6) |
| F15 | FLOAT(15) | VARCHAR | nvarchar(4000) |  precision 5 scale 255 | string | yes (6) |
| L | LONG | VARCHAR | nvarchar(4000) |  | string | yes (3) |
| LR | LONG RAW | BLOB | varbinary(max) |  | []uint8 | NO: 1 of 3 differ |
| COUNT(*) | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| SUM(I10) | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| AVG(N9_2) | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| 1/3 | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| 2/3 | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| CAST(D AS TIMESTAMP WITH TIME ZONE) | expression | VARCHAR | nvarchar(4000) |  | time.Time | NO: 1 of 1 differ |
| SYSDATE | expression | TIMESTAMP | datetime2(6) |  | time.Time | yes (1) |
| TO_CHAR(D, 'YYYY') | expression | VARCHAR | nvarchar(4000) |  length 4 | string | yes (1) |
| D - 1 | expression | TIMESTAMP | datetime2(6) |  | time.Time | yes (1) |
| I10 + 0.5 | expression | DECIMAL(38,10) | decimal(38,10) |  precision 38 scale 255 | string | yes (1) |
| CAST(I10 AS NUMBER(12,2)) | expression | DECIMAL(12,2) | decimal(12,2) |  precision 12 scale 2 | string | yes (1) |
| TO_BINARY_DOUBLE(I10) | expression | DOUBLE | float |  | float64 | yes (1) |
| SYSTIMESTAMP | expression | VARCHAR | nvarchar(4000) |  | time.Time | NO: 1 of 1 differ |

Values, as text, for the differing cells and for the types whose text matters:

| column | ID | extension | go-ora |
|---|---|---|---|
| JS | 1 | `{"a":1,"b":[1,2.5,"é"]}` | `&{{[255 74 90 1 97 38 2 0 4 0 …` (179 bytes, sha 040aad9da6a4f4d4) |
| JS | 2 | `[]` | `&{{[255 74 90 1 32 6 0 0 0 0 2…` (80 bytes, sha 854f3fb24c8dbd47) |
| JS | 3 | `{"big":12345678901234567890.123}` | `&{{[255 74 90 1 33 6 1 0 4 0 2…` (154 bytes, sha e5174465808ee01f) |
| JS | 4 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3acbb0 <nil>}}` |
| JS | 5 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3acc60 <nil>}}` |
| JS | 6 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3acd10 <nil>}}` |
| JS | 7 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3ace70 <nil>}}` |
| JS | 8 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3acf20 <nil>}}` |
| JS | 9 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3acfd0 <nil>}}` |
| JS | 10 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3ad080 <nil>}}` |
| JS | 11 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3ad130 <nil>}}` |
| JS | 12 | NULL | `&{{[] 0} 0x63c4740 [] {0x18f4f3ad1e0 <nil>}}` |
| JS (value) | 1 | `{"a":1,"b":[1,2.5,"é"]}` | `&{{[255 74 90 1 97 38 2 0 4 0 …` (179 bytes, sha 040aad9da6a4f4d4) |
| JS (value) | 2 | `[]` | `&{{[255 74 90 1 32 6 0 0 0 0 2…` (80 bytes, sha 854f3fb24c8dbd47) |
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
| TL7 (value) | 1 | `-` | `2020-06-15 01:02:03.1234567 +00:00 UTC (location UTC)` |
| TL7 (value) | 2 | `-` | `9999-12-31 23:59:59.9999999 +00:00 UTC (location UTC)` |
| TL9 (value) | 1 | `-` | `2020-06-15 01:02:03.123456789 +00:00 UTC (location UTC)` |
| TL9 (value) | 2 | `-` | `9999-12-31 23:59:59.999999999 +00:00 UTC (location UTC)` |
| BL | 4 | NULL | (empty) |
| BL | 5 | NULL | (empty) |
| BL | 6 | NULL | (empty) |
| BL | 7 | NULL | (empty) |
| BL | 8 | NULL | (empty) |
| BL | 9 | NULL | (empty) |
| BL | 10 | NULL | (empty) |
| BL | 11 | NULL | (empty) |
| BL | 12 | NULL | (empty) |
| R | 3 | NULL | (empty) |
| R | 4 | NULL | (empty) |
| R | 5 | NULL | (empty) |
| R | 6 | NULL | (empty) |
| R | 7 | NULL | (empty) |
| R | 8 | NULL | (empty) |
| R | 9 | NULL | (empty) |
| R | 10 | NULL | (empty) |
| R | 11 | NULL | (empty) |
| R | 12 | NULL | (empty) |
| RID | 12 | NULL | `AAAAAAAAAAAAAAAAAA` |
| RID (value) | 1 | `AAASG+AAAAAAAMOAAA` | `AAASG+AAAAAAAMOAAA` |
| RID (value) | 2 | `AAASG+AAAAAAAMPAAA` | `AAASG+AAAAAAAMPAAA` |
| B (value) | 1 | `true` | `true` |
| B (value) | 2 | `false` | `false` |
| F | 4 | `0.0000000000000000000000000000…` (132 bytes, sha b189107733bae8c3) | `0` |
| F (value) | 1 | `1.5` | `1.5` |
| F (value) | 2 | `0.33333333333333333333333333333333333333` | `0.33333333333333333333333333333333333333` |
| F10 | 4 | `0.0000000000000000000000000000…` (132 bytes, sha b189107733bae8c3) | `0` |
| F10 (value) | 1 | `1.5` | `1.5` |
| F10 (value) | 2 | `0.3333` | `0.3333` |
| F126 | 4 | `0.0000000000000000000000000000…` (132 bytes, sha b189107733bae8c3) | `0` |
| F126 (value) | 1 | `1.5` | `1.5` |
| F126 (value) | 2 | `0.33333333333333333333333333333333333333` | `0.33333333333333333333333333333333333333` |
| TZ | 1 | `2020-01-02 03:04:05.123456000+05:00` | `2020-01-01 22:04:05.123456` |
| TZ | 2 | `2020-01-02 03:04:05-08:00` | `2020-01-02 11:04:05` |
| TZ | 3 | `1000-01-01 00:00:00+00:00` | `1000-01-01 00:00:00` |
| TZ | 4 | `2020-01-02 03:04:05+00:00` | `2020-01-02 03:04:05` |
| TZ | 5 | `2020-01-02 03:04:05.500000000-03:30` | `2020-01-02 06:34:05.5` |
| TZ (value) | 1 | `2020-01-02 03:04:05.123456000+05:00` | `2020-01-02 03:04:05.123456 +05:00 +05:00 (location +05:00)` |
| TZ (value) | 2 | `2020-01-02 03:04:05-08:00` | `2020-01-02 03:04:05 -08:00 -08:00 (location -08:00)` |
| TZR (value) | 1 | `-` | `2020-06-15 12:00:00 +01:00 BST (location Europe/London)` |
| TZ9 | 1 | `2020-01-02 03:04:05.123456789+05:30` | `2020-01-01 21:34:05.123456` |
| TZ9 (value) | 1 | `2020-01-02 03:04:05.123456789+05:30` | `2020-01-02 03:04:05.123456789 +05:30 +05:30 (location +05:30)` |
| TZ0 | 1 | `2020-01-02 03:04:05+05:00` | `2020-01-01 22:04:05` |
| TZ0 (value) | 1 | `2020-01-02 03:04:05+05:00` | `2020-01-02 03:04:05 +05:00 +05:00 (location +05:00)` |
| IYM (value) | 1 | `1 year 2 months` | `0001-01-31 00:00:00 +00:00 UTC (location UTC)` |
| IYM (value) | 2 | `-3 years -11 months` | `0017-04-30 00:00:00 +00:00 UTC (location UTC)` |
| IDS (value) | 1 | `1 day 02:03:04.567891` | `0001-01-31 00:00:00 +00:00 UTC (location UTC)` |
| IDS (value) | 2 | `-1 day -00:00:00.000001` | `-0002-11-30 00:00:00 +00:00 UTC (location UTC)` |
| URID | 6 | NULL | (empty) |
| URID (value) | 1 | `AAASIAAAAAAAAt9AAA` | `AAASIAAAAAAAAt9AAA` |
| URID (value) | 2 | `AAASIAAAAAAAAt9AAB` | `AAASIAAAAAAAAt9AAB` |
| F15 (value) | 1 | `1.5` | `1.5` |
| F15 (value) | 2 | `0.33333` | `0.33333` |
| LR | 3 | NULL | (empty) |
| COUNT(*) (value) | 1 | `4.0000000000` | `4` |
| SUM(I10) (value) | 1 | `1.0000000000` | `1` |
| AVG(N9_2) (value) | 1 | `0.0000000000` | `0` |
| 1/3 (value) | 1 | `0.3333333333` | `0.3333333333333333333333333333333333333333` |
| 2/3 (value) | 1 | `0.6666666667` | `0.6666666666666666666666666666666666666667` |
| CAST(D AS TIMESTAMP WITH TIME ZONE) | 1 | `2020-02-29 12:34:56+00:00` | `2020-02-29 12:34:56` |
| CAST(D AS TIMESTAMP WITH TIME ZONE) (value) | 1 | `2020-02-29 12:34:56+00:00` | `2020-02-29 12:34:56 +00:00 UTC (location UTC)` |
| SYSDATE (value) | 1 | `2026-12-20 09:44:45` | `2026-12-20 09:44:45 +00:00 UTC (location UTC)` |
| TO_CHAR(D, 'YYYY') (value) | 1 | `2020` | `2020` |
| D - 1 (value) | 1 | `2020-02-28 12:34:56` | `2020-02-28 12:34:56 +00:00 UTC (location UTC)` |
| I10 + 0.5 (value) | 1 | `9999999999.5000000000` | `9999999999.5` |
| CAST(I10 AS NUMBER(12,2)) (value) | 1 | `9999999999.00` | `9999999999` |
| TO_BINARY_DOUBLE(I10) (value) | 1 | `9999999999.0` | `9.999999999e+09` |
| SYSTIMESTAMP | 1 | `2026-12-20 09:44:46.053483000+00:00` | `2026-12-20 09:44:46.087588` |
| SYSTIMESTAMP (value) | 1 | `2026-12-20 09:44:46.053483000+00:00` | `2026-12-20 09:44:46.087588 +00:00 UTC (location UTC)` |

## Added for v3

A row with values (ID 1), a row of NULLs (ID 2) and a row with an empty BLOB (ID 3), each value as the driver gives it (`%#v`):

- as they are:

| ID | RID | URID | R | BL |
|---|---|---|---|---|
| "1" | "AAAACVAAAAAAAShAAA" | "AAAACVAAAAAAAShAAA" | []byte{0x0, 0xff} | []byte{0x0} |
| "2" | "AAAAAAAAAAAAAAAAAA" | "" | []byte(nil) | []byte(nil) |
| "3" | "AAAAAAAAAAAAAAAAAA" | "" | []byte(nil) | []byte(nil) |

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
| "2" | "AAAAAAAAAAAAAAAAAA" | "1" | "" | "1" | []byte(nil) | "1" | []byte(nil) | "1" |
| "3" | "AAAAAAAAAAAAAAAAAA" | "1" | "" | "1" | []byte(nil) | "1" | []byte(nil) | "0" |

Column metadata for the date types, `DatabaseTypeName`, `Length`, `DecimalSize`, `ScanType`:

| column | name | length, ok | precision, scale, ok | scan type |
|---|---|---|---|---|
| D |  | 0 false | 0 0 false | time.Time |
| T0 |  | 0 false | 0 0 false | time.Time |
| T3 |  | 0 false | 0 0 false | time.Time |
| T9 |  | 0 false | 0 0 false | time.Time |
| TZ3 |  | 0 false | 0 0 false | time.Time |
| TL9 |  | 0 false | 0 0 false | time.Time |
| CL |  | 0 false | 0 0 false | nil |
| NCL |  | 0 false | 0 0 false | nil |
| CH |  | 7 true | 0 0 false | string |
| NCH |  | 7 true | 0 0 false | string |

