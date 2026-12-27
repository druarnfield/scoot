#!/bin/sh
# `docker compose` for this directory's compose.yaml, with the values from
# ~/airflow/airflow.env. ./up.sh, ./down.sh and ./airflow.sh go through it.
set -eu
cd "$(dirname "$0")"
[ -f "$HOME/airflow/airflow.env" ] || { echo "no ~/airflow/airflow.env: run ./write-env.sh first" >&2; exit 2; }
exec docker compose --env-file "$HOME/airflow/airflow.env" "$@"
