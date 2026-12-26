#!/usr/bin/env bash
# Saves what the test databases say about themselves, for a run that failed:
# each container's log (SQL Server's has its error log), how it stands, how
# often it was restarted and whether it ran out of memory, and the machine's
# memory and disk. `make databases-logs` runs it.
#
#   scripts/databases-logs.sh DIR COMPOSE-COMMAND...
#
# It saves what it can: a container that is gone costs its own file only.
set -uo pipefail
[ $# -ge 2 ] || { sed -n '2,10p' "$0"; exit 2; }
dir=$1; shift
mkdir -p "$dir" || exit 1

{ free -m; echo; df -h; } >"$dir/machine.txt" 2>&1
"$@" ps --all >"$dir/containers.txt" 2>&1
for id in $("$@" ps --all --quiet); do
  name=$(docker inspect --format '{{.Name}}' "$id"); name=${name#/}
  docker inspect --format '{{.Name}} {{.State.Status}}, exit code {{.State.ExitCode}}, out of memory {{.State.OOMKilled}}, restarts {{.RestartCount}}, started {{.State.StartedAt}}' "$id" >>"$dir/containers.txt" 2>&1
  docker logs --timestamps "$id" >"$dir/$name.log" 2>&1
done
echo "the test databases' logs are in $dir"
