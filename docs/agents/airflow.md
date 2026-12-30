# Airflow on the dev machine

An Airflow 3.1.7 that schedules scoot against the dev servers (`docs/agents/dev-servers.md`), as a production install would. It is opt-in: nothing starts it but `./up.sh`, and CI never runs it.

- **Built from**: `infra/airflow/`. Its README has every command and says what each file is.
- **Compose project**: `scoot-airflow`, apart from the test databases' `scoot-test`.
- **Runs scoot as**: the image `scoot:dev-servers` through the `DockerOperator`, with `infra/airflow/project/` mounted at `/project`. Build the image with `make image TAG=dev-servers`.
- **The DAG**: `scoot_dev_servers`: `validate`, then `run --run-key {{ run_id }}` with two retries. Nightly at 02:00 UTC, and paused.
- **A second DAG and project**: `adventure_works`, in `infra/airflow/` beside the first. They are the files of the how-to page [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md), and `run` needs the database its project file names on the target.
- **Another DAGs folder**: `infra/airflow/compose.dags.yaml` mounts the folder `SCOOT_AIRFLOW_DAGS` names in place of `infra/airflow/dags`, when `up.sh` is run with `COMPOSE_FILE=compose.yaml:compose.dags.yaml`; `up.sh` by itself puts `infra/airflow/dags` back. It is for [the cold read](../maintainers/the-cold-read.md#the-pages-that-need-a-server).
- **UI**: `127.0.0.1:8080` on the dev machine only.
- **Memory**: about 1 GB while idle.

## Credentials

Everything secret is in `~/airflow/` on the dev machine, written by `infra/airflow/write-env.sh`.

- `~/airflow/airflow.env`: Airflow's own keys, and a Connection for each dev server (`scoot_dev_target`, `scoot_dev_mssql`, `scoot_dev_oracle`) copied from `~/dev-servers/connection.env`.
- `~/airflow/passwords.json`: the password of the UI's one user, `admin`.

Never copy a value from them anywhere. A DAG takes connection values as `{{ conn.<id>.<field> }}`, never as text.

## Starting and stopping

An agent may start it when its task needs a scheduler, and stops it when the task is done.

```
infra/airflow/up.sh
infra/airflow/down.sh
```

`up.sh` fails with `no ~/airflow/airflow.env` on a machine where `write-env.sh` has never run; run it. `down.sh` keeps the metadata and the task logs.

## Running the DAG

```
infra/airflow/airflow.sh dags unpause scoot_dev_servers
infra/airflow/airflow.sh dags trigger scoot_dev_servers
infra/airflow/airflow.sh tasks states-for-dag-run scoot_dev_servers <run id>
infra/airflow/airflow.sh dags pause scoot_dev_servers
```

- **Unpausing starts a run at once** when the day's 02:00 has passed and has not run, besides the one you trigger.
- **Pause it again** before you finish. An unpaused DAG runs every night, and fails every night the servers are deallocated.
- **`validate` needs no server**, so it passes with the dev servers deallocated or not built. `run` needs all three running, the Connections in `~/airflow/airflow.env`, and the database `scoot_dev` on the target (`infra/airflow/create-target-database.sh`).
- **`run` failing to render `environment`** means the Connections are missing: `write-env.sh` ran before `~/dev-servers/connection.env` existed. Run it again, then `up.sh`.
- **Task logs** are in the compose volume `scoot-airflow_logs`, at `/opt/airflow/logs` in the scheduler.

## What is yours to change

DAG files and the project in `infra/airflow/`, as the task needs. A DAG of your own for a measurement belongs beside `scoot_dev_servers.py`.

## Never

- Bind the UI to anything but `127.0.0.1`, or publish another port.
- Put a value from `~/airflow/` or `~/dev-servers/` in a DAG, the project, the repo, a commit message, an issue or a pull request.
- Delete the volumes `scoot-airflow_metadata` or `scoot-airflow_logs` without asking the owner: they hold the history of every run.
- Leave the DAG unpaused, or Airflow running, when your task is done, without having asked.
- Use the scheduler's Docker socket for anything but running scoot. It can do whatever Docker can do on the dev machine.

## What has been tried

On 27 December 2026 the DAG ran to the end against the three servers: `validate`, then `run`, which loaded 2,650 rows from the SQL Server source and 66,904 from Oracle into `scoot_dev.landing` in 4.4 seconds. Not tried: a retry under the same run key, a task stopped from Airflow, and scoot's JSON log form in the UI. `docs/reference/what-is-tested.md` says the same.
