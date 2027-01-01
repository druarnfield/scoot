## tabular: binary XML against text XML

### dax-types

```
EVALUATE ROW("i_zero", 0,
  "i_one", 1,
  "i_minus", -1,
  "i_max", 9223372036854775807,
  "i_min", -9223372036854775807 - 1,
  "i_2p53", 9007199254740993,
  "i_2p31", 2147483648,
  "d_tenth", 0.1,
  "d_sum", 0.1 + 0.2,
  "d_third", DIVIDE(1, 3),
  "d_huge", 1.5e300,
  "d_max", 1.7976931348623157e308,
  "d_16m", 16777217 * 1.0,
  "d_eps", 1 + 1 / 4503599627370496,
  "c_four", CURRENCY(1234.5678),
  "c_small", CURRENCY(0.0001),
  "c_neg", CURRENCY(-1234.5678),
  "c_big", CURRENCY(900000000000000) + CURRENCY(0.5807),
  "c_eight", CURRENCY(1.23456789),
  "c_third", CURRENCY(1) / 3,
  "t_date", DATE(2024, 2, 29),
  "t_time", DATE(2024, 2, 29) + TIME(13, 14, 15),
  "t_ms1", DATE(2024, 1, 1) + 1 / 86400000,
  "t_ms2", DATE(2024, 1, 1) + 2 / 86400000,
  "t_ms5", DATE(2024, 1, 1) + 5 / 86400000,
  "t_ms789", DATE(2024, 1, 1) + 45296789 / 86400000,
  "t_ms999", DATE(2024, 1, 1) + 86399999 / 86400000,
  "t_1899", DATE(1899, 12, 31),
  "t_1900", DATE(1900, 3, 1),
  "t_9999", DATE(9999, 12, 31),
  "b_true", TRUE(),
  "b_false", FALSE(),
  "s_empty", "",
  "s_space", " ",
  "s_pad", "  a  ",
  "s_xml", "<&>""'",
  "s_white", "a" & UNICHAR(9) & "b" & UNICHAR(10) & "c" & UNICHAR(13) & "d",
  "s_latin", "héllo wörld",
  "s_cjk", "日本語",
  "s_astral", "😀",
  "s_comb", "e" & UNICHAR(769),
  "s_127", REPT("a", 127),
  "s_128", REPT("a", 128),
  "blank", BLANK())
```

- unsealed bytes: `text/xml` 8035, `application/xml+xpress` 2234, `application/sx` 6513, `application/sx+xpress` 2397
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 106 elements in step; 81 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x195; ELEMENT-TOKEN x106; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x56; ENDELEMENT-TOKEN x106; NAMEDEF-TOKEN x81; QNAMEDEF-TOKEN x73; SQL-BIGINT x7; SQL-DATETIME x10; SQL-FLOAT x7; SQL-MONEY x6; SQL-NCHAR x195; SQL-NVARCHAR x10; XMLDECL-TOKEN x1; XSD-BOOLEAN x2
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x43; the schema block's element name: escaped in text, C<ordinal> in binary x44
  values, SQL-BIGINT, for declared xsd:long: 7, the same 7
  values, SQL-DATETIME, for declared xsd:dateTime: 10, the same 10
  values, SQL-FLOAT, for declared xsd:double: 7, the same 7
  values, SQL-MONEY, for declared xsd:decimal: 6, the same 6
  values, SQL-NVARCHAR, for declared xsd:string: 10, the same 10
  values, XSD-BOOLEAN, for declared xsd:boolean: 2, the same 2
  values, attribute values as SQL-NCHAR: 188, the same 188
  values, no atom, for declared xsd:string: 1, the same 1

  the two readers: 44 columns, 1 rows, 44 cells, 0 differ; binary cells were SQL-FLOAT x7, SQL-MONEY x6, SQL-BIGINT x7, SQL-NVARCHAR x10, SQL-DATETIME x10, XSD-BOOLEAN x2; 1 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[i_zero]` | declared xsd:long | `0` | `SQL-BIGINT 0` | yes | 0 |
| 1 | `[i_one]` | declared xsd:long | `1` | `SQL-BIGINT 1` | yes | 1 |
| 1 | `[i_minus]` | declared xsd:long | `-1` | `SQL-BIGINT -1` | yes | -1 |
| 1 | `[i_max]` | declared xsd:long | `9223372036854775807` | `SQL-BIGINT 9223372036854775807` | yes | 9223372036854775807 |
| 1 | `[i_min]` | declared xsd:long | `-9223372036854775808` | `SQL-BIGINT -9223372036854775808` | yes | -9223372036854775808 |
| 1 | `[i_2p53]` | declared xsd:long | `9007199254740993` | `SQL-BIGINT 9007199254740993` | yes | 9007199254740993 |
| 1 | `[i_2p31]` | declared xsd:long | `2147483648` | `SQL-BIGINT 2147483648` | yes | 2147483648 |
| 1 | `[d_tenth]` | declared xsd:double | `1.E-1` | `SQL-FLOAT 0.1 (bits 3fb999999999999a)` | yes | 0.1 (bits 3fb999999999999a) |
| 1 | `[d_sum]` | declared xsd:double | `3.0000000000000004E-1` | `SQL-FLOAT 0.30000000000000004 (bits 3fd3333333333334)` | yes | 0.30000000000000004 (bits 3fd3333333333334) |
| 1 | `[d_third]` | declared xsd:double | `3.333333333333333E-1` | `SQL-FLOAT 0.3333333333333333 (bits 3fd5555555555555)` | yes | 1/3 (bits 3fd5555555555555) |
| 1 | `[d_huge]` | declared xsd:double | `1.5E300` | `SQL-FLOAT 1.5e+300 (bits 7e41eb2d66005835)` | yes | 1.5e300 |
| 1 | `[d_max]` | declared xsd:double | `1.7976931348623157E308` | `SQL-FLOAT 1.7976931348623157e+308 (bits 7fefffffffffffff)` | yes | bits 7fefffffffffffff |
| 1 | `[d_16m]` | declared xsd:double | `1.6777217E7` | `SQL-FLOAT 1.6777217e+07 (bits 4170000010000000)` | yes | 16777217, which a 4-byte real cannot hold (bits 4170000010000000) |
| 1 | `[d_eps]` | declared xsd:double | `1.0000000000000002` | `SQL-FLOAT 1.0000000000000002 (bits 3ff0000000000001)` | yes | 1 + 2^-52 (bits 3ff0000000000001) |
| 1 | `[c_four]` | declared xsd:decimal | `1234.5678` | `SQL-MONEY 1234.5678` | yes | 1234.5678 |
| 1 | `[c_small]` | declared xsd:decimal | `0.0001` | `SQL-MONEY 0.0001` | yes | 0.0001 |
| 1 | `[c_neg]` | declared xsd:decimal | `-1234.5678` | `SQL-MONEY -1234.5678` | yes | -1234.5678 |
| 1 | `[c_big]` | declared xsd:decimal | `900000000000000.5807` | `SQL-MONEY 900000000000000.5807` | yes | 900000000000000.5807 |
| 1 | `[c_eight]` | declared xsd:decimal | `1.2346` | `SQL-MONEY 1.2346` | yes | 1.23456789 made a currency: 1.2346 if rounded |
| 1 | `[c_third]` | declared xsd:decimal | `0.3333` | `SQL-MONEY 0.3333` | yes | 1/3 of a currency: its type is the server's choice |
| 1 | `[t_date]` | declared xsd:dateTime | `2024-02-29T00:00:00` | `SQL-DATETIME day 45349 tick 0 = 2024-02-29T00:00:00.000000000` | yes | 2024-02-29T00:00:00 |
| 1 | `[t_time]` | declared xsd:dateTime | `2024-02-29T13:14:15` | `SQL-DATETIME day 45349 tick 14296500 = 2024-02-29T13:14:15.000000000` | yes | 2024-02-29T13:14:15 |
| 1 | `[t_ms1]` | declared xsd:dateTime | `2024-01-01T00:00:00` | `SQL-DATETIME day 45290 tick 0 = 2024-01-01T00:00:00.000000000` | yes | 2024-01-01T00:00:00.001 |
| 1 | `[t_ms2]` | declared xsd:dateTime | `2024-01-01T00:00:00.003333` | `SQL-DATETIME day 45290 tick 1 = 2024-01-01T00:00:00.003333000` | yes | 2024-01-01T00:00:00.002 |
| 1 | `[t_ms5]` | declared xsd:dateTime | `2024-01-01T00:00:00.006667` | `SQL-DATETIME day 45290 tick 2 = 2024-01-01T00:00:00.006667000` | yes | 2024-01-01T00:00:00.005 |
| 1 | `[t_ms789]` | declared xsd:dateTime | `2024-01-01T12:34:56.79` | `SQL-DATETIME day 45290 tick 13589037 = 2024-01-01T12:34:56.790000000` | yes | 2024-01-01T12:34:56.789 |
| 1 | `[t_ms999]` | declared xsd:dateTime | `2024-01-02T00:00:00` | `SQL-DATETIME day 45291 tick 0 = 2024-01-02T00:00:00.000000000` | yes | 2024-01-01T23:59:59.999 |
| 1 | `[t_1899]` | declared xsd:dateTime | `1899-12-31T00:00:00` | `SQL-DATETIME day -1 tick 0 = 1899-12-31T00:00:00.000000000` | yes | 1899-12-31T00:00:00 |
| 1 | `[t_1900]` | declared xsd:dateTime | `1900-03-01T00:00:00` | `SQL-DATETIME day 59 tick 0 = 1900-03-01T00:00:00.000000000` | yes | 1900-03-01T00:00:00 |
| 1 | `[t_9999]` | declared xsd:dateTime | `9999-12-31T00:00:00` | `SQL-DATETIME day 2958463 tick 0 = 9999-12-31T00:00:00.000000000` | yes | 9999-12-31T00:00:00 |
| 1 | `[b_true]` | declared xsd:boolean | `true` | `XSD-BOOLEAN true` | yes | true |
| 1 | `[b_false]` | declared xsd:boolean | `false` | `XSD-BOOLEAN false` | yes | false |
| 1 | `[s_empty]` | declared xsd:string | `` | `` | yes | the empty string |
| 1 | `[s_space]` | declared xsd:string | ` ` | `SQL-NVARCHAR " "` | yes | one space |
| 1 | `[s_pad]` | declared xsd:string | `  a  ` | `SQL-NVARCHAR "  a  "` | yes | two spaces, a, two spaces |
| 1 | `[s_xml]` | declared xsd:string | `<&>"'` | `SQL-NVARCHAR "<&>\\"'"` | yes | <&>"' |
| 1 | `[s_white]` | declared xsd:string | `a\tb\nc\rd` | `SQL-NVARCHAR "a\\tb\\nc\\rd"` | yes | a, tab, b, line feed, c, carriage return, d |
| 1 | `[s_latin]` | declared xsd:string | `h\u00e9llo w\u00f6rld` | `SQL-NVARCHAR "h\u00e9llo w\u00f6rld"` | yes | héllo wörld |
| 1 | `[s_cjk]` | declared xsd:string | `\u65e5\u672c\u8a9e` | `SQL-NVARCHAR "\u65e5\u672c\u8a9e"` | yes | 日本語 |
| 1 | `[s_astral]` | declared xsd:string | `\U0001f600` | `SQL-NVARCHAR "\U0001f600"` | yes | U+1F600, beyond the BMP |
| 1 | `[s_comb]` | declared xsd:string | `e\u0301` | `SQL-NVARCHAR "e\u0301"` | yes | e and U+0301, not composed |
| 1 | `[s_127]` | declared xsd:string | `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (127 bytes)` | `SQL-NVARCHAR "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (127 bytes of UTF-8)"` | yes | 127 a |
| 1 | `[s_128]` | declared xsd:string | `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (128 bytes)` | `SQL-NVARCHAR "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (128 bytes of UTF-8)"` | yes | 128 a |

### dax-nulls

```
EVALUATE UNION(
  ROW("i", 1, "d", 0.5, "c", CURRENCY(1.5), "s", "a", "t", DATE(2020, 1, 2), "b", TRUE()),
  ROW("i", BLANK(), "d", BLANK(), "c", BLANK(), "s", BLANK(), "t", BLANK(), "b", BLANK()),
  ROW("i", 2, "d", BLANK(), "c", CURRENCY(2), "s", "", "t", BLANK(), "b", FALSE()))
