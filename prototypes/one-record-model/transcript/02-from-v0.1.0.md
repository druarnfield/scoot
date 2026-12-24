# Records v0.1.0 made, read after the step to version 2

v0.1.0's own code (its statements, unchanged on `main`) wrote a run with two pipeline runs: `orders` succeeded and `lines` is still going when a newer engine migrates.

- `status` still finds both: `orders` succeeded, `lines` interrupted (interrupted because this test holds no run lock for it; a live run's would read running).

- The run key still skips 1 pipeline.

- What v0.1.0 never recorded is NULL, and `status` has to say "not recorded":

| pipeline | source | fresh_at | target_rows | declaration_hash |
|---|---|---|---|---|
| lines | NULL | NULL | NULL | NULL |
| orders | NULL | NULL | NULL | NULL |

- The old engine **can finish** `lines`, whose row was already there: succeeded.

- It **cannot start** another: `Invalid column name 'project'. (SQL Server error 207, state 1)`

Dropping `pipeline_runs.project` is what stops it, as #249 worked out. Nothing in step 2 needs a full refresh.
