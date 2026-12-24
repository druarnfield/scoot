# PROTOTYPE: declared checks on the extract (#262)

Throwaway, never to be merged. It answers: how does an author declare a check on the extract, and how does its failure read?

`make prototype-checks` runs 11 scenarios against the compose SQL Server (about 40 seconds) and rewrites `transcript/`. Start with `02-a-check-stops-a-run.md`. The tests hold what happens, gaps included. `make prototype-checks-cost` does the timing.

## The form

```yaml
strategy: full
checks:
  - min_rows: 500
  - unique: [order_id, line_no]
  - not_null: [customer_id]
    on_failure: warn        # stop unless declared
  - usual_rows: 50          # percent; only ever warns
```

| Check | Fails when |
|---|---|
| `min_rows` | the extract has fewer rows |
| `unique` | two rows have the same key; two NULLs are the same, as in a SQL Server unique index |
| `not_null` | a row holds NULL; one result for each column |
| `usual_rows` | the row count is further than this from the middle one of the last 10 successful runs; needs 3 |

Two other forms, not built:

```yaml
# Keyed by check: shorter, but one key only for unique, and one severity for each kind
checks:
  min_rows: 500
  unique: [order_id, line_no]
warn:
  not_null: [customer_id]

# On the column: reads well for one column, but min_rows and a key of two columns need another home
columns:
  customer_id: {not_null: warn}
```

## What it does

- **Where:** in the check stage, after scoot's own check has converted the overridden columns and before anything is sent. A stopped first run creates no table.
- **All of them are made,** also after one fails and after scoot's own check fails, so one run tells everything. If both fail the code is scoot's own `check_failed`, and the message holds both (03). Otherwise it is a new code, `declared_check_failed`.
- **First run and full refresh:** the same fixed bounds. A full refresh from a short source stops before it discards anything (05). `usual_rows` is not compared on a full refresh of `append` or `group_replace`, and those runs do not count towards the usual.
- **A stopped run did not succeed,** so its run key does not skip the retry (05).
- **A warning** is a WARN line, "warned by 1 declared check" on the closing line, and a line in `status`. The outcome is still succeeded and the exit code 0.
- **The record:** one `_scoot.check_results` row for each check, passes included, counts and bounds only. `status` shows the ones that warned; `status --run` and the JSON show all.
- **A column the extract lacks** is blocked by `plan` (09).

## What it found

1. **A `full` pipeline already refuses an empty extract today,** unless it says `allow_empty: true` (01). The ticket says otherwise. What gets through is an extract that is nearly empty: 3 rows of 1,000 replaced the target, and the run succeeded. That is what `min_rows` is for.
2. **`usual_rows` alone does not protect a target.** It warns after the damage (07).
3. **`unique` misses two kinds of duplicate** (04): keys equal only by the target's collation (`ab`, `AB`, `ab ` with a space), and times that an override rounds, which happens later, as the load is written. Decimals are rounded in time and are caught.
4. **`nullable: false` in a column override already stops on NULL,** but it changes the target's definition: `append` then asked for a full refresh (08). It cannot warn either.
5. **`min_rows` on `append`** has to suit quiet days: with `min_rows: 1`, a day with no new rows fails (06).
6. **A short group is not seen** under `group_replace`: 1 row of 500 in one month passed (10).
7. **A source that shrinks for good** warned on 6 runs, then became the usual (11). By the same rule a slow decline would never warn; not run.
8. **#250's draft table needed two bounds,** not one, for `usual_rows`.

## Cost

5,000,000 rows, three timings each, on a machine busy with other work, so only the size of the gap means anything.

| | DuckDB, as built | SQL Server, on a loaded table |
|---|---|---|
| `not_null` | about 20 ms | not timed |
| `unique`, a whole number | 0.2 to 0.4 s | 1.9 to 17.9 s |
| `unique`, an 18-character string and a number | 0.4 to 0.6 s | 4.2 to 14.6 s |

Testing `unique` in the load table would close both gaps of finding 3 with the target still untouched, but only after the whole load has been sent. Not built.

## Rough, or not looked at

- `check_results` is typed columns, after #250's draft. Nothing prunes it.
- An interrupted run records no check results.
- Only a SQL Server source was run. No Oracle, no SSAS.
- Log lines for `unique` show up to five repeated keys. They are not recorded.

## Tests

All 55 tests in the engine's append, full, full refresh, status, run key, check, group replace and logging files passed, as did the packages project, plan, cli, engine, definition and pipelinerun. One fails and was left: the state schema test that wants exactly four tables. The full suite was not run.
