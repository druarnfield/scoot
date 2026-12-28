#!/usr/bin/env bash
# wait-any.sh NAME [NAME...]
#
# Block until one of the named implementers has something for the
# orchestrator, then say which file it is and print it:
#
#   - its report, `<name>.md`, starting `DONE #<name>` or `BLOCKED #<name>`;
#   - its request mid-task, `<name>-ready.md`, written or rewritten after this
#     script started.
#
# A report or a request that was there at the start is passed over: name only
# the implementers you are still waiting on. NAME is a ticket number or the
# name work without a ticket was launched under.
#
# Environment: AGENT_STATE (required), SCOOT_REPO, WAIT_SECONDS (default
# 14400).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
[ $# -ge 1 ] || { sed -n '2,16p' "$0"; exit 2; }
start=$(date +%s)
end=$((SECONDS + ${WAIT_SECONDS:-14400}))
declare -A had
for n in "$@"; do
  n=${n#t}
  f=$(report_file "$n")
  if [ -f "$f" ]; then had[$n]=1; fi
done
while :; do
  for n in "$@"; do
    n=${n#t}
    f=$(report_file "$n")
    r=${f%.md}-ready.md
    if [ -z "${had[$n]:-}" ] && [ -f "$f" ] && grep -Eq "^(DONE|BLOCKED) #$n\$" < <(head -1 "$f"); then
      echo "REPORT $f"
      cat "$f"
      exit 0
    fi
    if [ -f "$r" ] && [ "$(stat -c %Y "$r")" -ge "$start" ]; then
      echo "READY $r"
      cat "$r"
      exit 0
    fi
  done
  [ $SECONDS -lt $end ] || { echo "timed out waiting for: $*" >&2; exit 1; }
  sleep 30
done
