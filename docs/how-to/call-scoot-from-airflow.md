# Call scoot from Airflow

For whoever writes the DAG: one thin example DAG that runs scoot's image, and notes on what to set in it. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

Airflow schedules; scoot loads. One thin DAG per project is enough. These notes were written for Airflow 3.1 with `apache-airflow-providers-docker` 4.5. They are guidance, and nothing here is enforced. Tested in part: [what is tested](../reference/what-is-tested.md#calling-scoot-from-airflow). Try it in your own Airflow before relying on it.

## The example DAG

```python
from datetime import datetime

from airflow.providers.docker.operators.docker import DockerOperator
from docker.types import Mount
from airflow.sdk import DAG

IMAGE = "ghcr.io/<owner>/scoot:0.3.0"

# Every connection variable the project's environment refers to, filled from
# Airflow Connections. The templated `environment` is rendered per task run.
ENVIRONMENT = {
    "SCOOT_ENVIRONMENT": "prod",
    "SCOOT_PROD_HOST": "{{ conn.finance_sql.host }}",
    "SCOOT_PROD_USER": "{{ conn.finance_sql.login }}",
    "SCOOT_PROD_PASSWORD": "{{ conn.finance_sql.password }}",
    "ORACLE_PROD_HOST": "{{ conn.finance_oracle.host }}",
    "ORACLE_PROD_USER": "{{ conn.finance_oracle.login }}",
    "ORACLE_PROD_PASSWORD": "{{ conn.finance_oracle.password }}",
}


def scoot(task_id: str, *args: str) -> DockerOperator:
    return DockerOperator(
        task_id=task_id,
        image=IMAGE,
        command=["run", *args],
        environment=ENVIRONMENT,
        mounts=[Mount(source="/srv/finance_dw", target="/project", type="bind", read_only=True)],
        auto_remove="success",
        retries=2,
    )


with DAG("finance_dw", schedule="0 2 * * *", start_date=datetime(2026, 1, 1), catchup=False):
    # The run id is the same across the attempts of one task and differs
    # between schedules, so a retry redoes only what did not succeed.
    scoot("load_nightly", "--select", "tag:nightly", "--run-key", "{{ run_id }}")


# The periodic full refresh is its own schedule.
with DAG("finance_dw_full_refresh", schedule="0 3 * * 0", start_date=datetime(2026, 1, 1), catchup=False):
    scoot("full_refresh", "--full-refresh", "--run-key", "{{ run_id }}")


# A weekly sweep, which finds the rows a merge past a watermark has missed. As
# a DAG of its own it has a run id of its own, and so a run key of its own. The
# tag is on merges only: an append pipeline would load its rows again.
with DAG("finance_dw_sweep", schedule="0 5 * * 6", start_date=datetime(2026, 1, 1), catchup=False):
    scoot("sweep", "--sweep", "--select", "tag:merged", "--run-key", "{{ run_id }}")
```

`command` is a list, and the image's entrypoint is `scoot`, so the list starts at the subcommand. Check the templated field names against the provider version you run (`environment` and `command` are templated in 4.5).

## Notes

- **Airflow in a container.** Where Airflow itself runs in a container and starts scoot's beside it through the host's Docker socket, give the operator `mount_tmp_dir=False`: without it each task logs a warning that the temporary directory cannot be mounted, and falls back. The bind mount's `source` is then a path on the host, not in Airflow's container.
- **Unpausing can start a run.** A DAG unpaused after the day's schedule time has passed runs for that schedule at once. With `catchup=False` it is that one run only.
- **Environment from Connections.** Put `SCOOT_ENVIRONMENT` and every variable the environment and sources refer to in `environment`, and fill them from Airflow Connections with templates. Do not write passwords into the DAG file.
- **Name every password variable with `PASSWORD` in it.** Airflow then redacts it in Rendered Templates. Scoot also replaces the values of its `password` variables with `***` in everything it prints.
- **Treat every non-zero exit code as failed.** Do not set `skip_on_exit_code`. Exit 1 means a pipeline run failed or a plan was blocked; exit 2 means scoot could not do its job; both must fail the task, which is the DockerOperator's default.
- **Retries with `--run-key` set to the Airflow run id.** `retries` reruns the task; the run key makes the rerun skip every pipeline that already succeeded. The key must be the same across one task's attempts and differ between schedules. A constant key skips every pipeline after its first success. Where the environment sets [`retention_days`](../reference/project-file.md#how-long-runs-are-kept), do not retry or clear a task older than that: its key is forgotten, and an `append` pipeline loads again.
- **A separate full-refresh schedule.** The periodic `--full-refresh` is another DAG (or schedule) with its own run key. Protected pipelines are skipped by it. A query that scopes itself to recent periods and a full refresh do not mix: see [Full refresh](../reference/strategies.md#full-refresh).
- **A sweep as a task of its own.** [`--sweep`](find-and-load-the-rows-a-merge-missed.md#finding-what-a-merge-missed) finds the rows that arrived later than a merge's overlap reaches. Schedule it weekly, or trigger it after an outage at the source. **Give it a run key of its own:** under the key of a run that already succeeded, every pipeline is skipped and nothing is swept. In a DAG of its own `{{ run_id }}` is such a key. As a second task of the nightly DAG it shares the run id, so add to it: `"--run-key", "{{ run_id }}/sweep"`. **Select only merges for it:** every other selected pipeline runs as on any run, and under another key an `append` pipeline loads its rows a second time. A sweep also does all that an ordinary run does, so with the usual selection it can take the place of that night's load instead of following it. It is refused with exit code 2, which fails the task, beside `--full-refresh`, `--reread` or `--reread-from`.
- **A reread by hand.** To [read every row again](../reference/reread.md) with `--reread`, trigger a DAG of its own with no schedule, and select its pipelines: a selection with an `append` pipeline is refused with exit code 2, which fails the task. Give it its own run key, `{{ run_id }}` as elsewhere: under the key of a run that already succeeded, everything is skipped.
- **Staged ordering** is two tasks with different `--select`s, in the order you set.
- **Stopping.** Airflow stops the container with SIGTERM, then SIGKILL after 10 seconds. Scoot's stop takes about 5 seconds, so it records `interrupted` first; the next run marks interrupted any it did not.
- **The task log.** With `--log-format json` each log line is itself JSON, which the Airflow UI may show as one long string. The default text form is for people; parse neither text nor the UI, use the exit code.

## A developer on the server

A developer runs the same image by hand, with the variables in an env file instead of Connections, or runs the binary of the same version with the variables in the shell ([The binary](install-scoot.md#the-binary)):

```sh
docker run --rm --env-file dev.env -v "$PWD":/project:ro ghcr.io/<owner>/scoot:0.3.0 plan -e dev
```

`dev.env` holds `NAME=value` lines (no quotes), is readable only by that developer, and stays out of the project's repository.

See [Supplying a CA bundle](connect-to-a-sql-server-whose-certificate-is-refused.md#supplying-a-ca-bundle), [Working data](../reference/variables.md#working-data) and [Recover from a failed or interrupted run](recover-from-a-failed-run.md) for the CA bundle, working data and recovery.
