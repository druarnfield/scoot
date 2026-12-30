#!/usr/bin/env bash
# Runs a command, such as `go test`, with the test harness's variables naming
# the dev servers (docs/agents/dev-servers.md): the target as the harness's SQL
# Server 2019, the SQL Server source as its 2017 and Oracle as its Oracle. In
# what the command prints, an address reads as the server's name and a password
# as (hidden), so that a log can be kept. To run SQL on one of the servers, use
# scripts/dev-servers-sql.sh.
#
#   scripts/dev-servers-harness.sh COMMAND [ARGUMENT...]
#
# It reads ~/dev-servers/connection.env itself, or the file DEV_SERVERS_ENV
# names. The servers must be running: starting one needs the owner's yes.
set -uo pipefail
# shellcheck source=dev-servers-hide.sh
. "$(dirname "${BASH_SOURCE[0]}")/dev-servers-hide.sh"
[ $# -ge 1 ] || { sed -n '2,12p' "$0"; exit 2; }
file=${DEV_SERVERS_ENV:-$HOME/dev-servers/connection.env}
[ -r "$file" ] || { echo "no $file: the owner builds the servers and writes it" >&2; exit 2; }
unset "${!SCOOT_DEV_@}" "${!SCOOT_TEST_@}"
set -a
# shellcheck disable=SC1090 # the file is the owner's, outside the repository
. "$file"
missing=
for name in {TARGET,MSSQL,ORACLE}_{HOST,PORT,USER,PASSWORD} ORACLE_SERVICE_NAME; do
  name=SCOOT_DEV_$name
  [ -n "${!name-}" ] || missing="$missing $name"
done
[ -z "$missing" ] || { echo "$file does not set$missing" >&2; exit 2; }

SCOOT_TEST_REQUIRE_DATABASES=1
SCOOT_TEST_MSSQL_HOST=$SCOOT_DEV_TARGET_HOST SCOOT_TEST_MSSQL_PORT=$SCOOT_DEV_TARGET_PORT
SCOOT_TEST_MSSQL_USER=$SCOOT_DEV_TARGET_USER SCOOT_TEST_MSSQL_PASSWORD=$SCOOT_DEV_TARGET_PASSWORD
SCOOT_TEST_MSSQL2017_HOST=$SCOOT_DEV_MSSQL_HOST SCOOT_TEST_MSSQL2017_PORT=$SCOOT_DEV_MSSQL_PORT
SCOOT_TEST_MSSQL2017_USER=$SCOOT_DEV_MSSQL_USER SCOOT_TEST_MSSQL2017_PASSWORD=$SCOOT_DEV_MSSQL_PASSWORD
SCOOT_TEST_ORACLE_HOST=$SCOOT_DEV_ORACLE_HOST SCOOT_TEST_ORACLE_PORT=$SCOOT_DEV_ORACLE_PORT
SCOOT_TEST_ORACLE_USER=$SCOOT_DEV_ORACLE_USER SCOOT_TEST_ORACLE_PASSWORD=$SCOOT_DEV_ORACLE_PASSWORD
SCOOT_TEST_ORACLE_SERVICE=$SCOOT_DEV_ORACLE_SERVICE_NAME
set +a

"$@" 2>&1 | hide
exit "${PIPESTATUS[0]}"