```

- unsealed bytes: `text/xml` 2040, `application/xml+xpress` 888, `application/sx` 2623, `application/sx+xpress` 1232
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 37 elements in step; 43 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x43; ELEMENT-TOKEN x37; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x18; ENDELEMENT-TOKEN x37; NAMEDEF-TOKEN x43; QNAMEDEF-TOKEN x35; SQL-BIGINT x4; SQL-FLOAT x2; SQL-MONEY x2; SQL-NCHAR x43; SQL-NVARCHAR x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x10; the schema block's element name: escaped in text, C<ordinal> in binary x6
  values, SQL-BIGINT, for declared xsd:long: 4, the same 4
  values, SQL-FLOAT, for declared xsd:double: 2, the same 2
  values, SQL-MONEY, for declared xsd:decimal: 2, the same 2
  values, SQL-NVARCHAR, for declared xsd:string: 1, the same 1
  values, attribute values as SQL-NCHAR: 36, the same 36
  values, no atom, for declared xsd:string: 1, the same 1

  the two readers: 6 columns, 3 rows, 18 cells, 0 differ; binary cells were SQL-FLOAT x2, SQL-MONEY x2, SQL-BIGINT x4, SQL-NVARCHAR x1; 1 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[i]` | declared xsd:long | `1` | `SQL-BIGINT 1` | yes |  |
| 1 | `[d]` | declared xsd:double | `5.E-1` | `SQL-FLOAT 0.5 (bits 3fe0000000000000)` | yes |  |
| 1 | `[c]` | declared xsd:decimal | `1.5` | `SQL-MONEY 1.5` | yes |  |
| 1 | `[s]` | declared xsd:string | `a` | `SQL-NVARCHAR "a"` | yes |  |
| 1 | `[t]` | declared xsd:double | `4.3832E4` | `SQL-FLOAT 43832 (bits 40e5670000000000)` | yes |  |
| 1 | `[b]` | declared xsd:long | `1` | `SQL-BIGINT 1` | yes |  |
| 3 | `[i]` | declared xsd:long | `2` | `SQL-BIGINT 2` | yes |  |
| 3 | `[c]` | declared xsd:decimal | `2` | `SQL-MONEY 2` | yes |  |
| 3 | `[s]` | declared xsd:string | `` | `` | yes |  |
| 3 | `[b]` | declared xsd:long | `0` | `SQL-BIGINT 0` | yes |  |

### dax-names

```
EVALUATE ROW("a b", 1, "é col", 2, "x.y", 3, "1st", 4, "a<b", 5)
```

