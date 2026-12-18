# Oracle types

DuckDB 2.0.1, mssql v0.3.0, oracle_scanner 0.9.0. Oracle AI Database 26ai Free Release 23.26.4.0.0 - Develop, Learn, and Run for Free. Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64).

## Probe values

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

### `RT_ORA`: metadata and derived target

| column | DATA_TYPE | DATA_LENGTH | CHAR_LENGTH | CHAR_USED | DATA_PRECISION | DATA_SCALE | DuckDB reads | target |
|---|---|---|---|---|---|---|---|---|
| VC_B | VARCHAR2 | 20.0000000000 | 20.0000000000 | B | NULL | NULL | VARCHAR | nvarchar(20) |
| VC_C | VARCHAR2 | 20.0000000000 | 5.0000000000 | C | NULL | NULL | VARCHAR | nvarchar(5) |
| VC_4K | VARCHAR2 | 4000.0000000000 | 4000.0000000000 | B | NULL | NULL | VARCHAR | nvarchar(4000) |
| NVC | NVARCHAR2 | 20.0000000000 | 10.0000000000 | C | NULL | NULL | VARCHAR | nvarchar(10) |
| CH | CHAR | 10.0000000000 | 10.0000000000 | B | NULL | NULL | VARCHAR | nchar(10) |
| CH_C | CHAR | 20.0000000000 | 5.0000000000 | C | NULL | NULL | VARCHAR | nchar(5) |
| NCH | NCHAR | 10.0000000000 | 5.0000000000 | C | NULL | NULL | VARCHAR | nchar(5) |
| CL | CLOB | 4000.0000000000 | 0E-10 | NULL | NULL | NULL | VARCHAR | nvarchar(max) |
| NCL | NCLOB | 4000.0000000000 | 0E-10 | NULL | NULL | NULL | VARCHAR | nvarchar(max) |
| XML | XMLTYPE | 2000.0000000000 | 0E-10 | NULL | NULL | NULL | VARCHAR | nvarchar(max) |
| JS | JSON | 8200.0000000000 | 0E-10 | NULL | NULL | NULL | JSON | nvarchar(max) |
| I10 | NUMBER | 22.0000000000 | 0E-10 | NULL | 10.0000000000 | 0E-10 | BIGINT | bigint |
| I18 | NUMBER | 22.0000000000 | 0E-10 | NULL | 18.0000000000 | 0E-10 | BIGINT | bigint |
| I19 | NUMBER | 22.0000000000 | 0E-10 | NULL | 19.0000000000 | 0E-10 | DECIMAL(19,0) | decimal(19,0) |
| I38 | NUMBER | 22.0000000000 | 0E-10 | NULL | 38.0000000000 | 0E-10 | DECIMAL(38,0) | decimal(38,0) |
| INTG | NUMBER | 22.0000000000 | 0E-10 | NULL | NULL | 0E-10 | DECIMAL(38,0) | decimal(38,0) |
| N9_2 | NUMBER | 22.0000000000 | 0E-10 | NULL | 9.0000000000 | 2.0000000000 | DECIMAL(9,2) | decimal(9,2) |
| N38_38 | NUMBER | 22.0000000000 | 0E-10 | NULL | 38.0000000000 | 38.0000000000 | DECIMAL(38,38) | decimal(38,38) |
| NNEG | NUMBER | 22.0000000000 | 0E-10 | NULL | 10.0000000000 | -2.0000000000 | BIGINT | bigint |
| NSTAR | NUMBER | 22.0000000000 | 0E-10 | NULL | NULL | 3.0000000000 | DECIMAL(38,3) | decimal(38,3) |
| BF | BINARY_FLOAT | 4.0000000000 | 0E-10 | NULL | NULL | NULL | FLOAT | real |
| BD | BINARY_DOUBLE | 8.0000000000 | 0E-10 | NULL | NULL | NULL | DOUBLE | float |
| D | DATE | 7.0000000000 | 0E-10 | NULL | NULL | NULL | TIMESTAMP | datetime2(0) |
| T0 | TIMESTAMP(0) | 7.0000000000 | 0E-10 | NULL | NULL | 0E-10 | TIMESTAMP | datetime2(0) |
| T3 | TIMESTAMP(3) | 11.0000000000 | 0E-10 | NULL | NULL | 3.0000000000 | TIMESTAMP | datetime2(3) |
| T6 | TIMESTAMP(6) | 11.0000000000 | 0E-10 | NULL | NULL | 6.0000000000 | TIMESTAMP | datetime2(6) |
| T7 | TIMESTAMP(7) | 11.0000000000 | 0E-10 | NULL | NULL | 7.0000000000 | TIMESTAMP_NS | datetime2(7) |
| T9 | TIMESTAMP(9) | 11.0000000000 | 0E-10 | NULL | NULL | 9.0000000000 | TIMESTAMP_NS | datetime2(7) |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | 11.0000000000 | 0E-10 | NULL | NULL | 6.0000000000 | TIMESTAMP WITH TIME ZONE | datetimeoffset(6) |
| BL | BLOB | 4000.0000000000 | 0E-10 | NULL | NULL | NULL | BLOB | varbinary(max) |
| R | RAW | 16.0000000000 | 0E-10 | NULL | NULL | NULL | BLOB | varbinary(16) |
| RID | ROWID | 10.0000000000 | 0E-10 | NULL | NULL | NULL | VARCHAR | varchar(18) |
| B | BOOLEAN | 1.0000000000 | 0E-10 | NULL | NULL | NULL | BOOLEAN | bit |

