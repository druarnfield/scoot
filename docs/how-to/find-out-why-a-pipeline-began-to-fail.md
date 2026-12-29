# Find out why a pipeline began to fail

For the operator whose pipeline has begun to fail: where `scoot status --history` says to look first.

You'll need the project and the variables of its environment. No source is read, so a source's variables are not needed.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

The examples are of a pipeline `orders`, a merge that reads `ADVENTUREWORKS.SALES_ORDER_HEADER` of Adventure Works from an Oracle source.

1. Ask for the pipeline's history. It shows that pipeline's pipeline runs, newest first.

   ```sh
   scoot status --history orders
   ```

2. Read the lines above the list. When the pipeline has failed since it last succeeded, they name its last success and the first failure after it, and say whether the declaration changed between the two.

   ```
   Pipeline orders   target landing_zone.stg.orders

   Last success             2026-12-29 10:35:40   run 01a2c15e-b720-7ce7-9171-3e8433bbcfc9
   First failure after it   2026-12-29 10:35:45   run 01a2c15e-c917-7f13-b964-54476a7a6f2a
   The declaration changed between the two.
   ```

   They are there even where `--limit` leaves the two pipeline runs out of the list.

3. Look where the last of those lines points:

   | It says | Look first at |
   |---|---|
   | The declaration changed | The pull request that changed the pipeline's files. An edited comment counts as a change |
   | The declaration did not change | The source and its data, then the error itself |
   | It is not known: the fingerprint of the declaration was not recorded | Either. An older engine, v0.1.0, made one of the two or both. Nothing is said to be unchanged |
   | No success of this pipeline is recorded | The error. There is nothing to compare with |

4. Read the error of the first failure, in the list below. Each failed pipeline run has its error under its line, with its code first.

   ```
   STARTED (UTC)        OUTCOME    DURATION  ROWS IN  RUN
   2026-12-29 10:35:45  failed     932 ms    -        01a2c15e-c917-7f13-b964-54476a7a6f2a
       key_changed: the key of orders is SALES_ORDER_NUMBER, and the rows of landing_zone.stg.orders were matched by SALES_ORDER_ID; run with --full-refresh to replace the table, which discards the 31,465 rows it holds and loads the current extract
   ```

   Here someone had edited the pipeline's `key`. [The codes](../reference/codes.md) has the way out for each code.

Where nothing in the pipeline's files changed, the same lines say so. This pipeline failed because the source's login was refused:

```
Last success             2026-12-29 10:35:06   run 01a2c15e-2e80-734c-81ae-e230e5aea834
First failure after it   2026-12-29 10:35:19   run 01a2c15e-66b0-76a3-9396-84415dec68e7
The declaration did not change between the two.
```

Only a pipeline run that `failed` counts as a failure here: an `interrupted` one is in the list and is not where the pipeline is said to have begun to fail.

[One pipeline's history](../reference/run-record.md#one-pipelines-history) has everything the view shows, and [Recover from a failed or interrupted run](recover-from-a-failed-run.md) has how to run the pipeline again.
