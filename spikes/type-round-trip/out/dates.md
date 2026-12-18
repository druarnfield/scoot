# Oracle dates at volume

DuckDB 2.0.1, oracle_scanner 0.9.0. Oracle AI Database 26ai Free Release 23.26.4.0.0 - Develop, Learn, and Run for Free.


## Detecting unloadable dates before writing

Probe dates at 13:14:15 in a `DATE` and in a `TIMESTAMP WITH LOCAL TIME ZONE` column (session time zone `+00:00`). A value is unloadable when `(x IS NOT NULL AND oracle_label_date(x) IS NULL)`: the relabel has no Gregorian date for it. `oracle_printed_date(x)` rebuilds the text Oracle prints from the value DuckDB holds; the last column checks it against `TO_CHAR(D, 'SYYYY-MM-DD')` from Oracle.

| D: Oracle prints | DuckDB reads | relabelled | verdict | printed from DuckDB | = Oracle | TL: Oracle prints | DuckDB reads (UTC) | relabelled | verdict | printed from DuckDB | = Oracle |
|---|---|---|---|---|---|---|---|---|---|---|---|
| -4712-01-01 | 4714-11-25 (BC) | NULL | unloadable | -4712-01-02 | NO | -4712-01-01 | 4714-11-25 (BC) | NULL | unloadable | -4712-01-02 | NO |
| -0001-12-31 | 0002-12-29 (BC) | NULL | unloadable | -0001-12-31 | yes | -0001-12-31 | 0002-12-29 (BC) | NULL | unloadable | -0001-12-31 | yes |
| 0001-01-01 | 0001-12-30 (BC) | 0001-01-01 | loads | 0001-01-01 | yes | 0001-01-01 | 0001-12-30 (BC) | 0001-01-01 | loads | 0001-01-01 | yes |
| 0001-01-02 | 0001-12-31 (BC) | 0001-01-02 | loads | 0001-01-02 | yes | 0001-01-02 | 0001-12-31 (BC) | 0001-01-02 | loads | 0001-01-02 | yes |
| 0100-02-28 | 0100-02-26 | 0100-02-28 | loads | 0100-02-28 | yes | 0100-02-28 | 0100-02-26 | 0100-02-28 | loads | 0100-02-28 | yes |
| 0100-02-29 | 0100-02-27 | NULL | unloadable | 0100-02-29 | yes | 0100-02-29 | 0100-02-28 | 0100-03-01 | loads | 0100-03-01 | NO |
| 0100-03-01 | 0100-02-28 | 0100-03-01 | loads | 0100-03-01 | yes | 0100-03-01 | 0100-02-28 | 0100-03-01 | loads | 0100-03-01 | yes |
| 0200-02-29 | 0200-02-28 | NULL | unloadable | 0200-02-29 | yes | 0200-02-29 | 0200-03-01 | 0200-03-01 | loads | 0200-03-01 | NO |
| 0300-02-29 | 0300-03-01 | NULL | unloadable | 0300-02-29 | yes | 0300-02-29 | 0300-03-02 | 0300-03-01 | loads | 0300-03-01 | NO |
| 0400-02-29 | 0400-03-01 | 0400-02-29 | loads | 0400-02-29 | yes | 0400-02-29 | 0400-03-01 | 0400-02-29 | loads | 0400-02-29 | yes |
| 1000-02-29 | 1000-03-06 | NULL | unloadable | 1000-02-29 | yes | 1000-02-29 | 1000-03-07 | 1000-03-01 | loads | 1000-03-01 | NO |
| 1500-02-29 | 1500-03-10 | NULL | unloadable | 1500-02-29 | yes | 1500-02-29 | 1500-03-11 | 1500-03-01 | loads | 1500-03-01 | NO |
| 1582-10-04 | 1582-10-14 | 1582-10-04 | loads | 1582-10-04 | yes | 1582-10-04 | 1582-10-14 | 1582-10-04 | loads | 1582-10-04 | yes |
| 1582-10-15 | 1582-10-15 | 1582-10-15 | loads | 1582-10-15 | yes | 1582-10-15 | 1582-10-15 | 1582-10-15 | loads | 1582-10-15 | yes |
| 1600-02-29 | 1600-02-29 | 1600-02-29 | loads | 1600-02-29 | yes | 1600-02-29 | 1600-02-29 | 1600-02-29 | loads | 1600-02-29 | yes |
| 2020-02-29 | 2020-02-29 | 2020-02-29 | loads | 2020-02-29 | yes | 2020-02-29 | 2020-02-29 | 2020-02-29 | loads | 2020-02-29 | yes |

