# Write probe

DuckDB 2.0.1, mssql v0.3.0, oracle_scanner 0.9.0

SQL Server: Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64) 

## Whole table, one statement

| CREATE TABLE AS from the staged rows | result |
|---|---|
| every row | failed, a table with 0 rows is left behind: Invalid Input Error: MSSQL: a date / timestamp value dated 4714-11-25 (BC) is outside SQL Server's range (0001-01-01 to 9999-12-31) and cannot be sent: the wire would turn it into another date (column D) |
| rows that arrive on or after 0001-01-01 | succeeded, 20 rows |

Column types the successful CTAS created:

| column | type | fractional digits |
|---|---|---|
| ID | bigint | 0 |
| D | datetime2 | 6 |
| TS | datetime2 | 6 |

## Value by value into a designed table: as read

Each cell is one single-row `INSERT` of `TS` into a column of that type; the cell shows what SQL Server then holds.

| id | Oracle TIMESTAMP says | DuckDB reads | date | datetime2(6) | datetime | smalldatetime |
|---|---|---|---|---|---|---|
| 1 | -4712-01-01 00:00:00.000000 | 4714-11-25 (BC) 00:00:00 | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending |
| 2 | -0001-12-31 00:00:00.000000 | 0002-12-29 (BC) 00:00:00 | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending |
| 3 | 0001-01-01 00:00:00.000000 | 0001-12-30 (BC) 00:00:00 | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending |
| 4 | 0001-01-02 00:00:00.000000 | 0001-12-31 (BC) 00:00:00 | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending |
| 5 | 0001-01-03 00:00:00.000000 | 0001-01-01 00:00:00 | 0001-01-01 | 0001-01-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 6 | 0001-01-01 13:14:15.000000 | 0001-12-30 (BC) 13:14:15 | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending | refused by the extension before sending |
| 7 | 0001-12-31 00:00:00.000000 | 0001-12-29 00:00:00 | 0001-12-29 | 0001-12-29 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 8 | 0100-02-29 00:00:00.000000 | 0100-02-27 00:00:00 | 0100-02-27 | 0100-02-27 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 9 | 0100-03-01 00:00:00.000000 | 0100-02-28 00:00:00 | 0100-02-28 | 0100-02-28 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 10 | 0200-03-01 00:00:00.000000 | 0200-03-01 00:00:00 | 0200-03-01 | 0200-03-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 11 | 0300-03-01 00:00:00.000000 | 0300-03-02 00:00:00 | 0300-03-02 | 0300-03-02 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 12 | 1000-01-01 00:00:00.000000 | 1000-01-06 00:00:00 | 1000-01-06 | 1000-01-06 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 13 | 1500-03-01 00:00:00.000000 | 1500-03-11 00:00:00 | 1500-03-11 | 1500-03-11 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 14 | 1582-10-04 23:59:59.999999 | 1582-10-14 23:59:59.999999 | 1582-10-14 | 1582-10-14 23:59:59.999999 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 15 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 16 | 1582-10-16 00:00:00.000000 | 1582-10-16 00:00:00 | 1582-10-16 | 1582-10-16 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 17 | 1752-12-31 00:00:00.000000 | 1752-12-31 00:00:00 | 1752-12-31 | 1752-12-31 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 18 | 1753-01-01 00:00:00.000000 | 1753-01-01 00:00:00 | 1753-01-01 | 1753-01-01 00:00:00.000000 | 1753-01-01 00:00:00.000 | refused by SQL Server (error 242, out of range) |
| 19 | 1900-01-01 00:00:00.000000 | 1900-01-01 00:00:00 | 1900-01-01 | 1900-01-01 00:00:00.000000 | 1900-01-01 00:00:00.000 | 1900-01-01 00:00:00.000 |
| 20 | 1900-03-01 00:00:00.000000 | 1900-03-01 00:00:00 | 1900-03-01 | 1900-03-01 00:00:00.000000 | 1900-03-01 00:00:00.000 | 1900-03-01 00:00:00.000 |
| 21 | 2026-12-17 13:14:15.000000 | 2026-12-17 13:14:15 | 2026-12-17 | 2026-12-17 13:14:15.000000 | 2026-12-17 13:14:15.000 | 2026-12-17 13:14:00.000 |
| 22 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.999999 | 9999-12-31 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.997 | refused by SQL Server (error 242, out of range) |
| 23 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 24 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 25 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |

