#!/usr/bin/env bash
# Runs `docker run` with the variables the how-to pages name set in the
# container from the dev servers (docs/agents/dev-servers.md): WAREHOUSE_HOST,
# _USER and _PASSWORD from the target, AW_SQLSERVER_* from the SQL Server
# source and AW_ORACLE_* from Oracle. In what the container prints, an address
# reads as the server's name, a password as (hidden) and a login as (login)
# wherever it stands as a word, so that a transcript can be kept. It is the
# wrapper a cold reader is given (docs/maintainers/the-cold-read.md).
#
#   scripts/dev-servers-docker-run.sh ARGUMENT-OF-DOCKER-RUN...
#   scripts/dev-servers-docker-run.sh --rm -v "$PWD":/project:ro IMAGE doctor
#
# It reads ~/dev-servers/connection.env itself, or the file DEV_SERVERS_ENV
# names, and needs no other file of the repository: a copy of it works from
# any folder. The servers must be running: starting one needs the owner's yes.
# A value is hidden as it stands in the file. One that a command prints in
# another form, encoded or a letter to a line, is not.
set -uo pipefail
[ $# -ge 1 ] || { sed -n '2,17p' "$0"; exit 2; }
file=${DEV_SERVERS_ENV:-$HOME/dev-servers/connection.env}
[ -r "$file" ] || { echo "no $file: the owner builds the servers and writes it" >&2; exit 2; }
unset "${!SCOOT_DEV_@}"
set -a
# shellcheck disable=SC1090 # the file is the owner's, outside the repository
. "$file"
missing=
for name in {TARGET,MSSQL,ORACLE}_{HOST,USER,PASSWORD}; do
  name=SCOOT_DEV_$name
  [ -n "${!name-}" ] || missing="$missing $name"
done
[ -z "$missing" ] || { echo "$file does not set$missing" >&2; exit 2; }

WAREHOUSE_HOST=$SCOOT_DEV_TARGET_HOST WAREHOUSE_USER=$SCOOT_DEV_TARGET_USER WAREHOUSE_PASSWORD=$SCOOT_DEV_TARGET_PASSWORD
AW_SQLSERVER_HOST=$SCOOT_DEV_MSSQL_HOST AW_SQLSERVER_USER=$SCOOT_DEV_MSSQL_USER AW_SQLSERVER_PASSWORD=$SCOOT_DEV_MSSQL_PASSWORD
AW_ORACLE_HOST=$SCOOT_DEV_ORACLE_HOST AW_ORACLE_USER=$SCOOT_DEV_ORACLE_USER AW_ORACLE_PASSWORD=$SCOOT_DEV_ORACLE_PASSWORD
set +a

# docker takes each value from its environment by the variable's name, so that
# none is among its arguments, and is not given the file's own names.
container() {
  unset "${!SCOOT_DEV_@}"
  exec docker run \
    -e WAREHOUSE_HOST -e WAREHOUSE_USER -e WAREHOUSE_PASSWORD \
    -e AW_SQLSERVER_HOST -e AW_SQLSERVER_USER -e AW_SQLSERVER_PASSWORD \
    -e AW_ORACLE_HOST -e AW_ORACLE_USER -e AW_ORACLE_PASSWORD "$@"
}

# Reads the values from its environment, so that no process has one among its
# arguments. Addresses and passwords go first, the longest first: one address
# can start another. A login goes last and only as a word, since `sa` is part
# of many. An interrupt is for the command, whose last words are still to be
# printed.
hide() {
  trap '' INT TERM
  exec awk '
    function hides(name, as) { if (ENVIRON[name] != "") { value[++n] = ENVIRON[name]; word[n] = as } }
    function login(name) { if (ENVIRON[name] != "") logins[++m] = ENVIRON[name] }
    function inword(c) { return c ~ /[A-Za-z0-9_]/ }
    BEGIN {
      hides("SCOOT_DEV_TARGET_HOST", "target"); hides("SCOOT_DEV_MSSQL_HOST", "mssql"); hides("SCOOT_DEV_ORACLE_HOST", "oracle")
      hides("SCOOT_DEV_TARGET_PASSWORD", "(hidden)"); hides("SCOOT_DEV_MSSQL_PASSWORD", "(hidden)")
      hides("SCOOT_DEV_ORACLE_PASSWORD", "(hidden)"); hides("SCOOT_DEV_SSH_USER", "(hidden)")
      for (i = 1; i <= n; i++) for (j = i + 1; j <= n; j++) if (length(value[j]) > length(value[i])) {
        t = value[i]; value[i] = value[j]; value[j] = t; t = word[i]; word[i] = word[j]; word[j] = t
      }
      login("SCOOT_DEV_TARGET_USER"); login("SCOOT_DEV_MSSQL_USER"); login("SCOOT_DEV_ORACLE_USER")
    }
    {
      line = $0
      for (i = 1; i <= n; i++) {
        done = ""
        while (at = index(line, value[i])) { done = done substr(line, 1, at - 1) word[i]; line = substr(line, at + length(value[i])) }
        line = done line
      }
      for (i = 1; i <= m; i++) {
        done = ""; size = length(logins[i])
        while (at = index(line, logins[i])) {
          before = at > 1 ? substr(line, at - 1, 1) : (done == "" ? "" : substr(done, length(done), 1))
          if (inword(before) || inword(substr(line, at + size, 1))) { done = done substr(line, 1, at); line = substr(line, at + 1) }
          else { done = done substr(line, 1, at - 1) "(login)"; line = substr(line, at + size) }
        }
        line = done line
      }
      print line; fflush()
    }'
}
container "$@" 2>&1 | hide
exit "${PIPESTATUS[0]}"
