# Oracle dates through the generated query

DuckDB 2.0.1, oracle_scanner 0.9.0. Oracle AI Database 26ai Free Release 23.26.4.0.0 - Develop, Learn, and Run for Free.


## Detecting unloadable dates before writing

Probe dates at 13:14:15 in a `DATE` and in a `TIMESTAMP WITH LOCAL TIME ZONE` column, read through the generated SELECT:

```sql
SELECT "ID", "D", SYS_EXTRACT_UTC("TL") AS "TL" FROM "SCOOT_SPIKE"."RT_DATE_PROBES"
```

Both columns arrive as a plain DuckDB `TIMESTAMP`. A value is unloadable when `(x IS NOT NULL AND oracle_label_date(x) IS NULL)`. `oracle_printed_date(x)` rebuilds the text Oracle prints from the value DuckDB holds; the `= Oracle` columns check it against `TO_CHAR(x, 'SYYYY-MM-DD')` from Oracle.

DuckDB types: ID `BIGINT`, D `TIMESTAMP`, TL `TIMESTAMP`.

| D: Oracle prints | relabelled | verdict | printed from DuckDB | = Oracle | TL: Oracle prints | relabelled | verdict | printed from DuckDB | = Oracle |
|---|---|---|---|---|---|---|---|---|---|
| -4712-01-01 | NULL | unloadable | -4712-01-02 | NO | -4712-01-01 | NULL | unloadable | -4712-01-02 | NO |
| -0001-12-31 | NULL | unloadable | -0001-12-31 | yes | -0001-12-31 | NULL | unloadable | -0001-12-31 | yes |
| 0001-01-01 | 0001-01-01 | loads | 0001-01-01 | yes | 0001-01-01 | 0001-01-01 | loads | 0001-01-01 | yes |
| 0001-01-02 | 0001-01-02 | loads | 0001-01-02 | yes | 0001-01-02 | 0001-01-02 | loads | 0001-01-02 | yes |
| 0100-02-28 | 0100-02-28 | loads | 0100-02-28 | yes | 0100-02-28 | 0100-02-28 | loads | 0100-02-28 | yes |
| 0100-02-29 | NULL | unloadable | 0100-02-29 | yes | 0100-02-29 | NULL | unloadable | 0100-02-29 | yes |
| 0100-03-01 | 0100-03-01 | loads | 0100-03-01 | yes | 0100-03-01 | 0100-03-01 | loads | 0100-03-01 | yes |
| 0200-02-29 | NULL | unloadable | 0200-02-29 | yes | 0200-02-29 | NULL | unloadable | 0200-02-29 | yes |
| 0300-02-29 | NULL | unloadable | 0300-02-29 | yes | 0300-02-29 | NULL | unloadable | 0300-02-29 | yes |
| 0400-02-29 | 0400-02-29 | loads | 0400-02-29 | yes | 0400-02-29 | 0400-02-29 | loads | 0400-02-29 | yes |
| 1000-02-29 | NULL | unloadable | 1000-02-29 | yes | 1000-02-29 | NULL | unloadable | 1000-02-29 | yes |
| 1500-02-29 | NULL | unloadable | 1500-02-29 | yes | 1500-02-29 | NULL | unloadable | 1500-02-29 | yes |
| 1582-10-04 | 1582-10-04 | loads | 1582-10-04 | yes | 1582-10-04 | 1582-10-04 | loads | 1582-10-04 | yes |
| 1582-10-15 | 1582-10-15 | loads | 1582-10-15 | yes | 1582-10-15 | 1582-10-15 | loads | 1582-10-15 | yes |
| 1600-02-29 | 1600-02-29 | loads | 1600-02-29 | yes | 1600-02-29 | 1600-02-29 | loads | 1600-02-29 | yes |
| 2020-02-29 | 2020-02-29 | loads | 2020-02-29 | yes | 2020-02-29 | 2020-02-29 | loads | 2020-02-29 | yes |

Loadable values whose relabelled date is not the date Oracle prints: **0**.

The failure report, as one query over the staged extract:

