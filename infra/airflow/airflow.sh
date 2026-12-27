#!/bin/sh
# Runs an `airflow` command in the running scheduler:
#   ./airflow.sh dags list
#   ./airflow.sh dags unpause scoot_dev_servers
#   ./airflow.sh dags trigger scoot_dev_servers
set -eu
exec "$(dirname "$0")/compose.sh" exec scheduler airflow "$@"
