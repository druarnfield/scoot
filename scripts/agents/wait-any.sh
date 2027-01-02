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
# A report that is there at the start is returned at once: name only the
# implementers you are still waiting on. A request that is there at the start
# is passed over, since its file stays after you have answered it, and the
# script says so on standard error. NAME is a ticket number or the
# name work without a ticket was launched under.
#
# Environment: AGENT_STATE (required), SCOOT_REPO, WAIT_SECONDS (default
# 14400).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
[ $# -ge 1 ] || { sed -n '2,18p' "$0"; exit 2; }
start=$(date +%s)
end=$((SECONDS + ${WAIT_SECONDS:-14400}))
for n in "$@"; do
  r=$(report_file "${n#t}"); r=${r%.md}-ready.md
  if [ -f "$r" ] && [ "$(stat -c %Y "$r")" -lt "$start" ]; then
    echo "passed over, there before this wait: $r" >&2
  fi
done
while :; do
  for n in "$@"; do
    n=${n#t}
    f=$(report_file "$n")
    r=${f%.md}-ready.md
    if [ -f "$f" ] && grep -Eq "^(DONE|BLOCKED) #$n\$" < <(head -1 "$f"); then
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