The same `TL` leap days read instead as `SYS_EXTRACT_UTC(TL)` through `oracle_query` (a plain `TIMESTAMP`, converted in Oracle):

| Oracle day number | DuckDB day number | printed from DuckDB | Oracle prints |
|---|---|---|---|
| 1757642 | 1757642 | 0100-02-29 | 0100-02-29 |
| 1794167 | 1794167 | 0200-02-29 | 0200-02-29 |
| 1830692 | 1830692 | 0300-02-29 | 0300-02-29 |
| 1867217 | 1867217 | 0400-02-29 | 0400-02-29 |
| 2086367 | 2086367 | 1000-02-29 | 1000-02-29 |
| 2268992 | 2268992 | 1500-02-29 | 1500-02-29 |
| 2305507 | 2305507 | 1600-02-29 | 1600-02-29 |
| 2458909 | 2458909 | 2020-02-29 | 2020-02-29 |

The failure report, as one query over a staged extract (columns `D` and `TL`):

```sql
SELECT col, count(*) AS rows_out_of_range, list(DISTINCT printed ORDER BY printed)[1:5] AS examples
        FROM (SELECT 'D' AS col, oracle_printed_date(D) AS printed FROM o.SCOOT_SPIKE.RT_DATE_PROBES WHERE (D IS NOT NULL AND oracle_label_date(D) IS NULL)
              UNION ALL
              SELECT 'TL', oracle_printed_date(timezone('UTC', TL)) FROM o.SCOOT_SPIKE.RT_DATE_PROBES WHERE (timezone('UTC', TL) IS NOT NULL AND oracle_label_date(timezone('UTC', TL)) IS NULL))
        GROUP BY col ORDER BY col
```

| column | rows out of range | up to five, as Oracle prints them |
|---|---|---|
| D | 7 | ['-0001-12-31', '-4712-01-02', '0100-02-29', '0200-02-29', '0300-02-29'] |
| TL | 2 | ['-0001-12-31', '-4712-01-02'] |

The probes whose `D` is loadable, relabelled and written to `datetime2(0)` and `datetimeoffset(6)`:

| Oracle prints | SQL Server datetime2(0) | SQL Server datetimeoffset(6) |
|---|---|---|
| 0001-01-01 | 0001-01-01 13:14:15 | 0001-01-01 13:14:15.000000 +00:00 |
| 0001-01-02 | 0001-01-02 13:14:15 | 0001-01-02 13:14:15.000000 +00:00 |
| 0100-02-28 | 0100-02-28 13:14:15 | 0100-02-28 13:14:15.000000 +00:00 |
| 0100-03-01 | 0100-03-01 13:14:15 | 0100-03-01 13:14:15.000000 +00:00 |
| 0400-02-29 | 0400-02-29 13:14:15 | 0400-02-29 13:14:15.000000 +00:00 |
| 1582-10-04 | 1582-10-04 13:14:15 | 1582-10-04 13:14:15.000000 +00:00 |
| 1582-10-15 | 1582-10-15 13:14:15 | 1582-10-15 13:14:15.000000 +00:00 |
| 1600-02-29 | 1600-02-29 13:14:15 | 1600-02-29 13:14:15.000000 +00:00 |
| 2020-02-29 | 2020-02-29 13:14:15 | 2020-02-29 13:14:15.000000 +00:00 |
## Cost of the relabel

Two Oracle tables of 2,000,000 rows, each with two `DATE` and two `TIMESTAMP(6)` columns. In `RT_DATES_MODERN` every value is after 2000; in `RT_DATES_EARLY` one row in ten is before 1582-10-15. Each read is a `CREATE TEMP TABLE AS` on a fresh DuckDB connection, best and median of 3.

- **bare**: the columns as read.
- **macro**: `oracle_label_ts(x)` on all four columns.
- **guarded**: `CASE WHEN x >= TIMESTAMP '1582-10-15' THEN x ELSE oracle_label_ts(x) END`.

| table | expression | read best s | read median s | on staged data, best s | million values/s on staged data |
|---|---|---|---|---|---|
| RT_DATES_MODERN | bare | 1.45 | 2.38 | 0.086 | 93 |
| RT_DATES_MODERN | macro | 1.69 | 2.07 | 1.126 | 7 |
| RT_DATES_MODERN | guarded | 1.95 | 3.71 | 0.743 | 11 |
| RT_DATES_EARLY | bare | 0.74 | 0.92 | 0.026 | 313 |
| RT_DATES_EARLY | macro | 1.56 | 2.28 | 0.847 | 9 |
| RT_DATES_EARLY | guarded | 1.68 | 1.94 | 1.043 | 8 |