### `RT_ORA`: round trip

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 6 | 0.05 | BD, CH, T9 |
| bulk | loaded | 1500 | 2.43 | CH, T9 |
| bcp | loaded | 1500 | 2.22 | CH, T9 |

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
| T7 | datetime2(7) | ts | - | - | - |  |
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
| stmt | T9 | 2 | 2262-04-10 23:59:59.999999999 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 |
| stmt | T9 | 3 | 2020-06-15 01:02:03.00000005 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 |
| stmt | T9 | 1 | 2020-06-15 01:02:03.123456789 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 |
| bulk | CH | 2 | é         | CCBB36ABC90DB71B1F86891950D2A50FC1F4D287273DB9E9B9FF7F4390DD731E | D83747460DB5BF4468C0616D692F139380E6E9D43D139E27427E555CFFA1A7B8 |
| bulk | T9 | 2 | 2262-04-10 23:59:59.999999999 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 |
| bulk | T9 | 3 | 2020-06-15 01:02:03.00000005 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 |
| bulk | T9 | 1 | 2020-06-15 01:02:03.123456789 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 |
| bcp | CH | 2 | é         | CCBB36ABC90DB71B1F86891950D2A50FC1F4D287273DB9E9B9FF7F4390DD731E | D83747460DB5BF4468C0616D692F139380E6E9D43D139E27427E555CFFA1A7B8 |
| bcp | T9 | 2 | 2262-04-10 23:59:59.999999999 |  2262-04-10 23:59:59.999999999 | 2262-04-11 00:00:00.0000000 |
| bcp | T9 | 3 | 2020-06-15 01:02:03.00000005 |  2020-06-15 01:02:03.000000050 | 2020-06-15 01:02:03.0000001 |
| bcp | T9 | 1 | 2020-06-15 01:02:03.123456789 |  2020-06-15 01:02:03.123456789 | 2020-06-15 01:02:03.1234568 |

### `RT_ORA_LONG`: metadata and derived target

| column | DATA_TYPE | DATA_LENGTH | CHAR_LENGTH | CHAR_USED | DATA_PRECISION | DATA_SCALE | DuckDB reads | target |
|---|---|---|---|---|---|---|---|---|
| L | LONG | 0E-10 | 0E-10 | NULL | NULL | NULL | VARCHAR | nvarchar(max) |

### `RT_ORA_LONG`: round trip

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 3 | 0.03 | none |
| bulk | loaded | 750 | 0.54 | none |
| bcp | loaded | 750 | 0.08 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| L | nvarchar(max) | lob | - | - | - |  |

### `RT_ORA_LRAW`: metadata and derived target

| column | DATA_TYPE | DATA_LENGTH | CHAR_LENGTH | CHAR_USED | DATA_PRECISION | DATA_SCALE | DuckDB reads | target |
|---|---|---|---|---|---|---|---|---|
| LR | LONG RAW | 0E-10 | 0E-10 | NULL | NULL | NULL | BLOB | varbinary(max) |

