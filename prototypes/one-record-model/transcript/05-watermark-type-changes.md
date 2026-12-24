# A watermark whose source column changes type between two runs (append)

Real pipeline runs of the #252 prototype. Each source holds a few values and one run loads them. The column is altered, nothing is added, and a second run follows: right is to load nothing. Two rows are added, one a hair above the newest old value and one well above it, and a third run follows: right is to load both.

| from | to | target pinned to | newest value before | after the change | recorded | second run, wants 0 | third run, wants 2 |
|---|---|---|---|---|---|---|---|
| int | bigint | decimal(18,6) | `2` | `2` | `2` | 0 | 2 |
| int | decimal(12,2) | decimal(18,6) | `2` | `2.00` | `2` | 0 | 2 |
| decimal(10,2) | decimal(12,4) | decimal(18,6) | `2.25` | `2.2500` | `2.25` | 0 | 2 |
| decimal(10,4) | decimal(10,2) | decimal(18,6) | `2.2551` | `2.26` | `2.2551` | 0 | 2 |
| date | datetime2(3) | datetime2(6) | `2026-12-20 00:00:00.0000000` | `2026-12-20 00:00:00.0000000` | `2026-12-20 00:00:00.000000` | 0 | 2 |
| datetime2(3) | date | datetime2(6) | `2026-12-20 10:00:00.0070000` | `2026-12-20 00:00:00.0000000` | `2026-12-20 10:00:00.007000` | 0 | 2 |
| smalldatetime | datetime2(7) | datetime2(6) | `2026-12-20 10:01:00.0000000` | `2026-12-20 10:01:00.0000000` | `2026-12-20 10:01:00.000000` | 0 | 1 |
| datetime | datetime2(3) | datetime2(6) | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.0070000` | `2026-12-20 10:00:00.006666` | 0 | 2 |
| datetime | datetime2(6) | datetime2(6) | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.0066670` | `2026-12-20 10:00:00.006666` | 1 | 2 |
| datetime | datetime2(7) | datetime2(6) | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.006666` | 0 | 2 |
| datetime2(3) | datetime | datetime2(6) | `2026-12-20 10:00:00.0070000` | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.007000` | 0 | 2 |
| datetime2(7) | datetime2(3) | datetime2(6) | `2026-12-20 10:00:00.1235555` | `2026-12-20 10:00:00.1240000` | `2026-12-20 10:00:00.123555` | 0 | 2 |
| datetime2(3) | datetime2(7) | datetime2(6) | `2026-12-20 10:00:00.0070000` | `2026-12-20 10:00:00.0070000` | `2026-12-20 10:00:00.007000` | 0 | 1 |
| int | bigint | nothing | `2` | `2` | `2` | stops: `definition_change_needs_full_refresh` | stops: `definition_change_needs_full_refresh` |
| datetime | datetime2(7) | nothing | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.0066667` | `2026-12-20 10:00:00.006666` | stops: `definition_change_needs_full_refresh` | stops: `definition_change_needs_full_refresh` |
