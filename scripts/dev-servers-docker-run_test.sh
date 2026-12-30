#!/usr/bin/env bash
# Tests scripts/dev-servers-docker-run.sh with a made-up connection file and a
# stand-in for docker: the container is given the variables the how-to pages
# name, docker's end is the script's, and no made-up address, login or password
# reaches what is printed, a command line that ps shows, or a file.
# Needs no server and no docker. Run: scripts/dev-servers-docker-run_test.sh
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION GOT WANT
  if [ "$2" = "$3" ]; then echo "ok   $1"; else printf 'FAIL %s\n got: %s\nwant: %s\n' "$1" "$2" "$3"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/home/dev-servers" "$T/bin" "$T/tmp" "$T/work" "$T/witness"

# One address starts another, two servers share a login that is a short word,
# and the passwords hold what a shell or a pattern would read as its own.
cat >"$T/home/dev-servers/connection.env" <<'E'
SCOOT_DEV_SSH_USER=cold-read-admin
SCOOT_DEV_TARGET_HOST=198.51.100.1
SCOOT_DEV_TARGET_PORT=1433
SCOOT_DEV_TARGET_USER=sa
SCOOT_DEV_TARGET_PASSWORD='p.q*r&s'
SCOOT_DEV_MSSQL_HOST=198.51.100.12
SCOOT_DEV_MSSQL_PORT=1433
SCOOT_DEV_MSSQL_USER=sa
SCOOT_DEV_MSSQL_PASSWORD='t\u$v'
SCOOT_DEV_ORACLE_HOST=198.51.100.3
SCOOT_DEV_ORACLE_PORT=1521
SCOOT_DEV_ORACLE_SERVICE_NAME=FREEPDB1
SCOOT_DEV_ORACLE_USER=reader_login
SCOOT_DEV_ORACLE_PASSWORD='w x'
E
# What is searched for on command lines and in files. The login `sa` is left
# out of it: it is part of a thousand ordinary words, and is tested as a word
# in what is printed.
cat >"$T/witness/values" <<'E'
198.51.100.
cold-read-admin
reader_login
p.q*r&s
t\u$v
w x
E

# The stand-in for docker. It keeps its arguments, the command lines ps shows
# while it runs, and the page's variables as it has them, in $T/witness. What
# it prints it takes from its own environment, so that this test puts no value
# on a command line. Its last argument says what it does.
cat >"$T/bin/docker" <<'E'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$T/witness/calls"
ps -eo args >>"$T/witness/ps"
printf '%s|' "$WAREHOUSE_HOST" "$WAREHOUSE_USER" "$WAREHOUSE_PASSWORD" \
  "$AW_SQLSERVER_HOST" "$AW_SQLSERVER_USER" "$AW_SQLSERVER_PASSWORD" \
  "$AW_ORACLE_HOST" "$AW_ORACLE_USER" "$AW_ORACLE_PASSWORD" >"$T/witness/got"
for last; do :; done
case $last in
  doctor)
    echo "dial $WAREHOUSE_HOST:1433, $AW_SQLSERVER_HOST:1433 and $AW_ORACLE_HOST"
    echo "login failed for $WAREHOUSE_USER, for '$AW_SQLSERVER_USER' and for $AW_ORACLE_USER@$AW_ORACLE_HOST" >&2
    echo "passwords $WAREHOUSE_PASSWORD $AW_SQLSERVER_PASSWORD $AW_ORACLE_PASSWORD" >&2
    echo "a message says a thing, sa_2 too"
    printf 'no newline ends %s' "$WAREHOUSE_HOST" ;;
  env) env ;;
  cat) cat ;;
  fail) exit 7 ;;
esac
E
chmod +x "$T/bin/docker"
export T
home=$T/home
run() { (cd "$T/work" && HOME="$home" TMPDIR="$T/tmp" PATH="$T/bin:$PATH" "$root/scripts/dev-servers-docker-run.sh" "$@"); }

out=$(run --rm -v /srv/adventure_works:/project:ro scoot:made-up doctor 2>&1)
# shellcheck disable=SC2016 # a password with a $ in it, as it is
check "the container has the variables the how-to pages name" "$(cat "$T/witness/got")" \
  '198.51.100.1|sa|p.q*r&s|198.51.100.12|sa|t\u$v|198.51.100.3|reader_login|w x|'
