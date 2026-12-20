
### mssql fact, 5,000,000 rows, written to a typed heap

| route | runs | time / extension (1 connection) | time / extension at 8 connections | rows/s | seconds median (min-max) | of which getting rows out of DuckDB | same checksum as the extension | log MiB | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 |  | 1.86 (1.73-2.04) | 848,006 | 5.9 (5.9-6.3) |  | yes | 5 | 0.5 | 399 | 2.1-3.1 |
| extension, 8 connections | 5 | 0.54 (0.49-0.58) |  | 1,578,961 | 3.2 (3.1-3.4) |  | yes | 6 | 0.4 | 407 | 1.8-3.0 |
| Go: go-mssqldb bulk copy, 1 connection | 5 | 1.86 (1.75-1.92) | 3.55 (3.29-3.57) | 452,201 | 11.1 (10.9-11.3) |  | yes | 5 | 11.7 | 636 | 1.5-2.0 |
| Go: go-mssqldb bulk copy, 8 connections | 5 | 1.41 (1.30-1.41) | 2.63 (2.44-2.70) | 606,036 | 8.3 (8.2-8.3) |  | yes | 5 | 18.5 | 645 | 1.5-3.3 |
| Go: vector encoder, 1 connection | 5 | 0.94 (0.93-0.96) | 1.77 (1.63-1.91) | 893,473 | 5.6 (5.5-5.9) |  | yes | 5 | 1.0 | 419 | 1.8-2.4 |
| Go: vector encoder, one scan, 8 connections | 5 | 0.50 (0.49-0.58) | 0.91 (0.87-1.18) | 1,694,496 | 3.0 (2.9-3.7) |  | yes | 5 | 1.1 | 431 | 1.7-2.6 |
| Python: bcp from a file DuckDB wrote | 5 | 1.79 (1.71-1.89) | 3.42 (3.16-3.50) | 461,977 | 10.8 (10.5-11.1) | 2.2 s | yes | 6 | 11.1 | 672 | 1.4-2.0 |
| Python: pandas to_sql (fast_executemany) | 5 | 11.48 (10.72-11.75) | 21.38 (20.33-22.07) | 73,677 | 67.9 (67.7-68.9) | 0.6 s | yes | 771 | 35.7 | 2536 | 1.3-1.9 |
| Python: pyodbc fast_executemany | 5 | 12.71 (12.11-13.14) | 23.66 (22.75-24.81) | 65,595 | 76.2 (74.9-77.0) | 14.7 s | yes | 792 | 43.4 | 3522 | 1.4-2.6 |

### mssql text, 2,000,000 rows, written to a typed heap

| route | runs | time / extension (1 connection) | time / extension at 8 connections | rows/s | seconds median (min-max) | of which getting rows out of DuckDB | same checksum as the extension | log MiB | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 |  | 1.60 (1.49-1.71) | 469,630 | 4.3 (4.2-4.3) |  | yes | 6 | 2.0 | 627 | 1.9-3.6 |
| extension, 8 connections | 5 | 0.62 (0.59-0.67) |  | 742,689 | 2.7 (2.5-2.8) |  | yes | 6 | 2.5 | 652 | 1.9-3.3 |
| Go: vector encoder, 1 connection | 5 | 0.82 (0.80-0.87) | 1.30 (1.24-1.39) | 576,608 | 3.5 (3.4-3.7) |  | yes | 6 | 2.4 | 607 | 1.9-3.3 |
| Go: vector encoder, one scan, 8 connections | 5 | 0.58 (0.58-0.68) | 0.93 (0.87-1.16) | 798,229 | 2.5 (2.5-2.9) |  | yes | 6 | 3.5 | 643 | 1.9-3.5 |
| Python: bcp from a file DuckDB wrote, UTF-16 file | 5 | 2.20 (2.12-2.34) | 3.40 (3.29-3.75) | 214,920 | 9.3 (9.2-10.0) | 3.2 s | yes | 7 | 9.0 | 1522 | 1.8-2.1 |
| Python: pandas to_sql (fast_executemany) | 5 | 8.96 (8.77-10.16) | 14.36 (13.30-15.70) | 51,969 | 38.5 (37.3-42.5) | 2.6 s | yes | 753 | 24.1 | 2719 | 1.8-2.6 |
| Python: pyodbc fast_executemany | 5 | 6.74 (6.70-6.89) | 10.81 (10.06-11.43) | 70,090 | 28.5 (28.3-29.6) | 4.0 s | yes | 741 | 14.7 | 2538 | 2.1-3.2 |

### mssql wide, 2,000,000 rows, written to a typed heap

| route | runs | time / extension (1 connection) | time / extension at 8 connections | rows/s | seconds median (min-max) | of which getting rows out of DuckDB | same checksum as the extension | log MiB | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|
| extension | 5 |  | 1.68 (1.44-1.93) | 247,736 | 8.1 (8.0-8.1) |  | yes | 13 | 1.4 | 815 | 2.6-3.8 |
| extension, 8 connections | 5 | 0.59 (0.52-0.70) |  | 416,236 | 4.8 (4.2-5.6) |  | yes | 13 | 1.5 | 842 | 2.4-3.7 |
| Go: go-mssqldb bulk copy, 1 connection | 5 | 2.12 (2.09-2.13) | 3.52 (3.06-4.07) | 117,206 | 17.1 (16.9-17.1) |  | yes | 11 | 18.7 | 1594 | 1.7-2.5 |
| Go: go-mssqldb bulk copy, 8 connections | 5 | 1.62 (1.62-1.64) | 2.74 (2.33-3.12) | 152,210 | 13.1 (13.0-13.2) |  | yes | 11 | 28.8 | 1616 | 1.9-3.9 |
| Go: vector encoder, 1 connection | 5 | 1.02 (1.00-1.17) | 1.71 (1.45-2.09) | 242,867 | 8.2 (8.1-9.3) |  | yes | 11 | 2.4 | 792 | 2.5-3.5 |
| Go: vector encoder, one scan, 8 connections | 5 | 0.53 (0.52-0.59) | 0.88 (0.77-1.14) | 465,852 | 4.3 (4.2-4.8) |  | yes | 12 | 2.9 | 825 | 2.0-3.2 |
| Python: bcp from a file DuckDB wrote | 5 | 2.28 (2.21-2.36) | 3.84 (3.38-4.28) | 108,360 | 18.5 (18.0-18.9) | 4.9 s | NO | 12 | 20.1 | 1950 | 1.4-2.4 |
| Python: pandas to_sql (fast_executemany) | 5 | 10.15 (9.80-10.18) | 17.07 (14.62-19.12) | 24,549 | 81.5 (79.7-82.0) | 2.0 s | NO | 1204 | 52.8 | 4467 | 1.4-2.8 |
| Python: pyodbc fast_executemany | 5 | 8.67 (8.37-8.73) | 14.69 (12.36-16.66) | 28,675 | 69.7 (68.0-70.6) | 13.1 s | yes | 1204 | 41.6 | 4360 | 1.6-3.0 |

Python: bcp from a file DuckDB wrote lands other values than the extension in: v6

Python: bcp from a file DuckDB wrote, empty strings landed against staged: v6 0 of 33103

Python: pandas to_sql (fast_executemany) lands other values than the extension in: d2
