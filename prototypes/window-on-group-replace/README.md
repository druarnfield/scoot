# PROTOTYPE: a window on group replace (#259)

Throwaway. It answers: how does a window that counts back from the newest period loaded behave against the model of load state (#248)? Nothing here is to be merged. It is built on the watermark prototype (#252).

`make prototype-window` runs 32 scenarios against the compose databases (under a minute) and rewrites `transcript/`, one file each. Start with `01-ordinary-life.md`. The chunked scenarios use the tests' fake SSAS server, never a real one. The checks hold what happens, losses included; a passing check of a loss does not say the loss is right.

## What was built

```yaml
strategy: group_replace
group_by: [month]
window:
  column: month
  period: month       # day, month, year, or number
  length: 3           # the newest period loaded, and the two before it
  vanished: keep      # or remove; keep is the default
```

| Part | What the prototype does |
|---|---|
| A period | A day, month or year, held in a date column, a whole number (`202612`) or text (`2026-12`, `202612`). Or `number`: whole numbers that go up by one |
| The next extract | `WHERE month >= '2026-10'`, plus rows with no period. The column stands bare, so an index on it can be used |
| The record | One `_scoot.load_state` row of kind `window`: column, period, how it is written, the newest period, the source and what was read. Its shape is a placeholder for #249 |
| The newest period | The newest one loaded **that has begun by the day of the run**. The window counts back from it, never from the clock |
| No usable record | Reads everything, warns, and records again. It does not stop |
| Changed length | Carries on |
| Changed source or query | Warns and carries on |
| Failed run, full refresh | As #248: left alone; everything read and a new record written |
| `plan` | `reads month from 2026-06 on (3 back from 2026-08)`, and for chunks `3 of 5 chunks: 2026-07, 2026-08, 2026-09` |

## What the ticket asked

1. **Down for longer than the window:** nothing is missed (02).
2. **A vanished period:** group replace leaves it, so the target keeps figures the source has withdrawn. The run can tell, because it read that period whole, and warns. `vanished: remove` deletes such groups in the same commit (04).
3. **Grouping finer than the period:** safe, but it makes vanished groups common. A region corrected from `Nroth` to `North` leaves August at 45 where the source says 25 (05).
4. **Grouping without the period:** loses rows. Replacing the group `North` with only its last three months deletes the older ones. `validate` refuses it (06).
5. **One far-future period:** harmless for a day, month or year, because one that has not begun is loaded and never recorded (07). The same rule makes forecasts work (08). A plain `number` has no calendar: a placeholder of 9999 stops all loading, and every run succeeds (09).
6. **A chunked extract:** scoot cannot add a filter to DAX or MDX, so the window picks chunks: every chunk value must be a period (15, 17).

## Where it overturns the starting point

**A changed period column need not stop the run.** Reading everything under group replace loads nothing twice and misses nothing, so a missing, unreadable or changed record costs one long read and needs no `--full-refresh` (11). This is #248's rule 5, on its safe side. A window can be added to an existing target the same way.

## Where it strains

1. **A restatement older than the window is missed in silence** (03). A longer window for one run repairs it. There is no way to ask for one whole read without editing the file or discarding the rows (#251).
2. **Fiscal periods.** `202513` is not a month, so `period: month` refuses it. `period: number` accepts it, then counts wrongly across the year end: 202601 less 2 is 202599, and the window of 3 holds one period (10). Counting back over the periods the target holds would fix it. Not built.
3. **The source changes how it writes a period,** `202608` to `2026-08`: the filter finds nothing. The run succeeds with a warning; with `vanished: remove` it fails (13).
4. **The first chunk moves with the window.** The first chunk fixes an SSAS extract's column types, and an all-blank measure is typed `bigint`, so a window that begins at a blank month blocks the run (16). A column override should avoid it; not tried.
5. **In a chunked extract a vanished period goes unnoticed.** The values statement stops returning it, so nothing is asked about it (15).
6. **A chunked window needs the record before it opens the source,** the reverse of today's order. For those pipelines `plan` holds the SSAS connection while it reads the target.

Not looked at: speed, whether the filter uses an index, a column override on the period column, a period column in local time, weeks and quarters.

## What it breaks

The same four checks as the watermark prototype, left alone: the state schema test that wants exactly four tables, the import rules (twice) and the glossary check on the name `Filter`. The full suite was not run.
