#!/usr/bin/env bash
# ssas-vm.sh [--file-variables] COMMAND [ARGUMENT...]
#
# Runs a command that tests against the SSAS test VM: with the VM's address
# and account, read from ~/ssas/connection.env, in the variables the live suite
# looks for (docs/maintainers/testing.md), and with both taken out of whatever
# the command prints. Read docs/agents/ssas-vm.md before using the VM.
#
# With --file-variables the command is also given the file's own variables,
# SSAS_HOST and the rest, which is how the parity harness finds the VM.
set -euo pipefail
[ $# -gt 0 ] || { sed -n '2,10p' "$0"; exit 2; }
file_variables=
if [ "$1" = --file-variables ]; then
  file_variables=1
  shift
  [ $# -gt 0 ] || { sed -n '2,10p' "$0"; exit 2; }
fi

file=$HOME/ssas/connection.env
[ -r "$file" ] || { echo "ssas-vm.sh: ~/ssas/connection.env is not there: only the dev machine can reach the VM" >&2; exit 1; }
# The file is read by the shell, before anything can be taken out of what is
# printed. A line the shell cannot read as an assignment makes it print part of
# a value, so the file is read once with nothing shown, and is not used when
# reading it printed anything.
# shellcheck disable=SC1090
if [ -n "$( (set +e; . "$file") 2>&1 | head -c 1)" ]; then
  echo "ssas-vm.sh: ~/ssas/connection.env is not a list of NAME='value' lines: quote each value. Nothing of it is shown here" >&2
  exit 1
fi
# shellcheck disable=SC1090
. "$file" >/dev/null 2>&1
for name in HOST USER PASSWORD TABULAR_PORT TABULAR_DATABASE MULTIDIMENSIONAL_INSTANCE MULTIDIMENSIONAL_DATABASE; do
  name=SSAS_$name
  [ -n "${!name:-}" ] || { echo "ssas-vm.sh: ~/ssas/connection.env does not set $name" >&2; exit 1; }
done

timeout 10 bash -c 'exec 3<>"/dev/tcp/$0/$1"' "$SSAS_HOST" "$SSAS_TABULAR_PORT" 2>/dev/null \
  || { echo "ssas-vm.sh: the VM does not answer: start it as docs/agents/ssas-vm.md says" >&2; exit 1; }

export SCOOT_TEST_SSAS_VM=1
export SCOOT_TEST_SSAS_HOST=$SSAS_HOST
export SCOOT_TEST_SSAS_USER=$SSAS_USER SCOOT_TEST_SSAS_PASSWORD=$SSAS_PASSWORD
# The VM's one account is an administrator of both servers.
export SCOOT_TEST_SSAS_ADMIN_USER=$SSAS_USER SCOOT_TEST_SSAS_ADMIN_PASSWORD=$SSAS_PASSWORD
export SCOOT_TEST_SSAS_TABULAR_PORT=$SSAS_TABULAR_PORT SCOOT_TEST_SSAS_TABULAR_DATABASE=$SSAS_TABULAR_DATABASE
# By its instance, not its port: the lookup is tested over a real network.
export SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE=$SSAS_MULTIDIMENSIONAL_INSTANCE
export SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE=$SSAS_MULTIDIMENSIONAL_DATABASE

if [ -n "$file_variables" ]; then
  # shellcheck disable=SC2163
  for name in "${!SSAS_@}"; do export "$name"; done
fi

# Every address the host's name resolves to, when it is a name: an error may
# print the address in place of the name. The longest first, so that one
# address is not taken out of the middle of another.
addresses=()
if command -v getent >/dev/null; then
  while IFS= read -r address; do
    [ -z "$address" ] || [ "$address" = "$SSAS_HOST" ] || addresses+=("$address")
  done < <(getent ahosts "$SSAS_HOST" 2>/dev/null | awk '{ print length($1), $1 }' | sort -rn | awk '!seen[$2]++ { print $2 }')
fi

# redact copies its input without what identifies or unlocks the VM. It is the
# shell's own work: a password given to another program as an argument would
# show in the process list.
redact() {
  local line address quoted=${SSAS_USER//\\/\\\\} bare=${SSAS_USER##*\\}
  # The account's name without its domain is taken out when it is long enough
  # not to be part of ordinary words.
  [ "${#bare}" -ge 5 ] && [ "$bare" != "$SSAS_USER" ] || bare=
  shopt -s nocasematch # an error may write the account in another case
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line//"$SSAS_PASSWORD"/<vm password>}
    line=${line//"$quoted"/<vm account>}
    line=${line//"$SSAS_USER"/<vm account>}
    [ -z "$bare" ] || line=${line//"$bare"/<vm user>}
    line=${line//"$SSAS_HOST"/<vm host>}
    for address in ${addresses[@]+"${addresses[@]}"}; do
      line=${line//"$address"/<vm host>}
    done
    printf '%s\n' "$line"
  done
}

status=0
"$@" 2>&1 | redact || status=${PIPESTATUS[0]}
exit "$status"
