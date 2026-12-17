#!/usr/bin/env bash
# Shared helpers for this spike. Use: source spikes/parallel-writes/env.sh
#
# Nothing about the servers lives in this repository. Set these before sourcing:
#
#   SPIKE_DUCKDB            path to a DuckDB 2.0.x CLI
#   SPIKE_MSSQL_HOST        SQL Server host
#   SPIKE_MSSQL_PORT        SQL Server port
#   SPIKE_MSSQL_DB          database that holds the scoot_spike schema
#   SPIKE_MSSQL_USER        login
#   SPIKE_MSSQL_PASSWORD    password
#   SPIKE_MSSQL_CONTAINER   docker container running SQL Server (for sqlcmd)
#
# Optional, for the Oracle case only:
#
#   SPIKE_ORA_HOST SPIKE_ORA_PORT SPIKE_ORA_SERVICE SPIKE_ORA_USER SPIKE_ORA_PASSWORD

for v in SPIKE_DUCKDB SPIKE_MSSQL_HOST SPIKE_MSSQL_PORT SPIKE_MSSQL_DB SPIKE_MSSQL_USER \
         SPIKE_MSSQL_PASSWORD SPIKE_MSSQL_CONTAINER; do
  [ -n "${!v:-}" ] || { echo "env.sh: $v is not set" >&2; return 1 2>/dev/null || exit 1; }
done

SPIKE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export SPIKE_DIR
export SPIKE_DATA="${SPIKE_DATA:-$SPIKE_DIR/out/spike.duckdb}"
mkdir -p "$SPIKE_DIR/out"

# Escape a value for use inside a single-quoted SQL string.
_sq() { printf '%s' "$1" | sed "s/'/''/g"; }

_ms_sql() {
  cat <<SQL
LOAD mssql;
CREATE OR REPLACE SECRET ms_secret (
  TYPE mssql, host '${SPIKE_MSSQL_HOST}', port ${SPIKE_MSSQL_PORT}, database '${SPIKE_MSSQL_DB}',
  user '${SPIKE_MSSQL_USER}', password '$(_sq "$SPIKE_MSSQL_PASSWORD")', trust_server_certificate true);
ATTACH '' AS ms (TYPE mssql, SECRET ms_secret);
SET mssql_query_timeout = 0;
SET mssql_exec_invalidate_cache = true;
SQL
}

_ora_sql() {
  cat <<SQL
LOAD oracle_scanner;
CREATE OR REPLACE SECRET ora (
  TYPE oracle, HOST '${SPIKE_ORA_HOST}', PORT ${SPIKE_ORA_PORT}, SERVICE_NAME '${SPIKE_ORA_SERVICE}',
  USER '${SPIKE_ORA_USER}', PASSWORD '$(_sq "$SPIKE_ORA_PASSWORD")');
ATTACH 'ora' AS o (TYPE oracle_scanner);
SQL
}

# -no-agent: the CLI switches to an agent output mode when AI_AGENT is set; keep plain output.
ddb()     { "$SPIKE_DUCKDB" -no-agent "$@"; }
ddb_ms()  { "$SPIKE_DUCKDB" -no-agent -init <(_ms_sql) "$@"; }
ddb_all() { "$SPIKE_DUCKDB" -no-agent -init <(_ms_sql; _ora_sql) "$@"; }

# sqlcmd inside the SQL Server container. SQL is read from stdin. The password is passed
# through the environment, so it never appears on a command line.
mssql_q() {
  docker exec -i -e SQLCMDPASSWORD="$SPIKE_MSSQL_PASSWORD" "$SPIKE_MSSQL_CONTAINER" \
    /opt/mssql-tools18/bin/sqlcmd -C -S localhost -U "$SPIKE_MSSQL_USER" -d "$SPIKE_MSSQL_DB" \
    -h -1 -W -b "$@"
}
