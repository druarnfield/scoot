#!/usr/bin/env bash
# Saves what the test databases say about themselves, for a run that failed:
# each container's log (SQL Server's has its error log), how it stands, how
# often it was restarted and whether it ran out of memory, the machine's
# memory and disk, and for each SQL Server the deadlocks it has met, as it
# recorded them itself: who held what, and the statements. `make
# databases-logs` runs it.
#
#   scripts/databases-logs.sh DIR COMPOSE-COMMAND...
#
# It saves what it can: a container that is gone costs its own file only.
set -uo pipefail
[ $# -ge 2 ] || { sed -n '2,10p' "$0"; exit 2; }
dir=$1; shift
mkdir -p "$dir" || exit 1

# deadlocks CONTAINER FILE: the deadlock reports of a SQL Server, from the
# session system_health that every instance keeps. Error 1205 names only the
# victim; this names both sides. No file for a container that is not a SQL
# Server or has met none.
deadlocks() {
  docker exec "$1" sh -c '
    for sqlcmd in "/opt/mssql-tools18/bin/sqlcmd -C" /opt/mssql-tools/bin/sqlcmd; do
      [ -x "${sqlcmd%% *}" ] || continue
      exec $sqlcmd -S localhost -U sa -P "$MSSQL_SA_PASSWORD" -b -y 0 -Q "SET NOCOUNT ON;
        SELECT event_data FROM sys.fn_xe_file_target_read_file(N'"'"'system_health*.xel'"'"', NULL, NULL, NULL)
        WHERE object_name = N'"'"'xml_deadlock_report'"'"'"
    done; exit 1' >"$2" 2>/dev/null
  [ -s "$2" ] || rm -f "$2"
}

{ free -m; echo; df -h; } >"$dir/machine.txt" 2>&1
"$@" ps --all >"$dir/containers.txt" 2>&1
for id in $("$@" ps --all --quiet); do
  name=$(docker inspect --format '{{.Name}}' "$id"); name=${name#/}
  docker inspect --format '{{.Name}} {{.State.Status}}, exit code {{.State.ExitCode}}, out of memory {{.State.OOMKilled}}, restarts {{.RestartCount}}, started {{.State.StartedAt}}' "$id" >>"$dir/containers.txt" 2>&1
  docker logs --timestamps "$id" >"$dir/$name.log" 2>&1
  deadlocks "$id" "$dir/$name-deadlocks.xml"
done
echo "the test databases' logs are in $dir"
