# Call scoot from Airflow

For whoever writes the DAG: one thin DAG file that runs scoot's image for a nightly load, a full refresh and a sweep, and what to set in it.

You'll need:

- Airflow 3.1 with `apache-airflow-providers-docker`, and a Docker that its tasks can reach;
- scoot's image on that Docker: [Install scoot](install-scoot.md);
- your project in a folder of the Docker host, here `/srv/adventure_works`;
- an Airflow Connection for the target and one for each source, each with its host, login and password.

Airflow schedules; scoot loads. One thin DAG file per project is enough. This page was run on Airflow 3.1.7 with provider 4.5.2, and [what is tested](../reference/what-is-tested.md#calling-scoot-from-airflow) says which parts of it; nothing here is enforced, so try it in your own Airflow before you rely on it.

## The project

The DAG fills the variables these files refer to, and selects pipelines by their tags. The project loads Adventure Works: a table of a SQL Server source in full each night, and the orders of an Oracle source by a merge past a watermark.

Write each file in your project's folder, under the name its first line gives. Four things in the files of this page are yours to change: `database`, the Oracle source's `service_name`, `PROJECT_DIR`, and the three Connection ids in `ENVIRONMENT`, such as `adventure_works_warehouse`.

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

```yaml
# sources/aw_sqlserver.yaml
type: sqlserver
host: {env: AW_SQLSERVER_HOST}
database: AdventureWorks2022
user: {env: AW_SQLSERVER_USER}
password: {env: AW_SQLSERVER_PASSWORD}
```

```yaml
# sources/aw_oracle.yaml
type: oracle
host: {env: AW_ORACLE_HOST}
service_name: ERPPDB
user: {env: AW_ORACLE_USER}
password: {env: AW_ORACLE_PASSWORD}
```

```yaml
# pipelines/sales_territory.yaml
source: aw_sqlserver
table: Sales.SalesTerritory
target: landing.sales_territory
strategy: full
tags: [nightly]
```

```yaml
# pipelines/sales_order_header.yaml
source: aw_oracle
table: ADVENTUREWORKS.SALES_ORDER_HEADER
target: landing.sales_order_header
strategy: merge
key: [SALES_ORDER_ID]
watermark: MODIFIED_DATE
tags: [nightly, merged]
```

## The DAG

```python
# dags/adventure_works.py
from datetime import datetime

from airflow.providers.docker.operators.docker import DockerOperator
from airflow.sdk import DAG
from docker.types import Mount

IMAGE = "ghcr.io/druarnfield/scoot:0.3.2"
PROJECT_DIR = "/srv/adventure_works"

# Every variable the project refers to, filled from Airflow Connections.
# Airflow renders the templates for each task run.
ENVIRONMENT = {
    "WAREHOUSE_HOST": "{{ conn.adventure_works_warehouse.host }}",
    "WAREHOUSE_USER": "{{ conn.adventure_works_warehouse.login }}",
    "WAREHOUSE_PASSWORD": "{{ conn.adventure_works_warehouse.password }}",
    "AW_SQLSERVER_HOST": "{{ conn.adventure_works_sqlserver.host }}",
    "AW_SQLSERVER_USER": "{{ conn.adventure_works_sqlserver.login }}",
    "AW_SQLSERVER_PASSWORD": "{{ conn.adventure_works_sqlserver.password }}",
    "AW_ORACLE_HOST": "{{ conn.adventure_works_oracle.host }}",
    "AW_ORACLE_USER": "{{ conn.adventure_works_oracle.login }}",
    "AW_ORACLE_PASSWORD": "{{ conn.adventure_works_oracle.password }}",
}


def scoot(task_id: str, *args: str) -> DockerOperator:
    return DockerOperator(
        task_id=task_id,
        image=IMAGE,
        command=["run", *args],
        environment=ENVIRONMENT,
        mounts=[Mount(source=PROJECT_DIR, target="/project", type="bind", read_only=True)],
        mount_tmp_dir=False,
        auto_remove="success",
        retries=2,
    )


with DAG("adventure_works", schedule="0 2 * * *", start_date=datetime(2026, 12, 1), catchup=False):
    # The run id is the same across the attempts of one task and differs
    # between schedules, so a retry redoes only what did not succeed.
    scoot("load_nightly", "--select", "tag:nightly", "--run-key", "{{ run_id }}")


# The periodic full refresh is its own schedule.
with DAG("adventure_works_full_refresh", schedule="0 3 * * 0", start_date=datetime(2026, 12, 1), catchup=False):
    scoot("full_refresh", "--full-refresh", "--run-key", "{{ run_id }}")


# A weekly sweep, which finds the rows a merge past a watermark has missed. As
# a DAG of its own it has a run id of its own, and so a run key of its own. The
# tag is on merges only: an append pipeline that reads a table or a query
# would load its rows again.
with DAG("adventure_works_sweep", schedule="0 5 * * 6", start_date=datetime(2026, 12, 1), catchup=False):
    scoot("sweep", "--sweep", "--select", "tag:merged", "--run-key", "{{ run_id }}")
```

## Try it

1. Check the project by hand before Airflow runs it, with the `doctor` line of [Install scoot](install-scoot.md#check-that-the-server-can-run-your-project). A server whose certificate scoot refuses fails there with its reason, where in Airflow it is a failed task.

2. Put the file in your DAGs folder as `adventure_works.py`, and wait until Airflow lists its three DAGs.

   ```sh
   airflow dags list
   ```

3. Unpause the nightly DAG; `unpause` prints the state it found, `True`. If the day's schedule time has passed and that schedule has not run, unpausing starts a run at once.

   ```sh
   airflow dags unpause adventure_works
   ```

   Trigger a run only if `airflow dags list-runs adventure_works` shows that unpausing started none.

   ```sh
   airflow dags trigger adventure_works
   ```

4. Ask how the run's task ended, with the run id that `airflow dags list-runs adventure_works` gives. A triggered run's id starts `manual__`, its `logical_date` is empty, and a narrow table breaks the id over two lines.

   ```
   $ airflow tasks states-for-dag-run adventure_works scheduled__2026-12-29T02:00:00+00:00
   dag_id          | logical_date              | task_id      | state   | start_date                       | end_date
   ================+===========================+==============+=========+==================================+=================================
   adventure_works | 2026-12-29T02:00:00+00:00 | load_nightly | success | 2026-12-29T10:35:25.481159+00:00 | 2026-12-29T10:35:38.203721+00:00
   ```

5. Read the task's log, in the UI or in Airflow's log folder, as `dag_id=adventure_works/run_id=<the run id>/task_id=load_nightly/attempt=1.log`. It holds each line scoot printed, and the last of them counts the pipelines. In the file each is the `event` of a JSON line of Airflow's.

   ```
   2026-12-29T10:35:37Z INFO - run 01a2c15e-9b5c-74cb-be09-45b81b70720e succeeded in 4.1 s: 2 succeeded
   ```

## Notes

### The operator

- `command` is a list, and the image's entrypoint is `scoot`, so the list starts at the subcommand.
- Check the templated field names against the provider version you run. `environment` and `command` are templated in 4.5.
- **The mount's `source` is a path on the Docker host.** Where Airflow itself runs in a container and starts scoot's beside it through the host's Docker socket, that is not a path in Airflow's container.
- **`mount_tmp_dir=False`** because scoot uses no temporary directory of the operator's. Without it, an Airflow in a container logs a warning at each task that the directory cannot be mounted, and falls back.
- **Unpausing can start a run.** A DAG unpaused after the day's schedule time has passed, and that schedule has not run, runs for that schedule at once. With `catchup=False` it is that one run only.
- The full-refresh and sweep DAGs start as the nightly one does in step 3 of [Try it](#try-it): unpause each, and trigger it only where unpausing started no run.

### Connections and passwords

- **Environment from Connections.** Put every variable the environment and the sources refer to in `environment`, and fill them from Airflow Connections with templates. Do not write passwords into the DAG file.
- **Mount no `scoot.env`.** Scoot reads a file of that name in the mounted project for what `environment` lacks, and a variable set to nothing counts as lacking: one from a Connection with an empty field takes [the file's value](../reference/variables.md#the-env-file). Without the file, the task fails with `missing_env_var` and names the variable.
- To load into another environment than the project's default, add `SCOOT_ENVIRONMENT` to `ENVIRONMENT`, as text: `"SCOOT_ENVIRONMENT": "test"` for an environment named `test`.
- **Name every password variable with `PASSWORD` in it.** Airflow then redacts it in Rendered Templates. Scoot also replaces the values of its `password` variables with `***` in everything it prints.

### Exit codes and retries

- **Treat every non-zero exit code as failed.** Do not set `skip_on_exit_code`. Exit 1 means a pipeline run failed or a plan was blocked, and exit 2 means scoot could not do its job; both must fail the task, which is the DockerOperator's default.
- **Retries with `--run-key` set to the Airflow run id.** `retries` reruns the task; the run key makes the rerun skip every pipeline that already succeeded. The key must be the same across one task's attempts and differ between schedules.
- A retry's log names what it skipped, the run that loaded it and the key: `sales_territory skipped: already succeeded in run 01a2c160-123c-781f-a5fb-3c0a269ea38a at 2026-12-29T10:38:11Z under the run key "manual__2026-12-29T10:37:06.118871+00:00"`.
- To see a retry without waiting for a failure, run the image [by hand](#by-hand-on-the-server) with `run --select tag:nightly --run-key` and the id of an Airflow run that succeeded. Every pipeline is skipped, each with that line.
- [The run key](../reference/scoot-run.md#the-run-key) has what a key skips, and what a constant key does.
- Where the environment sets [`retention_days`](../reference/project-file.md#how-long-runs-are-kept), do not retry or clear a task older than that: its key is forgotten, and an `append` pipeline that reads a table or a query loads again.
- **Staged ordering** is two tasks with different `--select`s, in the order you set between them with `>>`.

### A full refresh

- **A separate full-refresh schedule.** The periodic `--full-refresh` is another DAG (or schedule) with its own run key. Protected pipelines are skipped by it.
- A query that scopes itself to recent periods and a full refresh do not mix: see [Full refresh](../reference/strategies.md#full-refresh).

### A sweep

- **A sweep as a task of its own.** [`--sweep`](find-and-load-the-rows-a-merge-missed.md#find-what-a-merge-missed) finds the rows that arrived later than a merge's overlap reaches. Schedule it weekly, or trigger it after an outage at the source.
- **Give it a run key of its own:** under the key of a run that already succeeded, every pipeline is skipped and nothing is swept. In a DAG of its own `{{ run_id }}` is such a key. As a second task of the nightly DAG it shares the run id, so add to it: `"--run-key", "{{ run_id }}/sweep"`.
- **Select only merges for it:** every other selected pipeline runs as on any run, and under another key an `append` pipeline that reads a table or a query loads its rows a second time.
- A sweep also does all that an ordinary run does, so with the usual selection it can take the place of that night's load instead of following it.
- It is refused with exit code 2, which fails the task, beside `--full-refresh`, `--reread` or `--reread-from`.

### A reread by hand

- To [read every row again](../reference/reread.md) with `--reread`, trigger a DAG of its own with no schedule, `schedule=None`, and select its pipelines. A selection with an `append` pipeline is refused with exit code 2, which fails the task.
- Give it its own run key, `{{ run_id }}` as elsewhere: under the key of a run that already succeeded, everything is skipped.

### Stop a run, and read the log

- **Stopping.** Airflow stops the container as `docker stop` does: SIGTERM, then SIGKILL after 10 seconds. Scoot's stop takes up to about 5 seconds when the server answers (under a second was seen for a pipeline that waited on a lock), so it records `interrupted` first; the next run marks interrupted any it did not.
- When the server answers nothing, scoot gives up at most 7 seconds after the signal and exits with code 143 and a warning for what it left, so that kill finds it gone. A stop during the apply was gone in about 4 seconds; one during the extract or the load uses the 7. `scoot status` shows the pipeline as `running` until the server is back.
- Airflow 3.1 also ends its own task process 5 seconds after it asks it to stop, whatever the container does. A stop that is not over by then can leave scoot's last lines out of the task log, which then ends `Task killed!`, and leave the container on the Docker host: `docker logs` has the lines, and the container is yours to remove.
- That was seen in one of two stops that took about 4 seconds. A stop that took the whole 7 seconds was not made under Airflow.
- A task marked failed while it runs is stopped that way, and when the stop is over within those 5 seconds its log ends with scoot's own account, which names the target and says it is as it was: `sales_order_header interrupted after 43.5 s`.
- **The task log.** `--log-format json` goes after `run`, among the task's arguments, as `"--log-format", "json"`. Each log line is then itself JSON, which the Airflow UI may show as one long string.
- The default text form is for people; parse neither text nor the UI, use the exit code.

## By hand on the server

You can run the same image by hand, with the variables in an env file instead of Connections, or run the binary of the same version with the variables in the shell ([The binary](install-scoot.md#the-binary)):

```sh
docker run --rm --env-file dev.env -v "$PWD":/project:ro ghcr.io/druarnfield/scoot:0.3.2 plan
```

`dev.env` holds `NAME=value` lines (no quotes). Keep it readable only by you, and out of the project's repository.

See [Supply a CA bundle](connect-to-a-sql-server-whose-certificate-is-refused.md#supply-a-ca-bundle), [Working data](../reference/variables.md#working-data) and [Recover from a failed or interrupted run](recover-from-a-failed-run.md) for the CA bundle, working data and recovery.
