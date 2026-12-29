# Upgrade scoot

For the operator who moves a project to a newer release: what to set, when to do it, and what the first run on the new engine does. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

Set the project's `engine` key to the new version and use that release's image or binary. The first `scoot run` then migrates the `_scoot` state schema, whole or not at all, and loads on from what the older engine recorded: an upgrade never asks for a full refresh, from any release since v0.1.0.

- **Do not upgrade while a run is in progress.** Let every run in the environment's database end first, those of other projects included. Scoot v0.1.0 checks the state schema's version only when a run starts, so a migration can change the tables under it: the pipeline run it is in can still finish, and it cannot start or skip another. A later engine protects itself, as [When a run and a migration meet](../reference/scoots-records.md#when-a-run-and-a-migration-meet) says, but its run then stops.
- **There is no way back.** An older engine refuses a newer state schema and names both versions.
- Projects whose environments use the same database share its state schema, so upgrade them together.
- **The first run after an upgrade from v0.1.0 builds indexes on scoot's records, so pick a quiet time for it.** With a few thousand recorded runs that takes about a second. On a development machine it took 8 seconds with 500,000 recorded pipeline runs and 32 seconds with 1,500,000, which puts one minute at about 2,700,000; a slower server takes longer. Other runs in the same database wait for it for at most one minute and then fail; run them again. `SELECT COUNT_BIG(*) FROM _scoot.pipeline_runs` says how large your record is. If that first run fails or is stopped meanwhile, nothing has changed and the next one starts again.
- **The first run on a new engine may not be previewed.** Where the state schema is older than the engine, `plan` and `status` refuse and say that the next run will migrate it.

[When a run and a migration meet](../reference/scoots-records.md#when-a-run-and-a-migration-meet) has what scoot does when they do.
