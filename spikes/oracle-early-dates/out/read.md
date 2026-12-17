# Read probe

DuckDB 2.0.1, oracle_scanner 0.9.0

## Column types

| column | DuckDB type |
|---|---|
| ID | BIGINT |
| LABEL | VARCHAR |
| D | TIMESTAMP |
| TS | TIMESTAMP |

## Hand-picked values

`JDN` is the Julian day number: Oracle's from `TO_CHAR(d, 'J')`, DuckDB's from `julian(d::DATE)`. `shift` is DuckDB's printed date minus Oracle's printed date, in days.

| id | probe | Oracle DATE says | DuckDB reads | Oracle JDN | DuckDB JDN | shift | label recovered by macro |
|---|---|---|---|---|---|---|---|
| 1 | oracle minimum | -4712-01-01 00:00:00 | 4714-11-25 (BC) 00:00:00 | 1 | 1 | NULL | NULL |
| 2 | 1 BC last day | -0001-12-31 00:00:00 | 0002-12-29 (BC) 00:00:00 | 1721057 | 1721057 | NULL | NULL |
| 3 | year 1 first day | 0001-01-01 00:00:00 | 0001-12-30 (BC) 00:00:00 | 1721424 | 1721424 | -2 | 0001-01-01 00:00:00 |
| 4 | year 1 second day | 0001-01-02 00:00:00 | 0001-12-31 (BC) 00:00:00 | 1721425 | 1721425 | -2 | 0001-01-02 00:00:00 |
| 5 | year 1 third day | 0001-01-03 00:00:00 | 0001-01-01 00:00:00 | 1721426 | 1721426 | -2 | 0001-01-03 00:00:00 |
| 6 | year 1 with time | 0001-01-01 13:14:15 | 0001-12-30 (BC) 13:14:15 | 1721424 | 1721424 | -2 | 0001-01-01 13:14:15 |
| 7 | year 1 last day | 0001-12-31 00:00:00 | 0001-12-29 00:00:00 | 1721788 | 1721788 | -2 | 0001-12-31 00:00:00 |
| 8 | julian-only leap day | 0100-02-29 00:00:00 | 0100-02-27 00:00:00 | 1757642 | 1757642 | NULL | NULL |
| 9 | day after it | 0100-03-01 00:00:00 | 0100-02-28 00:00:00 | 1757643 | 1757643 | -1 | 0100-03-01 00:00:00 |
| 10 | year 200 | 0200-03-01 00:00:00 | 0200-03-01 00:00:00 | 1794168 | 1794168 | 0 | 0200-03-01 00:00:00 |
| 11 | year 300 | 0300-03-01 00:00:00 | 0300-03-02 00:00:00 | 1830693 | 1830693 | 1 | 0300-03-01 00:00:00 |
| 12 | year 1000 | 1000-01-01 00:00:00 | 1000-01-06 00:00:00 | 2086308 | 2086308 | 5 | 1000-01-01 00:00:00 |
| 13 | year 1500 | 1500-03-01 00:00:00 | 1500-03-11 00:00:00 | 2268993 | 2268993 | 10 | 1500-03-01 00:00:00 |
| 14 | last julian day | 1582-10-04 23:59:59 | 1582-10-14 23:59:59 | 2299160 | 2299160 | 10 | 1582-10-04 23:59:59 |
| 15 | first gregorian day | 1582-10-15 00:00:00 | 1582-10-15 00:00:00 | 2299161 | 2299161 | 0 | 1582-10-15 00:00:00 |
| 16 | day after cutover | 1582-10-16 00:00:00 | 1582-10-16 00:00:00 | 2299162 | 2299162 | 0 | 1582-10-16 00:00:00 |
| 17 | before datetime minimum | 1752-12-31 00:00:00 | 1752-12-31 00:00:00 | 2361330 | 2361330 | 0 | 1752-12-31 00:00:00 |
| 18 | datetime minimum | 1753-01-01 00:00:00 | 1753-01-01 00:00:00 | 2361331 | 2361331 | 0 | 1753-01-01 00:00:00 |
| 19 | 1900 first day | 1900-01-01 00:00:00 | 1900-01-01 00:00:00 | 2415021 | 2415021 | 0 | 1900-01-01 00:00:00 |
| 20 | 1900 not a leap year | 1900-03-01 00:00:00 | 1900-03-01 00:00:00 | 2415080 | 2415080 | 0 | 1900-03-01 00:00:00 |
| 21 | modern | 2026-12-17 13:14:15 | 2026-12-17 13:14:15 | 2461392 | 2461392 | 0 | 2026-12-17 13:14:15 |
| 22 | maximum | 9999-12-31 23:59:59 | 9999-12-31 23:59:59 | 5373484 | 5373484 | 0 | 9999-12-31 23:59:59 |
| 23 | skipped day 1582-10-05 | 1582-10-15 00:00:00 | 1582-10-15 00:00:00 | 2299161 | 2299161 | 0 | 1582-10-15 00:00:00 |
| 24 | skipped day 1582-10-10 | 1582-10-15 00:00:00 | 1582-10-15 00:00:00 | 2299161 | 2299161 | 0 | 1582-10-15 00:00:00 |
| 25 | skipped day 1582-10-14 | 1582-10-15 00:00:00 | 1582-10-15 00:00:00 | 2299161 | 2299161 | 0 | 1582-10-15 00:00:00 |