- unsealed bytes: `text/xml` 1865, `application/xml+xpress` 822, `application/sx` 2519, `application/sx+xpress` 1158
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 29 elements in step; 42 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x39; ELEMENT-TOKEN x29; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x29; NAMEDEF-TOKEN x42; QNAMEDEF-TOKEN x34; SQL-BIGINT x5; SQL-NCHAR x39; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x5; the schema block's element name: escaped in text, C<ordinal> in binary x5
  values, SQL-BIGINT, for declared xsd:long: 5, the same 5
  values, attribute values as SQL-NCHAR: 32, the same 32

  the two readers: 5 columns, 1 rows, 5 cells, 0 differ; binary cells were SQL-BIGINT x5; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[a b]` | declared xsd:long | `1` | `SQL-BIGINT 1` | yes |  |
| 1 | `[é col]` | declared xsd:long | `2` | `SQL-BIGINT 2` | yes |  |
| 1 | `[x.y]` | declared xsd:long | `3` | `SQL-BIGINT 3` | yes |  |
| 1 | `[1st]` | declared xsd:long | `4` | `SQL-BIGINT 4` | yes |  |
| 1 | `[a<b]` | declared xsd:long | `5` | `SQL-BIGINT 5` | yes |  |

### dax-empty

```
EVALUATE FILTER(ROW("n", 1, "s", "x", "c", CURRENCY(1)), FALSE())
```

- unsealed bytes: `text/xml` 1404, `application/xml+xpress` 706, `application/sx` 2314, `application/sx+xpress` 1065
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 39 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x31; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x15; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x39; QNAMEDEF-TOKEN x31; SQL-NCHAR x31; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: the schema block's element name: escaped in text, C<ordinal> in binary x3
  values, attribute values as SQL-NCHAR: 24, the same 24

  the two readers: 3 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column

### dax-fault

```
EVALUATE ROW("x", 1 +)
```

- unsealed bytes: `text/xml` 3021, `application/xml+xpress` 832, `application/sx` 6016, `application/sx+xpress` 1411
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 16 elements in step; 51 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x34; ELEMENT-TOKEN x16; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x4; ENDELEMENT-TOKEN x16; NAMEDEF-TOKEN x51; QNAMEDEF-TOKEN x48; SQL-INT x6; SQL-NCHAR x34; SQL-NVARCHAR x2; XMLDECL-TOKEN x1
  namespace declarations: 31 in text, 31 in binary
  attributes only in text: {}HelpFile on Error x1
  values, SQL-INT, for outside the rows: 6, the same 6
  values, SQL-NVARCHAR, for outside the rows: 2, the same 2
  values, attribute values as SQL-NCHAR: 3, the same 3

  the two readers: 0 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server refused the statement: 0xC10E0002 Query (1, 22) The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)).
    the binary reader ended with: the server refused the statement: Query (1, 22) The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)).

### dax-late-fault

```
EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 300000), "v", IF([Value] = 299999, ERROR("late"), [Value]))
```

- unsealed bytes: `text/xml` 15492779, `application/xml+xpress` 1459547, `application/sx` 4507750, `application/sx+xpress` 1134714
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 600027 elements in step; 82 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x57; ELEMENT-TOKEN x600027; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x600027; NAMEDEF-TOKEN x82; QNAMEDEF-TOKEN x72; SQL-BIGINT x299998; SQL-INT x6; SQL-NCHAR x57; XMLDECL-TOKEN x1
  namespace declarations: 38 in text, 38 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x299998; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {}HelpFile on Error x1
  values, SQL-BIGINT, for declared xsd:long: 299998, the same 299998
  values, SQL-INT, for outside the rows: 6, the same 6
  values, attribute values as SQL-NCHAR: 19, the same 19

  the two readers: 1 columns, 299998 rows, 299998 cells, 0 differ; binary cells were SQL-BIGINT x299998; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server reported an error
    the binary reader ended with: the server refused the statement: Query (1, 77) late

### mdx-types

```
WITH MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_huge] AS 1.5e300
  MEMBER [Measures].[p_16m] AS 16777217.5
  MEMBER [Measures].[p_str] AS "héllo <&> 日本 😀"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_false] AS (1 = 2)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_huge], [Measures].[p_16m], [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_false], [Measures].[p_null]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 3761, `application/xml+xpress` 1215, `application/sx` 3155, `application/sx+xpress` 1404
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 42 elements in step; 49 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x55; ELEMENT-TOKEN x42; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x24; ENDELEMENT-TOKEN x42; NAMEDEF-TOKEN x49; QNAMEDEF-TOKEN x41; SQL-BIGINT x1; SQL-DATETIME x1; SQL-FLOAT x4; SQL-NCHAR x55; SQL-NVARCHAR x1; SQL-SMALLINT x1; XMLDECL-TOKEN x1; XSD-BOOLEAN x2
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x11; the schema block's element name: escaped in text, C<ordinal> in binary x12
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x9
  values, SQL-BIGINT, for undeclared, xsi:type xsd:long: 1, the same 1
  values, SQL-DATETIME, for undeclared, xsi:type xsd:dateTime: 1, the same 1
  values, SQL-FLOAT, for undeclared, xsi:type xsd:double: 4, the same 4
  values, SQL-NVARCHAR, for undeclared, no xsi:type: 1, the same 1
  values, SQL-SMALLINT, for undeclared, xsi:type xsd:short: 1, the same 1
  values, XSD-BOOLEAN, for undeclared, xsi:type xsd:boolean: 2, the same 2
  values, attribute values as SQL-NCHAR: 48, the same 48
  values, no atom, for undeclared, no xsi:type: 1, the same 1

  the two readers: 12 columns, 1 rows, 12 cells, 0 differ; binary cells were SQL-SMALLINT x1, SQL-FLOAT x4, SQL-BIGINT x1, SQL-NVARCHAR x1, SQL-DATETIME x1, XSD-BOOLEAN x2; 1 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_int]` | undeclared, xsi:type xsd:short | `42` | `SQL-SMALLINT 42` | yes | 42 |
| 1 | `[Measures].[p_big]` | undeclared, xsi:type xsd:long | `9007199254740993` | `SQL-BIGINT 9007199254740993` | yes | 9007199254740993 if an integer; 9007199254740992 through a double |
| 1 | `[Measures].[p_dbl]` | undeclared, xsi:type xsd:double | `1.E-1` | `SQL-FLOAT 0.1 (bits 3fb999999999999a)` | yes | 0.1 (bits 3fb999999999999a) |
| 1 | `[Measures].[p_third]` | undeclared, xsi:type xsd:double | `3.333333333333333E-1` | `SQL-FLOAT 0.3333333333333333 (bits 3fd5555555555555)` | yes | 1/3 (bits 3fd5555555555555) |
| 1 | `[Measures].[p_huge]` | undeclared, xsi:type xsd:double | `1.5E300` | `SQL-FLOAT 1.5e+300 (bits 7e41eb2d66005835)` | yes | 1.5e300 |
| 1 | `[Measures].[p_16m]` | undeclared, xsi:type xsd:double | `1.67772175E7` | `SQL-FLOAT 1.67772175e+07 (bits 4170000018000000)` | yes | 16777217.5, which a 4-byte real cannot hold |
| 1 | `[Measures].[p_str]` | undeclared, no xsi:type | `h\u00e9llo <&> \u65e5\u672c \U0001f600` | `SQL-NVARCHAR "h\u00e9llo <&> \u65e5\u672c \U0001f600"` | yes | héllo <&> 日本 😀 |
| 1 | `[Measures].[p_empty]` | undeclared, no xsi:type | `` | `` | yes | the empty string |
| 1 | `[Measures].[p_date]` | undeclared, xsi:type xsd:dateTime | `2024-02-29T13:14:15` | `SQL-DATETIME day 45349 tick 14296500 = 2024-02-29T13:14:15.000000000` | yes | 2024-02-29T13:14:15 |
| 1 | `[Measures].[p_bool]` | undeclared, xsi:type xsd:boolean | `true` | `XSD-BOOLEAN true` | yes | true |
| 1 | `[Measures].[p_false]` | undeclared, xsi:type xsd:boolean | `false` | `XSD-BOOLEAN false` | yes | false |

### mdx-empty

```
WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, {} ON ROWS FROM [Model]
```

- unsealed bytes: `text/xml` 1255, `application/xml+xpress` 678, `application/sx` 2194, `application/sx+xpress` 1020
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 19 elements in step; 37 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x19; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x19; NAMEDEF-TOKEN x37; QNAMEDEF-TOKEN x29; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column

### mdx-fault

```
SELECT {[Measures].[nothing]} ON COLUMNS FROM
```

- unsealed bytes: `text/xml` 439, `application/xml+xpress` 315, `application/sx` 866, `application/sx+xpress` 506
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 7 elements in step; 15 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x5; ELEMENT-TOKEN x7; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x3; ENDELEMENT-TOKEN x7; NAMEDEF-TOKEN x15; QNAMEDEF-TOKEN x13; SQL-NCHAR x5; SQL-NVARCHAR x2; XMLDECL-TOKEN x1
  namespace declarations: 2 in text, 2 in binary
  attributes only in text: {}HelpFile on Error x1
  values, SQL-NVARCHAR, for outside the rows: 2, the same 2
  values, attribute values as SQL-NCHAR: 3, the same 3

  the two readers: 0 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server refused the statement: 0xC10E0001 The end of the input was reached.
    the binary reader ended with: the server refused the statement: The end of the input was reached.

### discover-cubes

```
SELECT * FROM $SYSTEM.MDSCHEMA_CUBES
```

- unsealed bytes: `text/xml` 3478, `application/xml+xpress` 1269, `application/sx` 3956, `application/sx+xpress` 1684
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 51 elements in step; 56 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x94; ELEMENT-TOKEN x51; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x31; ENDELEMENT-TOKEN x51; NAMEDEF-TOKEN x56; QNAMEDEF-TOKEN x48; SQL-DATETIME x2; SQL-NCHAR x94; SQL-NVARCHAR x4; XMLDECL-TOKEN x1; XSD-BOOLEAN x4; XSD-UNSIGNEDSHORT x2
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x13; the schema block's element name: escaped in text, C<ordinal> in binary x19
  values, SQL-DATETIME, for declared xsd:dateTime: 2, the same 2
  values, SQL-NVARCHAR, for declared xsd:string: 4, the same 4
  values, XSD-BOOLEAN, for declared xsd:boolean: 4, the same 4
  values, XSD-UNSIGNEDSHORT, for declared xsd:unsignedShort: 2, the same 2
  values, attribute values as SQL-NCHAR: 87, the same 87
  values, no atom, for declared xsd:string: 1, the same 1

  the two readers: 19 columns, 1 rows, 19 cells, 0 differ; binary cells were SQL-NVARCHAR x4, SQL-DATETIME x2, XSD-BOOLEAN x4, XSD-UNSIGNEDSHORT x2; 1 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `CATALOG_NAME` | declared xsd:string | `scoot` | `SQL-NVARCHAR "scoot"` | yes |  |
| 1 | `CUBE_NAME` | declared xsd:string | `Model` | `SQL-NVARCHAR "Model"` | yes |  |
| 1 | `CUBE_TYPE` | declared xsd:string | `CUBE` | `SQL-NVARCHAR "CUBE"` | yes |  |
| 1 | `LAST_SCHEMA_UPDATE` | declared xsd:dateTime | `2027-01-01T09:08:09.366667` | `SQL-DATETIME day 46386 tick 9866810 = 2027-01-01T09:08:09.366667000` | yes |  |
| 1 | `LAST_DATA_UPDATE` | declared xsd:dateTime | `2027-01-01T09:08:09.593333` | `SQL-DATETIME day 46386 tick 9866878 = 2027-01-01T09:08:09.593333000` | yes |  |
| 1 | `DESCRIPTION` | declared xsd:string | `` | `` | yes |  |
| 1 | `IS_DRILLTHROUGH_ENABLED` | declared xsd:boolean | `true` | `XSD-BOOLEAN true` | yes |  |
| 1 | `IS_LINKABLE` | declared xsd:boolean | `false` | `XSD-BOOLEAN false` | yes |  |
| 1 | `IS_WRITE_ENABLED` | declared xsd:boolean | `false` | `XSD-BOOLEAN false` | yes |  |
| 1 | `IS_SQL_ENABLED` | declared xsd:boolean | `false` | `XSD-BOOLEAN false` | yes |  |
| 1 | `CUBE_CAPTION` | declared xsd:string | `Model` | `SQL-NVARCHAR "Model"` | yes |  |
| 1 | `CUBE_SOURCE` | declared xsd:unsignedShort | `1` | `XSD-UNSIGNEDSHORT 1` | yes |  |
| 1 | `PREFERRED_QUERY_PATTERNS` | declared xsd:unsignedShort | `3` | `XSD-UNSIGNEDSHORT 3` | yes |  |

### discover-columns

```
SELECT * FROM $SYSTEM.DBSCHEMA_COLUMNS
```

- unsealed bytes: `text/xml` 369892, `application/xml+xpress` 28693, `application/sx` 195924, `application/sx+xpress` 25506
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 11019 elements in step; 66 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x135; ELEMENT-TOKEN x11019; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x41; ENDELEMENT-TOKEN x11019; NAMEDEF-TOKEN x66; QNAMEDEF-TOKEN x58; SQL-NCHAR x135; SQL-NVARCHAR x5468; XMLDECL-TOKEN x1; XSD-BOOLEAN x1365; XSD-UNSIGNEDINT x1409; XSD-UNSIGNEDSHORT x1365
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x9607; the schema block's element name: escaped in text, C<ordinal> in binary x29
  values, SQL-NVARCHAR, for declared xsd:string: 5468, the same 5468
  values, XSD-BOOLEAN, for declared xsd:boolean: 1365, the same 1365
  values, XSD-UNSIGNEDINT, for declared xsd:unsignedInt: 1409, the same 1409
  values, XSD-UNSIGNEDSHORT, for declared xsd:unsignedShort: 1365, the same 1365
  values, attribute values as SQL-NCHAR: 128, the same 128

  the two readers: 29 columns, 1365 rows, 39585 cells, 0 differ; binary cells were SQL-NVARCHAR x5468, XSD-BOOLEAN x1365, XSD-UNSIGNEDSHORT x1365, XSD-UNSIGNEDINT x1409; 0 cells with no atom, 0 typed atoms printed for a string column

### dax-alone-s_16384

```
EVALUATE ROW("s_16384", REPT("a", 16384))
```

- unsealed bytes: `text/xml` 17689, `application/xml+xpress` 740, `application/sx` 34994, `application/sx+xpress` 1045
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x23; SQL-NVARCHAR x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-NVARCHAR, for declared xsd:string: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-NVARCHAR x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[s_16384]` | declared xsd:string | `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (16384 bytes)` | `SQL-NVARCHAR "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (16384 bytes of UTF-8)"` | yes | 16,384 a |

