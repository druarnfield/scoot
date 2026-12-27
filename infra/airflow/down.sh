#!/bin/sh
# Stops Airflow and keeps its metadata and task logs.
set -eu
"$(dirname "$0")/compose.sh" down
