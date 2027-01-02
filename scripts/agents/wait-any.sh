#!/usr/bin/env bash
# wait-any.sh [--or COMMAND] NAME [NAME...]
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
# With --or COMMAND it returns too when that command exits 0, and prints
# `COMMAND <command>` and what the command wrote to standard output. COMMAND is
# run by `bash -c` and left running; one that exits with a failure is started
# again at the next look, so it may be a wait of its own or a single check.
# Whatever it started is stopped when this script ends. A command that bash
# cannot run (exit 126 or 127) ends the script with exit 2.
#
# Environment: AGENT_STATE (required), SCOOT_REPO, WAIT_SECONDS (default
# 14400).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
usage() { sed -n '2,/^# 14400)/p' "$0"; exit 2; }
command="" names=()
while [ $# -gt 0 ]; do
  if [ "$1" = --or ]; then
    [ -z "$command" ] && [ -n "${2:-}" ] || usage
    command=$2
    shift 2
  else
    names+=("$1")
    shift
  fi
done
[ ${#names[@]} -ge 1 ] || usage
set -- "${names[@]}"
start=$(date +%s)
end=$((SECONDS + ${WAIT_SECONDS:-14400}))
for n in "$@"; do
  r=$(report_file "${n#t}"); r=${r%.md}-ready.md
  if [ -f "$r" ] && [ "$(stat -c %Y "$r")" -lt "$start" ]; then
    echo "passed over, there before this wait: $r" >&2
  fi
done

pid="" nap="" out=""
# The command runs in a session of its own, so that all it started can be
# stopped: a child left behind would hold the caller's pipe open.
stop() {
  [ -z "$pid" ] || pkill -s "$pid" 2>/dev/null || true
  [ -z "$nap" ] || kill "$nap" 2>/dev/null || true
  [ -z "$out" ] || rm -f "$out"
}
trap stop EXIT
[ -z "$command" ] || out=$(mktemp)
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
  sleep 30 &
  nap=$!
  if [ -n "$command" ]; then
    if [ -z "$pid" ]; then
      setsid bash -c "$command" </dev/null >"$out" &
      pid=$!
    fi
    # Whichever ends first: the command, or the time until the next look.
    rc=0
    wait -n -p ended "$pid" "$nap" || rc=$?
    if [ "${ended:-}" = "$pid" ]; then
      case $rc in
        0)
          echo "COMMAND $command"
          cat "$out"
          exit 0
          ;;
        126 | 127)
          echo "the command cannot be run (exit $rc): $command" >&2
          exit 2
          ;;
      esac
      # What a failed run left behind goes before the next one.
      pkill -s "$pid" 2>/dev/null || true
      pid=""
    else
      nap=""
    fi
  fi
  [ -z "$nap" ] || wait "$nap"
  nap=""
done