## Value by value into a designed table: label recovered

Each cell is one single-row `INSERT` of `oracle_label_ts(TS)` into a column of that type; the cell shows what SQL Server then holds.

| id | Oracle TIMESTAMP says | DuckDB reads | date | datetime2(6) | datetime | smalldatetime |
|---|---|---|---|---|---|---|
| 1 | -4712-01-01 00:00:00.000000 | 4714-11-25 (BC) 00:00:00 | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) |
| 2 | -0001-12-31 00:00:00.000000 | 0002-12-29 (BC) 00:00:00 | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) |
| 3 | 0001-01-01 00:00:00.000000 | 0001-12-30 (BC) 00:00:00 | 0001-01-01 | 0001-01-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 4 | 0001-01-02 00:00:00.000000 | 0001-12-31 (BC) 00:00:00 | 0001-01-02 | 0001-01-02 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 5 | 0001-01-03 00:00:00.000000 | 0001-01-01 00:00:00 | 0001-01-03 | 0001-01-03 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 6 | 0001-01-01 13:14:15.000000 | 0001-12-30 (BC) 13:14:15 | 0001-01-01 | 0001-01-01 13:14:15.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 7 | 0001-12-31 00:00:00.000000 | 0001-12-29 00:00:00 | 0001-12-31 | 0001-12-31 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 8 | 0100-02-29 00:00:00.000000 | 0100-02-27 00:00:00 | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) | no value to send (macro returned NULL) |
| 9 | 0100-03-01 00:00:00.000000 | 0100-02-28 00:00:00 | 0100-03-01 | 0100-03-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 10 | 0200-03-01 00:00:00.000000 | 0200-03-01 00:00:00 | 0200-03-01 | 0200-03-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 11 | 0300-03-01 00:00:00.000000 | 0300-03-02 00:00:00 | 0300-03-01 | 0300-03-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 12 | 1000-01-01 00:00:00.000000 | 1000-01-06 00:00:00 | 1000-01-01 | 1000-01-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 13 | 1500-03-01 00:00:00.000000 | 1500-03-11 00:00:00 | 1500-03-01 | 1500-03-01 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 14 | 1582-10-04 23:59:59.999999 | 1582-10-14 23:59:59.999999 | 1582-10-04 | 1582-10-04 23:59:59.999999 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 15 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 16 | 1582-10-16 00:00:00.000000 | 1582-10-16 00:00:00 | 1582-10-16 | 1582-10-16 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 17 | 1752-12-31 00:00:00.000000 | 1752-12-31 00:00:00 | 1752-12-31 | 1752-12-31 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 18 | 1753-01-01 00:00:00.000000 | 1753-01-01 00:00:00 | 1753-01-01 | 1753-01-01 00:00:00.000000 | 1753-01-01 00:00:00.000 | refused by SQL Server (error 242, out of range) |
| 19 | 1900-01-01 00:00:00.000000 | 1900-01-01 00:00:00 | 1900-01-01 | 1900-01-01 00:00:00.000000 | 1900-01-01 00:00:00.000 | 1900-01-01 00:00:00.000 |
| 20 | 1900-03-01 00:00:00.000000 | 1900-03-01 00:00:00 | 1900-03-01 | 1900-03-01 00:00:00.000000 | 1900-03-01 00:00:00.000 | 1900-03-01 00:00:00.000 |
| 21 | 2026-12-17 13:14:15.000000 | 2026-12-17 13:14:15 | 2026-12-17 | 2026-12-17 13:14:15.000000 | 2026-12-17 13:14:15.000 | 2026-12-17 13:14:00.000 |
| 22 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.999999 | 9999-12-31 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.997 | refused by SQL Server (error 242, out of range) |
| 23 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 24 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |
| 25 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | 1582-10-15 | 1582-10-15 00:00:00.000000 | refused by SQL Server (error 242, out of range) | refused by SQL Server (error 242, out of range) |

## One out-of-range value in a multi-row insert

| batch (good rows sent first) | result | rows that landed |
|---|---|---|
| datetime2(6), rows from Oracle 0001-01-01 on (ids 3-22) | refused by the extension before sending | 0 |
| datetime, rows from Oracle 1500-03-01 on (ids 13-22) | refused by SQL Server (error 242, out of range) | 0 |
