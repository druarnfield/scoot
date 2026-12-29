# dags/adventure_works.py
import os
from datetime import datetime

from airflow.providers.docker.operators.docker import DockerOperator
from airflow.sdk import DAG
from docker.types import Mount

IMAGE = os.environ["SCOOT_ADVENTURE_WORKS_IMAGE"]
PROJECT_DIR = os.environ["SCOOT_ADVENTURE_WORKS_PROJECT_DIR"]

# Every variable the project refers to, filled from Airflow Connections.
# Airflow renders the templates for each task run.
ENVIRONMENT = {
    "WAREHOUSE_HOST": "{{ conn.scoot_dev_target.host }}",
    "WAREHOUSE_USER": "{{ conn.scoot_dev_target.login }}",
    "WAREHOUSE_PASSWORD": "{{ conn.scoot_dev_target.password }}",
    "AW_SQLSERVER_HOST": "{{ conn.scoot_dev_mssql.host }}",
    "AW_SQLSERVER_USER": "{{ conn.scoot_dev_mssql.login }}",
    "AW_SQLSERVER_PASSWORD": "{{ conn.scoot_dev_mssql.password }}",
    "AW_ORACLE_HOST": "{{ conn.scoot_dev_oracle.host }}",
    "AW_ORACLE_USER": "{{ conn.scoot_dev_oracle.login }}",
    "AW_ORACLE_PASSWORD": "{{ conn.scoot_dev_oracle.password }}",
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
