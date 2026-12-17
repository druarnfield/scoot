#!/usr/bin/env bash
# Builds and runs the spike inside a golang container on the host network.
# Connection details come from the caller's environment and are passed through
# by name; nothing about the server lives in this repo.
#
#   export MSSQL_CONN='Server=<host>,<port>;Database=<db>;User Id=<user>;Password=<password>;TrustServerCertificate=yes'
#   export SPIKE_CACHE=<a scratch directory for the Go caches and the extension>
#   ./run.sh up            start the build container, install the extension, build
#   ./run.sh lock          items 1 and 2 (one process)
#   ./run.sh twoproc       items 1 and 2 (second process, SIGKILL)
#   ./run.sh session       item 3
#   ./run.sh long [secs]   items 4 and 5 (default 330 s idle)
#   ./run.sh swap          item 5 variants
#   ./run.sh fail          item 6
#   ./run.sh read          item 7
#   ./run.sh down          remove the container
set -euo pipefail
NAME=${NAME:-scoot-cp-spike}
HERE=$(cd "$(dirname "$0")" && pwd)

x() { docker exec -e MSSQL_CONN -e SCOOT_EXT_DIR=/ext "$NAME" "$@"; }

case "${1:-}" in
up)
    C=${SPIKE_CACHE:?set SPIKE_CACHE}
    mkdir -p "$C"/{home,gopath,gocache,ext}
    docker run -d --name "$NAME" --network host --user "$(id -u):$(id -g)" \
        -e HOME=/h -e GOPATH=/gopath -e GOCACHE=/gocache -e CGO_ENABLED=1 \
        -v "$C/home:/h" -v "$C/gopath:/gopath" -v "$C/gocache:/gocache" -v "$C/ext:/ext" \
        -v "$HERE:/src" -w /src golang:1.27.5-bookworm sleep infinity
    x sh -c 'go build -o /h/installer ./installer && /h/installer /ext mssql && go build -o /h/spike .'
    ;;
build) x go build -o /h/spike . ;;
down) docker rm -f "$NAME" ;;
twoproc)
    : "${MSSQL_CONN:?set MSSQL_CONN}"
    x sh -c '
        /h/spike hold 600 > /tmp/hold.out 2>&1 &
        pid=$!
        until grep -q HELD /tmp/hold.out; do sleep 0.2; done
        cat /tmp/hold.out
        echo "--- second process tries to acquire"
        /h/spike try
        echo "--- SIGKILL the holder (pid $pid) mid-transaction"
        /h/spike poll &
        sleep 3
        echo "kill -9 at $(date +%s.%N)"
        kill -9 $pid
        wait
        echo "poll finished at $(date +%s.%N)"
        echo "--- second process acquires after the kill"
        /h/spike sql "BEGIN" "SELECT mssql_exec('"'"'ms'"'"', '"'"'EXEC sp_getapplock @Resource = N'"''"'scoot_spike:p1'"''"', @LockMode = '"''"'Exclusive'"''"', @LockOwner = '"''"'Transaction'"''"', @LockTimeout = 0'"'"') AS n" "ROLLBACK"
    '
    ;;
"") echo "usage: $0 up|build|down|twoproc|lock|session|long|swap|fail|read" >&2; exit 2 ;;
*)
    : "${MSSQL_CONN:?set MSSQL_CONN}"
    x /h/spike "$@"
    ;;
esac
