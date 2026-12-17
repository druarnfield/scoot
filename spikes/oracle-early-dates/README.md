# Oracle early-date shift

**Question.** Which Oracle `DATE` and `TIMESTAMP` values arrive shifted in DuckDB through `oracle_scanner`, by how much, and what does the `mssql` extension do with each on write?

Setup: DuckDB 2.0.1, `oracle_scanner` 0.9.0, `mssql` v0.3.0, Oracle AI Database 26ai Free (23.26.4), SQL Server 2019 (15.0.4520.7). Run on 2026-12-17. Everything below was run, not read from source. Full output is in [`out/read.md`](out/read.md) and [`out/write.md`](out/write.md).

## Answer

**Every Oracle `DATE` and `TIMESTAMP` before 1582-10-15 arrives on the right day with the wrong printed date.** The printed date is off by between −2 and +10 days depending on the century. From 1582-10-15 onward nothing shifts. The time of day is never affected, and `DATE` and `TIMESTAMP(6)` behave identically.

The Julian-calendar explanation is confirmed. Oracle labels days before 1582-10-15 in the Julian calendar. DuckDB labels every day in the Gregorian calendar, extended backwards. `oracle_scanner` carries the day across, not the label: Oracle's Julian day number (`TO_CHAR(d, 'J')`) equalled DuckDB's (`julian(d::DATE)`) on all 584,025 days from Oracle 0001-01-01 to 1600-01-01.

## Size of the shift

Shift = the date DuckDB prints minus the date Oracle prints. It steps by one day at each 29 February that the Julian calendar has and the Gregorian does not.

| Oracle prints | Shift in days | Example: Oracle → DuckDB |
|---|---|---|
| 0001-01-01 to 0100-02-28 | −2 | 0001-01-01 → 0001-12-30 BC |
| 0100-03-01 to 0200-02-28 | −1 | 0100-03-01 → 0100-02-28 |
| 0200-03-01 to 0300-02-28 | 0 | 0200-03-01 → 0200-03-01 |
| 0300-03-01 to 0500-02-28 | +1 | 0300-03-01 → 0300-03-02 |
| 0500-03-01 to 0600-02-28 | +2 | |
| 0600-03-01 to 0700-02-28 | +3 | |
| 0700-03-01 to 0900-02-28 | +4 | |
| 0900-03-01 to 1000-02-28 | +5 | 1000-01-01 → 1000-01-06 |
| 1000-03-01 to 1100-02-28 | +6 | |
| 1100-03-01 to 1300-02-28 | +7 | |
| 1300-03-01 to 1400-02-28 | +8 | |
| 1400-03-01 to 1500-02-28 | +9 | |
| 1500-03-01 to 1582-10-04 | +10 | 1582-10-04 → 1582-10-14 |
| 1582-10-15 onward | 0 | 1753-01-01, 1900-01-01, 9999-12-31 all exact |

Two edge cases:

- **Twelve Oracle dates have no Gregorian counterpart at all:** 29 February of the years 100, 200, 300, 500, 600, 700, 900, 1000, 1100, 1300, 1400 and 1500. They arrive as an ordinary neighbouring day (Oracle 0100-02-29 → DuckDB 0100-02-27). Neither DuckDB nor SQL Server can hold a date with that label.
- **Oracle has no 1582-10-05 to 1582-10-14.** It accepted an insert of each and stored 1582-10-15 without an error. That happens inside Oracle, before scoot sees anything.

## What SQL Server accepts

Values as `oracle_scanner` delivered them, each sent as a single-row `INSERT` into a column of the given type.

| Oracle prints | DuckDB holds | `date` | `datetime2(6)` | `datetime` |
|---|---|---|---|---|
| any BC date | BC | refused | refused | refused |
| 0001-01-01, 0001-01-02 | 0001-12-30 BC, 0001-12-31 BC | refused | refused | refused |
| 0001-01-03 to 1582-10-04 | the shifted date | **stored, shifted** | **stored, shifted** | refused |
| 1582-10-15 to 1752-12-31 | same | stored, exact | stored, exact | refused |
| 1753-01-01 to 9999-12-31 | same | stored, exact | stored, exact | stored, to 1/300 second |

