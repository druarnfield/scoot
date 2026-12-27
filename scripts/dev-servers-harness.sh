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

# Reads the values from its environment, so that no process has one among its
# arguments. The longest goes first: one address can start another. An
# interrupt is for the command, whose last words are still to be printed.
hide() {
  trap '' INT TERM
  exec awk '
    function hides(name, as) { if (ENVIRON[name] != "") { value[++n] = ENVIRON[name]; word[n] = as } }
    BEGIN {
      hides("SCOOT_DEV_TARGET_HOST", "target"); hides("SCOOT_DEV_MSSQL_HOST", "mssql"); hides("SCOOT_DEV_ORACLE_HOST", "oracle")
      hides("SCOOT_DEV_TARGET_PASSWORD", "(hidden)"); hides("SCOOT_DEV_MSSQL_PASSWORD", "(hidden)")
      hides("SCOOT_DEV_ORACLE_PASSWORD", "(hidden)"); hides("SCOOT_DEV_SSH_USER", "(hidden)")
      for (i = 1; i <= n; i++) for (j = i + 1; j <= n; j++) if (length(value[j]) > length(value[i])) {
        t = value[i]; value[i] = value[j]; value[j] = t; t = word[i]; word[i] = word[j]; word[j] = t
      }
    }
    {
      line = $0
      for (i = 1; i <= n; i++) {
        done = ""
        while (at = index(line, value[i])) { done = done substr(line, 1, at - 1) word[i]; line = substr(line, at + length(value[i])) }
        line = done line
      }
      print line; fflush()
    }'
}
"$@" 2>&1 | hide
exit "${PIPESTATUS[0]}"
