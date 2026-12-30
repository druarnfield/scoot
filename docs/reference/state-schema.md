# Scoot's records

For the operator: what scoot keeps in `_scoot`, what a record that cannot be read stops, how old runs are pruned, and what a run does when a newer engine migrates the records.

What scoot keeps in `_scoot` ([the three kinds, and what each is for](../explanation/how-a-run-works.md#what-scoot-records)) is true only while scoot is the target's only writer. It does not see rows that something else adds, changes or deletes there. Changing the records themselves by hand, in SQL, is tolerated, not supported: scoot does not check for it, and the next run acts on what it finds.

**A record that cannot be read stops the pipeline.** `load_state` holds what the next run goes on from, such as a merge's watermark. When it has a record of a kind or in a format this engine does not know, or one whose text is damaged, `plan` and `run` say `load_state_damaged`, with which record and why, and nothing is changed:

| Strategy | What happens | The way out |
|---|---|---|
| `merge`, `group_replace` | The pipeline run fails | [`--reread`](reread.md), which passes over the record, reads every row, discards nothing and records anew. It works on a `protected` pipeline too |
| `append` | The pipeline run fails | `--full-refresh`, which discards the target's rows and loads the current extract. A `protected` pipeline is skipped under it, so take the protection out first |
| `full` | It goes on, since it replaces every row, and clears the record | |

## Pruning old runs

Where the environment sets [`retention_days`](project-file.md#how-long-runs-are-kept), `scoot run` ends by pruning the project's older runs in that environment. That page says what always stays and what pruning forgets.

- **When.** After the run's record is closed, so it is not in the run's duration, and before the closing line.
- A run that was cancelled or stopped early does not prune.
- **How much.** At most 1,000 rows in a transaction, oldest first, and for at most 60 seconds: the next run goes on from there. So the first runs after the setting is added to an old environment may each take a minute longer.
- An info line says how many rows went.
- **A failure to prune is a warning** and changes neither the outcome nor the exit code; the next run tries again.
- Pruning waits at most 5 seconds for a lock, whatever `lock_wait_seconds` says, and gives way in a deadlock. When a newer engine has migrated the state schema meanwhile it stops, because that engine may keep rows this one does not know of.
- **One run at a time prunes in a database,** whatever its project. A run that ends while another is at it does not prune, and says so in an info line: a later run will. If one project's runs say it every time, move them to end at another time than the others'.
- **A cancel while it prunes** stops it within about 5 seconds. The run was already over: its outcome stays, and the exit code is the signal's.

## When a run and a migration meet

What happens when a run and a migration by a newer engine do meet:

| When | What scoot does |
|---|---|
| A run starts | It migrates an older state schema and refuses a newer one (`state_schema_newer`). It leaves a current one alone, so runs of one engine never wait for each other's applies |
| A pipeline run has just taken its target's lock | It reads the version again, before it reads the source. A migration may still come and finish during the extract and the load |
| A pipeline run begins its apply, before it touches the target | It reads the version once more and holds it to the commit, also when no row moves: a migration that comes now waits for the apply |

- **A run that migrated says so in its log.** Straight after the line that names the run, an info line gives both versions and the time it took, any wait for the migration's lock and for other runs included: `migrated the state schema from version 1 to version 5 in 1.0 s`. In the JSON log it is a `log` event. A run that finds the state schema current, or creates a missing one, has no such line.
- **A run that finds the state schema newer stops.** The pipeline run fails with `state_schema_newer` and its target is as it was; no later pipeline is started, and the exit code is 2. Run it again on the new engine: with a run key, what had already succeeded is skipped.
- **A migration waits for `lock_wait_seconds`** for an apply, or for anyone else using scoot's records. Then the run that would migrate stops with `state_unwritable` and nothing changed; run it again.
- **A pipeline run waits as long for a migration**, and then fails with `lock_timeout` and a message that names the migration. The run goes on, unless the migration also keeps it from recording the failure: it then stops with `state_unwritable`.
- For anything of scoot's records but their version, a run outside an apply waits at least 5 seconds, however short the setting.
- **`plan`, `status` and `doctor` wait for it no longer than that either,** and then say what they waited for. `plan` and `status` end with exit code 2, and `doctor` fails its `state_schema` check. Ask again when the migration is over.
- **A run that starts while another run migrates** waits for it for one minute.

[Upgrade scoot](../how-to/upgrade-scoot.md) has the steps that keep a run and a migration apart.
