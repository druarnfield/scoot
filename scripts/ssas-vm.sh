#!/usr/bin/env bash
# ssas-vm.sh COMMAND [ARGUMENT...]
#
# Runs a command that tests against the SSAS test VM: with the VM's address
# and account, read from ~/ssas/connection.env, in the variables the live suite
# looks for (docs/maintainers/testing.md), and with both taken out of whatever
# the command prints. Read docs/agents/ssas-vm.md before using the VM.
set -euo pipefail
[ $# -gt 0 ] || { sed -n '2,7p' "$0"; exit 2; }

file=$HOME/ssas/connection.env
[ -r "$file" ] || { echo "ssas-vm.sh: ~/ssas/connection.env is not there: only the dev machine can reach the VM" >&2; exit 1; }
# shellcheck disable=SC1090
. "$file"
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

# redact copies its input without what identifies or unlocks the VM. It is the
# shell's own work: a password given to another program as an argument would
# show in the process list.
redact() {
  local line quoted=${SSAS_USER//\\/\\\\}
  shopt -s nocasematch # an error may write the account in another case
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line//"$SSAS_PASSWORD"/<vm password>}
    line=${line//"$quoted"/<vm account>}
    line=${line//"$SSAS_USER"/<vm account>}
    line=${line//"$SSAS_HOST"/<vm host>}
    printf '%s\n' "$line"
  done
}

status=0
"$@" 2>&1 | redact || status=${PIPESTATUS[0]}
exit "$status"
