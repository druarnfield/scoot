# PROTOTYPE: every kind of record in one model (#250)

Throwaway, never to be merged. It answers: do the kinds of scoot's records all fit one model without bending the future-proof rule (#249)?

**Yes, all of them fit.** Some rules need an amendment first, and two tickets contradict a third on one point.

`make prototype-records` runs it against the compose databases and rewrites `transcript/`. The draft schema, every kind at once, is `internal/state/recordproto/schema.go`; the documents and their converters are `kinds.go`; what the control transaction writes is `commit.go`. It is built on `prototype/merge-by-key`.

## The draft

| Record | Where | Rule it follows |
|---|---|---|
| Strategy, grouping, merge key | columns of `targets`; the key in a new `key_columns` | typed, migrated |
| Watermark, newest period loaded | `load_state`: a format and a document | converted on read |
| Fingerprints | settings in `load_state`, one row per group in `fingerprints` | converted on read, **per row** |
| Files loaded (sketch) | the same shape as fingerprints | the same |
| Run record | `runs`; `pipeline_runs` with six new columns and `project` gone; `check_results` | typed, migrated |
| Definition history | `definition_history`: a format and a document per entry | never rewritten |

Start with `01`: what one pipeline run reads and writes, of all of these.

## Where it strains

1. **Checking the version last can deadlock (06).** Rule 11 of #249 puts the second check just before the commit. By then the run has written some records and a migration can hold the next table: SQL Server kills one of them. It works when both take the version row **first**: the run at the start of apply, the migration as its first statement. The read needs `HOLDLOCK`; without it, on a database with `READ_COMMITTED_SNAPSHOT` on, a migration slips in and both commit.
2. **One hashing method per target is not enough (04).** With a window, only some groups are extracted, so after a change of method the table holds two methods. With one format number for the target, 9 of 12 unchanged groups looked changed. With the method on each row, none did. Old methods' code stays for ever.
3. **Definition history can miss a real change (07).** When a new format records something more, such as a collation, the old entry lacks it, so a later change to it is never noticed. The way out is one entry per target marked "more detail, no change". Computed from the rules, not run through a pipeline.
4. **A watermark whose source type changes (05, 12).** Nearly always safe already: the target's definition changes too, and `append` stops for that. The gap is a column override that pins the target's type. Of 13 such changes, **`datetime` to `datetime2(6)` loaded the newest row twice, in silence**; the other 12 loaded nothing twice. Recording the exact source type, not just its family, lets the run carry on and be right. The conversion was checked in SQL for all 300 `datetime` values in a second, not built into a pipeline.
5. **A run record column is permanent (08).** #254 has `status` show every column, so rule 7 of #249 lets almost none be dropped. `project` is the only one today. Meanings are permanent too: with fingerprints, `groups_replaced` needs a new `groups_unchanged` beside it.
6. **Fingerprints are big because of their key, not their hash (10).** A million groups take 310 to 370 MB keyed by project and target, and 90 to 148 MB keyed by a number that `load_state` hands out. As a document, 10,000 groups are 1.4 MB, rewritten whole every time.
7. **No identity of a file is right in every case (09).** The model has room for any of them. Which one is the file sources' decision.

One rule covers 2, 3, 4 and 7, and is worth stating in the closing document: **a new engine compares only what the old record holds, by the method it was made with, and records what it now knows.**

## Where the tickets disagree (11)

A **damaged** record: a kind or format nobody knows, or a document that cannot be read. #249 (rule 5) says the run stops. #259 says a window reads everything and warns, and #260 starts from the same for fingerprints. #258 settled it for merge: stop, provided #251 gives a command that forgets the record.

## Not established

- The engine and its upgrade are played by test code writing to a real SQL Server 2019. Only 05 is real pipeline runs, of the #252 prototype.
- Hashing here is a stand-in, in T-SQL. The real method and all timings are #260's.
- In 05 a row 0.1 µs past the watermark was lost, twice (`smalldatetime` and `datetime2(3)` to `datetime2(7)`): the read cuts the seventh digit. By the look of the code that is a limit of #252 on any `datetime2(7)` watermark and not the type change; it was not run without one.
- Oracle type changes were not tried. Neither was a migration with many runs going at once.
- The first try at the size scenario, with a million real rows and very long strings, ended in "SQL Server had internal error". The cause was not looked for; the server stayed up. Sizes are now measured at 20,000 and 50,000 rows and multiplied up.
