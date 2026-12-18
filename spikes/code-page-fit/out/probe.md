# Code page fit

DuckDB 2.0.1, mssql v0.3.0. Microsoft SQL Server 2019 (RTM-CU32-GDR) (KB5136060) - 15.0.4520.7 (X64).

The database default collation is `SQL_Latin1_General_CP1_CI_AS`, code page 1252, read with `DATABASEPROPERTYEX` and `COLLATIONPROPERTY`.

## 1. What each code page holds, asked of the server

For every code point U+0000–U+FFFF outside the surrogates, the server casts `NCHAR(i)` to `varchar` in the collation and back, and keeps the ones that come back unchanged under a binary comparison. One query per collation; the time is the whole query, read into DuckDB.

| Collation | Code page | Code points that fit | Ranges | Bytes each (code points of n bytes) | U+1F600 | Query time |
|---|---|---|---|---|---|---|
| `SQL_Latin1_General_CP1_CI_AS` | 1252 | 256 | 22 | 256 of 1 | does not fit | 591 ms |
| `Latin1_General_CI_AS` | 1252 | 256 | 22 | 256 of 1 | does not fit | 290 ms |
| `SQL_Latin1_General_CP850_CI_AS` | 850 | 256 | 31 | 256 of 1 | does not fit | 292 ms |
| `SQL_Latin1_General_CP437_CI_AS` | 437 | 256 | 59 | 256 of 1 | does not fit | 294 ms |
| `Polish_CI_AS` | 1250 | 256 | 60 | 256 of 1 | does not fit | 424 ms |
| `Cyrillic_General_CI_AS` | 1251 | 256 | 25 | 256 of 1 | does not fit | 311 ms |
| `Greek_CI_AS` | 1253 | 256 | 30 | 256 of 1 | does not fit | 409 ms |
| `Turkish_CI_AS` | 1254 | 256 | 26 | 256 of 1 | does not fit | 373 ms |
| `Hebrew_CI_AS` | 1255 | 256 | 29 | 256 of 1 | does not fit | 373 ms |
| `Arabic_CI_AS` | 1256 | 256 | 44 | 256 of 1 | does not fit | 294 ms |
| `Lithuanian_CI_AS` | 1257 | 256 | 57 | 256 of 1 | does not fit | 301 ms |
| `Vietnamese_CI_AS` | 1258 | 256 | 41 | 256 of 1 | does not fit | 335 ms |
| `Thai_CI_AS` | 874 | 256 | 13 | 256 of 1 | does not fit | 436 ms |
| `Japanese_CI_AS` | 932 | 9402 | 4249 | 196 of 1, 9206 of 2 | does not fit | 346 ms |
| `Chinese_PRC_CI_AS` | 936 | 24070 | 142 | 130 of 1, 23940 of 2 | does not fit | 345 ms |
| `Korean_Wansung_CI_AS` | 949 | 17366 | 3390 | 130 of 1, 17236 of 2 | does not fit | 310 ms |
| `Chinese_Taiwan_Stroke_CI_AS` | 950 | 19840 | 3806 | 130 of 1, 19710 of 2 | does not fit | 333 ms |
| `Latin1_General_100_CI_AS_SC_UTF8` | 65001 | 63488 | 2 | 128 of 1, 1920 of 2, 61440 of 3 | fits | 408 ms |

## 2. The same set through the bulk `INSERT`

Every code point U+0001–U+FFFF outside the surrogates was written as a one-character string into a `varchar(8)` column of each collation with one bulk `INSERT` through the extension. No statement raised an error.

