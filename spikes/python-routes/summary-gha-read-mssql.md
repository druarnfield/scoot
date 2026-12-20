
### mssql fact, 5,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 2,414,306 | 2.1 (2.0-2.1) | 1.0 | 401 | 1.3-1.7 |
| Go: driver fetch, rows dropped | 5 | 2.91 (2.90-2.92) | 831,358 | 6.0 (6.0-6.1) | 7.4 | 72 | 1.3-1.7 |
| Go: landed in DuckDB (ptf) | 5 | 3.53 (3.51-3.53) | 686,476 | 7.3 (7.2-7.4) | 11.9 | 361 | 1.3-1.8 |
| Python: pandas read_sql, frame kept | 5 | 13.02 (12.88-13.12) | 185,925 | 26.9 (26.8-27.0) | 27.1 | 5246 | 1.3-1.6 |
| Python: pymssql fetch, rows dropped | 5 | 24.12 (24.09-24.63) | 100,195 | 49.9 (49.6-51.1) | 49.9 | 33 | 1.3-1.7 |
| Python: pyodbc fetch, rows dropped | 5 | 5.79 (5.66-5.79) | 419,841 | 11.9 (11.7-12.0) | 11.9 | 36 | 1.3-1.8 |

Python: pandas read_sql, frame kept returns: [int64, int64, int64, int64, int64, int64, float64, float64, float64, datetime64[us]]

Python: pymssql fetch, rows dropped returns: [int, int, int, int, int, int, Decimal, Decimal, Decimal, datetime]

Python: pyodbc fetch, rows dropped returns: [int, int, int, int, int, int, Decimal, Decimal, Decimal, datetime]

### mssql text, 2,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 779,633 | 2.6 (2.5-3.0) | 1.6 | 628 | 1.4-2.0 |
| Go: driver fetch, rows dropped | 5 | 1.82 (1.57-1.85) | 428,874 | 4.7 (4.6-4.7) | 5.8 | 72 | 1.3-2.0 |
| Go: landed in DuckDB (ptf) | 5 | 2.06 (1.78-2.10) | 380,442 | 5.3 (5.2-5.3) | 9.1 | 588 | 1.4-2.1 |
| Python: pandas read_sql, frame kept | 5 | 4.13 (3.77-4.25) | 188,052 | 10.6 (10.6-11.1) | 10.9 | 2497 | 1.3-2.0 |
| Python: pymssql fetch, rows dropped | 5 | 6.88 (6.09-7.06) | 112,416 | 17.8 (17.5-18.0) | 17.8 | 39 | 1.4-1.9 |
| Python: pyodbc fetch, rows dropped | 5 | 2.36 (2.07-2.45) | 328,512 | 6.1 (6.0-6.2) | 6.1 | 42 | 1.6-2.1 |

Python: pandas read_sql, frame kept returns: [int64, str, str, str, str, str, str, str, str]

Python: pymssql fetch, rows dropped returns: [int, str, str, str, str, str, str, str, str]

Python: pyodbc fetch, rows dropped returns: [int, str, str, str, str, str, str, str, str]

### mssql wide, 2,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 571,864 | 3.5 (3.4-4.3) | 2.4 | 810 | 1.4-1.6 |
| Go: driver fetch, rows dropped | 5 | 1.66 (1.35-1.71) | 344,213 | 5.8 (5.8-5.9) | 7.4 | 72 | 1.3-1.6 |
| Go: landed in DuckDB (ptf) | 5 | 2.04 (1.67-2.10) | 277,540 | 7.2 (7.1-7.2) | 13.8 | 773 | 1.3-1.8 |
| Python: pandas read_sql, frame kept | 5 | 8.24 (6.69-8.44) | 69,107 | 28.9 (28.6-29.1) | 29.1 | 5328 | 1.2-1.4 |
| Python: pymssql fetch, rows dropped | 5 | 13.93 (11.29-14.25) | 40,994 | 48.8 (48.6-48.8) | 48.8 | 54 | 1.2-1.8 |
| Python: pyodbc fetch, rows dropped | 5 | 4.24 (3.45-4.34) | 134,833 | 14.8 (14.7-15.0) | 14.8 | 57 | 1.3-1.7 |

Python: pandas read_sql, frame kept returns: [int64, str, str, str, str, str, str, str, str, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, datetime64[us], datetime64[us], object, object, object]

Python: pymssql fetch, rows dropped returns: [int, str, str, str, str, str, str, str, str, float, float, float, float, float, int, int, int, int, int, int, int, Decimal, Decimal, Decimal, Decimal, datetime, datetime, date, bool, bytes]

Python: pyodbc fetch, rows dropped returns: [int, str, str, str, str, str, str, str, str, float, float, float, float, float, int, int, int, int, int, int, int, Decimal, Decimal, Decimal, Decimal, datetime, datetime, date, bool, bytes]
