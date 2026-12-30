#!/usr/bin/env bash
# Runs SQL on one of the dev servers (docs/agents/dev-servers.md) with its
# administrator, reading the address and the password from
# ~/dev-servers/connection.env itself: no value from that file is on a command
# line or in the environment of the calling shell. In what is printed, an
# address reads as the server's name and a password or the SSH user as (hidden).
# To run the test harness against the servers, use scripts/dev-servers-harness.sh.
#
#   scripts/dev-servers-sql.sh target|mssql [-d DATABASE] <<'SQL' ... SQL
#   scripts/dev-servers-sql.sh oracle <<'SQL' ... SQL
#
# The statements come on standard input. SQL Server runs them with sqlcmd from
# the image the test databases use, and stops at the first error; Oracle runs
# them with sqlplus from its image, in FREEPDB1, so end each with `;` or `/`.
# The server must be running: starting one needs the owner's yes.
set -euo pipefail
# shellcheck source=dev-servers-hide.sh
. "$(dirname "${BASH_SOURCE[0]}")/dev-servers-hide.sh"
[ $# -ge 1 ] || { sed -n '2,15p' "$0"; exit 2; }
server=$1; shift
env_file="$HOME/dev-servers/connection.env"
[ -f "$env_file" ] || { echo "no ~/dev-servers/connection.env: the owner builds the servers and writes it" >&2; exit 2; }
set -a
# shellcheck source=/dev/null  # the file is the owner's, outside the repository
. "$env_file"
set +a

case $server in
  target|mssql)
    prefix=SCOOT_DEV_$(tr '[:lower:]' '[:upper:]' <<<"$server")
    host=${prefix}_HOST port=${prefix}_PORT user=${prefix}_USER password=${prefix}_PASSWORD
    # sqlcmd reads these three itself.
    export SQLCMDSERVER="${!host},${!port}" SQLCMDUSER="${!user}" SQLCMDPASSWORD="${!password}"
    hidden docker run --rm -i --env SQLCMDSERVER --env SQLCMDUSER --env SQLCMDPASSWORD \
      mcr.microsoft.com/mssql/server:2019-latest \
     /opt/mssql-tools18/bin/sqlcmd -C -b "$@"
    ;;
  oracle)
    # The connect line goes in on standard input, before the statements.
    { printf 'whenever sqlerror exit failure\nconnect %s/"%s"@//%s:%s/FREEPDB1\n' \
        "$SCOOT_DEV_ORACLE_USER" "$SCOOT_DEV_ORACLE_PASSWORD" "$SCOOT_DEV_ORACLE_HOST" "$SCOOT_DEV_ORACLE_PORT"
      cat; printf '\nexit\n'; } |
      hidden docker run --rm -i container-registry.oracle.com/database/free:latest sqlplus -S /nolog
    ;;
  *) sed -n '2,15p' "$0"; exit 2 ;;
esac
