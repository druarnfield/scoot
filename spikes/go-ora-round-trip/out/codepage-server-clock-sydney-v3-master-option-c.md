# go-ora against oracle_scanner: codepage-server-clock-sydney-v3-master-option-c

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
| SYSTIMESTAMP offset (the server's clock) | +11:00 |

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

