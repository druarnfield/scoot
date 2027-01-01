## The readings

| reading | statements read | statements refused | cells |
|---|---|---|---|
| adomd-net8 | 56 | 7 | 6519 |
| msolap-bytes-by-scoot | 57 | 6 | 6520 |
| msolap-net48 | 57 | 6 | 6320 |
| msolap-net48-xml | 56 | 7 | 6319 |
| msolap-net8 | 57 | 6 | 6320 |
| msolap-through-relay | 57 | 6 | 6320 |
| scoot-binary | 57 | 6 | 6520 |
| scoot-binary-landed | 48 | 13 | 483 |
| scoot-binary-landed-ruled | 48 | 13 | 483 |
| scoot-text | 56 | 7 | 6519 |
| scoot-text-landed | 48 | 13 | 483 |
| scoot-text-landed-ruled | 48 | 13 | 483 |

## By bits: scoot's text reader against its binary reader

6519 cells in both, 8 differ.

| statement | row | column | scoot-text | scoot-binary | msolap-net48 |
|---|---|---|---|---|---|
| dax-alone-d_nan | 0 | `[d_nan]` | float `NaN` (7ff8000000000001) | float `NaN` (fff8000000000000 sent as SQL-FLOAT) | Double `NaN` (fff8000000000000) in Double |
| dax-alone-d_negzero | 0 | `[d_negzero]` | float `0` (0000000000000000) | float `-0` (8000000000000000 sent as SQL-FLOAT) | Double `0` (8000000000000000) in Double |
| mdx-alone-p_csng | 0 | `[Measures].[p_csng]` | float `0.100000001` (3fb999999de51c94 printed 1.00000001E-1) | float `0.10000000149011612` (3fb99999a0000000 sent as SQL-REAL) | Single `0.1` (3dcccccd) in Object |
| mdx-alone-p_nan | 0 | `[Measures].[p_nan]` | float `NaN` (7ff8000000000001 printed NaN) | float `NaN` (fff8000000000000 sent as SQL-FLOAT) | Double `NaN` (fff8000000000000) in Object |
| mdx-alone-p_negzero | 0 | `[Measures].[p_negzero]` | float `0` (0000000000000000 printed 0) | float `-0` (8000000000000000 sent as SQL-FLOAT) | Double `0` (8000000000000000) in Object |
| mdx-alone-p_real_max | 0 | `[Measures].[p_real_max]` | float `3.40282347e+38` (47efffffe091ff3d printed 3.40282347E38) | float `3.4028234663852886e+38` (47efffffe0000000 sent as SQL-REAL) | Single `3.40282347E+38` (7f7fffff) in Object |
| mdx-alone-p_real_min | 0 | `[Measures].[p_real_min]` | float `1.40129846e-45` (369ffffffe57d2bc printed 1.40129846E-45) | float `1.401298464324817e-45` (36a0000000000000 sent as SQL-REAL) | Single `1.401298E-45` (00000001) in Object |
| mdx-alone-p_real_third | 0 | `[Measures].[p_real_third]` | float `0.333333343` (3fd555555fb67c87 printed 3.33333343E-1) | float `0.3333333432674408` (3fd5555560000000 sent as SQL-REAL) | Single `0.333333343` (3eaaaaab) in Object |

## As landed: the extract table filled by the text reader against the one filled by the binary reader

483 cells in both, 8 differ.

| statement | row | column | scoot-text-landed | scoot-binary-landed |
|---|---|---|---|---|
| dax-alone-d_nan | 0 | `d_nan` | float64 `NaN` (7ff8000000000001) in DOUBLE | float64 `NaN` (fff8000000000000) in DOUBLE |
| dax-alone-d_negzero | 0 | `d_negzero` | float64 `0` (0000000000000000) in DOUBLE | float64 `-0` (8000000000000000) in DOUBLE |
| mdx-alone-p_csng | 0 | `p_csng` | float64 `0.100000001` (3fb999999de51c94) in DOUBLE | float64 `0.10000000149011612` (3fb99999a0000000) in DOUBLE |
| mdx-alone-p_nan | 0 | `p_nan` | float64 `NaN` (7ff8000000000001) in DOUBLE | float64 `NaN` (fff8000000000000) in DOUBLE |
| mdx-alone-p_negzero | 0 | `p_negzero` | float64 `0` (0000000000000000) in DOUBLE | float64 `-0` (8000000000000000) in DOUBLE |
| mdx-alone-p_real_max | 0 | `p_real_max` | float64 `3.40282347e+38` (47efffffe091ff3d) in DOUBLE | float64 `3.4028234663852886e+38` (47efffffe0000000) in DOUBLE |
| mdx-alone-p_real_min | 0 | `p_real_min` | float64 `1.40129846e-45` (369ffffffe57d2bc) in DOUBLE | float64 `1.401298464324817e-45` (36a0000000000000) in DOUBLE |
| mdx-alone-p_real_third | 0 | `p_real_third` | float64 `0.333333343` (3fd555555fb67c87) in DOUBLE | float64 `0.3333333432674408` (3fd5555560000000) in DOUBLE |

