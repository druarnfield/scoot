# Airflow for the dev servers

Airflow 3.1.7 on the dev machine, scheduling scoot against the servers of
`infra/dev-servers/` the way a production install would: scoot's image through
the `DockerOperator`, connection values from Airflow Connections, and the
Airflow run id as scoot's run key. It follows
`docs/how-to/call-scoot-from-airflow.md`, and is where that page's example is
tried.

Agents: read `docs/agents/airflow.md` first.

| Here | What it is |
|---|---|
| `compose.yaml` | API server, scheduler, DAG processor and a Postgres for the metadata, with the local executor |
| `dags/scoot_dev_servers.py` | The DAG: `validate`, then `run --run-key {{ run_id }}`, nightly at 02:00 UTC, paused until someone unpauses it |
| `project/` | A small scoot project: one `full` pipeline from each source's own catalogue into `scoot_dev.landing` on the target |
| `dags/adventure_works.py` | The DAG file of `docs/how-to/call-scoot-from-airflow.md`: a nightly load, a full refresh and a sweep, each a DAG and each paused |
| `adventure-works/` | That page's project: a table of Adventure Works from each source into `landing_zone.landing` on the target |
| `compose.dags.yaml` | An override that gives Airflow another DAGs folder than `dags/`, for a cold read of the page |

Nothing secret is in this directory. Airflow's keys, its admin password and the
servers' connections live in `~/airflow/` on the dev machine.

## First time

```
make image TAG=dev-servers   # from the repo's root: the image the DAG runs
./write-env.sh               # writes ~/airflow/airflow.env and passwords.json
./up.sh
```

Once the dev servers are built and `~/dev-servers/connection.env` is written:

```
./create-target-database.sh  # scoot_dev on the target, once for each build
./write-env.sh               # again: it now adds the servers' connections
./up.sh                      # restarts what the new values touch
```

## Using it

```
./up.sh                                        # start, and wait until the UI answers
./down.sh                                      # stop; metadata and task logs are kept
./airflow.sh dags unpause scoot_dev_servers
./airflow.sh dags trigger scoot_dev_servers
./airflow.sh dags pause scoot_dev_servers
```

The UI is on `127.0.0.1:8080` of the dev machine only. From a laptop:
`ssh -L 8080:127.0.0.1:8080 <dev machine>`, then `http://localhost:8080`. The
user is `admin`; the password is in `~/airflow/passwords.json`.

## What changes when

- **A DAG file**: picked up within a minute, with nothing restarted.
- **The project**: read at each task, from this checkout. `SCOOT_PROJECT_DIR`
  in `~/airflow/airflow.env` is this directory's `project/` as it was when
  `./write-env.sh` last ran, so run it again from another checkout.
- **The scoot image**: build it again under the same tag. The project's
  `engine:` must equal what `scoot --version` prints, which is `dev` for a
  build that is not a release.
- **The dev servers rebuilt**: `./write-env.sh`, then `./up.sh`.

## The page's DAG and project

`dags/adventure_works.py` and `adventure-works/` are the files that
`docs/how-to/call-scoot-from-airflow.md` shows, and a test holds them to the
page (`internal/user_docs_install_upgrade_airflow_test.go`): they differ from
it only in what belongs to this machine and its servers, which that test
lists. Change the page and these together.

- **The image** is `SCOOT_ADVENTURE_WORKS_IMAGE` in `~/airflow/airflow.env`,
  `scoot:0.3.0-dev-servers` unless the file says otherwise. The project's
  `engine:` is the page's, so build the image with that version stamped in:
  `scripts/build-image.sh scoot:0.3.0-dev-servers 0.3.0`.
- **The project's path** is `SCOOT_ADVENTURE_WORKS_PROJECT_DIR`, which
  `./write-env.sh` writes. An `airflow.env` written before these two existed
  lacks them, and Airflow then cannot read the DAG file: run `./write-env.sh`
  and `./up.sh`.
- **The sources** hold Adventure Works, which
  `scripts/adventure-works-dataset.sh` loads (`docs/maintainers/the-dataset.md`).
- **The target's database** is `landing_zone`: create it as
  `./create-target-database.sh` creates `scoot_dev`, with
  `scripts/dev-servers-sql.sh target`.

## Another DAGs folder

A cold read of the page (`docs/maintainers/the-cold-read.md`) gives Airflow a
folder that does not hold the page's DAG file. `compose.dags.yaml` mounts the
folder `SCOOT_AIRFLOW_DAGS` names, by its full path, where `compose.yaml`
mounts `dags/`:

```
COMPOSE_FILE=compose.yaml:compose.dags.yaml SCOOT_AIRFLOW_DAGS=/a/folder ./up.sh
```

`./up.sh` by itself puts `dags/` back, and with neither variable set nothing
here reads the override. `./airflow.sh` and `./down.sh` work as they do
without it. `make test-cold-read` holds what each service mounts.

## The Docker socket

The scheduler has the machine's Docker socket, because it is the scheduler
that starts scoot's containers. Whoever can write a DAG here can therefore do
anything Docker can do on the dev machine. That is accepted for a dev machine;
it is not advice for production.
