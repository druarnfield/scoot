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

## Metadata and derived target

`sys.columns` type text is built from `sys.types.name`, `max_length`, `precision` and `scale`. `sp_describe_first_result_set` was run through `mssql_scan` for `SELECT * FROM` the table. The target is the decided mapping applied to the `sys.columns` type, with no collation.

| column | sys.columns | collation | sp_describe type | sp_describe collation | DuckDB reads | target |
|---|---|---|---|---|---|---|
| c_bit | bit | NULL | bit | NULL | BOOLEAN | bit |
| c_tinyint | tinyint | NULL | tinyint | NULL | UTINYINT | tinyint |
| c_smallint | smallint | NULL | smallint | NULL | SMALLINT | smallint |
| c_int | int | NULL | int | NULL | INTEGER | int |
| c_bigint | bigint | NULL | bigint | NULL | BIGINT | bigint |
| c_dec38 | decimal(38,0) | NULL | decimal(38,0) | NULL | DECIMAL(38,0) | decimal(38,0) |
| c_dec38_38 | decimal(38,38) | NULL | decimal(38,38) | NULL | DECIMAL(38,38) | decimal(38,38) |
| c_num18_4 | numeric(18,4) | NULL | numeric(18,4) | NULL | DECIMAL(18,4) | numeric(18,4) |
| c_money | money | NULL | money | NULL | DECIMAL(19,4) | money |
| c_smallmoney | smallmoney | NULL | smallmoney | NULL | DECIMAL(10,4) | smallmoney |
| c_real | real | NULL | real | NULL | FLOAT | real |
| c_float | float | NULL | float | NULL | DOUBLE | float |
| c_date | date | NULL | date | NULL | DATE | date |
| c_time7 | time(7) | NULL | time(7) | NULL | TIME | time(7) |
| c_time0 | time(0) | NULL | time(0) | NULL | TIME | time(0) |
| c_datetime | datetime | NULL | datetime | NULL | TIMESTAMP | datetime |
| c_smalldatetime | smalldatetime | NULL | smalldatetime | NULL | TIMESTAMP | smalldatetime |
| c_dt2_7 | datetime2(7) | NULL | datetime2(7) | NULL | TIMESTAMP_NS | datetime2(7) |
| c_dt2_0 | datetime2(0) | NULL | datetime2(0) | NULL | TIMESTAMP_S | datetime2(0) |
| c_dt2_3 | datetime2(3) | NULL | datetime2(3) | NULL | TIMESTAMP_MS | datetime2(3) |
| c_dt2_6 | datetime2(6) | NULL | datetime2(6) | NULL | TIMESTAMP | datetime2(6) |
| c_dto | datetimeoffset(7) | NULL | datetimeoffset(7) | NULL | TIMESTAMP WITH TIME ZONE | datetimeoffset(7) |
| c_char | char(10) | SQL_Latin1_General_CP1_CI_AS | char(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_VARCHAR(10) | char(10) |
| c_varchar | varchar(10) | SQL_Latin1_General_CP1_CI_AS | varchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_VARCHAR(10) | varchar(10) |
| c_varchar_gr | varchar(10) | Greek_CI_AS | varchar(10) | Greek_CI_AS | MSSQL_VARCHAR(10) | varchar(10) |
| c_varchar_utf8 | varchar(10) | Latin1_General_100_CI_AS_SC_UTF8 | varchar(10) | Latin1_General_100_CI_AS_SC_UTF8 | MSSQL_VARCHAR(10) | varchar(10) |
| c_varchar_max | varchar(max) | SQL_Latin1_General_CP1_CI_AS | varchar(max) | SQL_Latin1_General_CP1_CI_AS | VARCHAR | varchar(max) |
| c_nchar | nchar(10) | SQL_Latin1_General_CP1_CI_AS | nchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_NVARCHAR(10) | nchar(10) |
| c_nvarchar | nvarchar(10) | SQL_Latin1_General_CP1_CI_AS | nvarchar(10) | SQL_Latin1_General_CP1_CI_AS | MSSQL_NVARCHAR(10) | nvarchar(10) |
| c_nvarchar_max | nvarchar(max) | SQL_Latin1_General_CP1_CI_AS | nvarchar(max) | SQL_Latin1_General_CP1_CI_AS | VARCHAR | nvarchar(max) |
| c_text | text | SQL_Latin1_General_CP1_CI_AS | text | SQL_Latin1_General_CP1_CI_AS | VARCHAR | varchar(max) |
| c_ntext | ntext | SQL_Latin1_General_CP1_CI_AS | ntext | SQL_Latin1_General_CP1_CI_AS | VARCHAR | nvarchar(max) |
| c_image | image | NULL | image | NULL | BLOB | varbinary(max) |
| c_xml | xml | NULL | xml | NULL | VARCHAR | nvarchar(max) |
| c_binary | binary(8) | NULL | binary(8) | NULL | BLOB | binary(8) |
| c_varbinary | varbinary(16) | NULL | varbinary(16) | NULL | BLOB | varbinary(16) |
| c_varbinary_max | varbinary(max) | NULL | varbinary(max) | NULL | BLOB | varbinary(max) |
| c_guid | uniqueidentifier | NULL | uniqueidentifier | NULL | UUID | uniqueidentifier |
| c_rowversion | timestamp | NULL | timestamp | NULL | BLOB | binary(8) |

A query with computed columns, described the same way:

`SELECT c_int + 1 AS expr_int, CAST(c_varchar AS nvarchar(3)) AS expr_nv, c_dec38_38 * 2 AS expr_dec, SYSDATETIMEOFFSET() AS expr_dto, NULL AS expr_null FROM scoot_spike.rt_ms_src`

| column | system_type_name | is_nullable |
|---|---|---|
| expr_int | int | True |
| expr_nv | nvarchar(3) | True |
| expr_dec | decimal(38,36) | True |
| expr_dto | datetimeoffset(7) | False |
| expr_null | int | True |

## Round trip

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.08 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bulk | loaded | 1500 | 5.54 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |
| bcp | loaded | 1500 | 6.52 | c_dt2_7, c_dto, c_time7, c_varchar_gr, c_varchar_utf8 |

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
| c_dt2_7 | datetime2(7) | hex | 2 | 500 | 500 |  |
| c_dt2_0 | datetime2(0) | hex | - | - | - |  |
| c_dt2_3 | datetime2(3) | hex | - | - | - |  |
| c_dt2_6 | datetime2(6) | hex | - | - | - |  |
| c_dto | datetimeoffset(7) | hex | 3 | 750 | 750 |  |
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
| stmt | c_dt2_7 | 1 | NULL | 070000000000000000 | NULL |
| stmt | c_dt2_7 | 2 | NULL | 07FFBF692AC9DAB937 | NULL |
| stmt | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| stmt | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| stmt | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| stmt | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| stmt | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| stmt | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| stmt | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |
| bulk | c_dt2_7 | 1 | NULL | 070000000000000000 | NULL |
| bulk | c_dt2_7 | 2 | NULL | 07FFBF692AC9DAB937 | NULL |
| bulk | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| bulk | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| bulk | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| bulk | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| bulk | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| bulk | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| bulk | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |
| bcp | c_dt2_7 | 1 | NULL | 070000000000000000 | NULL |
| bcp | c_dt2_7 | 2 | NULL | 07FFBF692AC9DAB937 | NULL |
| bcp | c_dto | 1 | 2020-01-01 16:30:00.123456+10 | 07877A8F7B3690400B4A01 | 07807A8F7B3690400B0000 |
| bcp | c_dto | 2 | 10000-01-01 09:59:59.999999+10 | 07FFBF692AC9DAB9370000 | 07F6BF692AC9DAB9370000 |
| bcp | c_dto | 4 | 2020-06-16 02:00:00+10 | 070080461C8636410B20FE | 070080461C8636410B0000 |
| bcp | c_time7 | 1 | 23:59:59.999999 | 07FFBF692AC9 | 07F6BF692AC9 |
| bcp | c_time7 | 3 | 12:34:56.123456 | 0787EE977669 | 0780EE977669 |
| bcp | c_varchar_gr | 1 | Ωμέγα | E4C888F9EA59845638D90FD76F582E452F79B73C94C6A889EF9C3FD38451C963 | 17F4C0854190FDF77CBB1650959CAB1D1FBB0ED241792740FCE7CCD580AE33F2 |
| bcp | c_varchar_utf8 | 2 | 😀 | 81C96284B596ED3155A3F0F11DA0DD13494DC91618323A3BFF4C9701229015CC | 5BF24EE4FE4F60DFE8F06CCF7EB26AAFA7D182D8A583A5F5220A6AA98E7655ED |

The mismatching columns as SQL Server prints them (`CONVERT(nvarchar(80), x, 121)` for dates and times, plain `CONVERT` otherwise), source then the bulk target:

| column | row | source | target |
|---|---|---|---|
| c_dt2_7 | 1 | 0001-01-01 00:00:00.0000000 | NULL |
| c_dt2_7 | 2 | 9999-12-31 23:59:59.9999999 | NULL |
| c_dto | 1 | 2020-01-01 12:00:00.1234567 +05:30 | 2020-01-01 06:30:00.1234560 +00:00 |
| c_dto | 2 | 9999-12-31 23:59:59.9999999 +00:00 | 9999-12-31 23:59:59.9999990 +00:00 |
| c_dto | 4 | 2020-06-15 08:00:00.0000000 -08:00 | 2020-06-15 16:00:00.0000000 +00:00 |
| c_time7 | 1 | 23:59:59.9999999 | 23:59:59.9999990 |
| c_time7 | 3 | 12:34:56.1234567 | 12:34:56.1234560 |
| c_varchar_gr | 1 | Ωμέγα | Oµ??a |
| c_varchar_utf8 | 2 | 😀 | ?? |

## The non-Unicode string columns again, with the source collation carried

Same probe rows; each target column declared `COLLATE <the source column's collation>`.

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.24 | none |
| bulk | loaded | 1500 | 3.49 | none |
| bcp | loaded | 1500 | 3.39 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| c_char | char(10) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_varchar | varchar(10) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_varchar_gr | varchar(10) COLLATE Greek_CI_AS | utf16-sha | - | - | - |  |
| c_varchar_utf8 | varchar(10) COLLATE Latin1_General_100_CI_AS_SC_UTF8 | utf16-sha | - | - | - |  |
| c_varchar_max | varchar(max) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |
| c_text | varchar(max) COLLATE SQL_Latin1_General_CP1_CI_AS | utf16-sha | - | - | - |  |

## `datetime2(7)` outside 1677 to 2262

Rows 1 and 2 of `c_dt2_7` hold `0001-01-01 00:00:00` and `9999-12-31 23:59:59.9999999`.

| how it was read | DuckDB type | rows 1, 2, 3 |
|---|---|---|
| attached table | TIMESTAMP_NS | None; None; 2020-01-01 00:00:00.0000001 |
| mssql_scan, bare column | TIMESTAMP | 0001-01-01 00:00:00; 9999-12-31 23:59:59.999999; 2020-01-01 00:00:00 |
| mssql_scan, CAST(c_dt2_7 AS datetime2(6)) | TIMESTAMP | 0001-01-01 00:00:00; 9999-12-31 23:59:59.999999; 2020-01-01 00:00:00 |
| attached table, datetimeoffset(7) | TIMESTAMP WITH TIME ZONE | 2020-01-01 16:30:00.123456+10; 10000-01-01 09:59:59.999999+10; 0001-01-01 10:12:08+10:12:08 |

## Types the mapping refuses

| type | DuckDB type from the attached catalog | reading the column |
|---|---|---|
| sql_variant | VARCHAR | reads as `1` |
| hierarchyid | VARCHAR | reads as `/` |
| geography | GEOMETRY | reads as `POINT (2 1)` |
| geometry | GEOMETRY | reads as `POINT (1 2)` |
