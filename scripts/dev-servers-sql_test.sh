#!/usr/bin/env bash
# Tests what scripts/dev-servers-sql.sh and
# infra/airflow/create-target-database.sh print, with made-up servers and a
# stand-in for docker: no address, password or SSH user is in either output, and
# the client's exit code is the script's. Needs no server.
# Run: scripts/dev-servers-sql_test.sh
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION GOT WANT
  if [ "$2" = "$3" ]; then echo "ok   $1"; else printf 'FAIL %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/home/dev-servers" "$T/bin"
cat >"$T/home/dev-servers/connection.env" <<'E'
SCOOT_DEV_SSH_USER=made-up-admin
SCOOT_DEV_TARGET_HOST=192.0.2.1
SCOOT_DEV_TARGET_PORT=1433
SCOOT_DEV_TARGET_USER=sa
SCOOT_DEV_TARGET_PASSWORD='a.b*c&d'
SCOOT_DEV_MSSQL_HOST=192.0.2.12
SCOOT_DEV_MSSQL_PORT=1434
SCOOT_DEV_MSSQL_USER=sa
SCOOT_DEV_MSSQL_PASSWORD='e\f$g'
SCOOT_DEV_ORACLE_HOST=192.0.2.3
SCOOT_DEV_ORACLE_PORT=1521
SCOOT_DEV_ORACLE_SERVICE_NAME=FREEPDB1
SCOOT_DEV_ORACLE_USER=system
SCOOT_DEV_ORACLE_PASSWORD='h i'
E
# docker is the client: it names every value on each of its outputs, as a failed
# connection names its server, and ends as $STATUS says.
cat >"$T/bin/docker" <<'E'
#!/usr/bin/env bash
echo "$*" >>"$T/calls"
[[ " $* " != *" -i "* ]] || cat >/dev/null
echo "out: 192.0.2.1,1433 192.0.2.12,1434 192.0.2.3 made-up-admin a.b*c&d e\\f\$g h i"
echo "err: 192.0.2.1,1433 192.0.2.12,1434 192.0.2.3 made-up-admin a.b*c&d e\\f\$g h i" >&2
exit "${STATUS:-0}"
E
chmod +x "$T/bin/docker"
export T
said='target,1433 mssql,1434 oracle (hidden) (hidden) (hidden) (hidden)'

# run STATUS SCRIPT [ARGUMENT...], with each output in its own file. A file of
# servers that DEV_SERVERS_ENV names is not read, so it hides nothing either.
run() {
  local status=$1; shift
  : >"$T/calls"
  STATUS=$status DEV_SERVERS_ENV="$T/none.env" HOME="$T/home" PATH="$T/bin:$PATH" "$@" >"$T/out" 2>"$T/err" <<<"SELECT 1"
}
printed() { # printed DESCRIPTION STATUS SCRIPT [ARGUMENT...]
  local what=$1 status=$2; shift 2
  run "$status" "$@"; check "$what: the client's exit code is the script's" $? "$status"
  check "$what: no value is on standard output" "$(cat "$T/out")" "out: $said${then:-}"
  check "$what: no value is on standard error" "$(cat "$T/err")" "err: $said"
  check "$what: no value is on docker's command line" "$(grep -c '192\.0\.2\.\|made-up-admin\|a\.b\|h i' "$T/calls")" 0
}

for server in target mssql oracle; do
  printed "$server, a client that fails" 7 "$root/scripts/dev-servers-sql.sh" "$server"
  printed "$server, a client that succeeds" 0 "$root/scripts/dev-servers-sql.sh" "$server"
done
printed "the Airflow database, a client that fails" 7 "$root/infra/airflow/create-target-database.sh"
then=$'\nscoot_dev is on the target' printed "the Airflow database, a client that succeeds" 0 "$root/infra/airflow/create-target-database.sh"

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
