# go-ora against oracle_scanner: codepage-v3.0.1-no-json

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

## Tables, read as a `table` pipeline reads them

Each table is read with the generated SELECT through `oracle_query`, staged and put through the check before writing (which relabels the dates), and read through go-ora with `SERVER LOCATION=UTC`, each column cast in DuckDB to the type the extension staged it as, and put through the same check. `XMLTYPE` is read through `XMLSERIALIZE` on both; `JSON` is read as it is by the extension and through `JSON_SERIALIZE(col RETURNING CLOB)` by go-ora.

### Table MAIN

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), CLOB, NCLOB, XMLTYPE, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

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

Columns: VARCHAR2(20 BYTE), VARCHAR2(5 CHAR), VARCHAR2(4000 BYTE), NVARCHAR2(10), CHAR(10 BYTE), CHAR(5 CHAR), NCHAR(5), NCLOB, NUMBER(10), NUMBER(18), NUMBER(19), NUMBER(38), INTEGER, NUMBER(9,2), NUMBER(38,38), NUMBER(3,5), NUMBER(10,-2), NUMBER(20,-2), NUMBER(*,3), NUMBER, BINARY_FLOAT, BINARY_DOUBLE, DATE, TIMESTAMP(0), TIMESTAMP(3), TIMESTAMP(6), TIMESTAMP(7), TIMESTAMP(9), TIMESTAMP(6) WITH LOCAL TIME ZONE, TIMESTAMP(0) WITH LOCAL TIME ZONE, TIMESTAMP(7) WITH LOCAL TIME ZONE, TIMESTAMP(9) WITH LOCAL TIME ZONE, BLOB, RAW(16), ROWID, BOOLEAN.

- **extension (today)**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
- **go-ora, dates as they come, no relabel**: check before writing: BF: range, 3 rows (-inf; inf; nan)<br>BD: range, 3 rows (-inf; inf; nan)
  - 432 cells compared with the extension's, 20 differ.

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
  - 432 cells compared with the extension's, 20 differ.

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

