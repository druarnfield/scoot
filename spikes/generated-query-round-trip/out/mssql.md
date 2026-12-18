# SQL Server types

DuckDB 2.0.1, mssql v0.3.0. Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64).

Database default collation: `SQL_Latin1_General_CP1_CI_AS`.

## Probe values

| column | source type | rows 1 to 5 (row 6 is all NULL except rowversion) |
|---|---|---|
| c_bit | bit | 0; 1 |
| c_tinyint | tinyint | 0; 255 |
| c_smallint | smallint | -32768; 32767 |
| c_int | int | -2147483648; 2147483647 |
| c_bigint | bigint | -9223372036854775808; 9223372036854775807 |
| c_dec38 | decimal(38,0) | -99999999999999999999999999999999999999; 99999999999999999999999999999999999999 |
| c_dec38_38 | decimal(38,38) | 0.99999999999999999999999999999999999999; -0.00000000000000000000000000000000000001 |
| c_num18_4 | numeric(18,4) | -99999999999999.9999; 0.0001 |
| c_money | money | -922337203685477.5808; 922337203685477.5807; 0.0001 |
| c_smallmoney | smallmoney | -214748.3648; 214748.3647 |
| c_real | real | CAST(3.4028235E38 AS real); CAST(1.17549435E-38 AS real); CAST(1.1 AS real); CAST(-1.5 AS real) |
| c_float | float | 1.7976931348623157E308; 2.2250738585072014E-308; 0.1; -1.0E-300 |
| c_date | date | '0001-01-01'; '9999-12-31'; '1582-10-04' |
| c_time7 | time(7) | '23:59:59.9999999'; '00:00:00'; '12:34:56.1234567' |
| c_time0 | time(0) | '23:59:59' |
| c_datetime | datetime | '1753-01-01 00:00:00'; '9999-12-31 23:59:59.997'; '2020-01-01 00:00:00.003'; '2020-01-01 00:00:00.007' |
| c_smalldatetime | smalldatetime | '1900-01-01 00:00'; '2079-06-06 23:59' |
| c_dt2_7 | datetime2(7) | '0001-01-01 00:00:00'; '9999-12-31 23:59:59.9999999'; '2020-01-01 00:00:00.0000001'; '2020-01-01 00:00:00.1234567' |
| c_dt2_0 | datetime2(0) | '0001-01-01 00:00:00'; '9999-12-31 23:59:59' |
| c_dt2_3 | datetime2(3) | '0001-01-01 00:00:00'; '9999-12-31 23:59:59.999' |
| c_dt2_6 | datetime2(6) | '0001-01-01 00:00:00'; '9999-12-31 23:59:59.999999' |
| c_dto | datetimeoffset(7) | '2020-01-01 12:00:00.1234567 +05:30'; '9999-12-31 23:59:59.9999999 +00:00'; '0001-01-01 00:00:00 +00:00'; '2020-06-15 08:00:00 -08:00' |
| c_char | char(10) | 'a'; 'café'; 'abcdefghij' |
| c_varchar | varchar(10) | 'café €'; 'abcdefghij'; ' sp ' |
| c_varchar_gr | varchar(10) COLLATE Greek_CI_AS | N'Ωμέγα'; 'abc' |
| c_varchar_utf8 | varchar(10) COLLATE Latin1_General_100_CI_AS_SC_UTF8 | N'é€'; N'😀' |
| c_varchar_max | varchar(max) | REPLICATE(CAST('café ' AS varchar(max)), 4000); 'x' |
| c_nchar | nchar(10) | N'Ω'; N'Ωé€😀' |
| c_nvarchar | nvarchar(10) | N'Ωé€😀'; N'abcdefghij' |
| c_nvarchar_max | nvarchar(max) | REPLICATE(CAST(N'Ωé€😀 ' AS nvarchar(max)), 4000); N'' |
| c_text | text | 'café text'; REPLICATE(CAST('t' AS varchar(max)), 9000) |
| c_ntext | ntext | N'Ω ntext 😀' |
| c_image | image | 0xDEADBEEF; CAST(REPLICATE(CAST(0xAB AS varbinary(max)), 9000… |
| c_xml | xml | N'<a x="1">é &amp; €</a>'; N'<r><b/>  <c>1</c></r>' |
| c_binary | binary(8) | 0x0001; 0xFFFFFFFFFFFFFFFF |
| c_varbinary | varbinary(16) | 0x00112233445566778899AABBCCDDEEFF; 0x; 0x00 |
| c_varbinary_max | varbinary(max) | CAST(REPLICATE(CAST(0x0102 AS varbinary(max)), 20… |
| c_guid | uniqueidentifier | '6F9619FF-8B86-D011-B42D-00C04FC964FF'; '00000000-0000-0000-0000-000000000000' |
| c_rowversion | rowversion | set by the server |

## Every column as it is

The decided form is a SELECT naming every column, each as it is, through `mssql_scan`. Staging it:

**It fails:** `Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in segment statistics update`

Each non-Unicode string column on its own, as it is. `staged` is a `CREATE TEMP TABLE AS` in DuckDB. `written straight through` is `INSERT INTO` a SQL Server table of the column's own type and collation, selecting from `mssql_scan` with no staging, then compared with the source row by row (hash of the UTF-16 text).

| column | type | collation | staged | written straight through |
|---|---|---|---|---|
| c_char | char(10) | SQL_Latin1_General_CP1_CI_AS | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected… | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in value construction |
| c_varchar | varchar(10) | SQL_Latin1_General_CP1_CI_AS | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected… | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in value construction |
| c_varchar_gr | varchar(10) | Greek_CI_AS | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected… | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in value construction |
| c_varchar_utf8 | varchar(10) | Latin1_General_100_CI_AS_SC_UTF8 | ok | exact |
| c_varchar_max | varchar(max) | SQL_Latin1_General_CP1_CI_AS | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected… | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in value construction |
| c_text | text | SQL_Latin1_General_CP1_CI_AS | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected… | error: Invalid Input Error: Invalid unicode (byte sequence mismatch) detected in value construction |

The error above comes from DuckDB finding bytes that are not UTF-8. A code-page value whose bytes are also valid UTF-8 raises nothing. Three `varchar(20)` values in a CP1252 column, staged and written to `nvarchar(20)`:

| read | source → target |
|---|---|
| as it is | row 1: `Ã©` → `é` **wrong**; row 2: `â‚¬ 5` → `€ 5` **wrong**; row 3: `plain` → `plain` |
| `CAST(v AS nvarchar(20))` | row 1: `Ã©` → `Ã©`; row 2: `â‚¬ 5` → `â‚¬ 5`; row 3: `plain` → `plain` |

## The generated SELECT used below

The same SELECT with every `char`, `varchar` and `text` column cast to its Unicode counterpart on the server:

```sql
SELECT [ID],
       [c_bit],
       [c_tinyint],
       [c_smallint],
       [c_int],
       [c_bigint],
       [c_dec38],
       [c_dec38_38],
       [c_num18_4],
       [c_money],
       [c_smallmoney],
       [c_real],
       [c_float],
       [c_date],
       [c_time7],
       [c_time0],
       [c_datetime],
       [c_smalldatetime],
       [c_dt2_7],
       [c_dt2_0],
       [c_dt2_3],
       [c_dt2_6],
       [c_dto],
       CAST([c_char] AS nchar(10)) AS [c_char],
       CAST([c_varchar] AS nvarchar(10)) AS [c_varchar],
       CAST([c_varchar_gr] AS nvarchar(10)) AS [c_varchar_gr],
       CAST([c_varchar_utf8] AS nvarchar(10)) AS [c_varchar_utf8],
       CAST([c_varchar_max] AS nvarchar(max)) AS [c_varchar_max],
       [c_nchar],
       [c_nvarchar],
       [c_nvarchar_max],
       CAST([c_text] AS nvarchar(max)) AS [c_text],
       [c_ntext],
       [c_image],
       [c_xml],
       [c_binary],
       [c_varbinary],
       [c_varbinary_max],
       [c_guid],
       [c_rowversion]
FROM [scoot_spike].[rt_ms_src]
```

## Metadata and derived target

| column | sys.columns | collation | DuckDB type, catalog | DuckDB type, generated query | target |
|---|---|---|---|---|---|
| c_bit | bit | NULL | BOOLEAN | BOOLEAN | bit |
| c_tinyint | tinyint | NULL | UTINYINT | UTINYINT | tinyint |
| c_smallint | smallint | NULL | SMALLINT | SMALLINT | smallint |
| c_int | int | NULL | INTEGER | INTEGER | int |
| c_bigint | bigint | NULL | BIGINT | BIGINT | bigint |
| c_dec38 | decimal(38,0) | NULL | DECIMAL(38,0) | DECIMAL(38,0) | decimal(38,0) |
| c_dec38_38 | decimal(38,38) | NULL | DECIMAL(38,38) | DECIMAL(38,38) | decimal(38,38) |
| c_num18_4 | numeric(18,4) | NULL | DECIMAL(18,4) | DECIMAL(18,4) | numeric(18,4) |
| c_money | money | NULL | DECIMAL(19,4) | DECIMAL(19,4) | money |
| c_smallmoney | smallmoney | NULL | DECIMAL(10,4) | DECIMAL(10,4) | smallmoney |
| c_real | real | NULL | FLOAT | FLOAT | real |
| c_float | float | NULL | DOUBLE | DOUBLE | float |
| c_date | date | NULL | DATE | DATE | date |
| c_time7 | time(7) | NULL | TIME | TIME | time(7) |
| c_time0 | time(0) | NULL | TIME | TIME | time(0) |
| c_datetime | datetime | NULL | TIMESTAMP | TIMESTAMP | datetime |
| c_smalldatetime | smalldatetime | NULL | TIMESTAMP | TIMESTAMP | smalldatetime |
| c_dt2_7 | datetime2(7) | NULL | TIMESTAMP_NS | TIMESTAMP | datetime2(7) |
| c_dt2_0 | datetime2(0) | NULL | TIMESTAMP_S | TIMESTAMP | datetime2(0) |
| c_dt2_3 | datetime2(3) | NULL | TIMESTAMP_MS | TIMESTAMP | datetime2(3) |
| c_dt2_6 | datetime2(6) | NULL | TIMESTAMP | TIMESTAMP | datetime2(6) |
| c_dto | datetimeoffset(7) | NULL | TIMESTAMP WITH TIME ZONE | TIMESTAMP WITH TIME ZONE | datetimeoffset(7) |
| c_char | char(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_VARCHAR(10) | MSSQL_NVARCHAR(10) | char(10) |
| c_varchar | varchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_VARCHAR(10) | MSSQL_NVARCHAR(10) | varchar(10) |
| c_varchar_gr | varchar(10) | Greek_CI_AS | MSSQL_VARCHAR(10) | MSSQL_NVARCHAR(10) | varchar(10) |
| c_varchar_utf8 | varchar(10) | Latin1_General_100_CI_AS_SC_UTF8 | MSSQL_VARCHAR(10) | MSSQL_NVARCHAR(10) | varchar(10) |
| c_varchar_max | varchar(max) | SQL_Latin1_General_CP1_CI_AS | VARCHAR | VARCHAR | varchar(max) |
| c_nchar | nchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_NVARCHAR(10) | MSSQL_NVARCHAR(10) | nchar(10) |
| c_nvarchar | nvarchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_NVARCHAR(10) | MSSQL_NVARCHAR(10) | nvarchar(10) |
| c_nvarchar_max | nvarchar(max) | SQL_Latin1_General_CP1_CI_AS | VARCHAR | VARCHAR | nvarchar(max) |
| c_text | text | SQL_Latin1_General_CP1_CI_AS | VARCHAR | VARCHAR | varchar(max) |
| c_ntext | ntext | SQL_Latin1_General_CP1_CI_AS | VARCHAR | VARCHAR | nvarchar(max) |
| c_image | image | NULL | BLOB | BLOB | varbinary(max) |
| c_xml | xml | NULL | VARCHAR | VARCHAR | nvarchar(max) |
| c_binary | binary(8) | NULL | BLOB | BLOB | binary(8) |
| c_varbinary | varbinary(16) | NULL | BLOB | BLOB | varbinary(16) |
| c_varbinary_max | varbinary(max) | NULL | BLOB | BLOB | varbinary(max) |
| c_guid | uniqueidentifier | NULL | UUID | UUID | uniqueidentifier |
| c_rowversion | timestamp | NULL | BLOB | BLOB | binary(8) |

## Staged values that differ between the two forms

Every staged cell cast to text in DuckDB, catalog read against generated query.

| column | row | staged from catalog | staged from generated query |
|---|---|---|---|
| c_dt2_7 | 1 | NULL | 0001-01-01 00:00:00 |
| c_dt2_7 | 2 | NULL | 9999-12-31 23:59:59.999999 |
| c_dt2_7 | 3 | 2020-01-01 00:00:00.0000001 | 2020-01-01 00:00:00 |
| c_dt2_7 | 4 | 2020-01-01 00:00:00.1234567 | 2020-01-01 00:00:00.123456 |

## Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | failed: Conversion Error: Could not convert Timestamp to higher precision. | 0 | 0.00 | none |
| bulk | failed: Conversion Error: Could not convert Timestamp to higher precision. when casting from source column c_dt2_7 | 0 | 0.00 | none |
| bcp | loaded | 1500 | 4.43 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| c_bit | bit | hex | - | - | - |  |
| c_tinyint | tinyint | hex | - | - | - |  |
| c_smallint | smallint | hex | - | - | - |  |
| c_int | int | hex | - | - | - |  |
| c_bigint | bigint | hex | - | - | - |  |
| c_dec38 | decimal(38,0) | hex | - | - | - |  |
| c_dec38_38 | decimal(38,38) | hex | - | - | - |  |
| c_num18_4 | numeric(18,4) | hex | - | - | - |  |
| c_money | money | hex | - | - | - |  |
| c_smallmoney | smallmoney | hex | - | - | - |  |
| c_real | real | hex | - | - | - |  |
| c_float | float | hex | - | - | - |  |
| c_date | date | hex | - | - | - |  |
| c_time7 | time(7) | hex | - | - | 500 |  |
| c_time0 | time(0) | hex | - | - | - |  |
| c_datetime | datetime | hex | - | - | - |  |
| c_smalldatetime | smalldatetime | hex | - | - | - |  |
| c_dt2_7 | datetime2(7) | hex | - | - | 750 |  |
| c_dt2_0 | datetime2(0) | hex | - | - | - |  |
| c_dt2_3 | datetime2(3) | hex | - | - | - |  |
| c_dt2_6 | datetime2(6) | hex | - | - | - |  |
| c_dto | datetimeoffset(7) | hex | - | - | 750 | refused since 'What a SQL Server datetimeoffset lands as'; kept for comparison |
| c_char | char(10) | utf16-sha | - | - | - |  |
| c_varchar | varchar(10) | utf16-sha | - | - | - |  |
| c_varchar_gr | varchar(10) | utf16-sha | - | - | 250 |  |
| c_varchar_utf8 | varchar(10) | utf16-sha | - | - | 250 |  |
| c_varchar_max | varchar(max) | utf16-sha | - | - | - |  |
| c_nchar | nchar(10) | utf16-sha | - | - | - |  |
| c_nvarchar | nvarchar(10) | utf16-sha | - | - | - |  |
| c_nvarchar_max | nvarchar(max) | utf16-sha | - | - | - |  |
| c_text | varchar(max) | utf16-sha | - | - | - |  |
| c_ntext | nvarchar(max) | utf16-sha | - | - | - |  |
| c_image | varbinary(max) | hex | - | - | - |  |
| c_xml | nvarchar(max) | utf16-sha | - | - | - |  |
| c_binary | binary(8) | hex | - | - | - |  |
| c_varbinary | varbinary(16) | hex | - | - | - |  |
| c_varbinary_max | varbinary(max) | hex | - | - | - |  |
| c_guid | uniqueidentifier | hex | - | - | - |  |
| c_rowversion | binary(8) | hex | - | - | - |  |

Mismatches, one line per path, column and probe row (copies of a row behave alike):

| path | column | row | DuckDB staged | source server says | target server says |
|---|---|---|---|---|---|
| bcp | c_dt2_7 | 2 | 9999-12-31 23:59:59.999999 | 07FFBF692AC9DAB937 | 07F6BF692AC9DAB937 |
| bcp | c_dt2_7 | 3 | 2020-01-01 00:00:00 | 07010000000090400B | 07000000000090400B |
| bcp | c_dt2_7 | 4 | 2020-01-01 00:00:00.123456 | 0787D612000090400B | 0780D612000090400B |
| bcp | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| bcp | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| bcp | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| bcp | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| bcp | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| bcp | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| bcp | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |

## Round trip through the catalog, same run

| path | outcome | rows in target | columns with a mismatch |
|---|---|---|---|
| stmt | loaded | 6 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bulk | loaded | 1500 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bcp | loaded | 1500 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |

## Cells that land differently

Paths where a load failed are left out of the cell comparison:

| path | catalog load | query load |
|---|---|---|
| stmt | loaded | failed: Conversion Error: Could not convert Timestamp to higher precision. |
| bulk | loaded | failed: Conversion Error: Could not convert Timestamp to higher precision. when casting from source column c_dt2_7 |

| path | column | row | source server says | target after catalog read | target after generated query |
|---|---|---|---|---|---|
| bcp | c_dt2_7 | 1 | 070000000000000000 | NULL | = source |
| bcp | c_dt2_7 | 2 | 07FFBF692AC9DAB937 | NULL | 07F6BF692AC9DAB937 |
| bcp | c_dt2_7 | 3 | 07010000000090400B | = source | 07000000000090400B |
| bcp | c_dt2_7 | 4 | 0787D612000090400B | = source | 0780D612000090400B |

## Which column fails a load

For each path that failed, the load repeated once per column with that column left out.

| path | column left out | its target type | result |
|---|---|---|---|
| stmt | c_dt2_7 | datetime2(7) | loads without it (6 rows) |
| bulk | c_dt2_7 | datetime2(7) | loads without it (1500 rows) |

## Again, with `datetime2(6)` in place of `datetime2(7)`

Same staged rows; only the declared precision of the `datetime2(7)` target columns changes.

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.08 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bulk | loaded | 1500 | 4.13 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bcp | loaded | 1500 | 4.59 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| c_bit | bit | hex | - | - | - |  |
| c_tinyint | tinyint | hex | - | - | - |  |
| c_smallint | smallint | hex | - | - | - |  |
| c_int | int | hex | - | - | - |  |
| c_bigint | bigint | hex | - | - | - |  |
| c_dec38 | decimal(38,0) | hex | - | - | - |  |
| c_dec38_38 | decimal(38,38) | hex | - | - | - |  |
| c_num18_4 | numeric(18,4) | hex | - | - | - |  |
| c_money | money | hex | - | - | - |  |
| c_smallmoney | smallmoney | hex | - | - | - |  |
| c_real | real | hex | - | - | - |  |
| c_float | float | hex | - | - | - |  |
| c_date | date | hex | - | - | - |  |
| c_time7 | time(7) | hex | 2 | 500 | 500 |  |
| c_time0 | time(0) | hex | - | - | - |  |
| c_datetime | datetime | hex | - | - | - |  |
| c_smalldatetime | smalldatetime | hex | - | - | - |  |
| c_dt2_7 | datetime2(6) | ts | 3 | 750 | 750 | compared as `CONVERT(varchar(40), x, 121)` text |
| c_dt2_0 | datetime2(0) | hex | - | - | - |  |
| c_dt2_3 | datetime2(3) | hex | - | - | - |  |
| c_dt2_6 | datetime2(6) | hex | - | - | - |  |
| c_dto | datetimeoffset(7) | hex | 3 | 750 | 750 | refused since 'What a SQL Server datetimeoffset lands as'; kept for comparison |
| c_char | char(10) | utf16-sha | - | - | - |  |
| c_varchar | varchar(10) | utf16-sha | - | - | - |  |
| c_varchar_gr | varchar(10) | utf16-sha | 1 | 250 | 250 |  |
| c_varchar_utf8 | varchar(10) | utf16-sha | 1 | 250 | 250 |  |
| c_varchar_max | varchar(max) | utf16-sha | - | - | - |  |
| c_nchar | nchar(10) | utf16-sha | - | - | - |  |
| c_nvarchar | nvarchar(10) | utf16-sha | - | - | - |  |
| c_nvarchar_max | nvarchar(max) | utf16-sha | - | - | - |  |
| c_text | varchar(max) | utf16-sha | - | - | - |  |
| c_ntext | nvarchar(max) | utf16-sha | - | - | - |  |
| c_image | varbinary(max) | hex | - | - | - |  |
| c_xml | nvarchar(max) | utf16-sha | - | - | - |  |
| c_binary | binary(8) | hex | - | - | - |  |
| c_varbinary | varbinary(16) | hex | - | - | - |  |
| c_varbinary_max | varbinary(max) | hex | - | - | - |  |
| c_guid | uniqueidentifier | hex | - | - | - |  |
| c_rowversion | binary(8) | hex | - | - | - |  |

Mismatches, one line per path, column and probe row (copies of a row behave alike):

| path | column | row | DuckDB staged | source server says | target server says |
|---|---|---|---|---|---|
| stmt | c_dt2_7 | 2 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.9999999 | 9999-12-31 23:59:59.999999 |
| stmt | c_dt2_7 | 3 | 2020-01-01 00:00:00 | 2020-01-01 00:00:00.0000001 | 2020-01-01 00:00:00.000000 |
| stmt | c_dt2_7 | 4 | 2020-01-01 00:00:00.123456 | 2020-01-01 00:00:00.1234567 | 2020-01-01 00:00:00.123456 |
| stmt | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| stmt | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| stmt | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| stmt | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| stmt | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| stmt | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| stmt | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |
| bulk | c_dt2_7 | 2 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.9999999 | 9999-12-31 23:59:59.999999 |
| bulk | c_dt2_7 | 3 | 2020-01-01 00:00:00 | 2020-01-01 00:00:00.0000001 | 2020-01-01 00:00:00.000000 |
| bulk | c_dt2_7 | 4 | 2020-01-01 00:00:00.123456 | 2020-01-01 00:00:00.1234567 | 2020-01-01 00:00:00.123456 |
| bulk | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| bulk | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| bulk | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| bulk | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| bulk | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| bulk | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| bulk | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |
| bcp | c_dt2_7 | 2 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.9999999 | 9999-12-31 23:59:59.999999 |
| bcp | c_dt2_7 | 3 | 2020-01-01 00:00:00 | 2020-01-01 00:00:00.0000001 | 2020-01-01 00:00:00.000000 |
| bcp | c_dt2_7 | 4 | 2020-01-01 00:00:00.123456 | 2020-01-01 00:00:00.1234567 | 2020-01-01 00:00:00.123456 |
| bcp | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| bcp | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| bcp | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| bcp | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| bcp | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| bcp | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| bcp | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |

## Writing a microsecond timestamp into a 7-digit column

Through `mssql_scan`, `datetime2(7)` arrives as a DuckDB `TIMESTAMP` (microseconds) with its full range. Each value below is written from DuckDB, as the DuckDB type shown, into a one-column table of the target type. `stmt` is an `INSERT` of one row, `bulk` an `INSERT` of 1,500 copies, `bcp` a `COPY` of 1,500 copies.

| DuckDB value | target column | stmt | bulk | bcp |
|---|---|---|---|---|
| `TIMESTAMP '0001-01-01 00:00:00'` | datetime2(7) | error: Conversion Error: Could not convert Timestamp to higher precision. | error: Conversion Error: Could not convert Timestamp to higher precision. | 0001-01-01 00:00:00.0000000 |
| `TIMESTAMP '0001-01-01 00:00:00'` | datetime2(6) | 0001-01-01 00:00:00.000000 | 0001-01-01 00:00:00.000000 | 0001-01-01 00:00:00.000000 |
| `TIMESTAMP '0001-01-01 00:00:00'` | datetime2(0) | 0001-01-01 00:00:00 | 0001-01-01 00:00:00 | 0001-01-01 00:00:00 |
| `TIMESTAMP '9999-12-31 23:59:59.999999'` | datetime2(7) | error: Conversion Error: Could not convert Timestamp to higher precision. | error: Conversion Error: Could not convert Timestamp to higher precision. | 9999-12-31 23:59:59.9999990 |
| `TIMESTAMP '9999-12-31 23:59:59.999999'` | datetime2(6) | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.999999 |
| `TIMESTAMP '1677-09-21 00:00:00'` | datetime2(7) | error: Conversion Error: Could not convert Timestamp to higher precision. | error: Conversion Error: Could not convert Timestamp to higher precision. | 1677-09-21 00:00:00.0000000 |
| `TIMESTAMP '2262-04-12 00:00:00'` | datetime2(7) | error: Conversion Error: Could not convert Timestamp to higher precision. | error: Conversion Error: Could not convert Timestamp to higher precision. | 2262-04-12 00:00:00.0000000 |
| `TIMESTAMP '2020-01-01 00:00:00.123456'` | datetime2(7) | 2020-01-01 00:00:00.1234560 | 2020-01-01 00:00:00.1234560 | 2020-01-01 00:00:00.1234560 |
| `'0001-01-01 00:00:00'::VARCHAR` | datetime2(7) | error: Conversion Error: Could not convert string '0001-01-01 00:00:00' to INT64 | error: Conversion Error: Could not convert string '0001-01-01 00:00:00' to INT64 | error: Invalid Input Error: MSSQL COPY: Column 'v' type mismatch: the target column cannot take V… |
| `TIMESTAMPTZ '0001-01-01 00:00:00+00'` | datetimeoffset(7) | 0001-01-01 00:00:00.0000000 +00:00 | 0001-01-01 00:00:00.0000000 +00:00 | 0001-01-01 00:00:00.0000000 +00:00 |
| `TIMESTAMPTZ '0001-01-01 00:00:00+00'` | datetimeoffset(6) | 0001-01-01 00:00:00.000000 +00:00 | 0001-01-01 00:00:00.000000 +00:00 | 0001-01-01 00:00:00.000000 +00:00 |
| `TIMESTAMPTZ '9999-12-31 23:59:59.999999+00'` | datetimeoffset(7) | 9999-12-31 23:59:59.9999990 +00:00 | 9999-12-31 23:59:59.9999990 +00:00 | 9999-12-31 23:59:59.9999990 +00:00 |
| `TIMESTAMPTZ '9999-12-31 23:59:59.999999+00'` | datetimeoffset(6) | 9999-12-31 23:59:59.999999 +00:00 | 9999-12-31 23:59:59.999999 +00:00 | 9999-12-31 23:59:59.999999 +00:00 |
| `TIME '23:59:59.999999'` | time(7) | 23:59:59.9999990 | 23:59:59.9999990 | 23:59:59.9999990 |

## The non-Unicode string columns again, with the source collation carried

Same probe rows, read through the generated query; each target column declared `COLLATE <the source column's collation>`.

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.02 | none |
| bulk | loaded | 1500 | 1.03 | none |
| bcp | loaded | 1500 | 1.24 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| c_char | char(10) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_varchar | varchar(10) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_varchar_gr | varchar(10) COLLATE Greek_CI_AS | utf16-sha | - | - | - |  |
| c_varchar_utf8 | varchar(10) COLLATE Latin1_General_100_CI_AS_SC_UTF8 | utf16-sha | - | - | - |  |
| c_varchar_max | varchar(max) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_text | varchar(max) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
