# Every strategy fills a load table, then changes the target in the control transaction

A pipeline run never bulk-loads its target directly. Whatever the strategy, it first fills a load table, a bare heap in the target's own schema, over several connections. Only then does it touch the target, and everything that touches the target happens inside the pipeline run's control transaction, together with the state writes: full swaps the load table in, append inserts from it, group replace deletes the groups present in it and then inserts, and merge deletes the rows whose key is in it and then inserts. A changed clustered index and an added column are applied in that transaction too.

The alternative for append was to bulk-insert straight into the target, which writes each row once. But that insert runs on a worker connection outside the control transaction, so the rows and scoot's record of them cannot commit together, and a several-connection load that fails partway leaves the target part loaded. The parallel-writes spike (`spikes/parallel-writes/`) also showed that only a bare heap loads in parallel, so a direct load into a target with a clustered index gains nothing. Loading a load table first costs a second write of every row under append, group replace and merge, and buys one commit for the target and the state, a target that readers never see half loaded, and one load mechanism for all four strategies.

Merge, the fourth strategy, was added later (#286). It is a delete and an insert, not `MERGE` or `UPDATE`: that is the shape group replace has already, and it was run on real pipelines before it was chosen. The load table is also where one key on two rows is found, because only the server compares as the target's collation does. That test comes after the load and before the target is touched.

## Consequences

- Append, group replace and merge write each row twice. The spike measured about 385,000 rows a second end to end for load-then-insert.
- The insert and delete take a table lock so that they are minimally logged, so readers of the target wait for the length of the move under append, group replace and merge. Under full they wait only for the swap.
- Full swaps by `TRUNCATE` plus whole-table `SWITCH` when the target definition is unchanged, which keeps the table's identity and the grants made on it. On a first run or a definition change it drops the target and renames the load table, and grants made directly on the table are lost.
- A failed load leaves only a load table, which is dropped. The target is untouched until the control transaction commits.
- Table names starting `scoot_load_` are reserved in every schema scoot loads into.
- Minimal logging depends on the recovery model. Under `FULL` recovery the moves are fully logged, and scoot has no second path for it.

## Amendment: full drops its emptied load table after the commit

*Added 25 December 2026, decided with the owner (#281).*

Under full with the target definition unchanged, and under a full refresh that keeps the table, the load table is empty once it is switched into the target. It was dropped in the control transaction and is now dropped just after the commit. Append and group replace still drop theirs in the commit, as merge does, and the target still changes only in the control transaction.

The first `TRUNCATE` in a database since the database started takes a shared lock on metadata of SQL Server's own (`ALL_AUDIT_SPECIFICATIONS_AND_ACTIONS`) and keeps it to the end of its transaction. Every `DROP TABLE` in the database needs that lock to itself. So a transaction that truncated and then dropped could deadlock with any other drop in the database, and SQL Server ended one pipeline run or left one load table behind. Measured on SQL Server 2019: of 14 kinds of statement, only `TRUNCATE` took the lock.

- A run killed between the commit and the drop leaves an empty load table, which the next run that loads drops.
- The target's lock ends with the control transaction, so a drop after it takes the lock again, and leaves the table when another run has it. The drop after a failed run does the same: before, it could drop the next run's load table.
- Turned down: truncating the new load table first, so that the lock is not taken later, which rests on behaviour SQL Server does not document; trying the apply again after error 1205, which needs the lock and every decision taken again; and one drop at a time in a database, under which one run waiting for a reader holds up all the others.

## Amendment: a sweep fills a second table beside the load table, the key table

*Added 26 December 2026 (#321, #322).*

A merge run with `--sweep` compares the key and the watermark column of every source row with its target before it reads. Only the server compares keys as the target's collation does, so those columns of every row are sent to the target's instance first, into a second table of the load table's sort: the **key table**. It is a bare heap in the target's own schema, in the target's types, filled over the load's connections as a load table is.

- **It is held to the rules a load table is held to.** No key column holds a NULL, which the check finds before anything is sent, and no key is on more than one row as the target compares keys, which the server finds once the table is filled. Either fails the pipeline run with `check_failed`, with the target untouched.
- **The target is read and never changed by it.** The comparison runs in the control transaction, under the target's lock. What it finds is read again from the source and goes through the load table like any other row: the target still changes only in the control transaction.
- **It is named for the load table,** `scoot_load_<target table>$keys`. A target's name holds no `$`, so the key table of one target is never the load table or the target of another, and it starts as a load table's name does, so `doctor` lists one that no pipeline owns.
- **It exists only for the length of the pipeline run.** It is dropped once the control transaction has ended, however the run ended, with the target's lock taken again, as a load table left by a failed run is. What a killed run leaves is dropped by the pipeline's next run, swept or not.
- **A range brings in rows the target already holds.** They are deleted from the load table before the tests of the load table and the merge: each row below the start of the ordinary read whose key and watermark value the target has. Which rows are below the start is told from the source's own value, in a column that stays in the load table, as the column that counts late rows does.
- **Its cost** is a second write, to the target's database and its log, of the key and watermark columns of the whole source.