## As landed, with #551's rulings switched on

483 cells in both, 2 differ.

| statement | row | column | scoot-text-landed-ruled | scoot-binary-landed-ruled |
|---|---|---|---|---|
| dax-alone-d_nan | 0 | `d_nan` | float64 `NaN` (7ff8000000000001) in DOUBLE | float64 `NaN` (fff8000000000000) in DOUBLE |
| mdx-alone-p_nan | 0 | `p_nan` | float64 `NaN` (7ff8000000000001) in DOUBLE | float64 `NaN` (fff8000000000000) in DOUBLE |

## Where the two comparisons give different verdicts

Differ by bits and the same as landed (0):

None.

The same by bits and differ as landed (0):

None.

Differ by bits and not landed by both, so not compared as landed (0):

None.

## The native provider against scoot's binary reader

6320 cells in both, 9 differ.

| statement | row | column | scoot-binary | msolap-net48 | scoot-text |
|---|---|---|---|---|---|
| dax-alone-t_third_ms | 0 | `[t_third_ms]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) |
| dax-more | 0 | `[t_tick1]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) |
| dax-more | 0 | `[t_tick2]` | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick) |
| dax-more | 0 | `[t_tick299]` | time `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.9970000` (ticks 638396640009970000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, 0 ns beyond a tick) |
| dax-types | 0 | `[t_ms2]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) |
| dax-types | 0 | `[t_ms5]` | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick) |
| discover-cubes | 0 | `LAST_SCHEMA_UPDATE` | time `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2027-01-01T13:49:35.9570000` (ticks 639344081759570000, kind Unspecified) in DateTime | time `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, 0 ns beyond a tick) |
| discover-cubes | 0 | `LAST_DATA_UPDATE` | time `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2027-01-01T13:49:36.1230000` (ticks 639344081761230000, kind Unspecified) in DateTime | time `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, 0 ns beyond a tick) |
| mdx-alone-p_tick | 0 | `[Measures].[p_tick]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in Object | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick printed 2024-01-01T00:00:00.003333) |

## The native provider against scoot's text reader

6319 cells in both, 17 differ.