### dax-alone-s_16383

```
EVALUATE ROW("s_16383", REPT("a", 16383))
```

- unsealed bytes: `text/xml` 17688, `application/xml+xpress` 740, `application/sx` 34991, `application/sx+xpress` 1044
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x23; SQL-NVARCHAR x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-NVARCHAR, for declared xsd:string: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-NVARCHAR x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[s_16383]` | declared xsd:string | `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (16383 bytes)` | `SQL-NVARCHAR "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\u2026 (16383 bytes of UTF-8)"` | yes | 16,383 a |

### dax-alone-s_long

```
EVALUATE ROW("s_long", REPT("x", 70000) & "é")
```

- unsealed bytes: `text/xml` 71303, `application/xml+xpress` 759, `application/sx` 142226, `application/sx+xpress` 1084
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x23; SQL-NVARCHAR x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-NVARCHAR, for declared xsd:string: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-NVARCHAR x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[s_long]` | declared xsd:string | `xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\u2026 (70002 bytes)` | `SQL-NVARCHAR "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\u2026 (70002 bytes of UTF-8)"` | yes | 70,000 x and an é |

### dax-alone-d_min

```
EVALUATE ROW("d_min", 4.9e-324)
```

- unsealed bytes: `text/xml` 1304, `application/xml+xpress` 702, `application/sx` 2227, `application/sx+xpress` 1043
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-FLOAT, for declared xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[d_min]` | declared xsd:double | `5.E-324` | `SQL-FLOAT 5e-324 (bits 0000000000000001)` | yes | the smallest double (bits 0000000000000001) |

### dax-alone-d_negzero

```
EVALUATE ROW("d_negzero", -0.0)
```

- unsealed bytes: `text/xml` 1314, `application/xml+xpress` 693, `application/sx` 2235, `application/sx+xpress` 1049
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-FLOAT, for declared xsd:double: 1, the same 0; differ: row 1 [d_negzero]: text "0", binary SQL-FLOAT -0 (bits 8000000000000000) (the text reads as bits 0000000000000000)
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 1 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column
    row 1, [d_negzero]: text float 0, binary float -0

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[d_negzero]` | declared xsd:double | `0` | `SQL-FLOAT -0 (bits 8000000000000000)` | **NO** the text reads as bits 0000000000000000 | -0 (bits 8000000000000000), or 0 |

