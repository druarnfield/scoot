# Upgrade scoot

For the operator who moves a project to a newer release: what to set, when to do it, and what the first run on the new engine does.

You'll need:

- the new release on the server, beside the one you run today: [Install scoot](install-scoot.md);
- a time when no run is going in the environment's database, and none is due;
- every project whose environments use that database, since they share its state schema and upgrade together.

This page moves the project `adventure_works` from 0.1.0 to 0.3.2.

The engine never stops to ask for a full refresh because of an upgrade, and from any release since v0.1.0 it loads on from what the older one recorded. One case needs one all the same, after an upgrade from releases up to 0.3: a `merge` whose `key`, or a `group_replace` whose `group_by`, holds a 4-byte real from an SSAS source. Run that pipeline once with `--full-refresh`, or the rows landed before stay beside the new ones, with no error: [The types of an SSAS source](../reference/ssas-types.md) says which columns these are.

Not run for this page: an upgrade while a run is going, the binary, a first run that a scheduler starts, and a first run on a large run record. [What is tested](../reference/what-is-tested.md#the-how-to-pages) has its row.

## Before you start

- **There is no way back.** The first run on the new engine migrates the `_scoot` state schema, and an older engine refuses a newer state schema. Upgrade a development environment first.
- **Do not upgrade while a run is in progress.** Let every run in the environment's database end first, those of other projects included. [Why it matters](#if-a-run-was-going-after-all) is below.
- **The first run after an upgrade from v0.1.0 builds indexes on scoot's records, so pick a quiet time for it.** With a few thousand recorded runs that takes about a second. [How long it takes](#how-long-the-first-run-takes) has the figures for a larger run record.

## Upgrade

1. See that nothing is running. On the engine you have, `scoot status` shows `running` for a pipeline whose run has not ended, and each project that uses the database is asked in turn.

   ```
   $ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.1.0 status
   scoot status   project adventure_works   environment prod   4 pipelines

   PIPELINE            OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
   product             succeeded  2026-12-29 10:32:07  1.8 s     504      2026-12-29 10:32:09
   sales_order_detail  running    2026-12-29 10:32:09  -         -        -
   sales_order_header  never run  -                    -         -        -
   sales_territory     never run  -                    -         -        -
   ```

2. Set the project's `engine` key to the new version, as in [the file below](#the-project-file). Nothing else in the project changes.

3. Ask the new engine's `doctor` what it finds. It writes nothing, and its `state_schema` line says that the next run will migrate.

   ```
   $ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 doctor
   ...
   ok       state_schema prod: at version 1, older than this engine's version 5; the next run migrates it
   ...
   19 checks, 0 failed, 0 warnings.
   ```

4. Change the image tag, or the path of the binary, in whatever starts scoot: the DAG, the scheduled task, your own shell.

5. Let the next scheduled run be the first on the new engine. That first `scoot run` migrates the state schema, whole or not at all, and then loads as any run does. Don't make it by hand: a run by hand has no run key of the night's, so beside the night's run it loads an `append` pipeline that reads a table or a query twice.

   Its log says that it migrated, on the line after the first, so you can see afterwards which run it was and what it cost:

   ```
   2026-12-30T10:38:27Z INFO - migrated the state schema from version 1 to version 5 in 1.0 s
   ```

   A first run that failed may still have migrated the state schema, even with no such line in its log. `scoot doctor` says whether the schema is current.

6. Check it with `status`, which the new engine answers again once that run has migrated.

   ```
   $ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 status
   scoot status   project adventure_works   environment prod   4 pipelines

   PIPELINE            OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
   product             succeeded  2026-12-29 10:32:31  1.2 s     504      2026-12-29 10:32:32
   sales_order_detail  succeeded  2026-12-29 10:32:33  1.6 s     121,317  2026-12-29 10:32:34
   sales_order_header  succeeded  2026-12-29 10:32:34  2.5 s     31,465   2026-12-29 10:32:37
   sales_territory     succeeded  2026-12-29 10:32:37  659 ms    10       2026-12-29 10:32:38
   ```

### The project file

`scoot_project.yaml` after step 2:

```yaml
# scoot_project.yaml
name: adventure_works
engine: 0.3.2
default_environment: prod
environments:
  prod:
    host: {env: WAREHOUSE_HOST}
    database: landing_zone
    user: {env: WAREHOUSE_USER}
    password: {env: WAREHOUSE_PASSWORD}
```

## What you may meet on the way

**The first run on a new engine may not be previewed.** Where the state schema is older than the engine, `plan`, `status` and every `scoot files` command refuse with exit code 2 and say that the next run will migrate it; a `scoot files` command for a pipeline that reads no data files is refused for that first, with `files_refused`. Go on to step 5:

```
$ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.2 plan
2026-12-29T10:32:28Z ERROR - state_schema_older: the state schema is at version 1 and this engine (0.3.2) needs version 5: the next run will migrate it
```

**The old engine no longer runs the project.** Once step 2 is done, every command of the older engine but `validate` and `doctor` stops with `engine_version_mismatch` and exit code 2, before it connects to anything. Whatever still starts the old engine needs step 4:

```
$ docker run --rm --env-file /etc/scoot/prod.env -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.1.0 run
2026-12-29T11:50:42Z ERROR - engine_version_mismatch: the project is written for engine 0.3.2 and this is engine 0.1.0; they must be equal exactly. Release 0.3.2, as an image and as binaries, is at https://github.com/druarnfield/scoot/releases/tag/v0.3.2
```

**Another project of the same database is refused too.** After the migration, a project whose `engine` is still the old version gets `state_schema_newer` from the old engine, with exit code 2. Upgrade it as well:

```
2026-12-29T10:32:44Z ERROR - state_schema_newer: the state schema is at version 5 and this engine (0.1.0) knows version 1: run a newer engine
```

**The new engine refuses a project you haven't changed yet.** With `engine` still at the old version it stops with `engine_version_mismatch` and exit code 2, and nothing has been migrated. Do step 2.

## How long the first run takes

- The run's own log has the figure for your server, on the line `migrated the state schema from version 1 to version 5 in ...`. The time holds any wait for other runs, and is not in the run's duration, which starts after it.
- On a development machine the indexes took 8 seconds with 500,000 recorded pipeline runs and 32 seconds with 1,500,000, which puts one minute at about 2,700,000; a slower server takes longer.
- `SELECT COUNT_BIG(*) FROM _scoot.pipeline_runs` says how large your run record is.
- Other runs in the same database wait for it for at most one minute and then fail; run them again.
- If that first run fails or is stopped while the migration is under way, nothing has changed and the next run starts the migration again. Once the migration is done it stays done, however the run ends.

## If a run was going after all

Scoot v0.1.0 checks the state schema's version only when a run starts, so a migration can change the tables under it. The pipeline run it is in can still finish, and it cannot start or skip another.

A later engine protects itself, but its run then stops. [When a run and a migration meet](../reference/state-schema.md#when-a-run-and-a-migration-meet) has what scoot does when they do.