### `RT_ORA_LRAW`: round trip

| path | outcome | rows in target | seconds | columns with a mismatch |
|---|---|---|---|---|
| stmt | loaded | 3 | 0.02 | none |
| bulk | loaded | 750 | 0.23 | none |
| bcp | loaded | 750 | 0.09 | none |

Per column (a cell counts mismatching rows on that path; `-` means none):

| column | target type | compared as | stmt | bulk | bcp | note |
|---|---|---|---|---|---|---|
| LR | varbinary(max) | blob | - | - | - |  |

## TIMESTAMP(7) to TIMESTAMP(9) outside 1677 to 2262

Rows: 1 = `2020-06-15 01:02:03.123456789`; 2 = `9999-12-31 23:59:59.9999999`; 3 = `1500-03-01 00:00:00.123456789`; 4 = `0001-01-01 00:00:00`.

| how it was read | DuckDB type | values |
|---|---|---|
| attached table, row 1 only | TIMESTAMP_NS | 2020-06-15 01:02:03.123456789 |
| attached table, all rows |  | error: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |
| attached table, rows 1 and 2, T7 |  | error: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |
| oracle_query, bare column |  | error: Conversion Error: Oracle timestamp 9999-12-31 23:59:59.999999900 is outside the nanosecond range DuckDB can represent |
| oracle_query, CAST(T9 AS TIMESTAMP(6)) |  | error: IO Error: oracle_query could not open Oracle query: ORA-01841: (full) year must be between -4713 and +9999, and not be 0 |
| oracle_query, TO_CHAR(T9, 'SYYYY-MM-DD HH24:MI:SS.FF9') | VARCHAR |  2020-06-15 01:02:03.123456789;  9999-12-31 23:59:59.999999900;  1500-03-01 00:00:00.123456789;  0001-01-01 00:00:00.000000000 |

## The same table read as a query

For a `query` or `query_file` pipeline only the DuckDB type of the result is known. What `oracle_query` reports for `SELECT * FROM RT_ORA`:

Each column was read alone, since one unreadable column fails the whole query. Value from row 2.

| column | Oracle type | DuckDB type | row 2 value |
|---|---|---|---|
| VC_B | VARCHAR2(20 BYTE) | VARCHAR | é€😀 |
| VC_C | VARCHAR2(5 CHAR) | VARCHAR | €€€€€ |
| VC_4K | VARCHAR2(4000 BYTE) | VARCHAR | ééééééééééééééééééééééééééééééééééééééééééééééééé… |
| NVC | NVARCHAR2(10) | VARCHAR | €€€€€€€€€€ |
| CH | CHAR(10 BYTE) | VARCHAR | é         |
| CH_C | CHAR(5 CHAR) | VARCHAR | abcde |
| NCH | NCHAR(5) | VARCHAR | Ωé€€€ |
| CL | CLOB | VARCHAR | a😀éab€éab€éab€éab€éab€éab€éab€éab€éab€éab€éab€éab… |
| NCL | NCLOB | VARCHAR | Ω€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é€é… |
| XML | XMLTYPE | error: IO Error: oracle_query could not open Oracle query: TTC execute response after DESCRIBE_INFO: unknow… |  |
| JS | JSON | JSON | [] |
| I10 | NUMBER(10) | BIGINT | -9999999999 |
| I18 | NUMBER(18) | BIGINT | -999999999999999999 |
| I19 | NUMBER(19) | DECIMAL(19,0) | -9999999999999999999 |
| I38 | NUMBER(38) | DECIMAL(38,0) | -99999999999999999999999999999999999999 |
| INTG | INTEGER | DECIMAL(38,0) | -1 |
| N9_2 | NUMBER(9,2) | DECIMAL(9,2) | -9999999.99 |
| N38_38 | NUMBER(38,38) | DECIMAL(38,38) | -.00000000000000000000000000000000000001 |
| NNEG | NUMBER(10,-2) | BIGINT | -123456789000 |
| NSTAR | NUMBER(*,3) | DECIMAL(38,3) | -0.001 |
| BF | BINARY_FLOAT | FLOAT | 3.4028235e+38 |
| BD | BINARY_DOUBLE | DOUBLE | 1.7976931348623157e+308 |
| D | DATE | TIMESTAMP | 9999-12-31 23:59:59 |
| T0 | TIMESTAMP(0) | TIMESTAMP | 2020-01-01 00:00:00 |
| T3 | TIMESTAMP(3) | TIMESTAMP | 1000-01-06 00:00:00.001 |
| T6 | TIMESTAMP(6) | TIMESTAMP | 0001-12-30 (BC) 00:00:00.000001 |
| T7 | TIMESTAMP(7) | TIMESTAMP_NS | 1677-09-22 00:00:00.0000001 |
| T9 | TIMESTAMP(9) | TIMESTAMP_NS | 2262-04-10 23:59:59.999999999 |
| TL | TIMESTAMP(6) WITH LOCAL TIME ZONE | TIMESTAMP WITH TIME ZONE | 10000-01-01 09:59:59.999999+10 |
| BL | BLOB | BLOB | \xDE\xAD\xBE\xEF\x01#Eg\x89\xAB\xCD\xEF\x01#Eg\x8… |
| R | RAW(16) | BLOB | \x00 |
| RID | ROWID | VARCHAR | AAASvVAAAAAAB0jAAA |
| B | BOOLEAN | BOOLEAN | false |

