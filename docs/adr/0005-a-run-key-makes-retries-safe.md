# A run key makes retries safe

A retry from Airflow is the same `scoot run` command again, with the same selection. Append is not safe to repeat: if one pipeline succeeded and another failed, running the selection again appends the first pipeline's extract a second time. Scoot therefore accepts an optional run key, a label the caller supplies with `--run-key`. A pipeline that has already succeeded under the same project, environment and run key is skipped; failed, interrupted and never-started pipelines run. Airflow passes a value that stays the same across the attempts of one task and differs between schedules, such as its own run id.

Two alternatives were turned down. Always running everything selected is simplest and double-loads append pipelines on every partial failure. A `--resume <run id>` flag needs the previous attempt's run id, which a retried Airflow task has no way to know.

## Consequences

- Without a run key every selected pipeline runs every time, and a retry after a partial failure can load append pipelines twice. Scoot does not detect it.
- The match is on project, environment, run key and pipeline name only. Flags and selectors are ignored, so adding `--full-refresh`, `--reread`, `--reread-from` or `--sweep` to a retry does not re-run a pipeline that already succeeded under the key. A sweep under the key of a run that succeeded therefore sweeps nothing, and needs a key of its own. To run it again the caller changes the key or leaves it off.
- A key lasts as long as its rows. Without a retention period that is for ever. Where the environment sets one, the rows of a run older than it are pruned, and its key is forgotten with them: a retry that comes later loads an append pipeline a second time, and scoot cannot detect it. The shortest period is 7 days for that reason. *(Until #277 a key never expired.)*
- A constant key in a DAG skips every pipeline after its first success. Each skip is recorded as a skipped pipeline run naming the earlier run, and the run's closing line counts them, so the mistake is visible.
- A run in which every pipeline is skipped for this reason succeeds.
- DAGs written against step 1 depend on this flag. Removing or changing its meaning later breaks their retries silently.
