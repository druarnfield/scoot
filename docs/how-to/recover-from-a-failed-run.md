# Recover from a failed or interrupted run

For the operator whose run failed or was interrupted: what the run left behind, and how to run it again.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

You'll need the project, and the variables of its environment. To run it again you'll need the variables of its sources too.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

Scoot never runs a failed pipeline run again by itself. Within a pipeline run it tries two things up to three times: a statement sent to an SSAS source ([SSAS sources](../reference/operating-an-ssas-source.md)), and the fetch of a data file from an SFTP, FTP or S3 source ([file sources](../reference/operating-file-sources.md)). After a failed or interrupted run, find out what happened and run it again.

The examples are a project of four pipelines that load tables of Adventure Works: `customers` and `order_lines` from a SQL Server source, `orders` and `products` from an Oracle source.

Not run for this page: Windows and `outcome_unknown`. [What is tested](../reference/what-is-tested.md#the-how-to-pages) has its row.

## See what happened

1. Ask for each pipeline's last outcome. `status` reads scoot's records, so it needs the environment's variables and no source.

   ```sh
   scoot status
   ```

   ```
   PIPELINE     OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
   customers    succeeded  2026-12-29 10:34:56  936 ms    19,820   2026-12-29 10:34:57
   order_lines  succeeded  2026-12-29 10:34:57  753 ms    96       2026-12-29 10:34:58
   orders       failed     2026-12-29 10:34:58  1.5 s     -        2026-12-29 10:34:54
       source_unreachable: the source aw_oracle could not be connected to: the Oracle server at erp-ora.example.internal:1521 refused the login: ORA-01017: invalid credential or not authorized; logon denied; check its connection values and that it is up
   products     failed     2026-12-29 10:35:00  374 ms    -        2026-12-29 10:34:55
       source_unreachable: the source aw_oracle could not be connected to: the Oracle server at erp-ora.example.internal:1521 refused the login: ORA-01017: invalid credential or not authorized; logon denied; check its connection values and that it is up
   ```

   Here the Oracle login was refused, so the two pipelines that read it failed and the other two loaded.

2. Look the code up. The word before the first colon, `source_unreachable` here, is in [the codes](../reference/codes.md) with its way out.

3. If you want one run whole, find it and ask for it.

   ```sh
   scoot status --runs
   scoot status --run 01a2c15e-0c6e-7ed3-8bfe-4f9468abc569
   ```

   ```
   RUN                                   OUTCOME      RUN KEY               STARTED (UTC)        DURATION
   01a2c15e-0c6e-7ed3-8bfe-4f9468abc569  failed       "nightly-2026-12-29"  2026-12-29 10:34:56  3.9 s
   01a2c15d-fa6a-79e0-81a8-ddee8b490a56  succeeded    "nightly-2026-12-28"  2026-12-29 10:34:51  4.0 s
   01a2c15d-d2c8-766d-9d00-014c26afe48b  interrupted  "nightly-2026-12-28"  2026-12-29 10:34:42  2.0 s
   ```

[The run record as `status` shows it](../reference/run-record.md) has what `scoot status`, `--runs` and `--run` show.

## Run it again

1. Put right what the error names. A failed pipeline run left its target as it was, so there is nothing to undo first, unless its code is `outcome_unknown`. That one may have changed its target: [check `status` before you run again](#if-it-fails-again-in-another-way).

2. Run the same command again. With the **run key** the failed run had, the retry redoes only what did not succeed.

   ```sh
   scoot run --run-key nightly-2026-12-29
   ```

   ```
   2026-12-29T10:35:05Z INFO customers skipped: already succeeded in run 01a2c15e-0c6e-7ed3-8bfe-4f9468abc569 at 2026-12-29T10:34:57Z under the run key "nightly-2026-12-29"
   2026-12-29T10:35:05Z INFO order_lines skipped: already succeeded in run 01a2c15e-0c6e-7ed3-8bfe-4f9468abc569 at 2026-12-29T10:34:58Z under the run key "nightly-2026-12-29"
   2026-12-29T10:35:09Z INFO - run 01a2c15e-2e80-734c-81ae-e230e5aea834 succeeded in 3.8 s: 2 succeeded, 2 skipped
   ```

What to know of a run key:

- **`--run-key <string>`** makes a retry redo only what did not succeed: [the run key](../reference/scoot-run.md#the-run-key) has what is skipped and what runs.
- Use one key per piece of work, the same across its attempts and different between schedules.
- Where the environment sets a retention period, a key is forgotten with the runs that carried it: a later retry loads an `append` pipeline that reads a table or a query again, and scoot cannot detect it (see [How long runs are kept](../reference/project-file.md#how-long-runs-are-kept)).

## If the run was interrupted

An interrupted run says so on its last lines, and counts what it did not start:

```
2026-12-29T10:34:44Z WARN - received SIGINT: stopping
2026-12-29T10:34:44Z WARN order_lines interrupted after 635 ms: landing_zone.stg.order_lines is as it was
2026-12-29T10:34:44Z WARN - run 01a2c15d-d2c8-766d-9d00-014c26afe48b interrupted in 2.0 s: 1 succeeded, 1 interrupted, 2 not started
```

`scoot status` shows the same afterwards:

```
PIPELINE     OUTCOME      STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
customers    succeeded    2026-12-29 10:34:42  1.2 s     19,820   2026-12-29 10:34:43
order_lines  interrupted  2026-12-29 10:34:43  639 ms    -        -
    interrupted: its run ended before it recorded another outcome
orders       never run    -                    -         -        -
products     never run    -                    -         -        -
```

Run it again as you would a failed run. Under the same run key `customers` is skipped, and the three others run.

- At the start of every `scoot run`, scoot marks as `interrupted` every run of the same project and environment that is still `running` with its lock free. A row that another session holds at that moment is left for a later run.
- Nothing is judged by elapsed time, and you never clear anything by hand.
- SIGTERM and SIGINT stop scoot within about 5 seconds when the target's server answers: it rolls back, records `interrupted`, starts nothing else, and exits 143 or 130.
- It has 1.5 seconds of that to record `interrupted`. When the server doesn't answer in that time, scoot warns with `state_unwritable` for each row it couldn't record, and exits. You have nothing to mend: the rows stay `running` in the state schema until a later run of the project and environment marks them.
- That run says so in a warning near its start: `marked 1 earlier run and 1 pipeline run as interrupted: their process ended without recording an outcome`.
- `scoot status` shows those rows as `interrupted` meanwhile, once SQL Server has dropped the stopped run's connection. Until then it shows them as `running`.
- A stop has 7 seconds as a whole for what scoot still does on the target's server; the 15 seconds further down are for a stop that something else holds up, a source or scoot itself. When the server answers nothing at all, scoot waits those 7 seconds for the rollback and then closes its connection. SQL Server rolls back by itself when it learns that the connection has gone.
- At those 7 seconds it gives up what's left, the drop of the load table and its own records, with a warning for each, and exits. A stop that comes during the apply ends sooner, in about 5 seconds, and its warnings end `context deadline exceeded`. A later run drops the table and marks the rows.
- A run started after a stop can fail with `target_lock_held`, because SQL Server is still rolling the stopped run back, or has not yet found that its connection has gone. Run it again: it succeeds once that is done.
- After a stop on a server that answered, that is seconds. After a stop while the network was down it was half a minute when measured, and once 16 minutes when the stop came during the apply. Until then readers of the target's table can wait too, and `scoot status` may already show the run as `interrupted`.
- The wait ends by itself. A database administrator can end it sooner by ending the stopped run's session on the server, which rolls it back.
- If it has not stopped 15 seconds after the signal it logs a warning and exits with the signal's code anyway; a second signal ends it at once. A run ended that way may be left `running` in the state schema, and a later run records it as `interrupted`.
- On Windows Ctrl+C stops a run in the same way, and it exits 130.
- Exit code 143 is Linux only: Windows has no SIGTERM to send.
- A process ended from Task Manager has no chance to stop: it leaves its target as it was, and a later run records it as `interrupted`.

## What a run can leave behind

- A run whose process ended leaves the target as it was, because the target changes only in one transaction that SQL Server rolls back: an interrupted pipeline run left its target untouched ([why](../explanation/how-a-run-works.md#what-happens-when-a-run-doesnt-finish)).
- The one exception is a run whose process ended after the commit: that pipeline run is `succeeded` and only the run itself is `running`.
- There are no stale locks to clear in scoot's records: SQL Server frees them when it drops the stopped run's connection, which after a network failure can be minutes after scoot has exited.
- A `full` or `--full-refresh` run that fails leaves the old rows in place for readers.
- A leftover `scoot_load_<table>` table is dropped by the next pipeline run of its target that loads. A run whose process ended right after the commit of a `full` or `--full-refresh` load can leave one too.
- `doctor` lists the leftover tables that no pipeline owns, with the `DROP TABLE` statement, and never drops one.

## If it fails again in another way

- A pipeline run that finds its target's lock held fails at once (`target_lock_held`) and the run carries on. Run it again when the other run is done.
- When a commit's outcome cannot be read back, the pipeline run fails as `outcome_unknown`: check `status` before running it again.
- After `outcome_unknown`, `succeeded` in `status` means the change landed. Run again under the same run key, which skips that pipeline, or leave it out with `--exclude`: with neither, an `append` pipeline that reads a table or a query loads its rows a second time.
- If `status` shows it as `running` once that run has ended, the commit did not land: the target and that record change in one transaction. A later run records it as `interrupted`, and the pipeline's next run loads it.
- If a pipeline fails on the same data file every time, [get past a broken or changed data file](get-past-a-broken-or-changed-data-file.md).
- If the pipeline has failed since some earlier day and you don't know why, [find out why it began to fail](find-out-why-a-pipeline-began-to-fail.md).
