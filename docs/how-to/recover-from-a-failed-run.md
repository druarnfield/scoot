# Recover from a failed or interrupted run

For the operator whose run failed or was interrupted: what the run left behind, and how to run it again. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

You'll need the project, and the variables of its environment. To run it again you'll need the variables of its sources too.

Scoot retries nothing itself, apart from an SSAS source's chunks (see [SSAS sources](../reference/operating-an-ssas-source.md)). After a failed or interrupted run, find out what happened and run it again.

The examples are a project of four pipelines that load tables of Adventure Works: `customers` and `order_lines` from a SQL Server source, `orders` and `products` from an Oracle source. The output is from runs into a database named `howto483_dw`.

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
       source_unreachable: the source aw_oracle could not be connected to: the Oracle server at oracle:1521 refused the login: ORA-01017: invalid credential or not authorized; logon denied; check its connection values and that it is up
   products     failed     2026-12-29 10:35:00  374 ms    -        2026-12-29 10:34:55
       source_unreachable: the source aw_oracle could not be connected to: the Oracle server at oracle:1521 refused the login: ORA-01017: invalid credential or not authorized; logon denied; check its connection values and that it is up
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

1. Put right what the error names. A failed pipeline run left its target as it was, so there is nothing to undo first.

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

- **`--run-key <string>`** makes a retry redo only what did not succeed: a pipeline that already succeeded under the same project, environment and run key is skipped, and failed, interrupted and never-started pipelines run.
- Use one key per piece of work, the same across its attempts and different between schedules.
- A constant key skips every pipeline after its first success.
- Without a run key every selected pipeline runs every time.
- Where the environment sets a retention period, a key is forgotten with the runs that carried it: a later retry loads an `append` pipeline again, and scoot cannot detect it (see [Pruning old runs](../reference/state-schema.md#pruning-old-runs)).

## If the run was interrupted

An interrupted run says so on its last lines, and names what it did not start:

```
2026-12-29T10:34:44Z WARN - received SIGINT: stopping
2026-12-29T10:34:44Z WARN order_lines interrupted after 635 ms: howto483_dw.stg.order_lines is as it was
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

- At the start of every `scoot run`, scoot marks as `interrupted` every run of the same project and environment that is still `running` with its lock free.
- Nothing is judged by elapsed time, and you never clear anything by hand.
- SIGTERM and SIGINT stop scoot within about 5 seconds: it rolls back, records `interrupted`, starts nothing else, and exits 143 or 130.
- If it has not stopped 15 seconds after the signal it logs a warning and exits with the signal's code anyway; a second signal ends it at once. A run ended that way may be left `running` in the state schema, and the next run records it as `interrupted`.
- On Windows Ctrl+C stops a run in the same way, and it exits 130.
- Exit code 143 is Linux only: Windows has no SIGTERM to send.
- A process ended from Task Manager has no chance to stop: it is a dead run, which leaves its target as it was, and the next run records it as `interrupted`.

## What a run can leave behind

- A dead run leaves the target as it was, because the target changes only in one transaction that SQL Server rolls back: an interrupted pipeline run left its target untouched.
- The one exception is a run that died after the commit: that pipeline run is `succeeded` and only the run itself is `running`.
- There are no stale locks: SQL Server frees them when the connection goes.
- A `full` or `--full-refresh` run that fails leaves the old rows in place for readers.
- A leftover `scoot_load_<table>` table is dropped by the next pipeline run of its target that loads. A run killed just after the commit of a `full` or `--full-refresh` load can leave one too.
- `doctor` lists the leftover tables that no pipeline owns, with the `DROP TABLE` statement, and never drops one.

## If it fails again in another way

- A pipeline run that finds its target's lock held fails at once (`target_lock_held`) and the run carries on. Run it again when the other run is done.
- When a commit's outcome cannot be read back, the pipeline run fails as `outcome_unknown`: check `status` before running it again.
- If the pipeline has failed since some earlier day and you don't know why, [find out why it began to fail](find-out-why-a-pipeline-began-to-fail.md).
