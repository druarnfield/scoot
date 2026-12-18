# Checks

DuckDB 2.0.1, mssql v0.3.0. Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64).

## A bad value on each write path

Target: `CREATE TABLE scoot_spike.rt_checks ( id int NOT NULL, nn int NOT NULL, nv nvarchar(5) NULL, v varchar(5) NULL, v8 varchar(5) COLLATE Latin1_General_100_CI_AS_SC_UTF8 NULL, vb varbinary(4) NULL)`. Each case sends good rows with one bad row last: 10 rows by `INSERT` (sent as statements), 1,500 rows by `INSERT` (sent as a bulk load), 1,500 rows by `COPY (FORMAT 'bcp', CREATE_TABLE false)`. `stored` is what SQL Server then holds in the bad row.

| case | statements (10 rows) | bulk INSERT (1,500 rows) | COPY bcp (1,500 rows) |
|---|---|---|---|
| NULL into NOT NULL int | error: IO Error: INSERT failed at statement 0 (rows 0-9): [515] Cannot insert the value NULL into…; 0 rows | error: IO Error: INSERT via BCP failed at batch 1 of a writer (1500 row(s) in it): MSSQL: BCP fai…; 0 rows | error: Invalid Input Error: MSSQL: BCP failed: Cannot insert the value NULL into column 'nn', tab…; 0 rows |
| 6 characters into nvarchar(5) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `abcde` | loaded; 1500 rows; stored `abcde` |
| 5 emoji (5 code points, 10 UTF-16 units) into nvarchar(5) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `😀😀` | loaded; 1500 rows; stored `😀😀` |
| 3 emoji (6 UTF-16 units) into nvarchar(5) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `😀😀` | loaded; 1500 rows; stored `😀😀` |
| 6 characters into varchar(5) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `abcde` | loaded; 1500 rows; stored `abcde` |
| 5 é into varchar(5), code page 1252 (5 bytes) | loaded; 10 rows; stored `ééééé` | loaded; 1500 rows; stored `ééééé` | loaded; 1500 rows; stored `ééééé` |
| 5 € into varchar(5), code page 1252 (5 bytes) | loaded; 10 rows; stored `€€€€€` | loaded; 1500 rows; stored `€€€€€` | loaded; 1500 rows; stored `€€€€€` |
| Ω (not in code page 1252) into varchar(5) | loaded; 10 rows; stored `O` | loaded; 1500 rows; stored `O` | loaded; 1500 rows; stored `O` |
| 3 é into UTF-8 varchar(5) (6 bytes) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `éé` | loaded; 1500 rows; stored `éé` |
| 5 bytes into varbinary(4) | error: IO Error: INSERT failed at statement 0 (rows 0-9): [2628] String or binary data would be t…; 0 rows | loaded; 1500 rows; stored `01020304` | loaded; 1500 rows; stored `01020304` |

## Measuring a string the way SQL Server counts it

`nvarchar(n)` counts UTF-16 code units; DuckDB's `length` counts code points. A check before writing has to count code units, and for a code-page `varchar(n)`, bytes in that code page.

| value | length (code points) | strlen (UTF-8 bytes) | UTF-16 code units |
|---|---|---|---|
| abcde | 5 | 5 | 5 |
| ééééé | 5 | 10 | 5 |
| 😀😀😀 | 3 | 12 | 6 |
| a😀 | 2 | 5 | 3 |
| Ω€ | 2 | 5 | 2 |

UTF-16 code units in DuckDB: `length(s) + length(regexp_replace(s, '[^\x{10000}-\x{10FFFF}]', '', 'g'))`.


## Loading into a non-unique clustered index

`k` takes 10 values, so every key value repeats. Checked: row count, distinct ids, sum of ids.

| path | rows | target | outcome | seconds | rows in target | all rows exact |
|---|---|---|---|---|---|---|
| stmt | 900 | heap | loaded | 0.27 | 900 | yes |
| stmt | 900 | clustered (k), non-unique | loaded | 0.23 | 900 | yes |
| bulk | 50000 | heap | loaded | 0.14 | 50000 | yes |
| bulk | 50000 | clustered (k), non-unique | loaded | 0.39 | 50000 | yes |
| bcp | 50000 | heap | loaded | 0.28 | 50000 | yes |
| bcp | 50000 | clustered (k), non-unique | loaded | 0.61 | 50000 | yes |
