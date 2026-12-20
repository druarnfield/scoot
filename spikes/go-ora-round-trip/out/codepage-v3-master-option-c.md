# go-ora against oracle_scanner: codepage-v3-master-option-c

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

## Tables, read as a `table` pipeline reads them

Each table is read with the generated SELECT through `oracle_query`, staged and put through the check before writing (which relabels the dates), and read through go-ora with `SERVER LOCATION=UTC`, each column cast in DuckDB to the type the extension staged it as, and put through the same check. `XMLTYPE` is read through `XMLSERIALIZE` on both; `JSON` is read as it is by the extension and through `JSON_SERIALIZE(col RETURNING CLOB)` by go-ora.

### Table MAIN

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), CLOB, NCLOB, XMLTYPE, JSON, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)

### Table FLT

Columns: FLOAT, FLOAT(1), FLOAT(10), FLOAT(38), FLOAT(39), FLOAT(126).

- **extension (today)**: check before writing: none
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none
  - 60 cells compared with the extension's, 0 differ.


### Table EMPTY

Columns: BLOB, CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table MAINNC

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), NCLOB, JSON, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
  - 444 cells compared with the extension's, 20 differ.

| column | ID | extension (today) | go-ora, option C (dates printed from their raw bytes) |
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
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table LRAW

Columns: LONG RAW.

- **extension (today)**: check before writing: none
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none
  - 3 cells compared with the extension's, 1 differ.

| column | ID | extension (today) | go-ora, option C (dates printed from their raw bytes) |
|---|---|---|---|
| LR | 3 | NULL | (empty) |


### Table EMOJI1

Columns: CLOB, NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read returned an odd number of UTF-16 bytes
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table EMOJI2

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table EMOJI3

Columns: NCLOB.

- **extension (today)**: fails: IO Error: oracle_query could not fetch from Oracle: a CLOB read ended on an unpaired UTF-16 surrogate
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table EMOJI4

Columns: CLOB.

- **extension (today)**: fails: Not implemented Error: oracle_query could not fetch from Oracle: LOB prefetch charset is not verified UTF-16BE
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table EMOJI5

Columns: NCLOB.

- **extension (today)**: check before writing: none
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX1

Columns: NUMBER.

- **extension (today)**: check before writing: none
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none
  - 3 cells compared with the extension's, 0 differ.


### Table NUMX2

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10)
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table NUMX3

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" to DECIMAL(38,10)
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

### Table NUMX4

Columns: NUMBER.

- **extension (today)**: fails: Invalid Input Error: Failed to cast value: Could not convert string "9999999999999999999999999999.99999999995" to DECIMAL(38,10)
- **go-ora, option C (dates printed from their raw bytes)**: check before writing: none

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
| MAIN | CL | 2 | 20005, go-ora 20005: same | n/a | n/a | 0 U+FFFD, 0 of U+1F600 |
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

## Dates

Every date is in five columns: `DATE`, `TIMESTAMP(6)`, `TIMESTAMP(9)`, and `TIMESTAMP(6)` and `(9) WITH LOCAL TIME ZONE` stored at +00:00. "Oracle prints" is `TO_CHAR` of the column (of `SYS_EXTRACT_UTC` of it for a local time zone), read as text. A path is right when what it would load is what Oracle prints. `SERVER LOCATION=Australia/Sydney` stands in for a server whose clock is at Sydney time: go-ora uses that option in place of the offset of `SYSTIMESTAMP`.

**This run is option C**: scoot's own coder is registered with `AddParameterCoder` for `DATE` and `TIMESTAMP` result columns and prints each value from Oracle's bytes; a local time zone column is read through `SYS_EXTRACT_UTC`, which makes it a `TIMESTAMP`. The text is parsed as today's `TIMESTAMP(7-9)` is.

Paths: **ext** is today's. The go-ora paths are named `<dates>/<SERVER LOCATION>`: `asis` binary values with no relabel; `asis+relabel` the same with ADR 0003's relabel run on them; `A` every date read as `TO_CHAR` text and parsed as today's `TIMESTAMP(7-9)` is; `B` binary values and a hidden `CASE WHEN col < 1582-10-15 THEN TO_CHAR(col) END` column; `ltzraw` as `asis` with a local time zone column read without `SYS_EXTRACT_UTC`; `fields` as `asis` with each `time.Time` rebuilt from its fields in UTC before staging. `TIMESTAMP(9)` columns are read as text on every path, as today.

