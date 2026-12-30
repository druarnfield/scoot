#!/usr/bin/env bash
# Tests infra/airflow/compose.dags.yaml, the override that gives Airflow another
# DAGs folder (docs/maintainers/the-cold-read.md): with it every service reads
# its DAGs from the folder SCOOT_AIRFLOW_DAGS names, and without it from
# infra/airflow/dags as before. It asks compose what it would run, with a
# made-up ~/airflow/airflow.env: needs docker compose and jq, and starts nothing.
# Run: scripts/airflow-dags-folder_test.sh
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION GOT WANT
  if [ "$2" = "$3" ]; then echo "ok   $1"; else printf 'FAIL %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/home/airflow" "$T/dags"
printf 'AIRFLOW_UID=1000\nDOCKER_GID=999\nAIRFLOW_POSTGRES_PASSWORD=made-up\n' >"$T/home/airflow/airflow.env"
: >"$T/home/airflow/passwords.json"
# The folder each service mounts at /opt/airflow/dags, and whether read-only.
dags() {
  HOME="$T/home" "$root/infra/airflow/compose.sh" config --format json 2>"$T/err" \
    | jq -r '.services | to_entries[] | .key as $s | (.value.volumes // [])[]
        | select(.target == "/opt/airflow/dags") | "\($s) \(.source) \(.read_only // false)"' | sort
}
unset COMPOSE_FILE SCOOT_AIRFLOW_DAGS
here="apiserver $root/infra/airflow/dags true
dag-processor $root/infra/airflow/dags true
init $root/infra/airflow/dags true
scheduler $root/infra/airflow/dags true"
check "with nothing set, every service reads infra/airflow/dags" "$(dags)" "$here"
check "a DAGs folder named without the override changes nothing" "$(SCOOT_AIRFLOW_DAGS="$T/dags" dags)" "$here"
check "with the override, every service reads the folder named, and no other" \
  "$(COMPOSE_FILE=compose.yaml:compose.dags.yaml SCOOT_AIRFLOW_DAGS="$T/dags" dags)" \
  "apiserver $T/dags true
dag-processor $T/dags true
init $T/dags true
scheduler $T/dags true"
check "the override without a folder is refused, by the variable's name" \
  "$(COMPOSE_FILE=compose.yaml:compose.dags.yaml dags; grep -q 'SCOOT_AIRFLOW_DAGS' "$T/err" && echo refused)" refused
check "the scheduler keeps the Docker socket under the override" \
  "$(COMPOSE_FILE=compose.yaml:compose.dags.yaml SCOOT_AIRFLOW_DAGS="$T/dags" HOME="$T/home" "$root/infra/airflow/compose.sh" config --format json \
    | jq -r '.services.scheduler.volumes | map(.target) | sort | join(" ")')" \
  "/opt/airflow/dags /opt/airflow/logs /opt/airflow/passwords.json /var/run/docker.sock"

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