| Collation | Rows written | Landed unchanged | Against the CAST set | Landed changed | …of which `?` | Examples of a lookalike |
|---|---|---|---|---|---|---|
| `SQL_Latin1_General_CP1_CI_AS` | 63487 | 255 | same | 63232 | 62791 | U+03A9 → `O`; U+FF21 → `A`; U+0100 → `A`; U+0101 → `a` |
| `Latin1_General_CI_AS` | 63487 | 255 | same | 63232 | 62791 | U+03A9 → `O`; U+FF21 → `A`; U+0100 → `A`; U+0101 → `a` |
| `SQL_Latin1_General_CP850_CI_AS` | 63487 | 255 | same | 63232 | 62764 | U+03A9 → `O`; U+2013 → `-`; U+FF21 → `A`; U+0100 → `A` |
| `SQL_Latin1_General_CP437_CI_AS` | 63487 | 255 | same | 63232 | 62760 | U+2013 → `-`; U+FF21 → `A`; U+00A4 → ``; U+00A6 → `▌` |
| `Polish_CI_AS` | 63487 | 255 | same | 63232 | 62797 | U+FF21 → `A`; U+00A1 → `!`; U+00A2 → `c`; U+00A3 → `L` |
| `Cyrillic_General_CI_AS` | 63487 | 255 | same | 63232 | 62849 | U+FF21 → `A`; U+00C0 → `A`; U+00C1 → `A`; U+00C2 → `A` |
| `Greek_CI_AS` | 63487 | 255 | same | 63232 | 62867 | U+FF21 → `A`; U+00B4 → `/`; U+00C0 → `A`; U+00C1 → `A` |
| `Turkish_CI_AS` | 63487 | 255 | same | 63232 | 62795 | U+FF21 → `A`; U+00DD → `Y`; U+00FD → `y`; U+0100 → `A` |
| `Hebrew_CI_AS` | 63487 | 255 | same | 63232 | 63137 | U+FF21 → `A`; U+00A4 → `₪`; U+0191 → `F`; U+FF01 → `!` |
| `Arabic_CI_AS` | 63487 | 255 | same | 63232 | 62945 | U+FF21 → `A`; U+00C0 → `A`; U+00C2 → `A`; U+00C7 → `C` |
| `Lithuanian_CI_AS` | 63487 | 255 | same | 63232 | 63139 | U+FF21 → `A`; U+FF01 → `!`; U+FF02 → `"`; U+FF03 → `#` |
| `Vietnamese_CI_AS` | 63487 | 255 | same | 63232 | 63139 | U+FF21 → `A`; U+FF01 → `!`; U+FF02 → `"`; U+FF03 → `#` |
| `Thai_CI_AS` | 63487 | 255 | same | 63232 | 63095 | U+FF21 → `A`; U+00A7 → ``; U+00B6 → ``; U+203C → `` |
| `Japanese_CI_AS` | 63487 | 9401 | same | 54086 | 54001 | U+00A1 → `!`; U+00A2 → `￠`; U+00A3 → `￡`; U+00A5 → `\` |
| `Chinese_PRC_CI_AS` | 63487 | 24069 | same | 39418 | 39006 | U+00A2 → `￠`; U+00A3 → `￡`; U+00A5 → `￥`; U+00A6 → `\|` |
| `Korean_Wansung_CI_AS` | 63487 | 17365 | same | 46122 | 45728 | U+00A2 → `￠`; U+00A3 → `￡`; U+00A5 → `￥`; U+00A6 → `\|` |
| `Chinese_Taiwan_Stroke_CI_AS` | 63487 | 19839 | same | 43648 | 43168 | U+00A1 → `!`; U+00A2 → `￠`; U+00A3 → `￡`; U+00A5 → `￥` |
| `Latin1_General_100_CI_AS_SC_UTF8` | 63487 | 63487 | same | 0 | 0 |  |

## 3. A code page table from elsewhere, against the server

Python's codec for the same code page stands in for a table built into scoot (Go's `x/text` tables were not run). A code point fits the codec when it encodes and decodes back to itself.

| Collation | Codec | Server | Codec | Server only | Codec only |
|---|---|---|---|---|---|
| `SQL_Latin1_General_CP1_CI_AS` | cp1252 | 256 | 251 | U+0081 U+008D U+008F U+0090 U+009D | none |
| `Latin1_General_CI_AS` | cp1252 | 256 | 251 | U+0081 U+008D U+008F U+0090 U+009D | none |
| `SQL_Latin1_General_CP850_CI_AS` | cp850 | 256 | 256 | none | none |
| `SQL_Latin1_General_CP437_CI_AS` | cp437 | 256 | 256 | none | none |
| `Polish_CI_AS` | cp1250 | 256 | 251 | U+0081 U+0083 U+0088 U+0090 U+0098 | none |
| `Cyrillic_General_CI_AS` | cp1251 | 256 | 255 | U+0098 | none |
| `Greek_CI_AS` | cp1253 | 256 | 239 | U+0081 U+0088 U+008A U+008C U+008D U+008E U+008F U+0090 … | none |
| `Turkish_CI_AS` | cp1254 | 256 | 249 | U+0081 U+008D U+008E U+008F U+0090 U+009D U+009E | none |
| `Hebrew_CI_AS` | cp1255 | 256 | 233 | U+0081 U+008A U+008C U+008D U+008E U+008F U+0090 U+009A … | none |
| `Arabic_CI_AS` | cp1256 | 256 | 256 | none | none |
| `Lithuanian_CI_AS` | cp1257 | 256 | 244 | U+0081 U+0083 U+0088 U+008A U+008C U+0090 U+0098 U+009A … | none |
| `Vietnamese_CI_AS` | cp1258 | 256 | 247 | U+0081 U+008A U+008D U+008E U+008F U+0090 U+009A U+009D … | none |
| `Thai_CI_AS` | cp874 | 256 | 225 | U+0081 U+0082 U+0083 U+0084 U+0086 U+0087 U+0088 U+0089 … | none |
| `Japanese_CI_AS` | cp932 | 9402 | 9402 | none | none |
| `Chinese_PRC_CI_AS` | cp936 | 24070 | 21919 | U+20AC U+E000 U+E001 U+E002 U+E003 U+E004 U+E005 U+E006 … | none |
| `Korean_Wansung_CI_AS` | cp949 | 17366 | 17176 | U+0080 U+E000 U+E001 U+E002 U+E003 U+E004 U+E005 U+E006 … | none |
| `Chinese_Taiwan_Stroke_CI_AS` | cp950 | 19840 | 13870 | U+0080 U+E000 U+E001 U+E002 U+E003 U+E004 U+E005 U+E006 … | U+0401 U+0414 U+0415 U+0416 U+0417 U+0418 U+0419 U+041A … |
| `Latin1_General_100_CI_AS_SC_UTF8` | utf-8 | 63488 | 63488 | none | none |

## 4. A regular expression built from the server's set

`regexp_matches(col, '[^…]')`, the class listing every range that fits. Tested against every BMP code point one at a time: it must flag exactly the code points the server does not hold. The last column is whether it flags `a😀b`.

| Collation | Ranges | Pattern length | Flags exactly the misfits | Flags U+1F600 |
|---|---|---|---|---|
| `SQL_Latin1_General_CP1_CI_AS` | 22 | 249 | exact | True |
| `Latin1_General_CI_AS` | 22 | 249 | exact | True |
| `SQL_Latin1_General_CP850_CI_AS` | 31 | 276 | exact | True |
| `SQL_Latin1_General_CP437_CI_AS` | 59 | 561 | exact | True |
| `Polish_CI_AS` | 60 | 659 | exact | True |
| `Cyrillic_General_CI_AS` | 25 | 297 | exact | True |
| `Greek_CI_AS` | 30 | 343 | exact | True |
| `Turkish_CI_AS` | 26 | 310 | exact | True |
| `Hebrew_CI_AS` | 29 | 335 | exact | True |
| `Arabic_CI_AS` | 44 | 433 | exact | True |
| `Lithuanian_CI_AS` | 57 | 653 | exact | True |
| `Vietnamese_CI_AS` | 41 | 472 | exact | True |
| `Thai_CI_AS` | 13 | 176 | exact | True |
| `Japanese_CI_AS` | 4249 | 47948 | exact | True |
| `Chinese_PRC_CI_AS` | 142 | 1692 | exact | True |
| `Korean_Wansung_CI_AS` | 3390 | 35778 | exact | True |
| `Chinese_Taiwan_Stroke_CI_AS` | 3806 | 53497 | exact | True |
| `Latin1_General_100_CI_AS_SC_UTF8` | 2 | 34 | exact | True |

## 5. Cost on 10,000,000 rows

Three string columns of about 40 characters, 10,000,000 rows, in-memory DuckDB, best of three. One row of the Latin and Japanese columns carries `Ω`, which neither code page 1252 nor the search should miss (932 holds it). The result column is what the query returned.

| Query | Time | Result |
|---|---|---|
| baseline: `max(length(col))`, Latin text | 0.04 s | (42,) |
| baseline: `max(length(col))`, ASCII text | 0.02 s | (50,) |
| baseline: `max(length(col))`, Japanese text | 0.04 s | (27,) |
| code page 1252 class, ASCII text | 0.26 s | (0, None) |
| code page 1252 class, Latin text | 0.27 s | (1, 'Customer 9999999 Straße Ünïcödé café 404 Ω') |
| code page 932 class, Japanese text | 0.47 s | (0, None) |
| code page 932 class, Latin text | 0.22 s | (10000000, 'Customer 0 Straße Ünïcödé café 0') |
| ASCII pre-filter, then 1252 class, ASCII text | 0.55 s | (0,) |
| ASCII pre-filter, then 1252 class, Latin text | 0.39 s | (1,) |
