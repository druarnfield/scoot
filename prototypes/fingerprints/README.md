# PROTOTYPE: fingerprints on group replace, and on full (#260)

Throwaway. It answers: do fingerprints fit the model of load state (#248), and do they fit at scale? Nothing here is to be merged. It is built on the watermark prototype (#252).

- `make prototype-fingerprints` runs 10 scenarios against the compose databases (under a minute) and rewrites `transcript/`. Start with `01-ordinary-life.md`. The checks hold what happens, losses included.
- `make prototype-fingerprints-scale GROUPS_=10000 ROWS_=1000000` measures one size and adds to `measured.md`. `INDEX_=1` gives the target a clustered index on the group, `FULL_=1` uses `full`.
- `across.py` hashes one table on one DuckDB version; `speed.py` times ways of hashing; `lock.sql` shows the locks on the fingerprint table; `del.sql` times the delete of 10% of the groups.

## What was built

```yaml
strategy: group_replace     # or full
group_by: [region]
fingerprints: true
```

| Part | What the prototype does |
|---|---|
| A fingerprint | A row count and a 128-bit hash of each group, taken from the staged extract after it is converted to the target's types |
| The run | Reads everything, hashes it, reads the recorded fingerprints, writes only groups that are new or changed |
| The record | The settings and format number in the target's `_scoot.load_state` row; a row for each group in `_scoot.fingerprints`, 66 bytes each. Written in the control transaction |
| `full` | One fingerprint, in the load state row. An unchanged table is not touched |
| Any doubt | Every group is written, and a warning says why when something looks wrong. Nothing stops |
| A changed way of hashing | Compared by the old way, recorded in the new, as #249 asks. A second way (SHA-256) stands for a newer engine |

## The answers

**1. Does it pay?** Yes when little changes. Seconds after the extract, one reading each:

| | plain group replace | nothing changed | 1% | 10% | 50% |
|---|---|---|---|---|---|
| 100 groups, 1M rows | 21.1 | 1.2 | 1.1 | 6.1 | 24.3 |
| 10,000 groups, 1M rows | 17.9 | 1.4 | 2.3 | 11.8 | 14.2 |
| 10,000, clustered index | 29.1 | 0.8 | 1.1 | 4.1 | 16.7 |
| 1,000,000 groups, 3M rows | 84.6 | 2.7 | 8.2 | 14.7 | 68.2 |
| 1,000,000, clustered index | 89.3 | 9.6 | 14.9 | 16.8 | not run |

- With **nine groups in ten unchanged** it won every time, by 1.5 to 7 times. With half unchanged it was anywhere from slightly slower to 1.7 times faster. With none unchanged it can only cost: 24.6 and 41.6 s on the heaps.
- What it saves is mostly SQL Server deleting rows one by one. The target is held for as long as that takes, so it is held for less too.
- The overhead is mostly the hash: 0.5 to 1.5 s for a million rows of 10 columns, more on a busy machine.
- **`full` gains less,** because its swap is quick already: unchanged 0.7 s against 2.5 s, or 0.9 against 10.0 with a clustered index to build.

**2. How many groups?** At 1,000,000, reading and comparing took 1 to 2 s. Recording is what grows: 8 to 10 s on a first run, 20 to 25 s when the hash changes. The fingerprints are written before the target is touched, so the target is not held meanwhile.

**3. The hash.**

- DuckDB's `hash()` gave three different answers over nine versions from 0.10.3 to 2.1.0-dev: it changed in 1.2 and in 1.3. MD5 over a text form that scoot fixes gave one answer on all nine, and so did SHA-256.
- MD5 and SHA-256 cost about the same. `hash()` is about 7 to 14 times faster.
- Hashes are added up, with the row count beside. That ignores row order and, unlike XOR, sees two equal rows change together (07). Hashing a sorted list was no better at any size.
- The row's text must be built by one `concat_ws`. With a chain of `||`, 30 columns did not finish in two minutes.
- **Hashing twice** costs one more hash. At 1,000,000 groups the upgrade run took about 32 s where an unchanged run takes 3 to 10, nearly all of it rewriting the records; no target row was written.

**4. Rows changed on the target by hand** (03).

- A group deleted by hand would never come back. Comparing the target's row count, from table metadata, with the count at the last commit catches it, for no measurable cost. The prototype then writes every group, which puts it back.
- A value edited by hand is not caught, nor is one row deleted and another added. Today group replace and `full` overwrite such an edit on the next run; with fingerprints it stays until that group changes at the source.

**5. What is said.** `plan`: `writes only groups that differ from the 3 fingerprints recorded`. It reads no rows, so it cannot say which. The run: `replaced 2 groups ...; left 2 groups unchanged (2 rows)`. `status`: the same counts, from two new columns of `pipeline_runs`.

## What a real version must get right

1. **Two groups to scoot can be one to the target** (04). `North` and `north` differ in the hash and are equal by the target's collation. Replacing only `north` deletes both and loads one. The prototype compares the rows deleted with the rows recorded; when they differ it undoes the delete and writes every group. A pipeline whose source holds both does that on every change.
2. **Never read a table's row count inside the control transaction.** After the transaction's own DDL it deadlocked with other pipelines, 12 times in one run of the scenarios. The prototype works the count out instead. This also bears on the target's total rows, which #255 adds to the run record.
3. **One fingerprint table for all targets locks out other pipelines.** Writing 10,000 groups took an exclusive lock on the whole table. With `LOCK_ESCALATION = DISABLE` it did not, at up to twice the time for 100,000 groups. The prototype leaves escalation on. A table for each target would avoid it; not built.
4. **After a changed hash or a doubt, the fingerprints of vanished groups are dropped.** When such a group returns, every group is written once (06).

## What was rough or not looked at

- Rows of 10 columns only, and one reading for each figure. A target with other indexes, a chunked extract, a window with fingerprints, and an SSAS source were not tried. Oracle was tried with two rows of seven column types.
- #249 rule 5 says a format the engine does not know means damage and stops the run. This ticket says no doubt about fingerprints stops one. The prototype follows the ticket.

## What it breaks

The state schema test that wants exactly four tables, as with the earlier prototypes. The tests of append, group replace, full, full refresh, plan, status, run key, clustered index and overrides pass, and so do the packages plan, project, cli, definition and pipelinerun. The import and glossary checks, the crash tests and the full suite were not run.
