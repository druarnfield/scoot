45 statements, 7321 cells read by more than one reading: 7119 the same in every reading that has the cell, 202 not.

## Every cell that is not the same in every reading

| statement | row | column | scoot, text | scoot, binary | driver, .NET 8 | driver, .NET 8, `Protocol Format=XML` | driver, .NET Framework | driver, .NET Framework, `Protocol Format=XML` |
|---|---|---|---|---|---|---|---|---|
| dax-alone-d_negzero | 0 | `[d_negzero]` | float `0` (0000000000000000) | float `-0` (8000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) |
| mdx-alone-p_csng | 0 | `[Measures].[p_csng]` | float `0.100000001` (3fb999999de51c94 printed 1.00000001E-1) | float `0.10000000149011612` (3fb99999a0000000) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) |
| mdx-properties | 0 | `[Date].[Date].[Date].[MEMBER_VALUE]` | string `2005-01-01T00:00:00` (19 UTF-16 units) | string `2005-01-01T00:00:00` (19 UTF-16 units) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) |
| mdx-properties | 1 | `[Date].[Date].[Date].[MEMBER_VALUE]` | string `2005-01-02T00:00:00` (19 UTF-16 units) | string `2005-01-02T00:00:00` (19 UTF-16 units) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) |

The same difference runs down that column of mdx-properties: 200 cells in all.

## How many cells differ between two readings

- scoot-binary against adomd-net48: 201
- scoot-binary against adomd-net48-xml: 201
- scoot-binary against adomd-net8: 201
- scoot-binary against adomd-net8-xml: 201
- scoot-text against adomd-net48: 201
- scoot-text against adomd-net48-xml: 201
- scoot-text against adomd-net8: 201
- scoot-text against adomd-net8-xml: 201
- scoot-text against scoot-binary: 2

## Statements a reading could not read

Where every reading was refused, the server's words are given once; where only some were, each is given.

| statement | reading | what it said |
|---|---|---|
| dax-alone-s_ctl | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Query (1, 29) Function 'UNICHAR' does not return invalid XML characters. |
| dax-alone-s_fffe | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Query (1, 30) The code point does not correspond to a valid character. |
| dax-alone-s_long | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Memory error: While attempting to store a string, a string was found that was larger than the page size selected. The operation cannot be completed. |
| dax-fault | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Query (1, 22) Parser: The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)). |
| dax-late-fault | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Query (1, 77) late |
| mdx-alone-p_ctl | scoot, text | xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow |
| mdx-alone-p_ctl | scoot, binary | read, 1 rows |
| mdx-alone-p_ctl | driver, .NET 8 | Microsoft.AnalysisServices.AdomdClient.AdomdUnknownResponseException: The server sent an unrecognizable response. <- System.Xml.XmlException: '\u0001', hexadecimal value 0x01, is an invalid character. Line 1, position 1248. |
| mdx-alone-p_ctl | driver, .NET 8, `Protocol Format=XML` | Microsoft.AnalysisServices.AdomdClient.AdomdUnknownResponseException: The server sent an unrecognizable response. <- System.Xml.XmlException: '\u0001', hexadecimal value 0x01, is an invalid character. Line 1, position 1248. |
| mdx-alone-p_ctl | driver, .NET Framework | Microsoft.AnalysisServices.AdomdClient.AdomdUnknownResponseException: The server sent an unrecognizable response. <- System.Xml.XmlException: '\u0001', hexadecimal value 0x01, is an invalid character. Line 1, position 1248. |
| mdx-alone-p_ctl | driver, .NET Framework, `Protocol Format=XML` | Microsoft.AnalysisServices.AdomdClient.AdomdUnknownResponseException: The server sent an unrecognizable response. <- System.Xml.XmlException: '\u0001', hexadecimal value 0x01, is an invalid character. Line 1, position 1248. |
| mdx-fault | all six | Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: Parser: The end of the input was reached. |

## Rows read, where the readings do not agree on the count


## The types the driver hands over, against the type the server declared and scoot's kind (.NET 8, as it comes)

