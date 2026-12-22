#!/usr/bin/env bash
# verdict.sh COMMAND...
#
# Runs the command, which is the harness under `go test -v`, and prints pass,
# fail or skip for each of its tests and nothing else: no name, value, count
# or message of a server. This is the output to keep of a run by hand against
# a server that is not one of compose.yaml's.
set -uo pipefail
"$@" 2>&1 | sed -nE 's/^ *--- (PASS|FAIL|SKIP): (Test[A-Za-z0-9_/]*).*/\1 \2/p'
status=${PIPESTATUS[0]}
[ "$status" -eq 0 ] && echo pass || echo fail
exit "$status"
