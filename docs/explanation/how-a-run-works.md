# How a run works

For anyone who runs scoot or reads what `scoot status` shows: why a load happens whole or not at all, what the four stages of a pipeline run are, and what scoot records along the way.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

A **run** is one call of `scoot run`. It takes the pipelines you selected, one at a time, against one environment, and each of them is a **pipeline run** with an outcome of its own. An ordinary failure of a pipeline run doesn't stop the ones after it: a run stops half way when scoot can no longer use its own records or has lost the run's lock. Every pipeline run goes through the same four **stages**, in the same order, and only the last one touches your target.

```mermaid
flowchart LR
    extract["Extract<br>read the source"] --> check["Check<br>test the extract"]
    check --> load["Load<br>fill the load table"]
    load --> apply["Apply<br>change the target"]
```

## The four stages

**Extract** reads the source. The rows a pipeline run reads are its **extract**, and scoot holds them in a table of its own, in DuckDB, on the machine the run is on. Nothing has been sent to SQL Server yet.

**Check** tests the extract against the target's columns before a row is sent: the longest value of every column with a length against that length, every column that takes no NULL for a NULL, and every conversion to a type you declared. A value that doesn't fit fails the pipeline run with the target untouched, and the error names the column. The alternatives were to give every text column `nvarchar(max)`, which can't be an index key and slows joins, or to trust the writer and the server, and the writer scoot had then cut a long value to its column's length with no error. [The decision record](../adr/0002-scoot-checks-the-extract-before-writing.md) has what was seen.

**Load** sends the extract to SQL Server, but not into your target. It fills a **load table**, a bare heap in the target's own schema, over several connections at once. The target hasn't changed, and anyone reading it sees what they saw before.

**Apply** changes the target, in one transaction: `full` swaps the load table in, `append` inserts from it, `group_replace` deletes the groups that are in it and then inserts, and `merge` deletes the rows whose key is in it and then inserts. Scoot's record of the load, such as a merge's watermark, is written in that same transaction.

## Why the load table comes first

Writing every row twice looks wasteful, and for `append`, `group_replace` and `merge` it is a second write of every row. Here is what it buys.

The quick way to load is over several connections, and a load over several connections can't be one transaction. If scoot loaded straight into the target that way, a load that failed half way would leave the target half loaded, and the rows could never commit together with scoot's record of them. With a load table, the part that can fail slowly happens off to the side. The part that changes your target is one transaction on one connection, and it holds the rows and the record together.

So a pipeline run is all or nothing, under every strategy. If it fails or is cancelled during the extract, the check or the load, the target is as it was and at most a load table is left, which scoot drops then or at the pipeline's next run that loads. If it stops during the apply, SQL Server rolls the transaction back. Readers never see a target that is half loaded.

There is a price beyond the second write. Under `append`, `group_replace` and `merge` the apply locks the whole target while it moves the rows, so readers wait for that long. Under `full` they wait only for the swap. [Choosing a strategy](choosing-a-strategy.md) has how long that was on measured targets, and [the decision record](../adr/0004-every-strategy-fills-a-load-table-first.md) has the alternative that was turned down.

## What happens when a run doesn't finish

A run that is stopped by a signal rolls back, records the pipeline run in flight as **interrupted**, and starts nothing else. It has 1.5 seconds to record that. If the server doesn't answer in that time, it warns with `state_unwritable` for each row it couldn't record and exits without it, so the record can't hold up a stop. The rollback before it can, but only so far: a stop has 7 seconds as a whole. When they're up, scoot closes its connection and gives up the rest: the drop of the load table and the record. SQL Server rolls back by itself when it learns that the connection has gone. Those rows stay running in scoot's tables until a later run of the project and environment marks them interrupted, and `scoot status` shows them as interrupted meanwhile, once SQL Server has dropped the stopped run's connection. A process that ends with no chance to stop records nothing at all, and that's fine: the target changes only in a transaction, and SQL Server rolls back a transaction whose connection has gone. The next run, or a later one, finds the old run still marked as running with its lock free, and records it as interrupted. If the process ended right before its commit, the first later run may mark the run and leave its pipeline run to the run after, because the old run's own transaction still holds that row until SQL Server has rolled it back. Nothing is judged by how long ago it started, and you never clear anything by hand.

