
### ora dates, 2,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 2.1 (2.0-2.2) | 965,291 |  | 3.4 | 1.6 | 259 | 0 | yes | 3.2-3.9 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 1.8 (1.8-1.8) | 1,117,095 | 0.86 (0.81-0.88) | 1.2 | 0.7 | 72 | 0 |  | 3.2-3.9 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 1.8 (1.8-1.8) | 1,096,254 | 0.88 (0.84-0.89) | 1.6 | 0.9 | 72 | 0 |  | 3.2-3.7 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 2.0 (2.0-2.0) | 992,562 | 0.97 (0.93-1.00) | 3.4 | 1.7 | 222 | 0 | yes | 3.2-3.7 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 1.8 (1.8-1.9) | 1,084,999 | 0.90 (0.83-0.90) | 1.6 | 0.9 | 72 | 0 |  | 3.3-3.5 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 2.0 (2.0-2.1) | 985,186 | 0.97 (0.95-1.00) | 3.4 | 1.7 | 220 | 0 | yes | 3.2-3.7 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 1.8 (1.8-1.9) | 1,084,165 | 0.90 (0.83-0.90) | 1.6 | 0.9 | 72 | 0 |  | 3.2-3.7 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 2.0 (2.0-2.1) | 981,853 | 0.98 (0.93-1.00) | 3.1 | 1.5 | 220 | 0 | yes | 3.0-3.7 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 2.0 (2.0-2.0) | 1,011,859 | 0.95 (0.91-0.97) | 2.8 | 1.4 | 426 | 0 | yes | 3.0-3.7 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 2.0 (2.0-2.0) | 1,006,842 | 0.96 (0.90-0.98) | 2.8 | 1.4 | 418 | 0 | yes | 3.0-3.7 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 2.2 (2.2-2.2) | 917,844 | 1.05 (1.01-1.08) | 3.1 | 1.4 | 248 | 0 | yes | 3.2-3.9 |

### ora fact, 5,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 3.4 (3.4-3.5) | 1,459,065 |  | 5.8 | 1.7 | 499 | 0 | yes | 3.5-4.0 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 2.8 (2.8-2.8) | 1,785,012 | 0.81 (0.81-0.82) | 2.2 | 0.8 | 72 | 0 |  | 3.4-4.0 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 3.3 (3.3-3.4) | 1,496,829 | 0.97 (0.96-0.98) | 3.0 | 0.9 | 73 | 0 |  | 3.2-3.9 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 3.9 (3.8-4.2) | 1,292,342 | 1.13 (1.11-1.19) | 5.5 | 1.4 | 460 | 0 | yes | 3.2-3.8 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 3.3 (3.3-3.5) | 1,499,597 | 0.97 (0.96-1.01) | 3.0 | 0.9 | 72 | 0 |  | 3.2-3.8 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 3.8 (3.8-3.9) | 1,301,313 | 1.11 (1.09-1.13) | 5.5 | 1.4 | 461 | 0 | yes | 3.2-4.1 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 3.4 (3.4-3.5) | 1,489,815 | 0.98 (0.96-1.00) | 3.0 | 0.9 | 72 | 0 |  | 3.2-4.4 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 3.9 (3.8-3.9) | 1,290,699 | 1.12 (1.11-1.14) | 5.4 | 1.4 | 460 | 0 | yes | 3.2-4.4 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 3.5 (3.5-3.6) | 1,412,100 | 1.03 (1.01-1.04) | 4.2 | 1.2 | 602 | 0 | yes | 3.2-4.2 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 3.6 (3.5-3.6) | 1,404,484 | 1.03 (1.01-1.04) | 4.2 | 1.2 | 598 | 0 | yes | 3.2-3.9 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 3.9 (3.9-4.0) | 1,276,626 | 1.14 (1.12-1.15) | 5.3 | 1.3 | 513 | 0 | yes | 3.2-3.9 |

### ora wide, 2,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 5.2 (5.2-5.7) | 383,652 |  | 9.1 | 1.7 | 864 | 0 | yes | 1.7-4.0 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 3.6 (3.6-3.8) | 552,938 | 0.69 (0.67-0.70) | 3.3 | 0.9 | 72 | 0 |  | 1.9-4.0 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 4.8 (4.7-4.8) | 419,090 | 0.92 (0.82-0.92) | 5.4 | 1.1 | 72 | 11 |  | 2.1-4.0 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 6.1 (6.1-6.2) | 325,990 | 1.18 (1.07-1.19) | 11.4 | 1.9 | 835 | 11 | yes | 2.1-4.1 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 4.2 (4.1-4.2) | 481,016 | 0.80 (0.71-0.81) | 4.4 | 1.0 | 73 | 0 |  | 2.3-4.1 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 5.8 (5.7-5.8) | 347,451 | 1.11 (1.01-1.11) | 9.8 | 1.7 | 832 | 0 | yes | 2.3-4.0 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 4.1 (4.1-4.2) | 483,205 | 0.80 (0.71-0.80) | 4.3 | 1.0 | 73 | 0 |  | 2.3-4.0 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 4.6 (4.5-4.8) | 437,259 | 0.88 (0.80-0.92) | 8.1 | 1.8 | 825 | 0 | yes | 2.4-4.1 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 5.4 (5.4-6.4) | 367,737 | 1.04 (1.03-1.12) | 9.4 | 1.7 | 1544 | 11 | yes | 2.4-4.1 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 4.5 (4.5-4.6) | 441,635 | 0.87 (0.81-0.87) | 7.8 | 1.7 | 1457 | 0 | yes | 2.5-4.2 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 5.4 (5.4-5.5) | 369,201 | 1.04 (0.95-1.05) | 10.1 | 1.9 | 911 | 1 | yes | 2.5-4.1 |
