#!/usr/bin/env bash
# wait.sh TICKET [TIMEOUT_SECONDS]
#
# Block until the implementer's report file exists and its first line is
# `DONE #<n>` or `BLOCKED #<n>`, then print the report. The file is the
# signal: an agent goes idle while its own background job runs, and terminal
# output is not a record.
#
# Environment: AGENT_STATE (required), SCOOT_REPO.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
[ $# -ge 1 ] || { sed -n '2,10p' "$0"; exit 2; }
n=${1#t} timeout=${2:-14400}
f=$(report_file "$n")
end=$((SECONDS + timeout))
until [ -f "$f" ] && grep -Eq "^(DONE|BLOCKED) #$n\$" < <(head -1 "$f"); do
  [ $SECONDS -lt $end ] || { echo "timed out waiting for $f" >&2; exit 1; }
  sleep 30
done
cat "$f"