### Table DATES

With the session time zone left as go-ora sets it (this machine's offset), `SYS_EXTRACT_UTC(TL)` fails on these rows, read one at a time: 9999-12-31 23:59:59 (ORA-01841: (full) year must be between -4713 and +9999, and not be 0).

The check before writing, per path:

| path | violations |
|---|---|
| ext | none |
| C/UTC | none |
| C/no option | none |
| C/Sydney | none |
| C/UTC, session zone left | FAILS: go-ora read: ORA-01841: (full) year must be between -4713 and +9999, and not be 0 |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, C/UTC, C/no option, C/Sydney.

(none)

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, C/UTC, C/no option, C/Sydney.

(none)

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, C/UTC, C/no option, C/Sydney.

(none)

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, C/UTC, C/no option, C/Sydney.

(none)

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 25 rows in all. Right on every row: ext, C/UTC, C/no option, C/Sydney.

(none)

### Table UNLOADABLE

The check before writing, per path:

| path | violations |
|---|---|
| ext | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-02 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00 +00:00; -0044-03-15 12:00:00 +00:00; -4712-01-02 00:00:00 +00:00; 0100-02-29 00:00:00 +00:00; 0200-02-29 12:34:56 +00:00)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| C/UTC | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| C/no option | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| C/Sydney | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |
| C/UTC, session zone left | D: oracle_date, 15 rows (-0001-12-31 00:00:00; -0044-03-15 12:00:00; -4712-01-01 00:00:00; 0100-02-29 00:00:00; 0200-02-29 12:34:56)<br>T6: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>T9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000)<br>TL9: oracle_date, 15 rows (-0001-12-31 00:00:00.000000000; -0044-03-15 12:00:00.000000000; -4712-01-01 00:00:00.000000000; 0100-02-29 00:00:00.000000000; 0200-02-29 12:34:56.000000000) |

**D `DATE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | C/UTC | C/no option | C/Sydney | C/UTC, session zone left |
|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00 | [check stops the run] [text]  0100-02-29 00:00:00 | [check stops the run] [text]  0100-02-29 00:00:00 | [check stops the run] [text]  0100-02-29 00:00:00 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56 | [check stops the run] [text]  0200-02-29 12:34:56 | [check stops the run] [text]  0200-02-29 12:34:56 | [check stops the run] [text]  0200-02-29 12:34:56 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00 | [check stops the run] [text]  0300-02-29 00:00:00 | [check stops the run] [text]  0300-02-29 00:00:00 | [check stops the run] [text]  0300-02-29 00:00:00 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00 | [check stops the run] [text]  0500-02-29 00:00:00 | [check stops the run] [text]  0500-02-29 00:00:00 | [check stops the run] [text]  0500-02-29 00:00:00 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00 | [check stops the run] [text]  0600-02-29 00:00:00 | [check stops the run] [text]  0600-02-29 00:00:00 | [check stops the run] [text]  0600-02-29 00:00:00 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00 | [check stops the run] [text]  0700-02-29 00:00:00 | [check stops the run] [text]  0700-02-29 00:00:00 | [check stops the run] [text]  0700-02-29 00:00:00 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00 | [check stops the run] [text]  0900-02-29 00:00:00 | [check stops the run] [text]  0900-02-29 00:00:00 | [check stops the run] [text]  0900-02-29 00:00:00 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00 | [check stops the run] [text]  1000-02-29 00:00:00 | [check stops the run] [text]  1000-02-29 00:00:00 | [check stops the run] [text]  1000-02-29 00:00:00 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00 | [check stops the run] [text]  1100-02-29 00:00:00 | [check stops the run] [text]  1100-02-29 00:00:00 | [check stops the run] [text]  1100-02-29 00:00:00 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00 | [check stops the run] [text]  1300-02-29 00:00:00 | [check stops the run] [text]  1300-02-29 00:00:00 | [check stops the run] [text]  1300-02-29 00:00:00 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00 | [check stops the run] [text]  1400-02-29 00:00:00 | [check stops the run] [text]  1400-02-29 00:00:00 | [check stops the run] [text]  1400-02-29 00:00:00 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59 | [check stops the run] [text]  1500-02-29 23:59:59 | [check stops the run] [text]  1500-02-29 23:59:59 | [check stops the run] [text]  1500-02-29 23:59:59 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00 | [check stops the run] [text] -0001-12-31 00:00:00 | [check stops the run] [text] -0001-12-31 00:00:00 | [check stops the run] [text] -0001-12-31 00:00:00 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00 | [check stops the run] [text] -0044-03-15 12:00:00 | [check stops the run] [text] -0044-03-15 12:00:00 | [check stops the run] [text] -0044-03-15 12:00:00 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00 | [check stops the run] [text] -4712-01-01 00:00:00 | [check stops the run] [text] -4712-01-01 00:00:00 | [check stops the run] [text] -4712-01-01 00:00:00 |

**T6 `TIMESTAMP(6)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | C/UTC | C/no option | C/Sydney | C/UTC, session zone left |
|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