## NUMBER with no precision, and FLOAT

Each value was inserted into all five columns. `Oracle holds` is `TO_CHAR(x, 'TM9')` from Oracle. FLOAT(p) has p binary digits, so Oracle itself rounds the value on insert.

| row | inserted | Oracle holds in N | Oracle holds in F | Oracle holds in F10 | Oracle holds in F63 | Oracle holds in F126 |
|---|---|---|---|---|---|---|
| 1 | 1.1 | 1.1 | 1.1 | 1.1 | 1.1 | 1.1 |
| 2 | 1/3 | .3333333333333333333333333333333333333333 | .33333333333333333333333333333333333333 | .3333 | .3333333333333333333 | .33333333333333333333333333333333333333 |
| 3 | 3.14159265358979323846264338327950288 | 3.14159265358979323846264338327950288 | 3.14159265358979323846264338327950288 | 3.142 | 3.141592653589793238 | 3.14159265358979323846264338327950288 |
| 4 | 12345678901.12345678901 | 12345678901.12345678901 | 12345678901.12345678901 | 12350000000 | 12345678901.12345679 | 12345678901.12345678901 |
| 5 | 0.00000000001 | .00000000001 | .00000000001 | .00000000001 | .00000000001 | .00000000001 |
| 6 | 0.000000000049 | .000000000049 | .000000000049 | .000000000049 | .000000000049 | .000000000049 |
| 7 | 0.000000000051 | .000000000051 | .000000000051 | .000000000051 | .000000000051 | .000000000051 |
| 8 | 1234567890123456789012345678 | 1234567890123456789012345678 | 1234567890123456789012345678 | 1235000000000000000000000000 | 1234567890123456789000000000 | 1234567890123456789012345678 |
| 9 | 12345678901234567890123456789 | 12345678901234567890123456789 | 12345678901234567890123456789 | 12350000000000000000000000000 | 12345678901234567890000000000 | 12345678901234567890123456789 |
| 10 | -1E125 | -1E+125 | -1E+125 | -1E+125 | -1E+125 | -1E+125 |
| 11 | 1E-130 | 1E-130 | 1E-130 | 1E-130 | 1E-130 | 1E-130 |

### `oracle_unconstrained_number = 'varchar'`

DuckDB types: N `VARCHAR`, F `VARCHAR`, F10 `VARCHAR`, F63 `VARCHAR`, F126 `VARCHAR`

Each column read whole on a fresh connection; where that failed, each row on its own fresh connection (a failure can invalidate the DuckDB database). `=` the value equals what Oracle holds, `≠` it does not.

- whole-column read of F10 failed: Invalid Input Error: Oracle NUMBER value exceeds its declared BIGINT m…