No shift is given for the BC rows (Oracle writes them with a signed year, where -0001 is 2 BC) or for the Julian-only leap day; their day numbers still match. The macro is defined from Oracle 0001-01-01 onward and returns NULL before it.


### TIMESTAMP(6) column

| id | Oracle TIMESTAMP says | DuckDB reads | same as the DATE column's shift |
|---|---|---|---|
| 1 | -4712-01-01 00:00:00.000000 | 4714-11-25 (BC) 00:00:00 | True |
| 2 | -0001-12-31 00:00:00.000000 | 0002-12-29 (BC) 00:00:00 | True |
| 3 | 0001-01-01 00:00:00.000000 | 0001-12-30 (BC) 00:00:00 | True |
| 4 | 0001-01-02 00:00:00.000000 | 0001-12-31 (BC) 00:00:00 | True |
| 5 | 0001-01-03 00:00:00.000000 | 0001-01-01 00:00:00 | True |
| 6 | 0001-01-01 13:14:15.000000 | 0001-12-30 (BC) 13:14:15 | True |
| 7 | 0001-12-31 00:00:00.000000 | 0001-12-29 00:00:00 | True |
| 8 | 0100-02-29 00:00:00.000000 | 0100-02-27 00:00:00 | True |
| 9 | 0100-03-01 00:00:00.000000 | 0100-02-28 00:00:00 | True |
| 10 | 0200-03-01 00:00:00.000000 | 0200-03-01 00:00:00 | True |
| 11 | 0300-03-01 00:00:00.000000 | 0300-03-02 00:00:00 | True |
| 12 | 1000-01-01 00:00:00.000000 | 1000-01-06 00:00:00 | True |
| 13 | 1500-03-01 00:00:00.000000 | 1500-03-11 00:00:00 | True |
| 14 | 1582-10-04 23:59:59.999999 | 1582-10-14 23:59:59.999999 | True |
| 15 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | True |
| 16 | 1582-10-16 00:00:00.000000 | 1582-10-16 00:00:00 | True |
| 17 | 1752-12-31 00:00:00.000000 | 1752-12-31 00:00:00 | True |
| 18 | 1753-01-01 00:00:00.000000 | 1753-01-01 00:00:00 | True |
| 19 | 1900-01-01 00:00:00.000000 | 1900-01-01 00:00:00 | True |
| 20 | 1900-03-01 00:00:00.000000 | 1900-03-01 00:00:00 | True |
| 21 | 2026-12-17 13:14:15.000000 | 2026-12-17 13:14:15 | True |
| 22 | 9999-12-31 23:59:59.999999 | 9999-12-31 23:59:59.999999 | True |
| 23 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | True |
| 24 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | True |
| 25 | 1582-10-15 00:00:00.000000 | 1582-10-15 00:00:00 | True |

## Every day from Oracle 0001-01-01 to 1600-01-01

584,025 days read. Julian day number identical on 584,025 of them.

Runs of consecutive days with the same shift (DuckDB's printed date minus Oracle's):

| Oracle from | Oracle to | days | shift in days | DuckDB from | DuckDB to |
|---|---|---|---|---|---|
| 0001-01-01 | 0100-02-28 | 36218 | -2 | 0001-12-30 (BC) | 0100-02-26 |
| 0100-03-01 | 0200-02-28 | 36524 | -1 | 0100-02-28 | 0200-02-27 |
| 0200-03-01 | 0300-02-28 | 36524 | 0 | 0200-03-01 | 0300-02-28 |
| 0300-03-01 | 0500-02-28 | 73049 | 1 | 0300-03-02 | 0500-03-01 |
| 0500-03-01 | 0600-02-28 | 36524 | 2 | 0500-03-03 | 0600-03-02 |
| 0600-03-01 | 0700-02-28 | 36524 | 3 | 0600-03-04 | 0700-03-03 |
| 0700-03-01 | 0900-02-28 | 73049 | 4 | 0700-03-05 | 0900-03-04 |
| 0900-03-01 | 1000-02-28 | 36524 | 5 | 0900-03-06 | 1000-03-05 |
| 1000-03-01 | 1100-02-28 | 36524 | 6 | 1000-03-07 | 1100-03-06 |
| 1100-03-01 | 1300-02-28 | 73049 | 7 | 1100-03-08 | 1300-03-07 |
| 1300-03-01 | 1400-02-28 | 36524 | 8 | 1300-03-09 | 1400-03-08 |
| 1400-03-01 | 1500-02-28 | 36524 | 9 | 1400-03-10 | 1500-03-09 |
| 1500-03-01 | 1582-10-04 | 30168 | 10 | 1500-03-11 | 1582-10-14 |
| 1582-10-15 | 1600-01-01 | 6288 | 0 | 1582-10-15 | 1600-01-01 |