The locks work the same way. A run holds a lock for its whole length and each pipeline run holds one on its target, and both belong to a transaction, so SQL Server frees them when the connection ends. There is no stale lock to find and remove. A pipeline run that finds its target's lock held by another run fails at once, and the run carries on with the next pipeline.

Two cases are less tidy. If the process ends after the commit but before the run closes its own record, the pipeline run is recorded as succeeded and only the run still shows as running. And if a commit's answer never arrives, scoot reads the pipeline run's record again to find out whether it landed. Where that can't be read either, the pipeline run fails as `outcome_unknown`, which is scoot saying that it may have changed its target. [Recover from a failed or interrupted run](../how-to/recover-from-a-failed-run.md) has what to check then.

## Why scoot doesn't try again by itself

A failed pipeline run is never run again by scoot. Within a pipeline run it makes up to three attempts at four things, and only after a lost connection: a chunk or an unchunked extract read from an SSAS source, the fetch of a remote data file, the first listing of a remote source, which finds the files to read, and the second listing of a remote source, which checks that no file changed while it was fetched. An SSAS source gets the same after one kind of lock conflict, which [Operating an SSAS source](../reference/operating-an-ssas-source.md) names. That is all. When a run fails you find out why, and you or your scheduler run it again.

That is safe because of the stages above, with one exception that you should know. A second successful `append` of the same rows from a table or a query loads them twice, and scoot can't detect it. So when two pipelines are selected and one fails, running the same command again would append the other one's rows a second time.

The **run key** is the answer to that. It is a label you give a run with `--run-key`, the same for every attempt at one piece of work. A pipeline that has already succeeded under the key is skipped, and the failed, interrupted and never-started ones run. Two other designs were turned down: running everything every time, which loads `append` pipelines that read a table or a query twice after every partial failure, and a flag to resume a run by its id, which a retried Airflow task has no way to know. [The decision record](../adr/0005-a-run-key-makes-retries-safe.md) has the consequences, and [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md) shows a key in use.

## Only targets scoot created

A first run creates the target and loads the extract. From then on it is a **managed target**, and scoot writes only to those. If a pipeline names a table that exists and that scoot didn't create, the pipeline run fails. Scoot can't adopt a table, so it can't harm one you made by hand, with one exception. Table names that start `scoot_load_` are scoot's own in every schema it loads into: a pipeline run that loads drops the table named `scoot_load_` and its target's table name, whoever made it.

## What scoot records

Scoot keeps its records in the environment it loads, in a schema of its own named `_scoot`. There are three kinds, and they do different jobs.

- **Load state** is what the next pipeline run into a target needs in order to load correctly: a merge's watermark, the list of data files a target's rows came from. It is written in the commit that changes the target, so the two can't disagree. When the target's rows are discarded, it is replaced.
- The **run record** is the account of each run and pipeline run: what was asked, what happened and how it ended. It is what `scoot status` reads. It is an account of the past, and only one thing in it changes what a later run loads: the run key's skip.
- The **target record** says that scoot created a target, and what its columns have been over time.

Two limits follow from this. The records are true only while scoot is the target's only writer: it doesn't see rows that something else adds, changes or deletes. And because a run key lives in the run record, it lasts only as long as the runs that carried it. Where an environment sets a retention period, a retry that comes after those runs are pruned loads an `append` pipeline that reads a table or a query again.

An **outcome** is one of four words: succeeded, failed, skipped or interrupted. A pipeline run is skipped when it has already succeeded under the run key, or when its pipeline is protected and the run is a full refresh. A run in which every pipeline is skipped succeeds.

## Related

- [The run record as `status` shows it](../reference/run-record.md), field by field.
- [Scoot's records](../reference/state-schema.md): what a record that can't be read stops, and how old runs are pruned.
- [The environment's connections](../reference/environment-connections.md): the locks, the control transaction and the load, as scoot sets them.
- [Strategies](../reference/strategies.md): what each strategy leaves in the target.
- [Previewing and checking](../reference/validate-plan-and-run.md): a run validates first and decides as `plan` does, so what `plan` showed is what `run` does.