| declared in the schema block | scoot's kind (binary reading) | the driver's field type | the value's .NET type | cells |
|---|---|---|---|---|
| `none declared` | bool | Object | Boolean | 2 |
| `none declared` | decimal | Object | Decimal | 10 |
| `none declared` | float | Object | Double | 20 |
| `none declared` | float | Object | Single | 1 |
| `none declared` | int | Object | Byte | 1 |
| `none declared` | int | Object | Int16 | 2 |
| `none declared` | int | Object | Int32 | 21 |
| `none declared` | int | Object | Int64 | 1 |
| `none declared` | null | Object | null | 242 |
| `none declared` | string | Object | String | 3 |
| `none declared` | time | Object | DateTime | 4 |
| `uuid` | null | Guid | null | 406 |
| `xsd:boolean` | bool | Boolean | Boolean | 226 |
| `xsd:boolean` | null | Boolean | null | 200 |
| `xsd:dateTime` | null | DateTime | null | 6 |
| `xsd:dateTime` | time | DateTime | DateTime | 25 |
| `xsd:decimal` | decimal | Decimal | Decimal | 10 |
| `xsd:decimal` | null | Decimal | null | 1 |
| `xsd:double` | float | Double | Double | 14 |
| `xsd:double` | null | Double | null | 4 |
| `xsd:long` | int | Int64 | Int64 | 216 |
| `xsd:long` | null | Int64 | null | 3 |
| `xsd:short` | null | Int16 | null | 200 |
| `xsd:string` | null | String | null | 2220 |
| `xsd:string` | string | String | DateTime | 200 |
| `xsd:string` | string | String | String | 1670 |
| `xsd:unsignedInt` | int | UInt32 | UInt32 | 524 |
| `xsd:unsignedInt` | null | UInt32 | null | 676 |
| `xsd:unsignedShort` | int | UInt16 | UInt16 | 212 |
| `xsd:unsignedShort` | null | UInt16 | null | 200 |

## The cases the ticket names

