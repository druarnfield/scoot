# Recover from a failed or interrupted run

For the operator whose run failed or was interrupted: what the run left behind, and how to run it again. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

Scoot retries nothing itself, apart from an SSAS source's chunks (see [SSAS sources](../reference/operating-an-ssas-source.md)). After a failed or interrupted run, find out what happened and run it again.

[The run record as `status` shows it](../reference/run-record.md) has what `scoot status`, `--runs` and `--run` show.

- A dead run leaves the target as it was, because the target changes only in one transaction that SQL Server rolls back: an interrupted pipeline run left its target untouched. The one exception is a run that died after the commit: that pipeline run is `succeeded` and only the run itself is `running`.
- There are no stale locks: SQL Server frees them when the connection goes.
- At the start of every `scoot run`, scoot marks as `interrupted` every run of the same project and environment that is still `running` with its lock free. Nothing is judged by elapsed time, and you never clear anything by hand.
- A pipeline run that finds its target's lock held fails at once (`target_lock_held`) and the run carries on. Run it again when the other run is done.
- **`--run-key <string>`** makes a retry redo only what did not succeed: a pipeline that already succeeded under the same project, environment and run key is skipped, and failed, interrupted and never-started pipelines run. Use one key per piece of work, the same across its attempts and different between schedules.
- A constant key skips every pipeline after its first success.
- Where the environment sets a retention period, a key is forgotten with the runs that carried it: a later retry loads an `append` pipeline again, and scoot cannot detect it (see [Pruning old runs](../reference/scoots-records.md#pruning-old-runs)).
- Without a run key every selected pipeline runs every time.
- When a commit's outcome cannot be read back, the pipeline run fails as `outcome_unknown`: check `status` before running it again.
- A `full` or `--full-refresh` run that fails leaves the old rows in place for readers.
- A leftover `scoot_load_<table>` table, which a run killed just after the commit of a `full` or `--full-refresh` load can leave too, is dropped by the next pipeline run of its target that loads; `doctor` lists those that no pipeline owns, with the `DROP TABLE` statement, and never drops one.
- SIGTERM and SIGINT stop scoot within about 5 seconds: it rolls back, records `interrupted`, starts nothing else, and exits 143 or 130. If it has not stopped 15 seconds after the signal it logs a warning and exits with the signal's code anyway; a second signal ends it at once. A run ended that way may be left `running` in the state schema, and the next run records it as `interrupted`.
- On Windows Ctrl+C stops a run in the same way, and it exits 130.
- Exit code 143 is Linux only: Windows has no SIGTERM to send.
- A process ended from Task Manager has no chance to stop: it is a dead run, which leaves its target as it was, and the next run records it as `interrupted`.