| row | N | F | F10 | F63 | F126 |
|---|---|---|---|---|---|
| 1 | = 1.1 | = 1.1 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 1.1 | = 1.1 |
| 2 | = 0.3333333333333333333333333333333333333333 | = 0.33333333333333333333333333333333333333 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.3333333333333333333 | = 0.33333333333333333333333333333333333333 |
| 3 | = 3.14159265358979323846264338327950288 | = 3.14159265358979323846264338327950288 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 3.141592653589793238 | = 3.14159265358979323846264338327950288 |
| 4 | = 12345678901.12345678901 | = 12345678901.12345678901 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 12345678901.12345679 | = 12345678901.12345678901 |
| 5 | = 0.00000000001 | = 0.00000000001 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000001 | = 0.00000000001 |
| 6 | = 0.000000000049 | = 0.000000000049 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000049 | = 0.000000000049 |
| 7 | = 0.000000000051 | = 0.000000000051 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000051 | = 0.000000000051 |
| 8 | = 1234567890123456789012345678 | = 1234567890123456789012345678 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 1234567890123456789000000000 | = 1234567890123456789012345678 |
| 9 | = 12345678901234567890123456789 | = 12345678901234567890123456789 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 12345678901234567890000000000 | = 12345678901234567890123456789 |
| 10 | = -100000000000000000000000000000000000000000… | = -100000000000000000000000000000000000000000… | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = -100000000000000000000000000000000000000000… | = -100000000000000000000000000000000000000000… |
| 11 | = 0.00000000000000000000000000000000000000000… | = 0.00000000000000000000000000000000000000000… | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000000000000000000000000000000000000… | = 0.00000000000000000000000000000000000000000… |

### `oracle_unconstrained_number = 'double'`

DuckDB types: N `DOUBLE`, F `VARCHAR`, F10 `VARCHAR`, F63 `VARCHAR`, F126 `VARCHAR`

Each column read whole on a fresh connection; where that failed, each row on its own fresh connection (a failure can invalidate the DuckDB database). `=` the value equals what Oracle holds, `≠` it does not.

- whole-column read of F10 failed: Invalid Input Error: Oracle NUMBER value exceeds its declared BIGINT m…

| row | N | F | F10 | F63 | F126 |
|---|---|---|---|---|---|
| 1 | = 1.1 | = 1.1 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 1.1 | = 1.1 |
| 2 | ≠ 0.3333333333333333 | = 0.33333333333333333333333333333333333333 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.3333333333333333333 | = 0.33333333333333333333333333333333333333 |
| 3 | ≠ 3.141592653589793 | = 3.14159265358979323846264338327950288 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 3.141592653589793238 | = 3.14159265358979323846264338327950288 |
| 4 | ≠ 12345678901.123457 | = 12345678901.12345678901 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 12345678901.12345679 | = 12345678901.12345678901 |
| 5 | = 1e-11 | = 0.00000000001 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000001 | = 0.00000000001 |
| 6 | = 4.9e-11 | = 0.000000000049 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000049 | = 0.000000000049 |
| 7 | = 5.1e-11 | = 0.000000000051 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000051 | = 0.000000000051 |
| 8 | ≠ 1.2345678901234569e+27 | = 1234567890123456789012345678 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 1234567890123456789000000000 | = 1234567890123456789012345678 |
| 9 | ≠ 1.2345678901234568e+28 | = 12345678901234567890123456789 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 12345678901234567890000000000 | = 12345678901234567890123456789 |
| 10 | = -1e+125 | = -100000000000000000000000000000000000000000… | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = -100000000000000000000000000000000000000000… | = -100000000000000000000000000000000000000000… |
| 11 | = 1e-130 | = 0.00000000000000000000000000000000000000000… | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000000000000000000000000000000000000… | = 0.00000000000000000000000000000000000000000… |

### `oracle_unconstrained_number = 'decimal(38,10)'`

DuckDB types: N `DECIMAL(38,10)`, F `VARCHAR`, F10 `VARCHAR`, F63 `VARCHAR`, F126 `VARCHAR`

Each column read whole on a fresh connection; where that failed, each row on its own fresh connection (a failure can invalidate the DuckDB database). `=` the value equals what Oracle holds, `≠` it does not.