### dax-alone-d_inf

```
EVALUATE ROW("d_inf", 1 / 0)
```

- unsealed bytes: `text/xml` 1300, `application/xml+xpress` 692, `application/sx` 2227, `application/sx+xpress` 1045
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-FLOAT, for declared xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[d_inf]` | declared xsd:double | `INF` | `SQL-FLOAT +Inf (bits 7ff0000000000000)` | yes | infinity |

### dax-alone-d_neginf

```
EVALUATE ROW("d_neginf", -1 / 0)
```

- unsealed bytes: `text/xml` 1313, `application/xml+xpress` 695, `application/sx` 2233, `application/sx+xpress` 1048
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-FLOAT, for declared xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[d_neginf]` | declared xsd:double | `-INF` | `SQL-FLOAT -Inf (bits fff0000000000000)` | yes | -infinity |

### dax-alone-d_nan

```
EVALUATE ROW("d_nan", 0 / 0)
```

- unsealed bytes: `text/xml` 1300, `application/xml+xpress` 692, `application/sx` 2227, `application/sx+xpress` 1044
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-FLOAT, for declared xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[d_nan]` | declared xsd:double | `NaN` | `SQL-FLOAT NaN (bits fff8000000000000)` | yes | NaN |

### dax-alone-c_max

```
EVALUATE ROW("c_max", CURRENCY("922337203685477.5807"))
```

- unsealed bytes: `text/xml` 1318, `application/xml+xpress` 710, `application/sx` 2229, `application/sx+xpress` 1044
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-MONEY, for declared xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[c_max]` | declared xsd:decimal | `922337203685477.5807` | `SQL-MONEY 922337203685477.5807` | yes | 922337203685477.5807 |

### dax-alone-c_min

```
EVALUATE ROW("c_min", CURRENCY("-922337203685477.5808"))
```

- unsealed bytes: `text/xml` 1319, `application/xml+xpress` 710, `application/sx` 2229, `application/sx+xpress` 1043
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-MONEY, for declared xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[c_min]` | declared xsd:decimal | `-922337203685477.5808` | `SQL-MONEY -922337203685477.5808` | yes | -922337203685477.5808 |

### dax-alone-t_old

```
EVALUATE ROW("t_old", DATE(1899, 12, 30) - 73000)
```

- unsealed bytes: `text/xml` 1318, `application/xml+xpress` 706, `application/sx` 2231, `application/sx+xpress` 1048
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-DATETIME, for declared xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[t_old]` | declared xsd:dateTime | `1700-02-16T00:00:00` | `SQL-DATETIME day -73002 tick 0 = 1700-02-16T00:00:00.000000000` | yes | about 1700-02-18: a date before 1753 |

### dax-alone-t_9999_end

```
EVALUATE ROW("t_9999_end", DATE(9999, 12, 31) + TIME(23, 59, 59))
```

- unsealed bytes: `text/xml` 1338, `application/xml+xpress` 712, `application/sx` 2241, `application/sx+xpress` 1055
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-DATETIME, for declared xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[t_9999_end]` | declared xsd:dateTime | `9999-12-31T23:59:59` | `SQL-DATETIME day 2958463 tick 25919700 = 9999-12-31T23:59:59.000000000` | yes | 9999-12-31T23:59:59 |

### dax-alone-t_third_ms

```
EVALUATE ROW("t_third_ms", DATE(2024, 1, 1) + 1 / 300 / 86400)
```

- unsealed bytes: `text/xml` 1345, `application/xml+xpress` 723, `application/sx` 2241, `application/sx+xpress` 1061
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x23; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x23; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, SQL-DATETIME, for declared xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 16, the same 16

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[t_third_ms]` | declared xsd:dateTime | `2024-01-01T00:00:00.003333` | `SQL-DATETIME day 45290 tick 1 = 2024-01-01T00:00:00.003333000` | yes | 2024-01-01T00:00:00.00333…: one tick of 1/300 s |

### dax-alone-s_ctl

```
EVALUATE ROW("s_ctl", "a" & UNICHAR(1) & "b")
```

- unsealed bytes: `text/xml` 4052, `application/xml+xpress` 1301, `application/sx` 7888, `application/sx+xpress` 2125
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 31 elements in step; 81 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x57; ELEMENT-TOKEN x31; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x31; NAMEDEF-TOKEN x81; QNAMEDEF-TOKEN x71; SQL-INT x6; SQL-NCHAR x57; XMLDECL-TOKEN x1
  namespace declarations: 38 in text, 38 in binary
  names that differ: the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {}HelpFile on Error x1
  values, SQL-INT, for outside the rows: 6, the same 6
  values, attribute values as SQL-NCHAR: 19, the same 19

  the two readers: 1 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server reported an error
    the binary reader ended with: the server refused the statement: Query (1, 29) Function 'UNICHAR' does not return invalid XML characters.

### dax-alone-s_fffe

```
EVALUATE ROW("s_fffe", "a" & UNICHAR(65534) & "b")
```

- unsealed bytes: `text/xml` 4052, `application/xml+xpress` 1303, `application/sx` 7886, `application/sx+xpress` 2135
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 31 elements in step; 81 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x57; ELEMENT-TOKEN x31; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x31; NAMEDEF-TOKEN x81; QNAMEDEF-TOKEN x71; SQL-INT x6; SQL-NCHAR x57; XMLDECL-TOKEN x1
  namespace declarations: 38 in text, 38 in binary
  names that differ: the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {}HelpFile on Error x1
  values, SQL-INT, for outside the rows: 6, the same 6
  values, attribute values as SQL-NCHAR: 19, the same 19

  the two readers: 1 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server reported an error
    the binary reader ended with: the server refused the statement: Query (1, 30) The code point does not correspond to a valid character.

### mdx-alone-p_cur

```
WITH MEMBER [Measures].[p_cur] AS CCur(1234.5678)
SELECT {[Measures].[p_cur]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1391, `application/xml+xpress` 736, `application/sx` 2225, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cur]` | undeclared, xsi:type xsd:decimal | `1234.5678` | `SQL-MONEY 1234.5678` | yes | 1234.5678 |

### mdx-alone-p_cur_third

```
WITH MEMBER [Measures].[p_cur_third] AS CCur(1) / 3
SELECT {[Measures].[p_cur_third]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1425, `application/xml+xpress` 740, `application/sx` 2237, `application/sx+xpress` 1050
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-FLOAT, for undeclared, xsi:type xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cur_third]` | undeclared, xsi:type xsd:double | `3.333333333333333E-1` | `SQL-FLOAT 0.3333333333333333 (bits 3fd5555555555555)` | yes | 1/3 of a currency |

### mdx-alone-p_cur_eight

```
WITH MEMBER [Measures].[p_cur_eight] AS CCur(1.23456789)
SELECT {[Measures].[p_cur_eight]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1412, `application/xml+xpress` 739, `application/sx` 2237, `application/sx+xpress` 1049
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cur_eight]` | undeclared, xsi:type xsd:decimal | `1.2346` | `SQL-MONEY 1.2346` | yes | 1.2346 if rounded to a currency |

### mdx-alone-p_cur_max

```
WITH MEMBER [Measures].[p_cur_max] AS CCur("922337203685477.5807")
SELECT {[Measures].[p_cur_max]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1418, `application/xml+xpress` 750, `application/sx` 2233, `application/sx+xpress` 1046
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cur_max]` | undeclared, xsi:type xsd:decimal | `922337203685477.5807` | `SQL-MONEY 922337203685477.5807` | yes | 922337203685477.5807 |

