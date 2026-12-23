# PROTOTYPE: merge by key past a watermark (#258)

Throwaway. It answers: how does a merge by key, reading only past a watermark, behave against the model of load state (#248)? Nothing here is to be merged. It is built on the `append` prototype (#252), whose behaviour is unchanged here, the part #252 later amended included.

`make prototype-merge` runs 34 scenarios against the compose databases and rewrites `transcript/`, one file each. Start with `01-ordinary-life.md`. The checks hold what happens, losses included. `make prototype-merge-speed` takes the timings.

## What was built

```yaml
strategy: merge
key: [order_id]
watermark: changed_at      # optional
overlap: 2 hours           # optional; a plain number when the watermark is a number
duplicate_keys: newest     # optional; the default is fail
```

| Part | What the prototype does |
|---|---|
| Apply | In the control transaction: delete the target's rows whose key is in the load table, then insert the load table |
| The next extract | Starts **at** the watermark less the overlap, itself included. `append` starts past it |
| The key's record | In `_scoot.targets`, in the column that holds grouping columns: it is the same piece of load state, what the target's rows were matched by. The watermark's record does not name it, so a merge with no watermark has it too |
| Changed key | Stops and asks for `--full-refresh`. Order and case do not count (09) |
| Watermark missing, unreadable, of another column or type family; a column added | **Does not stop.** Reads every row once, merges them, records a new watermark; `plan` and `run` warn (08, 10, 14) |
| Changed source or query | Warns and goes on (11) |
| Same key twice in one extract | Fails before the target is touched. With `duplicate_keys: newest`, the greatest watermark wins and an exact tie still fails (03) |
| NULL in the key | Fails (04) |
| NULL in the watermark, or a date more than a day ahead | Loaded, never becomes the watermark, and is read again on every run; the run says how many (07) |
| `plan` | `reads changed_at from 2026-12-20 08:00 on (the watermark 2026-12-20 10:00 less 2 hours)` |

## What it found

1. **Re-reading is harmless, and that changes the rules.** Rule 5 of #248 stops a run where carrying on could load rows twice. Under a key it cannot, so the only change that stops a merge is the key itself. This overturns #256's starting point for the watermark's column and type family.
2. **Three losses of `append` go away with no overlap at all:** a tie, a NULL, and one date far in the future (07). The price is that every run reads at least one row again, so "the extract is empty" is rare.
3. **An overlap catches late rows inside it and loses older ones in silence** (05). It counts back from the watermark, in the watermark's unit: 100 on a number means values, not rows (06). It is not recorded, and changing it stops nothing. Widening it for one run is a cheap repair (06).
4. **Rows deleted at the source stay, and nothing says so** (02). A key changed at the source leaves its old row behind too. Only a full refresh clears them.
5. **Merge without a watermark makes sense in one case:** a source that keeps only recent rows, or a query that limits itself (13). Otherwise it reads what `full` reads and leaves deleted rows.
6. **Keys are compared in the target's collation.** `a1` and `A1` from a case-sensitive source are caught in one extract. In two extracts the second replaces the first: a row is lost in silence (12). Not solved here.

## Where a real version would have more to do

- The lost row of finding 6: warn, or stop, when a replaced row's key differs from its replacement's byte for byte.
- A read of every row that discards nothing is useful by itself, after a widened query for one. Today it takes a change to the declaration. It belongs with #251.
- Inside the overlap scoot reads every row, so a target row there whose key did not come back was deleted at the source, or moved. Deletions could be caught that far back. Not built.
- The guard against dates in the future uses scoot's clock plus a day, so that a source on local time needs no time zone.
- SQL Server queries with a `WITH` or an `ORDER BY` still cannot be wrapped (#252).

## Speed

One run on a shared dev machine, source and target on the same local SQL Server 2019: a million narrow rows, 1% changed, the watermark column indexed at the source. Three rounds each, lowest to highest, in milliseconds.

| | Extract | Load | Apply | Whole run |
|---|---|---|---|---|
| `full` | 978 to 1143 | 836 to 1382 | 12 to 77 | 2340 to 2857 |
| merge into a heap | 66 to 270 | 99 to 141 | 223 to 1773 | 938 to 2223 |
| merge, `clustered_index` on the key | 38 to 99 | 99 to 115 | 383 to 665 | 1079 to 1316 |

- The reading shrinks as hoped: about a tenth of the time or less, in all but one round.
- **Apply gets slower, and it is the stage that locks the target.** `full` swaps in tens of milliseconds; merge deletes and inserts under a table lock for hundreds, up to 1.8 s on the heap.
- The spread is too wide to say whether an index on the key pays at this size. Larger targets, a source with no index on the watermark, and `UPDATE` or `MERGE` in place of delete and insert were not measured.

## What it breaks

Run and passing: the existing strategy, run key, full refresh, status and crash tests, the #252 scenarios, and the packages plan, cli, definition, source, extract and pipelinerun. One check fails because of this branch: the project test that spells out the list of strategies. The import rules (twice) and the glossary check on the name `Filter` still fail from #252. The full suite was not run.
