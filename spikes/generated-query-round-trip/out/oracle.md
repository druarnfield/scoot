# Oracle types through the generated query

DuckDB 2.0.1, mssql v0.3.0, oracle_scanner 0.9.0. Oracle AI Database 26ai Free Release 23.26.4.0.0 - Develop, Learn, and Run for Free. Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64).

## Probe values

`RT_ORA` holds the same probe values as the catalog run.

| column | Oracle type | rows 1 to 5 (row 6 is all NULL) |
|---|---|---|
| VC_B | VARCHAR2(20 BYTE) | 'a'; 'é€😀'; RPAD('x', 20, 'x'); ' sp '; 't' \|\| CHR(9) \|\| 'n' \|\| CHR(10) |
| VC_C | VARCHAR2(5 CHAR) | 'ééééé'; '€€€€€'; 'a😀' |
| VC_4K | VARCHAR2(4000 BYTE) | RPAD('x', 4000, 'x'); RPAD('é', 4000, 'é') |
| NVC | NVARCHAR2(10) | N'Ωé€'; RPAD(N'€', 10, N'€'); N'a😀' |
| CH | CHAR(10 BYTE) | 'a'; 'é'; RPAD('x', 10, 'x') |
| CH_C | CHAR(5 CHAR) | '€'; 'abcde' |
| NCH | NCHAR(5) | N'ab'; N'Ωé€€€' |
| CL | CLOB | TO_CLOB('short é'); TO_CLOB('a😀') \|\| RPAD(TO_CLOB('é'), 20000, TO_CLOB('ab€é'))… |
| NCL | NCLOB | TO_NCLOB(N'Ω€'); TO_NCLOB(RPAD(N'Ω', 3000, N'€é')) |
| XML | XMLTYPE | XMLTYPE('<a x="1">é &amp; €</a>'); XMLTYPE('<r><b/>  <c>1</c></r>') |
| JS | JSON | JSON('{"a":1,"b":[1,2.50,"é"]}'); JSON('[]'); JSON('{"big":12345678901234567890.123}') |
| I10 | NUMBER(10) | 9999999999; -9999999999; 0; 1 |
| I18 | NUMBER(18) | 999999999999999999; -999999999999999999 |
| I19 | NUMBER(19) | 9999999999999999999; -9999999999999999999 |
| I38 | NUMBER(38) | 99999999999999999999999999999999999999; -99999999999999999999999999999999999999 |
| INTG | INTEGER | 99999999999999999999999999999999999999; -1; 0 |
| N9_2 | NUMBER(9,2) | 9999999.99; -9999999.99; 0.01; -0.01 |
| N38_38 | NUMBER(38,38) | 0.99999999999999999999999999999999999999; -0.00000000000000000000000000000000000001 |
| NNEG | NUMBER(10,-2) | 999999999900; -123456789012 |
| NSTAR | NUMBER(*,3) | 12345678901234567890123456789012345.678; -0.001 |
| BF | BINARY_FLOAT | 1.1f; 3.40282347E+38f; 1.40129846E-45f; -0f; -1.17549435E-38f |
| BD | BINARY_DOUBLE | 1.1d; 1.7976931348623157E+308d; 4.9E-324d; -0d; 0.1d |
| D | DATE | TO_DATE('2020-02-29 12:34:56', 'YYYY-MM-DD HH24:MI:SS'); TO_DATE('9999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS'); TO_DATE('0001-01-01', 'YYYY-MM-DD'); TO_DATE('1582-10-04 23:59:59', 'YYYY-MM-DD HH24:MI:SS'); TO_DATE('1753-01-01', 'YYYY-MM-DD') |
| T0 | TIMESTAMP(0) | TIMESTAMP '9999-12-31 23:59:59'; TIMESTAMP '2020-01-01 00:00:00' |
| T3 | TIMESTAMP(3) | TIMESTAMP '2020-01-01 12:00:00.999'; TIMESTAMP '1000-01-01 00:00:00.001' |
| T6 | TIMESTAMP(6) | TIMESTAMP '9999-12-31 23:59:59.999999'; TIMESTAMP '0001-01-01 00:00:00.000001'; TIMESTAMP '2020-06-15 01:02:03.123456' |
| T7 | TIMESTAMP(7) | TIMESTAMP '2020-06-15 01:02:03.1234567'; TIMESTAMP '1677-09-22 00:00:00.0000001' |
| T9 | TIMESTAMP(9) | TIMESTAMP '2020-06-15 01:02:03.123456789'; TIMESTAMP '2262-04-10 23:59:59.999999999'; TIMESTAMP '2020-06-15 01:02:03.000000050' |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'; TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'; TIMESTAMP '0001-01-01 00:00:00 +00:00'; TIMESTAMP '1000-01-01 12:00:00 -08:00' |
| BL | BLOB | HEXTORAW('00FF'); TO_BLOB(HEXTORAW(RPAD('DEADBEEF', 4000, '0123456789ABCDEF')…; EMPTY_BLOB() |
| R | RAW(16) | HEXTORAW('00112233445566778899AABBCCDDEEFF'); HEXTORAW('00') |
| RID | ROWID | the row's own ROWID |
| B | BOOLEAN | TRUE; FALSE |

`RT_ORA_WIDE` holds the cells the catalog could not read or read wrongly (the last row is all NULL):

| column | Oracle type | rows |
|---|---|---|
| T7 | TIMESTAMP(7) | TIMESTAMP '9999-12-31 23:59:59.9999999'; TIMESTAMP '0001-01-01 00:00:00.0000001'; TIMESTAMP '1500-03-01 00:00:00.1234567'; TIMESTAMP '1500-02-29 12:00:00.1234567'; TO_TIMESTAMP('-0044-03-15 12:00:00.1234567', 'SYYYY-MM-DD HH24:MI:SS.…; TIMESTAMP '2020-06-15 01:02:03.9999999' |
| T9 | TIMESTAMP(9) | TIMESTAMP '9999-12-31 23:59:59.999999999'; TIMESTAMP '0001-01-01 00:00:00'; TIMESTAMP '1582-10-04 23:59:59.999999999'; TIMESTAMP '0100-02-29 00:00:00.000000001'; TO_TIMESTAMP('-4712-01-01 00:00:00.000000000', 'SYYYY-MM-DD HH24:MI:S…; TIMESTAMP '2020-06-15 01:02:03.999999999' |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'; TIMESTAMP '0001-01-01 00:00:00 +00:00'; TIMESTAMP '1582-10-04 23:59:59 +00:00'; TIMESTAMP '1500-02-29 12:00:00 +00:00'; FROM_TZ(TO_TIMESTAMP('-0044-03-15 12:00:00.000000', 'SYYYY-MM-DD HH24…; TIMESTAMP '2020-01-02 03:04:05.123456 +05:00' |

`RT_ORA_FLT` holds the cells the catalog could not read or read wrongly (the last row is all NULL):

| column | Oracle type | rows |
|---|---|---|
| F | FLOAT | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| F1 | FLOAT(1) | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| F10 | FLOAT(10) | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| F38 | FLOAT(38) | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| F39 | FLOAT(39) | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| F126 | FLOAT(126) | 1.5; 1/3; -1E125; 1E-130; 0.1; 3.14159265358979323846264338327950288; 12345678901234567890123456789 |
| X | XMLTYPE | XMLTYPE('<a x="1">é &amp; €</a>'); XMLTYPE('<r><b/>  <c>1</c></r>') |

## `RT_ORA`

The generated SELECT:

```sql
SELECT "ID",
       "VC_B",
       "VC_C",
       "VC_4K",
       "NVC",
       "CH",
       "CH_C",
       "NCH",
       "CL",
       "NCL",
       XMLSERIALIZE(CONTENT "XML" AS CLOB NO INDENT) AS "XML",
       "JS",
       "I10",
       "I18",
       "I19",
       "I38",
       "INTG",
       "N9_2",
       "N38_38",
       "NNEG",
       "NSTAR",
       "BF",
       "BD",
       "D",
       "T0",
       "T3",
       "T6",
       TO_CHAR("T7",
       'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T7",
       TO_CHAR("T9",
       'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T9",
       SYS_EXTRACT_UTC("TL") AS "TL",
       "BL",
       "R",
       "RID",
       "B"
FROM "SCOOT_SPIKE"."RT_ORA"
```

### Metadata, read expression and derived target

| column | DATA_TYPE | read as | DuckDB type, catalog | DuckDB type, generated query | staged as | target |
|---|---|---|---|---|---|---|
| VC_B | VARCHAR2 | the column | VARCHAR | VARCHAR | as read | nvarchar(20) |
| VC_C | VARCHAR2 | the column | VARCHAR | VARCHAR | as read | nvarchar(5) |
| VC_4K | VARCHAR2 | the column | VARCHAR | VARCHAR | as read | nvarchar(4000) |
| NVC | NVARCHAR2 | the column | VARCHAR | VARCHAR | as read | nvarchar(10) |
| CH | CHAR | the column | VARCHAR | VARCHAR | as read | nchar(10) |
| CH_C | CHAR | the column | VARCHAR | VARCHAR | as read | nchar(5) |
| NCH | NCHAR | the column | VARCHAR | VARCHAR | as read | nchar(5) |
| CL | CLOB | the column | VARCHAR | VARCHAR | as read | nvarchar(max) |
| NCL | NCLOB | the column | VARCHAR | VARCHAR | as read | nvarchar(max) |
| XML | XMLTYPE | `XMLSERIALIZE(CONTENT "XML" AS CLOB NO INDENT)` | VARCHAR | VARCHAR | as read | nvarchar(max) |
| JS | JSON | the column | JSON | JSON | `CAST("JS" AS VARCHAR)` | nvarchar(max) |
| I10 | NUMBER | the column | BIGINT | BIGINT | as read | bigint |
| I18 | NUMBER | the column | BIGINT | BIGINT | as read | bigint |
| I19 | NUMBER | the column | DECIMAL(19,0) | DECIMAL(19,0) | as read | decimal(19,0) |
| I38 | NUMBER | the column | DECIMAL(38,0) | DECIMAL(38,0) | as read | decimal(38,0) |
| INTG | NUMBER | the column | DECIMAL(38,0) | DECIMAL(38,0) | as read | decimal(38,0) |
| N9_2 | NUMBER | the column | DECIMAL(9,2) | DECIMAL(9,2) | as read | decimal(9,2) |
| N38_38 | NUMBER | the column | DECIMAL(38,38) | DECIMAL(38,38) | as read | decimal(38,38) |
| NNEG | NUMBER | the column | BIGINT | BIGINT | as read | bigint |
| NSTAR | NUMBER | the column | DECIMAL(38,3) | DECIMAL(38,3) | as read | decimal(38,3) |
| BF | BINARY_FLOAT | the column | FLOAT | FLOAT | as read | real |
| BD | BINARY_DOUBLE | the column | DOUBLE | DOUBLE | as read | float |
| D | DATE | the column | TIMESTAMP | TIMESTAMP | `CASE WHEN "D" >= TIMESTAMP '1582-10-15' THEN "D" ELSE oracle_label_ts("D") END` | datetime2(0) |
| T0 | TIMESTAMP(0) | the column | TIMESTAMP | TIMESTAMP | `CASE WHEN "T0" >= TIMESTAMP '1582-10-15' THEN "T0" ELSE oracle_label_ts("T0") END` | datetime2(0) |
| T3 | TIMESTAMP(3) | the column | TIMESTAMP | TIMESTAMP | `CASE WHEN "T3" >= TIMESTAMP '1582-10-15' THEN "T3" ELSE oracle_label_ts("T3") END` | datetime2(3) |
| T6 | TIMESTAMP(6) | the column | TIMESTAMP | TIMESTAMP | `CASE WHEN "T6" >= TIMESTAMP '1582-10-15' THEN "T6" ELSE oracle_label_ts("T6") END` | datetime2(6) |
| T7 | TIMESTAMP(7) | `TO_CHAR("T7", 'SYYYY-MM-DD HH24:MI:SS.FF9')` | TIMESTAMP_NS | VARCHAR | `CASE WHEN "T7" LIKE '-%' THEN NULL ELSE TRY_CAST(substr(ltrim("T7"), 1, 26) AS TIMESTAMP) END` | datetime2(7) |
| T9 | TIMESTAMP(9) | `TO_CHAR("T9", 'SYYYY-MM-DD HH24:MI:SS.FF9')` | TIMESTAMP_NS | VARCHAR | `CASE WHEN "T9" LIKE '-%' THEN NULL ELSE TRY_CAST(substr(ltrim("T9"), 1, 26) AS TIMESTAMP) END` | datetime2(7) |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | `SYS_EXTRACT_UTC("TL")` | TIMESTAMP WITH TIME ZONE | TIMESTAMP | `timezone('UTC', CASE WHEN "TL" >= TIMESTAMP '1582-10-15' THEN "TL" ELSE oracle_label_ts("TL") END)` | datetimeoffset(6) |
| BL | BLOB | the column | BLOB | BLOB | as read | varbinary(max) |
| R | RAW | the column | BLOB | BLOB | as read | varbinary(16) |
| RID | ROWID | the column | VARCHAR | VARCHAR | as read | varchar(18) |
| B | BOOLEAN | the column | BOOLEAN | BOOLEAN | as read | bit |

### Staged values that differ between the two forms

Every staged cell cast to text in DuckDB, catalog read against generated query.

| column | row | staged from catalog | staged from generated query |
|---|---|---|---|
| T7 | 1 | 2020-06-15 01:02:03.1234567 | 2020-06-15 01:02:03.123456 |
| T7 | 2 | 1677-09-22 00:00:00.0000001 | 1677-09-22 00:00:00 |
| T9 | 1 | 2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.123456 |
| T9 | 2 | 2262-04-10 23:59:59.999999999 | 2262-04-10 23:59:59.999999 |
| T9 | 3 | 2020-06-15 01:02:03.00000005 | 2020-06-15 01:02:03 |

### Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.08 | BD, CH, T7, T9 |
| bulk | loaded | 1500 | 2.44 | CH, T7, T9 |
| bcp | loaded | 1500 | 2.40 | CH, T7, T9 |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| VC_B | nvarchar(20) | str | - | - | - |  |
| VC_C | nvarchar(5) | str | - | - | - |  |
| VC_4K | nvarchar(4000) | str | - | - | - |  |
| NVC | nvarchar(10) | str | - | - | - |  |
| CH | nchar(10) | str | 1 | 250 | 250 |  |
| CH_C | nchar(5) | str | - | - | - |  |
| NCH | nchar(5) | str | - | - | - |  |
| CL | nvarchar(max) | lob | - | - | - |  |
| NCL | nvarchar(max) | lob | - | - | - |  |
| XML | nvarchar(max) | xml | - | - | - |  |
| JS | nvarchar(max) | json | - | - | - |  |
| I10 | bigint | num | - | - | - |  |
| I18 | bigint | num | - | - | - |  |
| I19 | decimal(19,0) | num | - | - | - |  |
| I38 | decimal(38,0) | num | - | - | - |  |
| INTG | decimal(38,0) | num | - | - | - | not in the decided table: NUMBER(*,s) taken as decimal(38,s) |
| N9_2 | decimal(9,2) | num | - | - | - |  |
| N38_38 | decimal(38,38) | num | - | - | - |  |
| NNEG | bigint | num | - | - | - | not in the decided table: negative scale, 12 integer digits |
| NSTAR | decimal(38,3) | num | - | - | - | not in the decided table: NUMBER(*,s) taken as decimal(38,s) |
| BF | real | bf | - | - | - |  |
| BD | float | bd | 1 | - | - |  |
| D | datetime2(0) | ts | - | - | - |  |
| T0 | datetime2(0) | ts | - | - | - |  |
| T3 | datetime2(3) | ts | - | - | - |  |
| T6 | datetime2(6) | ts | - | - | - |  |
| T7 | datetime2(7) | ts | 2 | 500 | 500 |  |
| T9 | datetime2(7) | ts | 3 | 750 | 750 |  |
| TL | datetimeoffset(6) | tsltz | - | - | - |  |
| BL | varbinary(max) | blob | - | - | - |  |
| R | varbinary(16) | raw | - | - | - |  |
| RID | varchar(18) | rowid | - | - | - |  |
| B | bit | bool | - | - | - |  |

Mismatches, one line per path, column and probe row (copies of a row behave alike):

| path | column | row | DuckDB staged | source server says | target server says |
|---|---|---|---|---|---|
| stmt | BD | 3 | 5e-324 | 0000000000000001 | 0000000000000000 |
| stmt | CH | 2 | é         | CCBB36ABC90DB71B1F86891950D2A50FC1F4D287273DB9E9B9FF7F4390DD731E | D83747460DB5BF4468C0616D692F139380E6E9D43D139E27427E555CFFA1A7B8 |
| stmt | T7 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456700 | 2020-06-15 01:02:03.1234560 |
| stmt | T7 | 2 | 1677-09-22 00:00:00 |  1677-09-22 00:00:00.000000100 | 1677-09-22 00:00:00.0000000 |
| stmt | T9 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234560 |
| stmt | T9 | 3 | 2020-06-15 01:02:03 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000000 |
| stmt | T9 | 2 | 2262-04-10 23:59:59.999999 |  2262-04-10 23:59:59.999999999 | 2262-04-10 23:59:59.9999990 |
| bulk | CH | 2 | é         | CCBB36ABC90DB71B1F86891950D2A50FC1F4D287273DB9E9B9FF7F4390DD731E | D83747460DB5BF4468C0616D692F139380E6E9D43D139E27427E555CFFA1A7B8 |
| bulk | T7 | 2 | 1677-09-22 00:00:00 |  1677-09-22 00:00:00.000000100 | 1677-09-22 00:00:00.0000000 |
| bulk | T7 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456700 | 2020-06-15 01:02:03.1234560 |
| bulk | T9 | 2 | 2262-04-10 23:59:59.999999 |  2262-04-10 23:59:59.999999999 | 2262-04-10 23:59:59.9999990 |
| bulk | T9 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234560 |
| bulk | T9 | 3 | 2020-06-15 01:02:03 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000000 |
| bcp | CH | 2 | é         | CCBB36ABC90DB71B1F86891950D2A50FC1F4D287273DB9E9B9FF7F4390DD731E | D83747460DB5BF4468C0616D692F139380E6E9D43D139E27427E555CFFA1A7B8 |
| bcp | T7 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456700 | 2020-06-15 01:02:03.1234560 |
| bcp | T7 | 2 | 1677-09-22 00:00:00 |  1677-09-22 00:00:00.000000100 | 1677-09-22 00:00:00.0000000 |
| bcp | T9 | 1 | 2020-06-15 01:02:03.123456 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234560 |
| bcp | T9 | 3 | 2020-06-15 01:02:03 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000000 |
| bcp | T9 | 2 | 2262-04-10 23:59:59.999999 |  2262-04-10 23:59:59.999999999 | 2262-04-10 23:59:59.9999990 |

### Round trip through the catalog, same run

| path | outcome | rows in target | columns with a mismatch |
|---|---|---|---|
| stmt | loaded | 6 | BD, CH, T9 |
| bulk | loaded | 1500 | CH, T9 |
| bcp | loaded | 1500 | CH, T9 |

### Cells that land differently

| path | column | row | source server says | target after catalog read | target after generated query |
|---|---|---|---|---|---|
| bcp | T7 | 1 |  2020-06-15 01:02:03.123456700 | = source | 2020-06-15 01:02:03.1234560 |
| bcp | T7 | 2 |  1677-09-22 00:00:00.000000100 | = source | 1677-09-22 00:00:00.0000000 |
| bcp | T9 | 1 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 | 2020-06-15 01:02:03.1234560 |
| bcp | T9 | 2 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 | 2262-04-10 23:59:59.9999990 |
| bcp | T9 | 3 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 | 2020-06-15 01:02:03.0000000 |
| bulk | T7 | 1 |  2020-06-15 01:02:03.123456700 | = source | 2020-06-15 01:02:03.1234560 |
| bulk | T7 | 2 |  1677-09-22 00:00:00.000000100 | = source | 1677-09-22 00:00:00.0000000 |
| bulk | T9 | 1 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 | 2020-06-15 01:02:03.1234560 |
| bulk | T9 | 2 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 | 2262-04-10 23:59:59.9999990 |
| bulk | T9 | 3 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 | 2020-06-15 01:02:03.0000000 |
| stmt | T7 | 1 |  2020-06-15 01:02:03.123456700 | = source | 2020-06-15 01:02:03.1234560 |
| stmt | T7 | 2 |  1677-09-22 00:00:00.000000100 | = source | 1677-09-22 00:00:00.0000000 |
| stmt | T9 | 1 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 | 2020-06-15 01:02:03.1234560 |
| stmt | T9 | 2 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 | 2262-04-10 23:59:59.9999990 |
| stmt | T9 | 3 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 | 2020-06-15 01:02:03.0000000 |

## `RT_ORA_LONG`

The generated SELECT:

```sql
SELECT "ID",
       "L"
FROM "SCOOT_SPIKE"."RT_ORA_LONG"
```

### Metadata, read expression and derived target

| column | DATA_TYPE | read as | DuckDB type, catalog | DuckDB type, generated query | staged as | target |
|---|---|---|---|---|---|---|
| L | LONG | the column | VARCHAR | VARCHAR | as read | nvarchar(max) |

### Staged values that differ between the two forms

Every staged cell cast to text in DuckDB, catalog read against generated query.

None: every staged cell is the same text.

### Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 3 | 0.03 | none |
| bulk | loaded | 750 | 0.28 | none |
| bcp | loaded | 750 | 0.23 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| L | nvarchar(max) | lob | - | - | - |  |

### Round trip through the catalog, same run

| path | outcome | rows in target | columns with a mismatch |
|---|---|---|---|
| stmt | loaded | 3 | none |
| bulk | loaded | 750 | none |
| bcp | loaded | 750 | none |

### Cells that land differently

No cell lands differently: both forms give the same target value in every cell on every compared path.

## `RT_ORA_LRAW`

The generated SELECT:

```sql
SELECT "ID",
       "LR"
FROM "SCOOT_SPIKE"."RT_ORA_LRAW"
```

### Metadata, read expression and derived target

| column | DATA_TYPE | read as | DuckDB type, catalog | DuckDB type, generated query | staged as | target |
|---|---|---|---|---|---|---|
| LR | LONG RAW | the column | BLOB | BLOB | as read | varbinary(max) |

### Staged values that differ between the two forms

Every staged cell cast to text in DuckDB, catalog read against generated query.

None: every staged cell is the same text.

### Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 3 | 0.02 | none |
| bulk | loaded | 750 | 0.23 | none |
| bcp | loaded | 750 | 0.09 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| LR | varbinary(max) | blob | - | - | - |  |

### Round trip through the catalog, same run

| path | outcome | rows in target | columns with a mismatch |
|---|---|---|---|
| stmt | loaded | 3 | none |
| bulk | loaded | 750 | none |
| bcp | loaded | 750 | none |

### Cells that land differently

No cell lands differently: both forms give the same target value in every cell on every compared path.

## `RT_ORA_WIDE`

The generated SELECT:

```sql
SELECT "ID",
       TO_CHAR("T7",
       'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T7",
       TO_CHAR("T9",
       'SYYYY-MM-DD HH24:MI:SS.FF9') AS "T9",
       SYS_EXTRACT_UTC("TL") AS "TL"
FROM "SCOOT_SPIKE"."RT_ORA_WIDE"
```

### Metadata, read expression and derived target

| column | DATA_TYPE | read as | DuckDB type, catalog | DuckDB type, generated query | staged as | target |
|---|---|---|---|---|---|---|
| T7 | TIMESTAMP(7) | `TO_CHAR("T7", 'SYYYY-MM-DD HH24:MI:SS.FF9')` | not read | VARCHAR | `CASE WHEN "T7" LIKE '-%' THEN NULL ELSE TRY_CAST(substr(ltrim("T7"), 1, 26) AS TIMESTAMP) END` | datetime2(7) |
| T9 | TIMESTAMP(9) | `TO_CHAR("T9", 'SYYYY-MM-DD HH24:MI:SS.FF9')` | not read | VARCHAR | `CASE WHEN "T9" LIKE '-%' THEN NULL ELSE TRY_CAST(substr(ltrim("T9"), 1, 26) AS TIMESTAMP) END` | datetime2(7) |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | `SYS_EXTRACT_UTC("TL")` | not read | TIMESTAMP | `timezone('UTC', CASE WHEN "TL" >= TIMESTAMP '1582-10-15' THEN "TL" ELSE oracle_label_ts("TL") END)` | datetimeoffset(6) |

### Values the check before writing refuses

A pipeline run would fail here. These rows are left out of the load below so the rest can be compared.

| column | row | reported as | Oracle prints (date part) |
|---|---|---|---|
| T7 | 4 | 1500-02-29 12:00:00.123456700 | 1500-02-29 |
| T7 | 5 | -0044-03-15 12:00:00.123456700 | -0044-03-15 |
| T9 | 4 | 0100-02-29 00:00:00.000000001 | 0100-02-29 |
| T9 | 5 | -4712-01-01 00:00:00.000000000 | -4712-01-01 |
| TL | 4 | 1500-02-29 | 1500-02-29 |
| TL | 5 | -0044-03-15 | -0044-03-15 |

### Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | failed: Conversion Error: Could not convert Timestamp to higher precision. | 0 | 0.00 | none |
| bulk | failed: Conversion Error: Could not convert Timestamp to higher precision. when casting from source column T7 | 0 | 0.00 | none |
| bcp | loaded | 1250 | 0.13 | T7, T9 |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| T7 | datetime2(7) | ts | - | - | 1000 |  |
| T9 | datetime2(7) | ts | - | - | 750 |  |
| TL | datetimeoffset(6) | tsltz | - | - | - |  |

Mismatches, one line per path, column and probe row (copies of a row behave alike):

| path | column | row | DuckDB staged | source server says | target server says |
|---|---|---|---|---|---|
| bcp | T7 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999900 | 9999-12-31 23:59:59.9999990 |
| bcp | T7 | 2 | 0001-01-01 00:00:00 |  0001-01-01 00:00:00.000000100 | 0001-01-01 00:00:00.0000000 |
| bcp | T7 | 3 | 1500-03-01 00:00:00.123456 |  1500-03-01 00:00:00.123456700 | 1500-03-01 00:00:00.1234560 |
| bcp | T7 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999900 | 2020-06-15 01:02:03.9999990 |
| bcp | T9 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999999 | 9999-12-31 23:59:59.9999990 |
| bcp | T9 | 3 | 1582-10-04 23:59:59.999999 |  1582-10-04 23:59:59.999999999 | 1582-10-04 23:59:59.9999990 |
| bcp | T9 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999999 | 2020-06-15 01:02:03.9999990 |

### Again, with `datetime2(6)` in place of `datetime2(7)`

Same staged rows; only the target columns' declared precision changes.

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 5 | 0.02 | T7, T9 |
| bulk | loaded | 1250 | 0.04 | T7, T9 |
| bcp | loaded | 1250 | 0.11 | T7, T9 |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| T7 | datetime2(6) | ts | 4 | 1000 | 1000 |  |
| T9 | datetime2(6) | ts | 3 | 750 | 750 |  |
| TL | datetimeoffset(6) | tsltz | - | - | - |  |

Mismatches, one line per path, column and probe row (copies of a row behave alike):

| path | column | row | DuckDB staged | source server says | target server says |
|---|---|---|---|---|---|
| stmt | T7 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999900 | 9999-12-31 23:59:59.999999 |
| stmt | T7 | 2 | 0001-01-01 00:00:00 |  0001-01-01 00:00:00.000000100 | 0001-01-01 00:00:00.000000 |
| stmt | T7 | 3 | 1500-03-01 00:00:00.123456 |  1500-03-01 00:00:00.123456700 | 1500-03-01 00:00:00.123456 |
| stmt | T7 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999900 | 2020-06-15 01:02:03.999999 |
| stmt | T9 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999999 | 9999-12-31 23:59:59.999999 |
| stmt | T9 | 3 | 1582-10-04 23:59:59.999999 |  1582-10-04 23:59:59.999999999 | 1582-10-04 23:59:59.999999 |
| stmt | T9 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999999 | 2020-06-15 01:02:03.999999 |
| bulk | T7 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999900 | 9999-12-31 23:59:59.999999 |
| bulk | T7 | 2 | 0001-01-01 00:00:00 |  0001-01-01 00:00:00.000000100 | 0001-01-01 00:00:00.000000 |
| bulk | T7 | 3 | 1500-03-01 00:00:00.123456 |  1500-03-01 00:00:00.123456700 | 1500-03-01 00:00:00.123456 |
| bulk | T7 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999900 | 2020-06-15 01:02:03.999999 |
| bulk | T9 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999999 | 9999-12-31 23:59:59.999999 |
| bulk | T9 | 3 | 1582-10-04 23:59:59.999999 |  1582-10-04 23:59:59.999999999 | 1582-10-04 23:59:59.999999 |
| bulk | T9 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999999 | 2020-06-15 01:02:03.999999 |
| bcp | T7 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999900 | 9999-12-31 23:59:59.999999 |
| bcp | T7 | 2 | 0001-01-01 00:00:00 |  0001-01-01 00:00:00.000000100 | 0001-01-01 00:00:00.000000 |
| bcp | T7 | 3 | 1500-03-01 00:00:00.123456 |  1500-03-01 00:00:00.123456700 | 1500-03-01 00:00:00.123456 |
| bcp | T7 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999900 | 2020-06-15 01:02:03.999999 |
| bcp | T9 | 1 | 9999-12-31 23:59:59.999999 |  9999-12-31 23:59:59.999999999 | 9999-12-31 23:59:59.999999 |
| bcp | T9 | 3 | 1582-10-04 23:59:59.999999 |  1582-10-04 23:59:59.999999999 | 1582-10-04 23:59:59.999999 |
| bcp | T9 | 6 | 2020-06-15 01:02:03.999999 |  2020-06-15 01:02:03.999999999 | 2020-06-15 01:02:03.999999 |

## `RT_ORA_FLT`

The generated SELECT:

```sql
SELECT "ID",
       "F",
       "F1",
       "F10",
       "F38",
       "F39",
       "F126",
       XMLSERIALIZE(CONTENT "X" AS CLOB NO INDENT) AS "X"
FROM "SCOOT_SPIKE"."RT_ORA_FLT"
```

### Metadata, read expression and derived target

| column | DATA_TYPE | read as | DuckDB type, catalog | DuckDB type, generated query | staged as | target |
|---|---|---|---|---|---|---|
| F | FLOAT | the column | not read | VARCHAR | `CAST("F" AS DOUBLE)` | float |
| F1 | FLOAT | the column | not read | VARCHAR | `CAST("F1" AS DOUBLE)` | float |
| F10 | FLOAT | the column | not read | VARCHAR | `CAST("F10" AS DOUBLE)` | float |
| F38 | FLOAT | the column | not read | VARCHAR | `CAST("F38" AS DOUBLE)` | float |
| F39 | FLOAT | the column | not read | VARCHAR | `CAST("F39" AS DOUBLE)` | float |
| F126 | FLOAT | the column | not read | VARCHAR | `CAST("F126" AS DOUBLE)` | float |
| X | XMLTYPE | `XMLSERIALIZE(CONTENT "X" AS CLOB NO INDENT)` | not read | VARCHAR | as read | nvarchar(max) |

### Round trip through the generated query

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 8 | 0.02 | none |
| bulk | loaded | 2000 | 0.10 | none |
| bcp | loaded | 2000 | 0.25 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| F | float | flt | - | - | - |  |
| F1 | float | flt | - | - | - |  |
| F10 | float | flt | - | - | - |  |
| F38 | float | flt | - | - | - |  |
| F39 | float | flt | - | - | - |  |
| F126 | float | flt | - | - | - |  |
| X | nvarchar(max) | xml | - | - | - |  |

## `TIMESTAMP(7–9) WITH LOCAL TIME ZONE`

The decided expressions cover `TIMESTAMP WITH LOCAL TIME ZONE` and `TIMESTAMP(7–9)` separately. A local-time-zone column with 7 to 9 fractional digits is both. Rows: 1 = `2020-06-15 01:02:03.123456789 +00:00`; 2 = `9999-12-31 23:59:59.999999999 +00:00`; 3 = `1500-03-01 00:00:00.123456789 +00:00`; 4 = `0001-01-01 00:00:00 +00:00`.

| read as, through `oracle_query` | DuckDB type | values |
|---|---|---|
| `SYS_EXTRACT_UTC(TL9)`, row 1 only | TIMESTAMP_NS | 2020-06-15 01:02:03.123456789 |
| `SYS_EXTRACT_UTC(TL9)`, all rows |  | error: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999999 is outside the nanosecond range DuckDB can represent |
| `SYS_EXTRACT_UTC(TL7)`, all rows |  | error: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |
| `TO_CHAR(SYS_EXTRACT_UTC(TL9), 'SYYYY-MM-DD HH24:MI:SS.FF9')`, all rows | VARCHAR |  2020-06-15 01:02:03.123456789;  9999-12-31 23:59:59.999999999;  1500-03-01 00:00:00.123456789;  0001-01-01 00:00:00.000000000 |