| statement | row | column | scoot, text | scoot, binary | driver, .NET 8 | driver, .NET 8, `Protocol Format=XML` | driver, .NET Framework | driver, .NET Framework, `Protocol Format=XML` |
|---|---|---|---|---|---|---|---|---|
| dax-alone-c_max | 0 | `[c_max]` | decimal `922337203685477.5807` | decimal `922337203685477.5807` | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) |
| dax-alone-d_negzero | 0 | `[d_negzero]` | float `0` (0000000000000000) | float `-0` (8000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) | Double `0` (0000000000000000) |
| dax-alone-t_third_ms | 0 | `[t_third_ms]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) |
| dax-types | 0 | `[c_four]` | decimal `1234.5678` | decimal `1234.5678` | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) |
| dax-types | 0 | `[c_eight]` | decimal `1.2346` | decimal `1.2346` | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) |
| dax-types | 0 | `[c_third]` | decimal `0.3333` | decimal `0.3333` | Decimal `0.3333` (scale 4, bits 000000000000000000000d05) | Decimal `0.3333` (scale 4, bits 000000000000000000000d05) | Decimal `0.3333` (scale 4, bits 000000000000000000000d05) | Decimal `0.3333` (scale 4, bits 000000000000000000000d05) |
| dax-types | 0 | `[t_ms1]` | time `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, 0 ns beyond a tick) | time `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) |
| dax-types | 0 | `[t_ms789]` | time `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, 0 ns beyond a tick) | time `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, 0 ns beyond a tick) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) |
| dax-types | 0 | `[blank]` | null | null | null | null | null | null |
| mdx-alone-p_cdec | 0 | `[Measures].[p_cdec]` | decimal `1.2346` (printed 1.2346) | decimal `1.2346` | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) |
| mdx-alone-p_csng | 0 | `[Measures].[p_csng]` | float `0.100000001` (3fb999999de51c94 printed 1.00000001E-1) | float `0.10000000149011612` (3fb99999a0000000) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) | Single `0.1` (3dcccccd) |
| mdx-alone-p_ctl | 0 | `[Measures].[p_ctl]` | (no cell) | string `a\u0001b` (3 UTF-16 units) | (no cell) | (no cell) | (no cell) | (no cell) |
| mdx-alone-p_cur | 0 | `[Measures].[p_cur]` | decimal `1234.5678` (printed 1234.5678) | decimal `1234.5678` | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) | Decimal `1234.5678` (scale 4, bits 000000000000000000bc614e) |
| mdx-alone-p_cur_eight | 0 | `[Measures].[p_cur_eight]` | decimal `1.2346` (printed 1.2346) | decimal `1.2346` | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) | Decimal `1.2346` (scale 4, bits 00000000000000000000303a) |
| mdx-alone-p_cur_max | 0 | `[Measures].[p_cur_max]` | decimal `922337203685477.5807` (printed 922337203685477.5807) | decimal `922337203685477.5807` | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) | Decimal `922337203685477.5807` (scale 4, bits 000000007fffffffffffffff) |
| mdx-alone-p_cur_third | 0 | `[Measures].[p_cur_third]` | float `0.3333333333333333` (3fd5555555555555 printed 3.333333333333333E-1) | float `0.3333333333333333` (3fd5555555555555) | Double `0.3333333333333333` (3fd5555555555555) | Double `0.3333333333333333` (3fd5555555555555) | Double `0.33333333333333331` (3fd5555555555555) | Double `0.33333333333333331` (3fd5555555555555) |
| mdx-alone-p_ms | 0 | `[Measures].[p_ms]` | time `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, 0 ns beyond a tick printed 2024-01-01T12:34:56.79) | time `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, 0 ns beyond a tick) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) | DateTime `2024-01-01T12:34:56.7900000` (ticks 638397092967900000, kind Unspecified) |
| mdx-alone-p_ms1 | 0 | `[Measures].[p_ms1]` | time `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, 0 ns beyond a tick printed 2024-01-01T00:00:00) | time `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) | DateTime `2024-01-01T00:00:00.0000000` (ticks 638396640000000000, kind Unspecified) |
| mdx-mixed | 0 | `[Measures].[mix]` | null | null | null | null | null | null |
| mdx-mixed | 1 | `[Measures].[mix]` | null | null | null | null | null | null |
| mdx-mixed | 2 | `[Measures].[mix]` | null | null | null | null | null | null |
| mdx-mixed | 3 | `[Measures].[mix]` | null | null | null | null | null | null |
| mdx-mixed | 4 | `[Measures].[mix]` | null | null | null | null | null | null |
| mdx-mixed | 5 | `[Measures].[mix]` | float `2` (4000000000000000 printed 2.) | float `2` (4000000000000000) | Double `2` (4000000000000000) | Double `2` (4000000000000000) | Double `2` (4000000000000000) | Double `2` (4000000000000000) |
| mdx-mixed | 6 | `[Measures].[mix]` | float `316.57142857142856` (4073c92492492492 printed 3.1657142857142855E2) | float `316.57142857142856` (4073c92492492492) | Double `316.57142857142856` (4073c92492492492) | Double `316.57142857142856` (4073c92492492492) | Double `316.57142857142856` (4073c92492492492) | Double `316.57142857142856` (4073c92492492492) |
| mdx-mixed | 7 | `[Measures].[mix]` | decimal `5842485.1952` (printed 5842485.1952) | decimal `5842485.1952` | Decimal `5842485.1952` (scale 4, bits 000000000000000d9a647df0) | Decimal `5842485.1952` (scale 4, bits 000000000000000d9a647df0) | Decimal `5842485.1952` (scale 4, bits 000000000000000d9a647df0) | Decimal `5842485.1952` (scale 4, bits 000000000000000d9a647df0) |
| mdx-mixed | 8 | `[Measures].[mix]` | string `many` (4 UTF-16 units) | string `many` (4 UTF-16 units) | String `many` (4 UTF-16 units) | String `many` (4 UTF-16 units) | String `many` (4 UTF-16 units) | String `many` (4 UTF-16 units) |
| mdx-mixed | 9 | `[Measures].[mix]` | float `281.42857142857144` (407196db6db6db6e printed 2.8142857142857144E2) | float `281.42857142857144` (407196db6db6db6e) | Double `281.42857142857144` (407196db6db6db6e) | Double `281.42857142857144` (407196db6db6db6e) | Double `281.42857142857144` (407196db6db6db6e) | Double `281.42857142857144` (407196db6db6db6e) |
| mdx-properties | 0 | `[Date].[Date].[Date].[MEMBER_VALUE]` | string `2005-01-01T00:00:00` (19 UTF-16 units) | string `2005-01-01T00:00:00` (19 UTF-16 units) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) | DateTime `2005-01-01T00:00:00.0000000` (ticks 632401344000000000, kind Unspecified) |
| mdx-properties | 0 | `[Date].[Date].[Date].[Day Name]` | string `Saturday` (8 UTF-16 units) | string `Saturday` (8 UTF-16 units) | String `Saturday` (8 UTF-16 units) | String `Saturday` (8 UTF-16 units) | String `Saturday` (8 UTF-16 units) | String `Saturday` (8 UTF-16 units) |
| mdx-properties | 1 | `[Date].[Date].[Date].[MEMBER_VALUE]` | string `2005-01-02T00:00:00` (19 UTF-16 units) | string `2005-01-02T00:00:00` (19 UTF-16 units) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) | DateTime `2005-01-02T00:00:00.0000000` (ticks 632402208000000000, kind Unspecified) |
| mdx-properties | 1 | `[Date].[Date].[Date].[Day Name]` | string `Sunday` (6 UTF-16 units) | string `Sunday` (6 UTF-16 units) | String `Sunday` (6 UTF-16 units) | String `Sunday` (6 UTF-16 units) | String `Sunday` (6 UTF-16 units) | String `Sunday` (6 UTF-16 units) |
| mdx-properties | 2 | `[Date].[Date].[Date].[MEMBER_VALUE]` | string `2005-01-03T00:00:00` (19 UTF-16 units) | string `2005-01-03T00:00:00` (19 UTF-16 units) | DateTime `2005-01-03T00:00:00.0000000` (ticks 632403072000000000, kind Unspecified) | DateTime `2005-01-03T00:00:00.0000000` (ticks 632403072000000000, kind Unspecified) | DateTime `2005-01-03T00:00:00.0000000` (ticks 632403072000000000, kind Unspecified) | DateTime `2005-01-03T00:00:00.0000000` (ticks 632403072000000000, kind Unspecified) |
| mdx-properties | 2 | `[Date].[Date].[Date].[Day Name]` | string `Monday` (6 UTF-16 units) | string `Monday` (6 UTF-16 units) | String `Monday` (6 UTF-16 units) | String `Monday` (6 UTF-16 units) | String `Monday` (6 UTF-16 units) | String `Monday` (6 UTF-16 units) |
| mdx-types | 0 | `[Measures].[p_int]` | int `42` (printed 42) | int `42` | Int16 `42` | Int16 `42` | Int16 `42` | Int16 `42` |
| mdx-types | 0 | `[Measures].[p_dbl]` | float `0.1` (3fb999999999999a printed 1.E-1) | float `0.1` (3fb999999999999a) | Double `0.1` (3fb999999999999a) | Double `0.1` (3fb999999999999a) | Double `0.1` (3fb999999999999a) | Double `0.1` (3fb999999999999a) |
| mdx-types | 0 | `[Measures].[p_str]` | string `héllo <&> 日本 😀` (15 UTF-16 units) | string `héllo <&> 日本 😀` (15 UTF-16 units) | String `héllo <&> 日本 😀` (15 UTF-16 units) | String `héllo <&> 日本 😀` (15 UTF-16 units) | String `héllo <&> 日本 😀` (15 UTF-16 units) | String `héllo <&> 日本 😀` (15 UTF-16 units) |
| mdx-types | 0 | `[Measures].[p_date]` | time `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, 0 ns beyond a tick printed 2024-02-29T13:14:15) | time `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, 0 ns beyond a tick) | DateTime `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, kind Unspecified) | DateTime `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, kind Unspecified) | DateTime `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, kind Unspecified) | DateTime `2024-02-29T13:14:15.0000000` (ticks 638448092550000000, kind Unspecified) |
| mdx-types | 0 | `[Measures].[p_bool]` | bool `true` (printed true) | bool `true` | Boolean `true` | Boolean `true` | Boolean `true` | Boolean `true` |
| mdx-types | 0 | `[Measures].[p_null]` | null | null | null | null | null | null |
