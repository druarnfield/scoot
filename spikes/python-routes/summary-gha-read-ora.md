
### ora dates, 2,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 1,277,298 | 1.6 (1.5-1.6) | 2.6 | 258 | 1.6-2.1 |
| Go: driver fetch, rows dropped | 5 | 2.10 (2.03-2.11) | 613,291 | 3.3 (3.2-3.3) | 3.8 | 72 | 1.7-2.1 |
| Go: landed in DuckDB (ptf) | 5 | 3.21 (3.11-3.28) | 399,224 | 5.0 (5.0-5.1) | 7.8 | 220 | 1.7-2.2 |
| Python: pandas read_sql, frame kept | 5 | 5.93 (5.88-6.07) | 215,155 | 9.3 (9.3-9.4) | 7.9 | 1647 | 1.8-2.1 |
| Python: python-oracledb thin fetch, rows dropped | 5 | 2.63 (2.58-2.70) | 485,036 | 4.1 (4.1-4.1) | 2.4 | 54 | 1.8-2.2 |
| Python: python-oracledb thin fetch, rows dropped, arraysize 1000 | 5 | 1.48 (1.43-1.51) | 866,425 | 2.3 (2.3-2.3) | 2.1 | 54 | 1.9-2.1 |

Python: pandas read_sql, frame kept returns: [int64, datetime64[us], datetime64[us], datetime64[us], datetime64[us], datetime64[us], datetime64[us], datetime64[us], datetime64[us]]

Python: python-oracledb thin fetch, rows dropped returns: [int, datetime, datetime, datetime, datetime, datetime, datetime, datetime, datetime]

Python: python-oracledb thin fetch, rows dropped, arraysize 1000 returns: [int, datetime, datetime, datetime, datetime, datetime, datetime, datetime, datetime]

### ora fact, 5,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 1,869,523 | 2.7 (2.6-2.7) | 4.5 | 498 | 1.4-1.8 |
| Go: driver fetch, rows dropped | 5 | 3.65 (3.60-3.74) | 517,449 | 9.7 (9.6-10.3) | 11.2 | 72 | 1.5-1.9 |
| Go: landed in DuckDB (ptf) | 5 | 5.01 (4.89-5.18) | 371,832 | 13.4 (13.1-13.7) | 23.4 | 460 | 1.8-2.7 |
| Python: pandas read_sql, frame kept | 5 | 10.91 (10.80-11.07) | 171,291 | 29.2 (28.9-29.7) | 25.0 | 4647 | 1.4-2.3 |
| Python: python-oracledb thin fetch, rows dropped | 5 | 4.55 (4.42-4.67) | 410,281 | 12.2 (12.0-12.3) | 8.0 | 51 | 1.5-2.7 |
| Python: python-oracledb thin fetch, rows dropped, arraysize 1000 | 5 | 2.95 (2.81-3.00) | 640,528 | 7.8 (7.6-8.1) | 7.2 | 52 | 1.5-2.5 |

Python: pandas read_sql, frame kept returns: [int64, int64, int64, int64, int64, int64, float64, float64, float64, datetime64[us]]

Python: python-oracledb thin fetch, rows dropped returns: [int, int, int, int, int, int, float, float, float, datetime]

Python: python-oracledb thin fetch, rows dropped, arraysize 1000 returns: [int, int, int, int, int, int, float, float, float, datetime]

### ora lob, 100,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 57,786 | 1.7 (1.7-1.8) | 1.9 | 324 | 1.4-1.9 |
| Go: driver fetch, rows dropped | 5 | 1.12 (1.10-1.14) | 51,188 | 2.0 (1.9-2.0) | 3.1 | 76 | 1.6-1.9 |
| Go: landed in DuckDB (ptf) | 5 | 1.01 (0.99-1.05) | 56,684 | 1.8 (1.7-1.8) | 2.7 | 262 | 1.6-1.9 |
| Python: pandas read_sql, frame kept | 5 | 0.88 (0.88-0.90) | 64,954 | 1.5 (1.5-1.6) | 1.4 | 296 | 1.4-1.8 |
| Python: python-oracledb thin fetch, rows dropped | 5 | 11.52 (11.26-11.91) | 5,014 | 19.9 (19.6-20.6) | 5.7 | 60 | 1.4-1.9 |
| Python: python-oracledb thin fetch, rows dropped, arraysize 1000 | 5 | 11.30 (11.20-11.66) | 5,064 | 19.7 (19.6-20.0) | 5.7 | 60 | 1.4-1.8 |

Python: pandas read_sql, frame kept returns: [int64, str, str, object]

Python: python-oracledb thin fetch, rows dropped returns: [int, str, LOB, LOB]

Python: python-oracledb thin fetch, rows dropped, arraysize 1000 returns: [int, str, LOB, LOB]

### ora wide, 2,000,000 rows, read

| route | runs | time / extension (1 connection) | rows/s | seconds median (min-max) | CPU s | peak RSS MiB | 1-min load |
|---|---|---|---|---|---|---|---|
| extension | 5 |  | 467,928 | 4.3 (4.2-4.3) | 7.5 | 863 | 1.4-2.1 |
| Go: driver fetch, rows dropped | 5 | 2.39 (2.36-2.49) | 196,958 | 10.2 (10.0-10.5) | 13.0 | 72 | 1.4-2.1 |
| Go: landed in DuckDB (ptf) | 5 | 2.98 (2.95-3.03) | 157,715 | 12.7 (12.5-12.8) | 23.0 | 826 | 1.4-2.0 |
| Python: pandas read_sql, frame kept | 5 | 5.33 (5.28-5.43) | 87,772 | 22.8 (22.4-22.8) | 21.2 | 4707 | 1.4-2.0 |
| Python: python-oracledb thin fetch, rows dropped | 5 | 2.49 (2.44-2.51) | 189,838 | 10.5 (10.5-10.7) | 8.8 | 72 | 1.6-2.1 |
| Python: python-oracledb thin fetch, rows dropped, arraysize 1000 | 5 | 2.07 (2.04-2.10) | 227,267 | 8.8 (8.8-8.9) | 8.5 | 74 | 1.5-2.1 |

Python: pandas read_sql, frame kept returns: [int64, str, str, str, str, str, str, str, str, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, float64, datetime64[us], datetime64[us], datetime64[us], float64, object]

Python: python-oracledb thin fetch, rows dropped returns: [int, str, str, str, str, str, str, str, str, float, float, float, float, float, int, int, int, int, int, int, int, float, float, float, int, datetime, datetime, datetime, int, bytes]

Python: python-oracledb thin fetch, rows dropped, arraysize 1000 returns: [int, str, str, str, str, str, str, str, str, float, float, float, float, float, int, int, int, int, int, int, int, float, float, float, int, datetime, datetime, datetime, int, bytes]
