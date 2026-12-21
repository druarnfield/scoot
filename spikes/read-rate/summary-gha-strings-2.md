
### ora dates, 2,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 1.5 (1.5-1.6) | 1,314,640 |  | 2.6 | 1.7 | 259 | 0 | yes | 2.5-3.5 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 1.1 (1.1-1.2) | 1,748,062 | 0.75 (0.71-0.78) | 0.8 | 0.7 | 73 | 0 |  | 2.6-3.5 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 1.2 (1.2-1.2) | 1,648,873 | 0.80 (0.76-0.82) | 1.1 | 0.9 | 72 | 0 |  | 2.6-3.5 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 1.4 (1.4-1.5) | 1,410,336 | 0.93 (0.88-0.96) | 2.4 | 1.7 | 225 | 0 | yes | 2.6-3.5 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 1.2 (1.2-1.3) | 1,652,136 | 0.79 (0.78-0.80) | 1.1 | 0.9 | 72 | 0 |  | 2.7-3.5 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 1.4 (1.4-1.5) | 1,392,466 | 0.94 (0.89-0.98) | 2.4 | 1.7 | 223 | 0 | yes | 2.7-3.5 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 1.2 (1.2-1.2) | 1,656,204 | 0.79 (0.76-0.81) | 1.0 | 0.9 | 73 | 0 |  | 2.7-3.4 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 1.4 (1.4-1.5) | 1,386,237 | 0.93 (0.91-0.95) | 2.3 | 1.6 | 220 | 0 | yes | 2.7-3.4 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 1.4 (1.4-1.5) | 1,419,834 | 0.93 (0.87-0.93) | 2.1 | 1.5 | 425 | 0 | yes | 2.6-3.7 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 1.4 (1.4-1.4) | 1,446,899 | 0.91 (0.86-0.94) | 2.1 | 1.5 | 408 | 0 | yes | 2.6-3.7 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 1.6 (1.6-1.7) | 1,221,154 | 1.06 (1.01-1.15) | 2.5 | 1.5 | 250 | 0 | yes | 2.6-3.7 |

### ora fact, 5,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 2.6 (2.6-2.7) | 1,932,248 |  | 4.5 | 1.7 | 499 | 0 | yes | 2.3-2.9 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 1.9 (1.8-2.0) | 2,689,280 | 0.72 (0.68-0.76) | 1.5 | 0.8 | 72 | 0 |  | 2.5-2.7 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 2.4 (2.4-2.5) | 2,070,244 | 0.93 (0.93-0.94) | 2.2 | 0.9 | 73 | 0 |  | 2.3-2.7 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 2.8 (2.8-2.9) | 1,775,498 | 1.09 (1.04-1.13) | 4.1 | 1.5 | 460 | 0 | yes | 2.3-2.7 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 2.4 (2.4-2.4) | 2,082,878 | 0.93 (0.91-0.94) | 2.2 | 0.9 | 73 | 0 |  | 2.3-2.8 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 2.8 (2.8-2.8) | 1,773,412 | 1.09 (1.03-1.09) | 4.1 | 1.5 | 460 | 0 | yes | 2.4-2.8 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 2.4 (2.4-2.5) | 2,065,877 | 0.93 (0.90-0.96) | 2.2 | 0.9 | 72 | 0 |  | 2.3-2.7 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 2.8 (2.8-2.9) | 1,791,141 | 1.08 (1.04-1.12) | 4.1 | 1.5 | 461 | 0 | yes | 2.3-2.7 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 2.6 (2.6-2.7) | 1,939,922 | 1.00 (0.99-1.01) | 3.2 | 1.2 | 600 | 0 | yes | 2.3-2.7 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 2.6 (2.6-2.6) | 1,916,818 | 1.01 (0.96-1.02) | 3.2 | 1.2 | 598 | 0 | yes | 2.3-2.7 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 3.0 (3.0-3.0) | 1,655,966 | 1.17 (1.12-1.18) | 4.3 | 1.4 | 515 | 0 | yes | 2.3-2.6 |

### ora wide, 2,000,000 rows

| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 | 4.3 (4.2-4.3) | 470,494 |  | 7.4 | 1.7 | 863 | 0 | yes | 1.4-3.4 |
| raw: discard, raw bytes, guard C, prefetch 1000 | 5 | 2.4 (2.4-2.4) | 833,305 | 0.57 (0.56-0.57) | 2.3 | 0.9 | 73 | 0 |  | 1.8-3.3 |
| raw: batches, raw bytes, guard C, prefetch 1000 | 5 | 3.6 (3.6-3.7) | 552,496 | 0.85 (0.85-0.86) | 4.3 | 1.2 | 73 | 11 |  | 1.8-3.3 |
| raw: tf, raw bytes, guard C, prefetch 1000 | 5 | 4.9 (4.8-5.0) | 406,856 | 1.16 (1.15-1.18) | 9.1 | 1.8 | 835 | 11 | yes | 2.0-3.2 |
| raw: batches, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 3.0 (2.9-3.2) | 667,518 | 0.70 (0.70-0.75) | 3.2 | 1.1 | 73 | 0 |  | 2.3-3.2 |
| raw: tf, raw bytes, strings buf, guard C, prefetch 1000 | 5 | 4.9 (4.7-5.0) | 411,338 | 1.16 (1.11-1.16) | 8.0 | 1.7 | 832 | 0 | yes | 2.6-3.2 |
| raw: batches, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 3.0 (3.0-3.4) | 665,913 | 0.70 (0.70-0.80) | 3.2 | 1.0 | 73 | 0 |  | 2.7-3.2 |
| raw: tf, raw bytes, strings bulk, guard C, prefetch 1000 | 5 | 3.5 (3.3-4.1) | 567,447 | 0.82 (0.80-0.95) | 6.6 | 1.9 | 832 | 0 | yes | 2.7-3.3 |
| raw: arrow, raw bytes 122880, guard C, prefetch 1000 | 5 | 4.4 (4.3-4.5) | 450,971 | 1.04 (1.02-1.04) | 7.7 | 1.7 | 1546 | 11 | yes | 2.8-3.3 |
| raw: arrow, raw bytes, strings buf 122880, guard C, prefetch 1000 | 5 | 3.7 (3.6-3.8) | 540,075 | 0.86 (0.84-0.90) | 6.4 | 1.7 | 1458 | 0 | yes | 2.8-3.2 |
| raw: arrow, raw bytes, strings buf 2048, guard C, prefetch 1000 | 5 | 4.3 (4.2-4.4) | 466,316 | 1.01 (1.00-1.03) | 8.7 | 2.0 | 913 | 1 | yes | 2.9-3.4 |