### mdx-alone-p_cdec

```
WITH MEMBER [Measures].[p_cdec] AS CDec("1.23456789")
SELECT {[Measures].[p_cdec]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1392, `application/xml+xpress` 733, `application/sx` 2227, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-MONEY x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-MONEY x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cdec]` | undeclared, xsi:type xsd:decimal | `1.2346` | `SQL-MONEY 1.2346` | yes | 1.23456789: a decimal of more than four places, if the server makes one |

### mdx-alone-p_cint

```
WITH MEMBER [Measures].[p_cint] AS CInt(7)
SELECT {[Measures].[p_cint]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1385, `application/xml+xpress` 719, `application/sx` 2221, `application/sx+xpress` 1039
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x22; SQL-SMALLINT x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-SMALLINT, for undeclared, xsi:type xsd:short: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-SMALLINT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cint]` | undeclared, xsi:type xsd:short | `7` | `SQL-SMALLINT 7` | yes | 7, a 16-bit integer |

### mdx-alone-p_clng

```
WITH MEMBER [Measures].[p_clng] AS CLng(70000)
SELECT {[Measures].[p_clng]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1387, `application/xml+xpress` 721, `application/sx` 2223, `application/sx+xpress` 1041
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-INT x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-INT, for undeclared, xsi:type xsd:int: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-INT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_clng]` | undeclared, xsi:type xsd:int | `70000` | `SQL-INT 70000` | yes | 70000, a 32-bit integer |

### mdx-alone-p_cbyte

```
WITH MEMBER [Measures].[p_cbyte] AS CByte(200)
SELECT {[Measures].[p_cbyte]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1398, `application/xml+xpress` 734, `application/sx` 2222, `application/sx+xpress` 1040
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x22; XMLDECL-TOKEN x1; XSD-BYTE x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, XSD-BYTE, for undeclared, xsi:type xsd:unsignedByte: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were XSD-BYTE x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cbyte]` | undeclared, xsi:type xsd:unsignedByte | `200` | `XSD-BYTE 200` | yes | 200, an unsigned byte |

### mdx-alone-p_csng

```
WITH MEMBER [Measures].[p_csng] AS CSng(0.1)
SELECT {[Measures].[p_csng]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1397, `application/xml+xpress` 733, `application/sx` 2223, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x22; SQL-REAL x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-REAL, for undeclared, xsi:type xsd:float: 1, the same 0; differ: row 1 [Measures].[p_csng]: text "1.00000001E-1", binary SQL-REAL 0.10000000149011612 (bits 3fb99999a0000000) (the same 4-byte real, but the text read as a double is bits 3fb999999de51c94)
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 1 differ; binary cells were SQL-REAL x1; 0 cells with no atom, 0 typed atoms printed for a string column
    row 1, [Measures].[p_csng]: text float 0.100000001, binary float 0.10000000149011612

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_csng]` | undeclared, xsi:type xsd:float | `1.00000001E-1` | `SQL-REAL 0.10000000149011612 (bits 3fb99999a0000000)` | **NO** the same 4-byte real, but the text read as a double is bits 3fb999999de51c94 | 0.1 as a 4-byte real: 0.100000001490116 (bits 3fb99999a0000000) |

### mdx-alone-p_cdbl

```
WITH MEMBER [Measures].[p_cdbl] AS CDbl(16777217)
SELECT {[Measures].[p_cdbl]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1396, `application/xml+xpress` 737, `application/sx` 2227, `application/sx+xpress` 1047
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-FLOAT, for undeclared, xsi:type xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_cdbl]` | undeclared, xsi:type xsd:double | `1.6777217E7` | `SQL-FLOAT 1.6777217e+07 (bits 4170000010000000)` | yes | 16777217 |

### mdx-alone-p_old

```
WITH MEMBER [Measures].[p_old] AS CDate("1700-01-01")
SELECT {[Measures].[p_old]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1402, `application/xml+xpress` 742, `application/sx` 2225, `application/sx+xpress` 1043
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-DATETIME, for undeclared, xsi:type xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_old]` | undeclared, xsi:type xsd:dateTime | `1700-01-01T00:00:00` | `SQL-DATETIME day -73048 tick 0 = 1700-01-01T00:00:00.000000000` | yes | 1700-01-01T00:00:00 |

### mdx-alone-p_ms

```
WITH MEMBER [Measures].[p_ms] AS CDate("2024-01-01") + 45296789 / 86400000
SELECT {[Measures].[p_ms]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1401, `application/xml+xpress` 748, `application/sx` 2223, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-DATETIME, for undeclared, xsi:type xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_ms]` | undeclared, xsi:type xsd:dateTime | `2024-01-01T12:34:56.79` | `SQL-DATETIME day 45290 tick 13589037 = 2024-01-01T12:34:56.790000000` | yes | 2024-01-01T12:34:56.789 |

### mdx-alone-p_ms1

```
WITH MEMBER [Measures].[p_ms1] AS CDate("2024-01-01") + 1 / 86400000
SELECT {[Measures].[p_ms1]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1402, `application/xml+xpress` 742, `application/sx` 2225, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-DATETIME x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-DATETIME, for undeclared, xsi:type xsd:dateTime: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-DATETIME x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_ms1]` | undeclared, xsi:type xsd:dateTime | `2024-01-01T00:00:00` | `SQL-DATETIME day 45290 tick 0 = 2024-01-01T00:00:00.000000000` | yes | 2024-01-01T00:00:00.001 |

### mdx-alone-p_inf

```
WITH MEMBER [Measures].[p_inf] AS 1 / 0
SELECT {[Measures].[p_inf]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1384, `application/xml+xpress` 728, `application/sx` 2225, `application/sx+xpress` 1042
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x21; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-FLOAT x1; SQL-NCHAR x22; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x1
  values, SQL-FLOAT, for undeclared, xsi:type xsd:double: 1, the same 1
  values, attribute values as SQL-NCHAR: 15, the same 15

  the two readers: 1 columns, 1 rows, 1 cells, 0 differ; binary cells were SQL-FLOAT x1; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[Measures].[p_inf]` | undeclared, xsi:type xsd:double | `INF` | `SQL-FLOAT +Inf (bits 7ff0000000000000)` | yes | infinity, or an error cell |

### mdx-alone-p_err