**T9 `TIMESTAMP(9)`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | C/UTC | C/no option | C/Sydney | C/UTC, session zone left |
|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

**TL `TIMESTAMP(6) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | C/UTC | C/no option | C/Sydney | C/UTC, session zone left |
|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] 0100-02-27 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] 0200-02-28 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] 0300-03-01 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] 0500-03-02 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] 0600-03-03 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] 0700-03-04 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] 0900-03-05 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] 1000-03-06 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] 1100-03-07 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] 1300-03-08 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] 1400-03-09 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] 1500-03-10 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] -1-12-29 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] -44-03-13 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] -4713-11-25 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

**TL9 `TIMESTAMP(9) WITH LOCAL TIME ZONE`**: rows where a path would not load what Oracle prints (`=` is the same; `[check stops the run]` is a column the check before writing failed, shown as it was staged; `[caught]` a value option B's hidden column caught; `-` a path that failed). 16 rows in all. Right on every row: .

| ID | Oracle prints | ext | C/UTC | C/no option | C/Sydney | C/UTC, session zone left |
|---|---|---|---|---|---|---|
| 1 | 0100-02-29 00:00:00.000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 | [check stops the run] [text]  0100-02-29 00:00:00.000000000 |
| 2 | 0200-02-29 12:34:56.000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 | [check stops the run] [text]  0200-02-29 12:34:56.000000000 |
| 3 | 0300-02-29 00:00:00.000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 | [check stops the run] [text]  0300-02-29 00:00:00.000000000 |
| 4 | 0500-02-29 00:00:00.000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 | [check stops the run] [text]  0500-02-29 00:00:00.000000000 |
| 5 | 0600-02-29 00:00:00.000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 | [check stops the run] [text]  0600-02-29 00:00:00.000000000 |
| 6 | 0700-02-29 00:00:00.000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 | [check stops the run] [text]  0700-02-29 00:00:00.000000000 |
| 7 | 0900-02-29 00:00:00.000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 | [check stops the run] [text]  0900-02-29 00:00:00.000000000 |
| 8 | 1000-02-29 00:00:00.000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 | [check stops the run] [text]  1000-02-29 00:00:00.000000000 |
| 9 | 1100-02-29 00:00:00.000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 | [check stops the run] [text]  1100-02-29 00:00:00.000000000 |
| 10 | 1300-02-29 00:00:00.000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 | [check stops the run] [text]  1300-02-29 00:00:00.000000000 |
| 11 | 1400-02-29 00:00:00.000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 | [check stops the run] [text]  1400-02-29 00:00:00.000000000 |
| 12 | 1500-02-29 23:59:59.000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 | [check stops the run] [text]  1500-02-29 23:59:59.000000000 |
| 13 | -0001-12-31 00:00:00.000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 | [check stops the run] [text] -0001-12-31 00:00:00.000000000 |
| 14 | -0044-03-15 12:00:00.000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 | [check stops the run] [text] -0044-03-15 12:00:00.000000000 |
| 15 | -4712-01-01 00:00:00.000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 | [check stops the run] [text] -4712-01-01 00:00:00.000000000 |

## Every day from 0001-01-01 to 1600-01-01, binary through go-ora

- SERVER LOCATION=UTC: 584025 days read. The `time.Time`'s own year, month and day differ from Oracle's printed date on 0: . The instant, which is what duckdb-go writes, is on another date than Oracle prints on 0 days.
- SERVER LOCATION=Australia/Sydney: 584025 days read. The `time.Time`'s own year, month and day differ from Oracle's printed date on 0: . The instant, which is what duckdb-go writes, is on another date than Oracle prints on 0 days.