| statement | row | column | scoot-text | msolap-net48 | scoot-binary |
|---|---|---|---|---|---|
| dax-alone-d_nan | 0 | `[d_nan]` | float `NaN` (7ff8000000000001) | Double `NaN` (fff8000000000000) in Double | float `NaN` (fff8000000000000 sent as SQL-FLOAT) |
| dax-alone-d_negzero | 0 | `[d_negzero]` | float `0` (0000000000000000) | Double `0` (8000000000000000) in Double | float `-0` (8000000000000000 sent as SQL-FLOAT) |
| dax-alone-t_third_ms | 0 | `[t_third_ms]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick1]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick2]` | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick299]` | time `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.9970000` (ticks 638396640009970000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-types | 0 | `[t_ms2]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-types | 0 | `[t_ms5]` | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick) | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) |
| discover-cubes | 0 | `LAST_SCHEMA_UPDATE` | time `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, 0 ns beyond a tick) | DateTime `2027-01-01T13:49:35.9570000` (ticks 639344081759570000, kind Unspecified) in DateTime | time `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, 0 ns beyond a tick sent as SQL-DATETIME) |
| discover-cubes | 0 | `LAST_DATA_UPDATE` | time `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, 0 ns beyond a tick) | DateTime `2027-01-01T13:49:36.1230000` (ticks 639344081761230000, kind Unspecified) in DateTime | time `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, 0 ns beyond a tick sent as SQL-DATETIME) |
| mdx-alone-p_csng | 0 | `[Measures].[p_csng]` | float `0.100000001` (3fb999999de51c94 printed 1.00000001E-1) | Single `0.1` (3dcccccd) in Object | float `0.10000000149011612` (3fb99999a0000000 sent as SQL-REAL) |
| mdx-alone-p_nan | 0 | `[Measures].[p_nan]` | float `NaN` (7ff8000000000001 printed NaN) | Double `NaN` (fff8000000000000) in Object | float `NaN` (fff8000000000000 sent as SQL-FLOAT) |
| mdx-alone-p_negzero | 0 | `[Measures].[p_negzero]` | float `0` (0000000000000000 printed 0) | Double `0` (8000000000000000) in Object | float `-0` (8000000000000000 sent as SQL-FLOAT) |
| mdx-alone-p_real_max | 0 | `[Measures].[p_real_max]` | float `3.40282347e+38` (47efffffe091ff3d printed 3.40282347E38) | Single `3.40282347E+38` (7f7fffff) in Object | float `3.4028234663852886e+38` (47efffffe0000000 sent as SQL-REAL) |
| mdx-alone-p_real_min | 0 | `[Measures].[p_real_min]` | float `1.40129846e-45` (369ffffffe57d2bc printed 1.40129846E-45) | Single `1.401298E-45` (00000001) in Object | float `1.401298464324817e-45` (36a0000000000000 sent as SQL-REAL) |
| mdx-alone-p_real_third | 0 | `[Measures].[p_real_third]` | float `0.333333343` (3fd555555fb67c87 printed 3.33333343E-1) | Single `0.333333343` (3eaaaaab) in Object | float `0.3333333432674408` (3fd5555560000000 sent as SQL-REAL) |
| mdx-alone-p_tick | 0 | `[Measures].[p_tick]` | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick printed 2024-01-01T00:00:00.003333) | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in Object | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |

## The native provider asked for `Protocol Format=XML` against as it comes

6319 cells in both, 4 differ.

| statement | row | column | msolap-net48 | msolap-net48-xml |
|---|---|---|---|---|
| dax-alone-d_nan | 0 | `[d_nan]` | Double `NaN` (fff8000000000000) in Double | Double `NaN` (7fffffffffffffff) in Double |
| dax-alone-d_negzero | 0 | `[d_negzero]` | Double `0` (8000000000000000) in Double | Double `0` (0000000000000000) in Double |
| mdx-alone-p_nan | 0 | `[Measures].[p_nan]` | Double `NaN` (fff8000000000000) in Object | Double `NaN` (7fffffffffffffff) in Object |
| mdx-alone-p_negzero | 0 | `[Measures].[p_negzero]` | Double `0` (8000000000000000) in Object | Double `0` (0000000000000000) in Object |

## The native provider on .NET 8 against on .NET Framework

6320 cells in both, 0 differ.

None.

## The native provider against the .NET driver

6319 cells in both, 11 differ.