Oracle dates with no Gregorian counterpart (the shift cannot be stated as a number because DuckDB has no such date):

| Oracle says | DuckDB reads |
|---|---|
| 0100-02-29 | 0100-02-27 |
| 0200-02-29 | 0200-02-28 |
| 0300-02-29 | 0300-03-01 |
| 0500-02-29 | 0500-03-02 |
| 0600-02-29 | 0600-03-03 |
| 0700-02-29 | 0700-03-04 |
| 0900-02-29 | 0900-03-05 |
| 1000-02-29 | 1000-03-06 |
| 1100-02-29 | 1100-03-07 |
| 1300-02-29 | 1300-03-08 |
| 1400-02-29 | 1400-03-09 |
| 1500-02-29 | 1500-03-10 |

Distribution of the shift:

| shift in days | days |
|---|---|
| -2 | 36218 |
| no Gregorian counterpart | 12 |
| -1 | 36524 |
| 0 | 42812 |
| 1 | 73049 |
| 2 | 36524 |
| 3 | 36524 |
| 4 | 73049 |
| 5 | 36524 |
| 6 | 36524 |
| 7 | 73049 |
| 8 | 36524 |
| 9 | 36524 |
| 10 | 30168 |

The `oracle_label_date` macro (in `common.py`) recovers Oracle's printed date on 584,013 of 584,025 days and returns NULL on 12.


## Does anything in the query sent to Oracle avoid it?

One value, Oracle `1000-01-01 00:00:00` (id 12), read each way:

| how it was read | DuckDB type | value |
|---|---|---|
| attached table | TIMESTAMP | 1000-01-06 00:00:00 |
| oracle_query, bare column | TIMESTAMP | 1000-01-06 00:00:00 |
| oracle_query, CAST(D AS TIMESTAMP) | TIMESTAMP | 1000-01-06 00:00:00 |
| oracle_query, CAST(D AS TIMESTAMP WITH TIME ZONE) | VARCHAR | 1000-01-01 00:00:00+00:00 |
| oracle_query, TRUNC(D) | TIMESTAMP | 1000-01-06 00:00:00 |
| oracle_query, TO_CHAR(D, 'YYYY-MM-DD HH24:MI:SS') | VARCHAR | 1000-01-01 00:00:00 |
| the same, cast to TIMESTAMP in DuckDB | TIMESTAMP | 1000-01-01 00:00:00 |
| oracle_query, TO_CHAR(D, 'J') (day number) | VARCHAR | 2086308 |
| attached table, then oracle_label_ts(D) in DuckDB | TIMESTAMP | 1000-01-01 00:00:00 |

Settings the extension exposes (none concerns dates or calendars):

| setting | default |
|---|---|
| oracle_aggregate_pushdown | true |
| oracle_consistent_read | false |
| oracle_deferred_columns | true |
| oracle_direct_scan | true |
| oracle_fetch_rows | 16384 |
| oracle_filter_pushdown | true |
| oracle_join_pushdown | true |
| oracle_parallel_count | false |
| oracle_parallel_scan | -1 |
| oracle_parallel_top_n | auto |
| oracle_scan_plan_cache | true |
| oracle_session_pool_size | 4 |
| oracle_statement_cache | true |
| oracle_top_n_pushdown | true |
| oracle_transaction_pool_size | 2 |
| oracle_unconstrained_number | varchar |

## Filters on an attached table

Oracle row id 12 prints as `1000-01-01` in Oracle and reads as `1000-01-06` in DuckDB. Which literal finds it?

| oracle_filter_pushdown | DuckDB predicate | rows found |
|---|---|---|
| true | D = TIMESTAMP '1000-01-01 00:00:00' | 0 |
| true | D = TIMESTAMP '1000-01-06 00:00:00' | 1 |
| true | D < TIMESTAMP '0001-01-01 00:00:00' | 5 |
| false | D = TIMESTAMP '1000-01-01 00:00:00' | 0 |
| false | D = TIMESTAMP '1000-01-06 00:00:00' | 1 |
| false | D < TIMESTAMP '0001-01-01 00:00:00' | 5 |

What Oracle was sent for `D = TIMESTAMP '1000-01-06 00:00:00'` with pushdown on (from `EXPLAIN ANALYZE`):

```
Oracle SQL:
SELECT "D", "ID" FROM "EARLY_DATES" WHERE "D" = TO_DATE('1000-01-01 00:00:00', 'YYYY-MM-DD HH24:MI:SS')
```

MIN and MAX pushed to Oracle:

| min(D) | max(D) |
|---|---|
| 0001-12-30 (BC) 00:00:00 | 1500-03-11 00:00:00 |
