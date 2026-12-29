"""Runs the scoot project in ../project against the dev servers.

Modelled on the example in docs/how-to/call-scoot-from-airflow.md: scoot's
image through the DockerOperator, every connection value from an Airflow Connection, and the
Airflow run id as scoot's run key.
"""

import os
from datetime import datetime

from airflow.providers.docker.operators.docker import DockerOperator
from airflow.sdk import DAG
from docker.types import Mount

# Both come from ~/airflow/airflow.env: the image differs between builds and
# the project's path between checkouts. The path is the dev machine's, since
# it is the machine's Docker that mounts it, not this container.
IMAGE = os.environ["SCOOT_IMAGE"]
PROJECT_DIR = os.environ["SCOOT_PROJECT_DIR"]

# Every variable the project refers to, filled from the Connections that
# ~/airflow/airflow.env defines. Rendered for each task run.
ENVIRONMENT = {
    "SCOOT_DEV_TARGET_HOST": "{{ conn.scoot_dev_target.host }}",
    "SCOOT_DEV_TARGET_USER": "{{ conn.scoot_dev_target.login }}",
    "SCOOT_DEV_TARGET_PASSWORD": "{{ conn.scoot_dev_target.password }}",
    "SCOOT_DEV_MSSQL_HOST": "{{ conn.scoot_dev_mssql.host }}",
    "SCOOT_DEV_MSSQL_USER": "{{ conn.scoot_dev_mssql.login }}",
    "SCOOT_DEV_MSSQL_PASSWORD": "{{ conn.scoot_dev_mssql.password }}",
    "SCOOT_DEV_ORACLE_HOST": "{{ conn.scoot_dev_oracle.host }}",
    "SCOOT_DEV_ORACLE_USER": "{{ conn.scoot_dev_oracle.login }}",
    "SCOOT_DEV_ORACLE_PASSWORD": "{{ conn.scoot_dev_oracle.password }}",
}


def scoot(task_id: str, *command: str, connects: bool = True, retries: int = 0) -> DockerOperator:
    return DockerOperator(
        task_id=task_id,
        image=IMAGE,
        command=list(command),
        environment=ENVIRONMENT if connects else {},
        mounts=[Mount(source=PROJECT_DIR, target="/project", type="bind", read_only=True)],
        auto_remove="success",
        # Airflow is in a container here and starts scoot's beside it, through
        # the machine's Docker. The operator's temporary directory would be a
        # path in Airflow's container, which that Docker cannot mount.
        mount_tmp_dir=False,
        retries=retries,
    )


with DAG(
    "scoot_dev_servers",
    schedule="0 2 * * *",
    start_date=datetime(2026, 12, 1),
    catchup=False,
    tags=["scoot"],
):
    # `validate` needs no connection, so it also runs while the servers are
    # deallocated or not yet built.
    validate = scoot("validate", "validate", connects=False)
    # The run id is the same across the attempts of this task and differs
    # between schedules, so a retry redoes only what did not succeed.
    run = scoot("run", "run", "--run-key", "{{ run_id }}", retries=2)
    validate >> run
