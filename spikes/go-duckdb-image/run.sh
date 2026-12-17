#!/usr/bin/env bash
# Runs the spike image. Connection details come from the caller's environment
# and are passed through by name; nothing about the servers lives in this repo.
#
#   ./run.sh load       offline: container has no network at all
#   ./run.sh transfer   needs ORA_DSN ORA_USER ORA_PASSWORD MSSQL_CONN
#                       and SPIKE_NETWORKS (space-separated docker networks
#                       from which the two servers are reachable)
set -euo pipefail
IMAGE=${IMAGE:-scoot-spike-s4}

case "${1:-}" in
load)
    docker run --rm --network none ${SCOOT_LOAD:+-e SCOOT_LOAD} ${SCOOT_EXT_DIR:+-e SCOOT_EXT_DIR} "$IMAGE" load
    ;;
transfer)
    nets=()
    for n in ${SPIKE_NETWORKS:?set SPIKE_NETWORKS}; do nets+=(--network "$n"); done
    docker run --rm "${nets[@]}" \
        -e ORA_DSN -e ORA_USER -e ORA_PASSWORD -e MSSQL_CONN ${SPIKE_TIMINGS:+-e SPIKE_TIMINGS} \
        ${ORA_SCHEMA:+-e ORA_SCHEMA} ${MSSQL_SCHEMA:+-e MSSQL_SCHEMA} \
        "$IMAGE" transfer
    ;;
*)
    echo "usage: $0 load|transfer" >&2; exit 2 ;;
esac