```
WITH MEMBER [Measures].[p_err] AS "a" / 2
SELECT {[Measures].[p_err]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 4206, `application/xml+xpress` 1377, `application/sx` 8064, `application/sx+xpress` 2202
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 32 elements in step; 81 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x59; ELEMENT-TOKEN x32; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x18; ENDELEMENT-TOKEN x32; NAMEDEF-TOKEN x81; QNAMEDEF-TOKEN x71; SQL-INT x6; SQL-NCHAR x59; XMLDECL-TOKEN x1
  namespace declarations: 38 in text, 38 in binary
  names that differ: the schema block's element name: escaped in text, C<ordinal> in binary x1
  attributes only in text: {}HelpFile on Error x2
  values, SQL-INT, for outside the rows: 6, the same 6
  values, attribute values as SQL-NCHAR: 21, the same 21

  the two readers: 1 columns, 0 rows, 0 cells, 0 differ; binary cells were ; 0 cells with no atom, 0 typed atoms printed for a string column
    the text reader ended with: xmla: the server reported an error
    the binary reader ended with: the server refused the statement: The following system error occurred:  Type mismatch. 

### mdx-alone-p_ctl

```
WITH MEMBER [Measures].[p_ctl] AS "a" + Chr(1) + "b"
SELECT {[Measures].[p_ctl]} ON COLUMNS FROM [Model]
```

- unsealed bytes: `text/xml` 1362, `application/xml+xpress` 709, `application/sx` 2224, `application/sx+xpress` 1044
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 21 elements in step; 38 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x22; ELEMENT-TOKEN x21; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x13; ENDELEMENT-TOKEN x15; NAMEDEF-TOKEN x38; QNAMEDEF-TOKEN x30; SQL-NCHAR x22; SQL-NVARCHAR x1; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1; the schema block's element name: escaped in text, C<ordinal> in binary x1
  values, attribute values as SQL-NCHAR: 15, the same 15
  STOPPED: the text reply: XML syntax error on line 1: illegal character code U+0001

  the two readers: 1 columns, 0 rows, 0 cells, 1 differ; binary cells were SQL-NVARCHAR x1; 0 cells with no atom, 0 typed atoms printed for a string column
    after row 0 text has another row: false, binary: true
    the text reader ended with: xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow
    the binary reader ended with: <nil>

### dax-stored

```
EVALUATE t ORDER BY t[id]
```

- unsealed bytes: `text/xml` 2350, `application/xml+xpress` 989, `application/sx` 2701, `application/sx+xpress` 1306
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 40 elements in step; 43 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x43; ELEMENT-TOKEN x40; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x18; ENDELEMENT-TOKEN x40; NAMEDEF-TOKEN x43; QNAMEDEF-TOKEN x35; SQL-BIGINT x3; SQL-DATETIME x2; SQL-FLOAT x2; SQL-MONEY x2; SQL-NCHAR x43; SQL-NVARCHAR x2; XMLDECL-TOKEN x1; XSD-BOOLEAN x2
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x13; the schema block's element name: escaped in text, C<ordinal> in binary x6
  values, SQL-BIGINT, for declared xsd:long: 3, the same 3
  values, SQL-DATETIME, for declared xsd:dateTime: 2, the same 2
  values, SQL-FLOAT, for declared xsd:double: 2, the same 2
  values, SQL-MONEY, for declared xsd:decimal: 2, the same 2
  values, SQL-NVARCHAR, for declared xsd:string: 2, the same 2
  values, XSD-BOOLEAN, for declared xsd:boolean: 2, the same 2
  values, attribute values as SQL-NCHAR: 36, the same 36

  the two readers: 6 columns, 3 rows, 18 cells, 0 differ; binary cells were SQL-FLOAT x2, SQL-MONEY x2, SQL-BIGINT x3, SQL-NVARCHAR x2, SQL-DATETIME x2, XSD-BOOLEAN x2; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `t[id]` | declared xsd:long | `1` | `SQL-BIGINT 1` | yes |  |
| 1 | `t[name]` | declared xsd:string | `a` | `SQL-NVARCHAR "a"` | yes |  |
| 1 | `t[amount]` | declared xsd:decimal | `1.5` | `SQL-MONEY 1.5` | yes |  |
| 1 | `t[ratio]` | declared xsd:double | `2.5E-1` | `SQL-FLOAT 0.25 (bits 3fd0000000000000)` | yes |  |
| 1 | `t[at]` | declared xsd:dateTime | `2024-01-02T00:00:00` | `SQL-DATETIME day 45291 tick 0 = 2024-01-02T00:00:00.000000000` | yes |  |
| 1 | `t[ok]` | declared xsd:boolean | `true` | `XSD-BOOLEAN true` | yes |  |
| 2 | `t[id]` | declared xsd:long | `2` | `SQL-BIGINT 2` | yes |  |
| 2 | `t[name]` | declared xsd:string | `b` | `SQL-NVARCHAR "b"` | yes |  |
| 2 | `t[amount]` | declared xsd:decimal | `2.25` | `SQL-MONEY 2.25` | yes |  |
| 2 | `t[ratio]` | declared xsd:double | `5.E-1` | `SQL-FLOAT 0.5 (bits 3fe0000000000000)` | yes |  |
| 2 | `t[at]` | declared xsd:dateTime | `2024-03-04T05:06:07` | `SQL-DATETIME day 45353 tick 5510100 = 2024-03-04T05:06:07.000000000` | yes |  |
| 2 | `t[ok]` | declared xsd:boolean | `false` | `XSD-BOOLEAN false` | yes |  |
| 3 | `t[id]` | declared xsd:long | `3` | `SQL-BIGINT 3` | yes |  |

### mdx-stored

```
WITH MEMBER [Measures].[one] AS 1 SELECT {[Measures].[one]} ON COLUMNS, [t].[name].[name].ALLMEMBERS DIMENSION PROPERTIES MEMBER_CAPTION, MEMBER_UNIQUE_NAME ON ROWS FROM [Model]
```

- unsealed bytes: `text/xml` 2908, `application/xml+xpress` 898, `application/sx` 2602, `application/sx+xpress` 1182
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 32 elements in step; 40 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x30; ELEMENT-TOKEN x32; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x15; ENDELEMENT-TOKEN x32; NAMEDEF-TOKEN x40; QNAMEDEF-TOKEN x32; SQL-NCHAR x30; SQL-NVARCHAR x5; SQL-SMALLINT x3; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x8; the schema block's element name: escaped in text, C<ordinal> in binary x3
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x3
  values, SQL-NVARCHAR, for declared xsd:string: 5, the same 5
  values, SQL-SMALLINT, for undeclared, xsi:type xsd:short: 3, the same 3
  values, attribute values as SQL-NCHAR: 23, the same 23

  the two readers: 3 columns, 3 rows, 9 cells, 0 differ; binary cells were SQL-SMALLINT x3, SQL-NVARCHAR x5; 0 cells with no atom, 0 typed atoms printed for a string column

| row | column | type in text | text | binary | same | expected |
|---|---|---|---|---|---|---|
| 1 | `[t].[name].[name].[MEMBER_UNIQUE_NAME]` | declared xsd:string | `[t].[name].&` | `SQL-NVARCHAR "[t].[name].&"` | yes |  |
| 1 | `[Measures].[one]` | undeclared, xsi:type xsd:short | `1` | `SQL-SMALLINT 1` | yes |  |
| 2 | `[t].[name].[name].[MEMBER_CAPTION]` | declared xsd:string | `a` | `SQL-NVARCHAR "a"` | yes |  |
| 2 | `[t].[name].[name].[MEMBER_UNIQUE_NAME]` | declared xsd:string | `[t].[name].&[a]` | `SQL-NVARCHAR "[t].[name].&[a]"` | yes |  |
| 2 | `[Measures].[one]` | undeclared, xsi:type xsd:short | `1` | `SQL-SMALLINT 1` | yes |  |
| 3 | `[t].[name].[name].[MEMBER_CAPTION]` | declared xsd:string | `b` | `SQL-NVARCHAR "b"` | yes |  |
| 3 | `[t].[name].[name].[MEMBER_UNIQUE_NAME]` | declared xsd:string | `[t].[name].&[b]` | `SQL-NVARCHAR "[t].[name].&[b]"` | yes |  |
| 3 | `[Measures].[one]` | undeclared, xsi:type xsd:short | `1` | `SQL-SMALLINT 1` | yes |  |

### dax-wide

```
EVALUATE SELECTCOLUMNS(GENERATESERIES(1, 150000),
  "id", [Value],
  "name", "customer " & [Value],
  "city", SWITCH(MOD([Value], 5), 0, "Leeds", 1, "York", 2, "Hull", 3, "Ripon", "Wakefield"),
  "amount", CURRENCY([Value]) / 7,
  "ratio", [Value] / 3,
  "at", DATE(2020, 1, 1) + [Value] / 1440,
  "ok", MOD([Value], 2) = 0,
  "qty", MOD([Value] * 7919, 1000),
  "note", IF(MOD([Value], 10) = 0, BLANK(), "n" & MOD([Value] * 31, 977)),
  "total", [Value] * 1.25)