```sql
SELECT col, count(*) AS rows_out_of_range, list(DISTINCT printed ORDER BY printed)[1:5] AS examples
        FROM (SELECT 'D' AS col, oracle_printed_date(D) AS printed FROM raw WHERE (D IS NOT NULL AND oracle_label_date(D) IS NULL)
              UNION ALL
              SELECT 'TL', oracle_printed_date(TL) FROM raw WHERE (TL IS NOT NULL AND oracle_label_date(TL) IS NULL))
        GROUP BY col ORDER BY col
```

| column | rows out of range | up to five, as Oracle prints them |
|---|---|---|
| D | 7 | ['-0001-12-31', '-4712-01-02', '0100-02-29', '0200-02-29', '0300-02-29'] |
| TL | 7 | ['-0001-12-31', '-4712-01-02', '0100-02-29', '0200-02-29', '0300-02-29'] |

The loadable probes, relabelled and written to `datetime2(0)` and `datetimeoffset(6)`:

| Oracle prints | SQL Server datetime2(0) | SQL Server datetimeoffset(6) | both = Oracle |
|---|---|---|---|
| 0001-01-01 | 0001-01-01 13:14:15 | 0001-01-01 13:14:15.000000 +00:00 | yes |
| 0001-01-02 | 0001-01-02 13:14:15 | 0001-01-02 13:14:15.000000 +00:00 | yes |
| 0100-02-28 | 0100-02-28 13:14:15 | 0100-02-28 13:14:15.000000 +00:00 | yes |
| 0100-03-01 | 0100-03-01 13:14:15 | 0100-03-01 13:14:15.000000 +00:00 | yes |
| 0400-02-29 | 0400-02-29 13:14:15 | 0400-02-29 13:14:15.000000 +00:00 | yes |
| 1582-10-04 | 1582-10-04 13:14:15 | 1582-10-04 13:14:15.000000 +00:00 | yes |
| 1582-10-15 | 1582-10-15 13:14:15 | 1582-10-15 13:14:15.000000 +00:00 | yes |
| 1600-02-29 | 1600-02-29 13:14:15 | 1600-02-29 13:14:15.000000 +00:00 | yes |
| 2020-02-29 | 2020-02-29 13:14:15 | 2020-02-29 13:14:15.000000 +00:00 | yes |

## Read time: the catalog against one `oracle_query` stream

Two Oracle tables of 2,000,000 rows, each with two `DATE` and two `TIMESTAMP(6)` columns (five columns with the id). In `RT_DATES_EARLY` one row in ten is before 1582-10-15. Each read is a `CREATE TEMP TABLE AS` on a fresh DuckDB connection, best and median of 3. The relabel is `CASE WHEN x >= TIMESTAMP '1582-10-15' THEN x ELSE oracle_label_ts(x) END` on all four columns. 
Statistics Oracle holds for the two tables (the catalog reads in parallel only when they show at least 500,000 rows and 2,048 blocks, and the grants are there):

| table | NUM_ROWS | BLOCKS | LAST_ANALYZED |
|---|---|---|---|
| RT_DATES_EARLY | 2000000 | 13067 | 2026-12-18 |
| RT_DATES_MODERN | 2000000 | 13067 | 2026-12-18 |

| table | read | best s | median s | rows/s at best |
|---|---|---|---|---|
| RT_DATES_MODERN | catalog, bare | 1.18 | 1.37 | 1,692,699 |
| RT_DATES_MODERN | generated query, bare | 5.70 | 6.44 | 351,164 |
| RT_DATES_MODERN | generated query, relabelled | 7.40 | 7.91 | 270,100 |
| RT_DATES_MODERN | generated query, staged bare, then relabelled from the stage | 5.57 | 6.05 | 358,968 |
| RT_DATES_EARLY | catalog, bare | 0.99 | 0.99 | 2,026,572 |
| RT_DATES_EARLY | generated query, bare | 4.16 | 4.75 | 480,285 |
| RT_DATES_EARLY | generated query, relabelled | 6.59 | 6.98 | 303,709 |
| RT_DATES_EARLY | generated query, staged bare, then relabelled from the stage | 4.99 | 6.32 | 400,462 |
