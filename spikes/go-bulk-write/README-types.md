# Prototype: does the vector encoder land every target type as the extension does?

Throwaway, for the ticket [Does the vector encoder land every target type as the extension does, with char and varchar sent as nvarchar on the wire?](https://github.com/druarnfield/scoot/issues/185). Never merged. It extends the encoder of [`README-encoder.md`](README-encoder.md) (issue #172); read that first.

Everything here ran on the dev machine against the compose SQL Server 2019 (15.0.4520), database `scoot_bulkwrite`, with DuckDB 2.0.1 and the `mssql` extension v0.3.0 driven as scoot drives it (`mssql_insert_bcp_threshold = 1`, a single row written twice and one deleted). The floor and a second run of the whole comparison were then run on a GitHub `ubuntu-24.04` runner (4 cores, SQL Server 2019 in a container, run 50801170015), with the owner's go-ahead. Nothing ran on SQL Server 2017.

## Answer

**Yes to both. The values match once the encoder copies two things from the extension, and with `nvarchar` on the wire the text table is within the floor on a 4-core GitHub runner at one, four and eight connections (1.02, 0.83 and 0.97 of the extension's time).**

1. **It must declare the wire types the extension declares,** not the column's own. The extension sends six kinds of column as another type and lets the server convert; an encoder that writes the column's own type lands different values in `datetime` and `smalldatetime`.
2. **It must round a time finer than the wire type as the extension does,** which is not one rule (below).

With both, **2,628 of the 2,696 cells the check before writing lets through land byte for byte as the extension's, and none lands differently**, across 88 target column types, each nullable and `NOT NULL`. Of the other 68, both paths refuse 48, and the extension cuts 20 that the server refuses under the encoder, all in a UTF-8 collation. A separate probe of 61,200 timestamps around every rounding tie into each of ten date and time types, and 1,020 times into each of `time(0)` to `time(7)`, found no cell that differs in 620,160 ([`round-probe.md`](round-probe.md)). The runner's run of both gave the same counts in every verdict ([`type-cells-gha.jsonl`](type-cells-gha.jsonl), [`round-probe-gha.md`](round-probe-gha.md)).

## The wire types

Read from the extension's own debug log (`MSSQL_DEBUG=1`), which prints each `INSERT BULK` it sends.

| Target column | What the extension declares, and the encoder now does |
|---|---|
| `money` | `decimal(19,4)` |
| `smallmoney` | `decimal(10,4)` |
| `datetime` | `datetime2(3)` |
| `smalldatetime` | `datetime2(0)` |
| `char(n)`, `varchar(n)` to 4000, not a UTF-8 collation | `nvarchar(n)` |
| `varchar(n)` over 4000 and `varchar(max)`, not a UTF-8 collation | `nvarchar(max)` |
| `char(n)`, `varchar(n)`, `varchar(max)` in a UTF-8 collation | `varchar` of the same length in the column's collation, the UTF-8 bytes as they are |
| `nchar(n)` | `nvarchar(n)` |
| `binary(n)` | `varbinary(n)` |
| `numeric(p,s)` | `decimal(p,s)` |
| every other type | the column's own |

It also asks for `TABLOCK, ROWS_PER_BATCH = 102400, CHECK_CONSTRAINTS, FIRE_TRIGGERS, KEEP_NULLS`. go-mssqldb's bulk copy asks for none of the last three unless told to; the encoder here sets them. `KEEP_NULLS` is the one that could change a value: without it a NULL sent to a column with a default lands as the default.

**`nvarchar` on the wire is accepted** for a `char`, a `varchar`, a `varchar(8000)` and a `varchar(max)` column in every collation tried: `Latin1_General_CI_AS` and `SQL_Latin1_General_CP1_CI_AS` (code page 1252), `Cyrillic_General_CI_AS` (1251), `Thai_CI_AS` (874), `Japanese_CI_AS` (932, double-byte), `Chinese_PRC_CI_AS` (936, double-byte) and `Latin1_General_100_CI_AS_SC_UTF8`. The landed bytes equal the extension's in every cell, among them characters the code page lacks, which the server replaces the same way on both paths (`Ā` as `A`, `ｆｕｌｌ` as `full`, `Ω√∞` as `Ov8`, `😀` as `??`, in 1252). In the UTF-8 collation, UTF-8 bytes sent as they are and UTF-16 sent as `nvarchar` land the same bytes.

**The fallback (scoot encoding the code page itself) does not land the same** where a character has no exact place in the code page: the encoder's own 1252 writes `?` where the server writes its nearest character (20 cells: `Ā`, `ｆｕｌｌ`, `Ω√∞`). The check before writing fails such a character in an overridden column, and a carried column cannot hold one, so this is not reachable today; it is still a reason to prefer `nvarchar`.

## What the driver addition must grow

`Bulk.Start` cannot do this: the driver builds `INSERT BULK` and the column metadata from the column's own type in one function, `sendBulkCommand`, with nowhere to step in. [`driverpatch/bulkraw.go`](driverpatch/bulkraw.go) grows from about 40 lines to about 125, still one new file with nothing existing edited:

- **`Bulk.StartAs(wire)`**: the caller's function may change a column's type token, size, precision and scale before the statement and the metadata are sent. It repeats the body of `sendBulkCommand` (about 70 lines). The alternative is a three-line edit inside that function, which makes the fork a patch to an existing file.
- **`BulkColumn.ColumnTypeId`**: the column's own type beside the one declared, because the rounding depends on it (a `datetime` column sent as `datetime2(3)` rounds differently from a `datetime2(3)` column).

## A time finer than the column holds

The extension rounds; it never cuts. Measured by loading every microsecond of one second through it at each scale, from five base times ([`round.go`](round.go), `-rounddump`):

| Target column | What the extension lands | 
|---|---|
| `datetime2(0)` | The nearest second, counted from 1970, a tie away from 1970: `2024-…:56.5` lands `:57`, `1960-…:56.5` lands `:56`. |
| `datetime2(3)` | The nearest millisecond, the same way: before 1970 a tie goes to the earlier one. |
| `datetime2(1)`, `datetime2(2)` | Rounded twice: to the millisecond as above, then to the column's scale with a tie to the later value. `.0495` lands `.1` in `datetime2(1)` (`.0495` exactly lands `.0` before 1970). |
| `datetime2(4)`, `datetime2(5)` | The nearest unit, a tie to the later one, before 1970 as after. |
| `time(0)` to `time(5)` | The nearest unit, once, a tie to the later one. A time that rounds to 24:00:00 lands as the last time the column holds (`23:59:59.5` as `23:59:59` in `time(0)`). |
| `datetime` | To the nearest millisecond, a tie to the later one, sent as `datetime2(3)`; the server then rounds to its three-hundredths. `…56.0015` lands `.003`, where the nearest three-hundredth is `.000`. |
| `smalldatetime` | To the nearest second, a tie to the later one, sent as `datetime2(0)`; the server then rounds to the minute. `12:34:29.5` lands `12:35`. |
| `datetime2(6)`, `time(6)`, `time(7)`, `datetimeoffset(6)` | Nothing to round. |

The encoder's `stamp` function does exactly this and is the whole of what a build must copy. The check before writing never tests loss of precision, so all of these values reach the load today.

## Every cell

[`type-cells.jsonl`](type-cells.jsonl) has every cell: the value sent, what each path landed as bytes and as text, each path's error, and whether the check before writing rejects the value today. [`type-check-raw.md`](type-check-raw.md) is the harness's own summary, a line a case and then every cell that is not simply the same.

| Target column | Cells | Let through by the check: same | refused by both | extension lands, encoder refused | different | Rejected by the check: same | refused by both | extension lands, encoder refused |
|---|---|---|---|---|---|---|---|---|
| `bit` | 6 | 5 | 0 | 0 | 0 | 0 | 1 | 0 |
| `tinyint` | 12 | 11 | 0 | 0 | 0 | 0 | 1 | 0 |
| `smallint` | 12 | 11 | 0 | 0 | 0 | 0 | 1 | 0 |
| `int` | 12 | 11 | 0 | 0 | 0 | 0 | 1 | 0 |
| `bigint` | 12 | 11 | 0 | 0 | 0 | 0 | 1 | 0 |
| `decimal` | 204 | 187 | 0 | 0 | 0 | 0 | 17 | 0 |
| `numeric` | 72 | 66 | 0 | 0 | 0 | 0 | 6 | 0 |
| `money` | 32 | 23 | 8 | 0 | 0 | 0 | 1 | 0 |
| `smallmoney` | 22 | 13 | 8 | 0 | 0 | 0 | 1 | 0 |
| `float` | 32 | 25 | 0 | 0 | 0 | 0 | 7 | 0 |
| `real` | 32 | 25 | 0 | 0 | 0 | 0 | 7 | 0 |
| `date` | 44 | 27 | 0 | 0 | 0 | 0 | 17 | 0 |
| `datetime2` | 570 | 441 | 0 | 0 | 0 | 0 | 121 | 8 |
| `datetime` | 76 | 59 | 0 | 0 | 0 | 6 | 11 | 0 |
| `smalldatetime` | 64 | 37 | 6 | 0 | 0 | 4 | 17 | 0 |
| `time` | 432 | 408 | 0 | 0 | 0 | 0 | 24 | 0 |
| `datetimeoffset` | 24 | 15 | 0 | 0 | 0 | 0 | 9 | 0 |
| `uniqueidentifier` | 16 | 15 | 0 | 0 | 0 | 0 | 1 | 0 |
| `nvarchar` | 164 | 151 | 0 | 0 | 0 | 0 | 3 | 10 |
| `nchar` | 32 | 23 | 0 | 0 | 0 | 0 | 1 | 8 |
| `char`, `varchar` in `Latin1_General_CI_AS` | 164 | 148 | 0 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Latin1_General_CI_AS`, the encoder's own code page 1252 | 164 | 128 | 0 | 0 | 20 | 0 | 6 | 10 |
| `char`, `varchar` in `SQL_Latin1_General_CP1_CI_AS` | 164 | 148 | 0 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Cyrillic_General_CI_AS` | 164 | 148 | 0 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Thai_CI_AS` | 164 | 148 | 0 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Japanese_CI_AS` | 176 | 148 | 12 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Chinese_PRC_CI_AS` | 176 | 146 | 14 | 0 | 0 | 0 | 6 | 10 |
| `char`, `varchar` in `Latin1_General_100_CI_AS_SC_UTF8` | 176 | 140 | 0 | 20 | 0 | 0 | 4 | 12 |
| `char`, `varchar` in `Latin1_General_100_CI_AS_SC_UTF8`, UTF-16 on the wire | 176 | 140 | 0 | 20 | 0 | 0 | 4 | 12 |
| `binary` | 14 | 11 | 0 | 0 | 0 | 0 | 1 | 2 |
| `varbinary` | 34 | 27 | 0 | 0 | 0 | 0 | 3 | 4 |
| **all** | **3442** | **2896** | **48** | **40** | **20** | **10** | **302** | **126** |

The counts above the table's last row include two extra runs of the same cases: Latin1 with the encoder's own code page, and the UTF-8 collation with UTF-16 on the wire. Without them there are 3,102 cells.

Each case is a target column type with the DuckDB type scoot stages for it, a list of values at the edges of its range, and a NULL; it runs once with the column nullable and once `NOT NULL`. Values the check rejects today are in the lists too, marked, each sent in a copy of its own so that what each path would do with it is on record.

## Values and the check before writing

**Nothing new must be rejected to keep a loaded value the same, and nothing rejected today need be allowed.** No value the check lets through lands differently under the encoder. What changes is what stands behind the check.

**Rejected today, and still to be rejected.** The check is no longer the only thing that stops them, except where noted.

| Value | The extension | The encoder |
|---|---|---|
| A string or binary longer than its column (`nvarchar`, `nchar`, `varchar`, `char`, `varbinary`, `binary`) | **Cuts it, no error** (126 cells) | The server refuses the copy: error 4815 (invalid column length) or 2628 (would be truncated) |
| A NULL in a `NOT NULL` column | The server refuses (515) | The server refuses (515); for `bit`, the integers, `float` and `real` the encoder refuses first, since their `NOT NULL` wire form has no NULL |
| A `float` or `real` that is NaN or infinite | Refuses | The server refuses, with an error that names no table (`OLE DB provider 'STREAM' … invalid data for column '[!BulkInsert].v'`) |
| A `date`, `datetime2` or `datetimeoffset` outside 0001 to 9999 | Refuses | **The encoder must refuse it itself.** Before it was given a range test it landed another date with no error (`infinity` as `1969-12-31`, year 47937 as 2003). A build keeps that test in the encoder or the check is load-bearing here. |
| A `datetime2(0)` to `(3)` one microsecond before year 1 | Lands `0001-01-01 00:00:00` | Refuses |
| A `datetime2(n)` that rounds into year 10000 | Refuses | Refuses |
| A `datetime` or `smalldatetime` outside its range | The server refuses the conversion | The same error |
| A `datetime` in the last two milliseconds of 9999, or a `datetime` or `smalldatetime` that rounds up to the first instant of its range | Lands the nearest value in range (`9999-12-31 23:59:59.999` as `.997`) | The same value |
| A `time` of 24:00:00 | Refuses | Refuses |

**Let through today, and refused at the load by both paths.** The check could say these in its own words; it does not have to.

| Value | What happens on both paths |
|---|---|
| A `money` beyond ±922,337,203,685,477.5807 or a `smallmoney` beyond ±214,748.3647. Both are staged as a decimal that holds more: `DECIMAL(19,4)` to ±999,999,999,999,999.9999, `DECIMAL(10,4)` to ±999,999.9999. | The server refuses: arithmetic overflow converting numeric to `money` |
| A `smalldatetime` from `2079-06-06 23:59:29.5` to `23:59:30`. The check's bound is `23:59:30`; the value is rounded to the second first, so the real one is half a second earlier. | The server refuses the conversion |
| In a double-byte collation, a `char` or `varchar` value within the column's length in characters and over it in bytes | The server refuses: 2628, would be truncated |

**Let through today, and different.** One class, not reachable as scoot stands.

| Value | The extension | The encoder |
|---|---|---|
| In a UTF-8 collation, a `char` or `varchar` value within the column's length in characters and over it in bytes (`naïve Zoë` into `char(10)`) | **Cuts it at the byte bound, no error** (20 cells) | The server refuses: 2628 |

A column override cannot declare `char` or `varchar` where the database's default collation is UTF-8, and a carried column's values already fitted the same bound in bytes, so no pipeline reaches this.

**Quirks looked for and not found.** A subnormal `float` and `real`, a −0, the largest and smallest of each, a string ending in a backslash before a line break, a NUL inside a string, an empty string, trailing spaces, a `uniqueidentifier` with its top bit set, 3,000,000-character `(max)` values: all land the same bytes on both paths.

## The floor

**Met on the runner at one, four and eight connections. On the dev machine it is met at one and four and missed at eight, on runs too uneven to rest on.**

On a GitHub `ubuntu-24.04` runner (4 cores, client and SQL Server 2019 on one machine, 1-minute load 2.1 to 4.0), five runs a cell interleaved with the extension, median seconds (range) and the ratio to the extension's median:

| Connections | Extension | Encoder, `nvarchar` on the wire | | Encoder, its own code page 1252 | |
|---|---|---|---|---|---|
| 1 | 6.09 (5.88 to 7.14) | 6.23 (6.15 to 7.36) | 1.02 | 5.16 (4.99 to 6.08) | 0.85 |
| 4 | 4.17 (3.55 to 4.80) | 3.44 (3.38 to 4.16) | 0.83 | 3.36 (3.12 to 3.44) | 0.81 |
| 8 | 3.93 (3.74 to 4.14) | 3.79 (3.47 to 4.16) | 0.97 | 3.35 (3.32 to 3.64) | 0.85 |

CPU in the process there was 3.0 to 3.7 s for the encoder with `nvarchar` against 3.2 to 4.0 for the extension, and peak memory 607 to 637 MiB against 629 to 653. Raw runs: [`results-gha-types185.jsonl`](results-gha-types185.jsonl).

On the dev machine, against the compose SQL Server 2019:

The text table (2,000,000 rows, six `varchar(60)` columns in `Latin1_General_CI_AS` and two `nvarchar(60)`), into a typed bare heap, 16 K packets, one scan handing its chunks to the connections, on both machines. Eight runs a cell here; bold is over the floor of 1.25.

| Connections | Extension | Encoder, `nvarchar` on the wire | | Encoder, its own code page 1252 | |
|---|---|---|---|---|---|
| 1 | 12.84 (10.76 to 30.80) | 12.56 (11.52 to 14.10) | 0.98 | 9.51 (9.17 to 15.07) | 0.74 |
| 4 | 4.02 (3.50 to 9.68) | 3.81 (3.55 to 6.00) | 0.95 | 4.00 (2.95 to 9.49) | 0.99 |
| 8 | 3.04 (2.51 to 12.71) | 4.58 (3.44 to 5.70) | **1.51** | 3.47 (3.01 to 4.46) | 1.14 |

- **The machine was shared and uneven:** its 1-minute load ran from 2.5 to 9.5 across the runs, and the extension's own runs at eight connections spread from 2.5 to 12.7 s. Issue #172 found this machine's eight-connection ratios unreliable for the same reason, and judged the floor on a 4-core runner.
- **`nvarchar` on the wire costs the encoder more than its own code page at eight connections** (4.58 s against 3.47, and 13.9 s of CPU in the process against 11.9; the extension used 8.3). It is twice the bytes for each `varchar` column, which the extension sends too.
- **Every run landed 2,000,000 rows with one checksum** across the three paths.
- Peak memory: 684 to 755 MiB for the encoder against 618 to 644 for the extension.

Raw runs, each with its load average: [`results-types185.jsonl`](results-types185.jsonl).

## What was built

- **`encoder.go`**: now also `real`, `money` and `smallmoney`, `datetime` and `smalldatetime`, `time(n)`, `datetimeoffset(n)` (always at `+00:00`, as the extension), `uniqueidentifier`, `tinyint` from DuckDB's unsigned byte, `char`, `nchar` and `binary`. `wire` is the table above; `stamp` is the rounding. `-wire native` sends each column's own type instead (the fallback, and how the first comparison ran); `-round halfup` rounds once.
- **`types.go`** (`-typecheck`): the cell-by-cell comparison.
- **`round.go`** (`-roundprobe`, `-rounddump`): the rounding probe, and the dump that found the extension's rule.
- **`driverpatch/bulkraw.go`**: `StartAs` and `ColumnTypeId`.

## Not done

- **SQL Server 2017.** It has no UTF-8 collations; everything else should be the same and was not run.
- **`datetimeoffset` at a scale other than 6** and any offset other than `+00:00`: no target definition has them.
- **Collations beyond the seven above.** `nvarchar` on the wire leaves the code page to the server, so none needs a table in scoot.
- **Cancel during a copy.**

## Running it

```sh
./patch-driver.sh && go build -o bulkwrite . && . ./env.sh
GODEBUG=asyncpreemptoff=1 ./bulkwrite -rows 1000 -typecheck > type-check-raw.md     # every cell to type-cells.jsonl
GODEBUG=asyncpreemptoff=1 ./bulkwrite -rows 1000 -roundprobe > round-probe.md
GODEBUG=asyncpreemptoff=1 ./bulkwrite -rows 1000 -rounddump
MSSQL_DEBUG=1 GODEBUG=asyncpreemptoff=1 ./bulkwrite -rows 1000 -typecheck 2>&1 | grep -a 'INSERT BULK'   # what the extension declares
OUT=results-types185.jsonl ./run.sh types185 8
```