ORDER BY [id]
```

- unsealed bytes: `text/xml` 74970917, `application/xml+xpress` 13782403, `application/sx` 21125250, `application/sx+xpress` 6985923
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 1635028 elements in step; 47 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x59; ELEMENT-TOKEN x1635028; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x22; ENDELEMENT-TOKEN x1635028; NAMEDEF-TOKEN x47; QNAMEDEF-TOKEN x39; SQL-BIGINT x300000; SQL-DATETIME x150000; SQL-FLOAT x300000; SQL-MONEY x150000; SQL-NCHAR x59; SQL-NVARCHAR x435000; XMLDECL-TOKEN x1; XSD-BOOLEAN x150000
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x1485000; the schema block's element name: escaped in text, C<ordinal> in binary x10
  values, SQL-BIGINT, for declared xsd:long: 300000, the same 300000
  values, SQL-DATETIME, for declared xsd:dateTime: 150000, the same 150000
  values, SQL-FLOAT, for declared xsd:double: 300000, the same 300000
  values, SQL-MONEY, for declared xsd:decimal: 150000, the same 150000
  values, SQL-NVARCHAR, for declared xsd:string: 435000, the same 435000
  values, XSD-BOOLEAN, for declared xsd:boolean: 150000, the same 150000
  values, attribute values as SQL-NCHAR: 52, the same 52

  the two readers: 10 columns, 150000 rows, 1500000 cells, 0 differ; binary cells were SQL-FLOAT x300000, SQL-MONEY x150000, SQL-BIGINT x300000, SQL-NVARCHAR x435000, SQL-DATETIME x150000, XSD-BOOLEAN x150000; 0 cells with no atom, 0 typed atoms printed for a string column

### mdx-grid

```
SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
```

- unsealed bytes: `text/xml` 800466522, `application/xml+xpress` 55400171, `application/sx` 61452676, `application/sx+xpress` 17098877
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 6000023 elements in step; 42 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x36; ELEMENT-TOKEN x6000023; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x6000023; NAMEDEF-TOKEN x42; QNAMEDEF-TOKEN x34; SQL-BIGINT x2000000; SQL-MONEY x1000000; SQL-NCHAR x36; SQL-NVARCHAR x2000000; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x5000000; the schema block's element name: escaped in text, C<ordinal> in binary x5
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x3000000
  values, SQL-BIGINT, for undeclared, xsi:type xsd:long: 2000000, the same 2000000
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 1000000, the same 1000000
  values, SQL-NVARCHAR, for declared xsd:string: 2000000, the same 2000000
  values, attribute values as SQL-NCHAR: 29, the same 29

  the two readers: 5 columns, 1000000 rows, 5000000 cells, 0 differ; binary cells were SQL-MONEY x1000000, SQL-BIGINT x2000000, SQL-NVARCHAR x2000000; 0 cells with no atom, 0 typed atoms printed for a string column

### mdx-sparse

```
SELECT {[Measures].[Web Amount], [Measures].[Web Quantity], [Measures].[Web Orders]} ON COLUMNS,
  [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
```

- unsealed bytes: `text/xml` 505535874, `application/xml+xpress` 21179224, `application/sx` 34452676, `application/sx+xpress` 7544291
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 3750023 elements in step; 42 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x36; ELEMENT-TOKEN x3750023; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x17; ENDELEMENT-TOKEN x3750023; NAMEDEF-TOKEN x42; QNAMEDEF-TOKEN x34; SQL-BIGINT x500000; SQL-MONEY x250000; SQL-NCHAR x36; SQL-NVARCHAR x2000000; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x2750000; the schema block's element name: escaped in text, C<ordinal> in binary x5
  attributes only in text: {http://www.w3.org/2001/XMLSchema-instance}type on a cell x750000
  values, SQL-BIGINT, for undeclared, xsi:type xsd:long: 500000, the same 500000
  values, SQL-MONEY, for undeclared, xsi:type xsd:decimal: 250000, the same 250000
  values, SQL-NVARCHAR, for declared xsd:string: 2000000, the same 2000000
  values, attribute values as SQL-NCHAR: 29, the same 29

  the two readers: 5 columns, 1000000 rows, 5000000 cells, 0 differ; binary cells were SQL-MONEY x250000, SQL-BIGINT x500000, SQL-NVARCHAR x2000000; 0 cells with no atom, 0 typed atoms printed for a string column

### dax-fact

```
EVALUATE TOPN(400000, bench_fact, bench_fact[id], ASC) ORDER BY bench_fact[id]
```

- unsealed bytes: `text/xml` 300415797, `application/xml+xpress` 47345163, `application/sx` 70305734, `application/sx+xpress` 19332465
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 4360028 elements in step; 47 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x59; ELEMENT-TOKEN x4360028; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x22; ENDELEMENT-TOKEN x4360028; NAMEDEF-TOKEN x47; QNAMEDEF-TOKEN x39; SQL-BIGINT x1600000; SQL-DATETIME x400000; SQL-FLOAT x400000; SQL-MONEY x400000; SQL-NCHAR x59; SQL-NVARCHAR x1160000; XMLDECL-TOKEN x1
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x3960000; the schema block's element name: escaped in text, C<ordinal> in binary x10
  values, SQL-BIGINT, for declared xsd:long: 1600000, the same 1600000
  values, SQL-DATETIME, for declared xsd:dateTime: 400000, the same 400000
  values, SQL-FLOAT, for declared xsd:double: 400000, the same 400000
  values, SQL-MONEY, for declared xsd:decimal: 400000, the same 400000
  values, SQL-NVARCHAR, for declared xsd:string: 1160000, the same 1160000
  values, attribute values as SQL-NCHAR: 52, the same 52

  the two readers: 10 columns, 400000 rows, 4000000 cells, 0 differ; binary cells were SQL-FLOAT x400000, SQL-MONEY x400000, SQL-BIGINT x1600000, SQL-NVARCHAR x1160000, SQL-DATETIME x400000; 0 cells with no atom, 0 typed atoms printed for a string column

### dax-bench-wide

```
EVALUATE TOPN(100000, bench_wide, bench_wide[id], ASC) ORDER BY bench_wide[id]
```

- unsealed bytes: `text/xml` 202683060, `application/xml+xpress` 47795828, `application/sx` 56798053, `application/sx+xpress` 17825079
- the 0x18 reply decompressed is the 0x08 reply, byte for byte; the 0x10 reply decompressed is the text reply
  binary: version 1, version=1.0 encoding=UTF-16 standalone=0; 3019889 elements in step; 67 names defined, 0 flushes, 0 extensions, 0 unpaired surrogates
  tokens: ATTRIBUTE-TOKEN x139; ELEMENT-TOKEN x3019889; ENCODING-TOKEN x1; ENDATTRIBUTES-TOKEN x42; ENDELEMENT-TOKEN x3019889; NAMEDEF-TOKEN x67; QNAMEDEF-TOKEN x59; SQL-BIGINT x900000; SQL-DATETIME x200000; SQL-FLOAT x600000; SQL-MONEY x400000; SQL-NCHAR x139; SQL-NVARCHAR x719841; XMLDECL-TOKEN x1; XSD-BOOLEAN x100000
  namespace declarations: 7 in text, 7 in binary
  names that differ: a cell's element: the escaped column name in text, C<ordinal> in binary x2919841; the schema block's element name: escaped in text, C<ordinal> in binary x30
  values, SQL-BIGINT, for declared xsd:long: 900000, the same 900000
  values, SQL-DATETIME, for declared xsd:dateTime: 200000, the same 200000
  values, SQL-FLOAT, for declared xsd:double: 600000, the same 600000
  values, SQL-MONEY, for declared xsd:decimal: 400000, the same 400000
  values, SQL-NVARCHAR, for declared xsd:string: 719841, the same 719841
  values, XSD-BOOLEAN, for declared xsd:boolean: 100000, the same 100000
  values, attribute values as SQL-NCHAR: 132, the same 132

  the two readers: 30 columns, 100000 rows, 3000000 cells, 0 differ; binary cells were SQL-FLOAT x600000, SQL-MONEY x400000, SQL-BIGINT x900000, SQL-NVARCHAR x719841, SQL-DATETIME x200000, XSD-BOOLEAN x100000; 0 cells with no atom, 0 typed atoms printed for a string column