check "docker is given each variable by its name, and then the reader's own arguments" "$(cat "$T/witness/calls")" \
  "docker run -e WAREHOUSE_HOST -e WAREHOUSE_USER -e WAREHOUSE_PASSWORD -e AW_SQLSERVER_HOST -e AW_SQLSERVER_USER -e AW_SQLSERVER_PASSWORD -e AW_ORACLE_HOST -e AW_ORACLE_USER -e AW_ORACLE_PASSWORD --rm -v /srv/adventure_works:/project:ro scoot:made-up doctor"
check "an address reads as the server's name, a password as (hidden) and a login as (login) where it is a word" "$out" \
  "dial target:1433, mssql:1433 and oracle
login failed for (login), for '(login)' and for (login)@oracle
passwords (hidden) (hidden) (hidden)
a message says a thing, sa_2 too
no newline ends target"
check "nothing is left for standard error, where it would not be changed" \
  "$(run scoot:made-up doctor 2>&1 >/dev/null)" ""

out=$(run scoot:made-up env)
check "a command that prints its whole environment prints no value" "$(printf '%s\n' "$out" | grep -c -F -f "$T/witness/values")" 0
check "and shows the page's variables set" "$(printf '%s\n' "$out" | grep -E '^(WAREHOUSE|AW_)' | sort)" \
  "AW_ORACLE_HOST=oracle
AW_ORACLE_PASSWORD=(hidden)
AW_ORACLE_USER=(login)
AW_SQLSERVER_HOST=mssql
AW_SQLSERVER_PASSWORD=(hidden)
AW_SQLSERVER_USER=(login)
WAREHOUSE_HOST=target
WAREHOUSE_PASSWORD=(hidden)
WAREHOUSE_USER=(login)"
check "docker has none of the connection file's own names" "$(printf '%s\n' "$out" | grep -c '^SCOOT_DEV_')" 0

check "standard input is docker's" "$(echo "sent to 198.51.100.12" | run -i scoot:made-up cat)" "sent to mssql"
check "the connection file itself, printed whole, comes out with no value, the SSH account's among them" \
  "$(run -i scoot:made-up cat <"$T/home/dev-servers/connection.env" | grep -c -F -f "$T/witness/values")" 0
run scoot:made-up fail >/dev/null 2>&1; check "docker's exit code is the script's" $? 7

check "no value is on a command line that ps shows while docker runs" "$(grep -c -F -f "$T/witness/values" "$T/witness/ps")" 0
check "nor among docker's arguments" "$(grep -c -F -f "$T/witness/values" "$T/witness/calls")" 0
# But for the test's own: the made-up connection file and what the stand-in saw.
check "no file holds a value" \
  "$(find "$T" -type f ! -path "$T/home/dev-servers/connection.env" ! -path "$T/witness/*" -exec grep -l -F -f "$T/witness/values" {} +)" ""

run >/dev/null 2>&1; check "no argument is a usage error" $? 2
calls=$(wc -l <"$T/witness/calls")
home=$T/nobody
out=$(run scoot:made-up doctor 2>&1); check "a missing file is refused" $? 2
check "in these words" "$out" "no $T/nobody/dev-servers/connection.env: the owner builds the servers and writes it"
cp "$T/home/dev-servers/connection.env" "$T/witness/other.env"
check "DEV_SERVERS_ENV names another file" "$(DEV_SERVERS_ENV="$T/witness/other.env" run scoot:made-up doctor 2>&1 | head -1)" \
  "dial target:1433, mssql:1433 and oracle"
calls=$((calls+1))
home=$T/home
sed -i '/ORACLE_USER/d' "$T/home/dev-servers/connection.env"
out=$(run scoot:made-up doctor 2>&1); check "a file without one of the values is refused" $? 2
check "naming it" "$out" "$T/home/dev-servers/connection.env does not set SCOOT_DEV_ORACLE_USER"
check "and docker is not run for either" "$(wc -l <"$T/witness/calls")" "$calls"

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