| statement | row | column | msolap-net48 | adomd-net8 | scoot-binary |
|---|---|---|---|---|---|
| dax-alone-d_negzero | 0 | `[d_negzero]` | Double `0` (8000000000000000) in Double | Double `0` (0000000000000000) in Double | float `-0` (8000000000000000 sent as SQL-FLOAT) |
| dax-alone-t_third_ms | 0 | `[t_third_ms]` | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick1]` | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick2]` | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-more | 0 | `[t_tick299]` | DateTime `2024-01-01T00:00:00.9970000` (ticks 638396640009970000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.9966670` (ticks 638396640009966670, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-types | 0 | `[t_ms2]` | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |
| dax-types | 0 | `[t_ms5]` | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime | DateTime `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, kind Unspecified) in DateTime | time `2024-01-01T00:00:00.0066670` (ticks 638396640000066670, 0 ns beyond a tick sent as SQL-DATETIME) |
| discover-cubes | 0 | `LAST_SCHEMA_UPDATE` | DateTime `2027-01-01T13:49:35.9570000` (ticks 639344081759570000, kind Unspecified) in DateTime | DateTime `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, kind Unspecified) in DateTime | time `2027-01-01T13:49:35.9566670` (ticks 639344081759566670, 0 ns beyond a tick sent as SQL-DATETIME) |
| discover-cubes | 0 | `LAST_DATA_UPDATE` | DateTime `2027-01-01T13:49:36.1230000` (ticks 639344081761230000, kind Unspecified) in DateTime | DateTime `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, kind Unspecified) in DateTime | time `2027-01-01T13:49:36.1233330` (ticks 639344081761233330, 0 ns beyond a tick sent as SQL-DATETIME) |
| mdx-alone-p_negzero | 0 | `[Measures].[p_negzero]` | Double `0` (8000000000000000) in Object | Double `0` (0000000000000000) in Object | float `-0` (8000000000000000 sent as SQL-FLOAT) |
| mdx-alone-p_tick | 0 | `[Measures].[p_tick]` | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in Object | DateTime `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, kind Unspecified) in Object | time `2024-01-01T00:00:00.0033330` (ticks 638396640000033330, 0 ns beyond a tick sent as SQL-DATETIME) |

## The bytes the provider was sent, read by scoot's decoder, against what the provider handed over for them

6320 cells in both, 9 differ.

| statement | row | column | msolap-bytes-by-scoot | msolap-through-relay |
|---|---|---|---|---|
| dax-alone-t_third_ms | 0 | `[t_third_ms]` | time `2024-01-01T00:00:00.0033330` in xsd:dateTime | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime |
| dax-more | 0 | `[t_tick1]` | time `2024-01-01T00:00:00.0033330` in xsd:dateTime | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime |
| dax-more | 0 | `[t_tick2]` | time `2024-01-01T00:00:00.0066670` in xsd:dateTime | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime |
| dax-more | 0 | `[t_tick299]` | time `2024-01-01T00:00:00.9966670` in xsd:dateTime | DateTime `2024-01-01T00:00:00.9970000` (ticks 638396640009970000, kind Unspecified) in DateTime |
| dax-types | 0 | `[t_ms2]` | time `2024-01-01T00:00:00.0033330` in xsd:dateTime | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in DateTime |
| dax-types | 0 | `[t_ms5]` | time `2024-01-01T00:00:00.0066670` in xsd:dateTime | DateTime `2024-01-01T00:00:00.0070000` (ticks 638396640000070000, kind Unspecified) in DateTime |
| discover-cubes | 0 | `LAST_SCHEMA_UPDATE` | time `2027-01-01T13:49:35.9566670` in xsd:dateTime | DateTime `2027-01-01T13:49:35.9570000` (ticks 639344081759570000, kind Unspecified) in DateTime |
| discover-cubes | 0 | `LAST_DATA_UPDATE` | time `2027-01-01T13:49:36.1233330` in xsd:dateTime | DateTime `2027-01-01T13:49:36.1230000` (ticks 639344081761230000, kind Unspecified) in DateTime |
| mdx-alone-p_tick | 0 | `[Measures].[p_tick]` | time `2024-01-01T00:00:00.0033330` | DateTime `2024-01-01T00:00:00.0030000` (ticks 638396640000030000, kind Unspecified) in Object |

## The bytes the provider was sent, read by scoot's decoder, against scoot's own binary reading

6520 cells in both, 0 differ.

None.

## The types the provider hands over, against the declared type and scoot's kind

| declared in the schema block | scoot's kind, and the binary type sent | the provider's field type | the value's .NET type | cells |
|---|---|---|---|---|
| `none declared` | bool, XSD-BOOLEAN | Object | Boolean | 3 |
| `none declared` | decimal, SQL-MONEY | Object | Decimal | 9 |
| `none declared` | float, SQL-FLOAT | Object | Double | 12 |
| `none declared` | float, SQL-REAL | Object | Single | 4 |
| `none declared` | int, SQL-BIGINT | Object | Int64 | 85 |
| `none declared` | int, SQL-INT | Object | Int32 | 1 |
| `none declared` | int, SQL-SMALLINT | Object | Int16 | 5 |
| `none declared` | int, XSD-BYTE | Object | Byte | 1 |
| `none declared` | null | Object | DBNull | 1 |
| `none declared` | string | Object | String | 1 |
| `none declared` | string, SQL-NVARCHAR | Object | String | 2 |
| `none declared` | time, SQL-DATETIME | Object | DateTime | 5 |
| `uuid` | null | Guid | DBNull | 401 |
| `xsd:boolean` | bool, XSD-BOOLEAN | Boolean | Boolean | 208 |
| `xsd:boolean` | null | Boolean | DBNull | 200 |
| `xsd:boolean` | null, XSD-BOOLEAN | Boolean | DBNull | 1 |
| `xsd:dateTime` | null | DateTime | DBNull | 1 |
| `xsd:dateTime` | null, SQL-DATETIME | DateTime | DBNull | 1 |
| `xsd:dateTime` | time, SQL-DATETIME | DateTime | DateTime | 20 |
| `xsd:decimal` | decimal, SQL-MONEY | Decimal | Decimal | 18 |
| `xsd:decimal` | null, SQL-MONEY | Decimal | DBNull | 2 |
| `xsd:double` | float, SQL-FLOAT | Double | Double | 23 |
| `xsd:double` | null, SQL-FLOAT | Double | DBNull | 5 |
| `xsd:long` | int, SQL-BIGINT | Int64 | Int64 | 19 |
| `xsd:long` | null | Int64 | DBNull | 1 |
| `xsd:long` | null, SQL-BIGINT | Int64 | DBNull | 2 |
| `xsd:short` | null | Int16 | DBNull | 200 |
| `xsd:string` | null | String | DBNull | 2204 |
| `xsd:string` | null, SQL-NVARCHAR | String | DBNull | 195 |
| `xsd:string` | string | String | String | 2 |
| `xsd:string` | string, SQL-BIGINT | String | String | 80 |
| `xsd:string` | string, SQL-NVARCHAR | String | String | 1006 |
| `xsd:unsignedInt` | int, XSD-UNSIGNEDINT | Int64 | Int64 | 224 |
| `xsd:unsignedInt` | null | Int64 | DBNull | 600 |
| `xsd:unsignedInt` | null, XSD-UNSIGNEDINT | Int64 | DBNull | 376 |
| `xsd:unsignedShort` | int, XSD-UNSIGNEDSHORT | Int32 | Int32 | 202 |
| `xsd:unsignedShort` | null | Int32 | DBNull | 200 |

## Statements a reading could not read

Left out where every reading was refused alike.

| statement | reading | what it said |
|---|---|---|
| mdx-alone-p_cbool | adomd-net8 | read, 1 rows |
| mdx-alone-p_cbool | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_cbool | msolap-net48 | read, 1 rows |
| mdx-alone-p_cbool | msolap-net48-xml | read, 1 rows |
| mdx-alone-p_cbool | msolap-net8 | read, 1 rows |
| mdx-alone-p_cbool | msolap-through-relay | read, 1 rows |
| mdx-alone-p_cbool | scoot-binary | read, 1 rows |
| mdx-alone-p_cbool | scoot-binary-landed | column p_cbool, row 1: a boolean cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_cbool | scoot-binary-landed-ruled | column p_cbool, row 1: a boolean cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_cbool | scoot-text | read, 1 rows |
| mdx-alone-p_cbool | scoot-text-landed | column p_cbool, row 1: a boolean cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_cbool | scoot-text-landed-ruled | column p_cbool, row 1: a boolean cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ctl | adomd-net8 | Microsoft.AnalysisServices.AdomdClient.AdomdUnknownResponseException: The server sent an unrecognizable response. <- System.Xml.XmlException: '\u0001', hexadecimal value 0x01, is an invalid character. Line 1, position 1248. |
| mdx-alone-p_ctl | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_ctl | msolap-net48 | read, 1 rows |
| mdx-alone-p_ctl | msolap-net48-xml | System.Data.OleDb.OleDbException: XML parsing failed at line 1, column 10119: Illegal xml character. . |
| mdx-alone-p_ctl | msolap-net8 | read, 1 rows |
| mdx-alone-p_ctl | msolap-through-relay | read, 1 rows |
| mdx-alone-p_ctl | scoot-binary | read, 1 rows |
| mdx-alone-p_ctl | scoot-binary-landed | column p_ctl, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ctl | scoot-binary-landed-ruled | column p_ctl, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ctl | scoot-text | xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow |
| mdx-alone-p_ctl | scoot-text-landed | xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow (0 rows had arrived) |
| mdx-alone-p_ctl | scoot-text-landed-ruled | xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow (0 rows had arrived) |
| mdx-alone-p_ms | adomd-net8 | read, 1 rows |
| mdx-alone-p_ms | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_ms | msolap-net48 | read, 1 rows |
| mdx-alone-p_ms | msolap-net48-xml | read, 1 rows |
| mdx-alone-p_ms | msolap-net8 | read, 1 rows |
| mdx-alone-p_ms | msolap-through-relay | read, 1 rows |
| mdx-alone-p_ms | scoot-binary | read, 1 rows |
| mdx-alone-p_ms | scoot-binary-landed | column p_ms, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms | scoot-binary-landed-ruled | column p_ms, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms | scoot-text | read, 1 rows |
| mdx-alone-p_ms | scoot-text-landed | column p_ms, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms | scoot-text-landed-ruled | column p_ms, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms1 | adomd-net8 | read, 1 rows |
| mdx-alone-p_ms1 | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_ms1 | msolap-net48 | read, 1 rows |
| mdx-alone-p_ms1 | msolap-net48-xml | read, 1 rows |
| mdx-alone-p_ms1 | msolap-net8 | read, 1 rows |
| mdx-alone-p_ms1 | msolap-through-relay | read, 1 rows |
| mdx-alone-p_ms1 | scoot-binary | read, 1 rows |
| mdx-alone-p_ms1 | scoot-binary-landed | column p_ms1, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms1 | scoot-binary-landed-ruled | column p_ms1, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms1 | scoot-text | read, 1 rows |
| mdx-alone-p_ms1 | scoot-text-landed | column p_ms1, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_ms1 | scoot-text-landed-ruled | column p_ms1, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_old | adomd-net8 | read, 1 rows |
| mdx-alone-p_old | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_old | msolap-net48 | read, 1 rows |
| mdx-alone-p_old | msolap-net48-xml | read, 1 rows |
| mdx-alone-p_old | msolap-net8 | read, 1 rows |
| mdx-alone-p_old | msolap-through-relay | read, 1 rows |
| mdx-alone-p_old | scoot-binary | read, 1 rows |
| mdx-alone-p_old | scoot-binary-landed | column p_old, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_old | scoot-binary-landed-ruled | column p_old, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_old | scoot-text | read, 1 rows |
| mdx-alone-p_old | scoot-text-landed | column p_old, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_old | scoot-text-landed-ruled | column p_old, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_tick | adomd-net8 | read, 1 rows |
| mdx-alone-p_tick | msolap-bytes-by-scoot | read, 1 rows |
| mdx-alone-p_tick | msolap-net48 | read, 1 rows |
| mdx-alone-p_tick | msolap-net48-xml | read, 1 rows |
| mdx-alone-p_tick | msolap-net8 | read, 1 rows |
| mdx-alone-p_tick | msolap-through-relay | read, 1 rows |
| mdx-alone-p_tick | scoot-binary | read, 1 rows |
| mdx-alone-p_tick | scoot-binary-landed | column p_tick, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_tick | scoot-binary-landed-ruled | column p_tick, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_tick | scoot-text | read, 1 rows |
| mdx-alone-p_tick | scoot-text-landed | column p_tick, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-alone-p_tick | scoot-text-landed-ruled | column p_tick, row 1: a date cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-types | adomd-net8 | read, 1 rows |
| mdx-types | msolap-bytes-by-scoot | read, 1 rows |
| mdx-types | msolap-net48 | read, 1 rows |
| mdx-types | msolap-net48-xml | read, 1 rows |
| mdx-types | msolap-net8 | read, 1 rows |
| mdx-types | msolap-through-relay | read, 1 rows |
| mdx-types | scoot-binary | read, 1 rows |
| mdx-types | scoot-binary-landed | column p_str, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-types | scoot-binary-landed-ruled | column p_str, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-types | scoot-text | read, 1 rows |
| mdx-types | scoot-text-landed | column p_str, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
| mdx-types | scoot-text-landed-ruled | column p_str, row 1: a string cell, and the column is read as float: the column declares no type, and with no column override that says how to read it only a number is |
