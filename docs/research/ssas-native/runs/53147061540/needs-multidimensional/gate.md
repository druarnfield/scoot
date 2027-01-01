# A first cut of the gate (multidimensional)

## With the rulings switched on

86 statements; 79 read by both, 83924 cells compared by bits; 6 refused by both readers; 0 differences outside the rulings; 2 NaN cells of different bits (no ruling; not counted as differences); 1 statements under the one allowed difference.

Cells met that a ruling is about (the text reader's and the binary reader's, over both reads of every statement):

- a 4-byte real, binary: 4
- a 4-byte real, text: 4
- a date in a column declared a string, binary: 3692
- a number in a column declared a string, binary: 110
- negative zero, binary: 2

| statement | row | column | what | text | binary |
|---|---|---|---|---|---|
| dax-alone-d_nan | 0 | `[d_nan]` | no ruling: NaN of different bits | float `NaN` 7ff8000000000001 | float `NaN` fff8000000000000 |
| mdx-alone-p_ctl | | | allowed: a string XML cannot carry | text: refused | binary: read, 1 rows |
| mdx-alone-p_nan | 0 | `[Measures].[p_nan]` | no ruling: NaN of different bits | float `NaN` 7ff8000000000001 printed NaN | float `NaN` fff8000000000000 |

## With the rulings switched off

86 statements; 79 read by both, 83924 cells compared by bits; 6 refused by both readers; 6 differences outside the rulings; 2 NaN cells of different bits (no ruling; not counted as differences); 1 statements under the one allowed difference.

Cells met that a ruling is about (the text reader's and the binary reader's, over both reads of every statement):

- a 4-byte real, binary: 4
- a 4-byte real, text: 4
- a date in a column declared a string, binary: 3692
- a number in a column declared a string, binary: 110
- negative zero, binary: 2

| statement | row | column | what | text | binary |
|---|---|---|---|---|---|
| dax-alone-d_negzero | 0 | `[d_negzero]` | differs | float `0` 0000000000000000 | float `-0` 8000000000000000 |
| dax-alone-d_nan | 0 | `[d_nan]` | no ruling: NaN of different bits | float `NaN` 7ff8000000000001 | float `NaN` fff8000000000000 |
| mdx-alone-p_csng | 0 | `[Measures].[p_csng]` | differs | float `0.100000001` 3fb999999de51c94 printed 1.00000001E-1 | float `0.10000000149011612` 3fb99999a0000000 |
| mdx-alone-p_ctl | | | allowed: a string XML cannot carry | text: refused | binary: read, 1 rows |
| mdx-alone-p_negzero | 0 | `[Measures].[p_negzero]` | differs | float `0` 0000000000000000 printed 0 | float `-0` 8000000000000000 |
| mdx-alone-p_nan | 0 | `[Measures].[p_nan]` | no ruling: NaN of different bits | float `NaN` 7ff8000000000001 printed NaN | float `NaN` fff8000000000000 |
| mdx-alone-p_real_max | 0 | `[Measures].[p_real_max]` | differs | float `3.40282347e+38` 47efffffe091ff3d printed 3.40282347E38 | float `3.4028234663852886e+38` 47efffffe0000000 |
| mdx-alone-p_real_min | 0 | `[Measures].[p_real_min]` | differs | float `1.40129846e-45` 369ffffffe57d2bc printed 1.40129846E-45 | float `1.401298464324817e-45` 36a0000000000000 |
| mdx-alone-p_real_third | 0 | `[Measures].[p_real_third]` | differs | float `0.333333343` 3fd555555fb67c87 printed 3.33333343E-1 | float `0.3333333432674408` 3fd5555560000000 |
