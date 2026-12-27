#!/usr/bin/env bash
# Tests scripts/dev-servers-harness.sh with made-up servers: the harness's variables
# name them, nothing printed does, and the command's own end is the script's.
# Needs no server. Run: scripts/dev-servers-harness_test.sh
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION GOT WANT
  if [ "$2" = "$3" ]; then echo "ok   $1"; else printf 'FAIL %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
cat >"$T/connection.env" <<'E'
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
run() { DEV_SERVERS_ENV="$T/connection.env" "$root/scripts/dev-servers-harness.sh" "$@"; }

# The values go to a file here, which is not printed: what is printed is changed.
# shellcheck disable=SC2016 # the inner shell expands them
run sh -c 'printf "%s|" "$SCOOT_TEST_MSSQL_HOST" "$SCOOT_TEST_MSSQL_PORT" "$SCOOT_TEST_MSSQL_PASSWORD" "$SCOOT_TEST_MSSQL2017_HOST" "$SCOOT_TEST_MSSQL2017_PORT" "$SCOOT_TEST_MSSQL2017_PASSWORD" "$SCOOT_TEST_ORACLE_HOST" "$SCOOT_TEST_ORACLE_SERVICE" "$SCOOT_TEST_ORACLE_PASSWORD" "${SCOOT_TEST_ORACLE_TCPS_PORT-}" "$SCOOT_TEST_REQUIRE_DATABASES" >"$1"' sh "$T/got"
# shellcheck disable=SC2016 # a password with a $ in it, as it is
check "the harness's variables name the dev servers" "$(cat "$T/got")" '192.0.2.1|1433|a.b*c&d|192.0.2.12|1434|e\f$g|192.0.2.3|FREEPDB1|h i||1|'
check "no value is printed, on either output" \
  "$(run sh -c 'echo "dial 192.0.2.1:1433, 192.0.2.12:1434 and 192.0.2.3"; printf "%s\n" "made-up-admin: a.b*c&d e\\f\$g h i" >&2' 2>&1)" \
  "dial target:1433, mssql:1434 and oracle
(hidden): (hidden) (hidden) (hidden)"
run sh -c 'exit 7' >/dev/null; check "the command's exit code is the script's" $? 7
DEV_SERVERS_ENV="$T/none.env" "$root/scripts/dev-servers-harness.sh" true >/dev/null 2>&1; check "a missing file is refused" $? 2
sed -i '/ORACLE_PASSWORD/d' "$T/connection.env"
run true >/dev/null 2>&1; check "a file without one of the values is refused" $? 2

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