- **Only two year-1 dates and BC dates fail the load.** Oracle 0001-01-01 and 0001-01-02 arrive in 1 BC, which is before SQL Server's minimum. Every other early date loads without any error and prints a different date in SQL Server than it did in Oracle.
- **Two different refusals.** A value before 0001-01-01 is refused by the `mssql` extension before anything is sent (`Invalid Input Error: … outside SQL Server's range`). A value before 1753-01-01 sent to a `datetime` column is refused by SQL Server itself (error 242).
- **Either refusal fails the whole statement and no rows land,** even when the bad row is sent last.
- **A failed `CREATE TABLE AS` leaves an empty table behind.**
- `CREATE TABLE AS` turns both the Oracle `DATE` and the `TIMESTAMP(6)` into `datetime2(6)`, which holds microseconds exactly up to 9999-12-31 23:59:59.999999. `datetime` stored that value as 23:59:59.997.

## Can it be avoided?

| Approach | Result |
|---|---|
| An extension setting | None exists. None of the 16 `oracle_*` settings concerns dates. |
| `CAST(d AS TIMESTAMP)` or `TRUNC(d)` in the query sent to Oracle | No effect; still shifted. |
| `TO_CHAR(d, 'YYYY-MM-DD HH24:MI:SS')` in `oracle_query`, cast back in DuckDB | Works: Oracle's printed date is kept. The column must be read through `oracle_query`, not the attached table, and the cast fails on the twelve Julian-only leap days. |
| `CAST(d AS TIMESTAMP WITH TIME ZONE)` in `oracle_query` | Arrives as text with Oracle's printed date, so it behaves like `TO_CHAR`. |
| Relabel in DuckDB after an ordinary attached read | Works. The `oracle_label_ts` macro in [`common.py`](common.py) rebuilds Oracle's printed date from the day number. It matched Oracle on 584,013 of 584,025 days and returned NULL on the twelve Julian-only leap days. With it, Oracle 0001-01-01 lands in SQL Server as 0001-01-01. |

Filters on an attached table are consistent with the shifted values, with pushdown on or off. `WHERE D = TIMESTAMP '1000-01-06'` finds the row Oracle prints as 1000-01-01, and the extension sends Oracle `TO_DATE('1000-01-01 …')`. Filtering by the date Oracle prints finds nothing. `MIN` and `MAX` pushed to Oracle come back shifted the same way.

## What this leaves for scoot to decide

The measurement does not choose a rule; it narrows the choice to two meanings of "the same date":

- **Keep the day** (what happens today). No work, but SQL Server prints a different date from Oracle for anything before 1582-10-15, and Oracle 0001-01-01 and 0001-01-02 cannot load at all.
- **Keep the printed date** (relabel, by macro or `TO_CHAR`). A sentinel such as 0001-01-01 survives as 0001-01-01. Twelve dates cannot be represented and need their own rule.

Either way, a `datetime` target column cannot take any date before 1753-01-01, and one such value fails the whole statement.

## Not tested

- `TIMESTAMP WITH TIME ZONE` and `TIMESTAMP WITH LOCAL TIME ZONE` columns.
- The relabelling macro's cost on a large table, and its effect on filter pushdown when a filter is written against the relabelled value.
- The bulk-copy write path on a large table; every write here was a small `INSERT` or `CREATE TABLE AS`.
- A production Oracle version (the dev server is 26ai Free; production's version is unknown).

## Running it

`./run.sh` needs `uv` and the environment variables listed at the top of [`common.py`](common.py). It creates `EARLY_DATES` and `EVERY_DAY` in the Oracle `scoot_spike` schema and `early_dates_ctas` and `early_dates_target` in the SQL Server `scoot_spike` schema, and rewrites `out/`.

## Verdict

**works with caveats**

The shift is fully explained and fully predictable: same day, Julian label versus Gregorian label, −2 to +10 days, only before 1582-10-15. No setting or cast to a date type avoids it, but it can be undone exactly in DuckDB for all but twelve dates.
