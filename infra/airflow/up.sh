#!/bin/sh
# Starts Airflow and waits until its UI answers on 127.0.0.1. Services that
# are already up are started again only if ~/airflow/airflow.env has changed.
set -eu
"$(dirname "$0")/compose.sh" up --detach --wait