- whole-column read of N failed: Invalid Input Error: Failed to cast value: Could not convert string "1…

- whole-column read of F10 failed: Invalid Input Error: Oracle NUMBER value exceeds its declared BIGINT m…

| row | N | F | F10 | F63 | F126 |
|---|---|---|---|---|---|
| 1 | = 1.1000000000 | = 1.1 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 1.1 | = 1.1 |
| 2 | ≠ 0.3333333333 | = 0.33333333333333333333333333333333333333 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.3333333333333333333 | = 0.33333333333333333333333333333333333333 |
| 3 | ≠ 3.1415926536 | = 3.14159265358979323846264338327950288 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 3.141592653589793238 | = 3.14159265358979323846264338327950288 |
| 4 | ≠ 12345678901.1234567890 | = 12345678901.12345678901 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 12345678901.12345679 | = 12345678901.12345678901 |
| 5 | ≠ 0.0000000000 | = 0.00000000001 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000001 | = 0.00000000001 |
| 6 | ≠ 0.0000000000 | = 0.000000000049 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000049 | = 0.000000000049 |
| 7 | ≠ 0.0000000001 | = 0.000000000051 | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.000000000051 | = 0.000000000051 |
| 8 | = 1234567890123456789012345678.0000000000 | = 1234567890123456789012345678 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 1234567890123456789000000000 | = 1234567890123456789012345678 |
| 9 | error: Invalid Input Error: Failed to cast value: Could not convert… | = 12345678901234567890123456789 | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = 12345678901234567890000000000 | = 12345678901234567890123456789 |
| 10 | error: Invalid Input Error: Failed to cast value: Could not convert… | = -100000000000000000000000000000000000000000… | error: Invalid Input Error: Oracle NUMBER value exceeds its declare… | = -100000000000000000000000000000000000000000… | = -100000000000000000000000000000000000000000… |
| 11 | ≠ 0.0000000000 | = 0.00000000000000000000000000000000000000000… | error: INTERNAL Error: Vector::Reference used on vector of differen… | = 0.00000000000000000000000000000000000000000… | = 0.00000000000000000000000000000000000000000… |

### Plain `NUMBER` into `decimal(38,10)`, one row per statement

| row | Oracle holds | result | SQL Server holds / error |
|---|---|---|---|
| 1 | 1.1 | stored | 1.1000000000 |
| 2 | .3333333333333333333333333333333333333333 | stored | 0.3333333333 |
| 3 | 3.14159265358979323846264338327950288 | stored | 3.1415926536 |
| 4 | 12345678901.12345678901 | stored | 12345678901.1234567890 |
| 5 | .00000000001 | stored | 0.0000000000 |
| 6 | .000000000049 | stored | 0.0000000000 |
| 7 | .000000000051 | stored | 0.0000000001 |
| 8 | 1234567890123456789012345678 | stored | 1234567890123456789012345678.0000000000 |
| 9 | 12345678901234567890123456789 | failed | Invalid Input Error: Failed to cast value: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10) |
| 10 | -1E+125 | failed | Invalid Input Error: Failed to cast value: Could not convert string "-10000000000000000000000000000000000000000000000000… |
| 11 | 1E-130 | stored | 0.0000000000 |

All 11 rows in one statement: failed: Invalid Input Error: Failed to cast value: Could not convert string "12345678901234567890123456789" to DECIMAL(38,10); 0 rows landed.


### Which FLOAT(p) can be read

Values 1.5 and 7 in each column, read on a fresh connection each time.

| column | attached table | oracle_query |
|---|---|---|
| FLOAT(1) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 2, 7 |
| FLOAT(18) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 1.5, 7 |
| FLOAT(19) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 1.5, 7 |
| FLOAT(20) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 1.5, 7 |
| FLOAT(30) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 1.5, 7 |
| FLOAT(38) | error: INTERNAL Error: Vector::Reference used on vector of different type (so… | 1.5, 7 |
| FLOAT(39) | 1.5, 7 | 1.5, 7 |
| FLOAT(40) | 1.5, 7 | 1.5, 7 |
| FLOAT(63) | 1.5, 7 | 1.5, 7 |
| FLOAT(126) | 1.5, 7 | 1.5, 7 |
