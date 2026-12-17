# Full takes its own write path, not group replace

The original design had one write path for everything except merge: full refresh was "replace a set of groups" with every group selected. The join-replace spike (`spikes/join-group-replace/`) measured that on a 10,000,000-row table: deleting every group by join took 110 to 290 seconds and wrote 1.5 to 1.8 GB of log, because every deleted row is fully logged, while truncate-and-load or load-then-swap took 11 to 74 seconds and wrote 2 MB. So the full strategy, and a full refresh of any pipeline, is defined as "the target becomes the extract" and is written by a dedicated path. Group replace remains a separate strategy for replacing only the groups present in an extract.

## Consequences

- There are three write paths to build and test in step 1 (full, append, group replace), not one.
- Step 2's window and fingerprint loads build on group replace; they do not change how full works.
- The log figures were measured under `SIMPLE` recovery. Under `FULL` recovery the gap in log narrows, but the delete is still avoided.
