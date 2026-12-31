#!/bin/sh
# Writes ~/airflow/airflow.env and ~/airflow/passwords.json, which compose.yaml
# reads. Run it on the dev machine before the first ./up.sh, and again after
# the dev servers are rebuilt: it prints no value.
#
# Airflow's own secrets are made once and kept across runs. The Connections
# for the dev servers are taken anew each time from
# ~/dev-servers/connection.env, and left out if that file is not there, so
# Airflow can be started before the servers exist.
set -eu
cd "$(dirname "$0")"

dir=$HOME/airflow
out=$dir/airflow.env
mkdir -p "$dir"
chmod 700 "$dir"
umask 077

# kept NAME COMMAND...: NAME's value in the existing file, else COMMAND's output.
kept() {
	name=$1
	shift
	if [ -f "$out" ] && value=$(sed -n "s/^$name=//p" "$out" | tail -n 1) && [ -n "$value" ]; then
		printf '%s' "$value"
	else
		"$@"
	fi
}
hex() { openssl rand -hex 32; }
fernet() { python3 -c 'import base64, os; print(base64.urlsafe_b64encode(os.urandom(32)).decode())'; }

[ -f "$dir/passwords.json" ] || printf '{"admin": "%s"}\n' "$(openssl rand -hex 16)" >"$dir/passwords.json"

{
	echo "# Written by infra/airflow/write-env.sh. Run it again after the dev servers are rebuilt."
	echo "AIRFLOW_UID=$(id -u)"
	echo "DOCKER_GID=$(getent group docker | cut -d: -f3)"
	echo "AIRFLOW_PORT=$(kept AIRFLOW_PORT echo 8080)"
	echo "AIRFLOW_POSTGRES_PASSWORD=$(kept AIRFLOW_POSTGRES_PASSWORD hex)"
	echo "AIRFLOW__CORE__FERNET_KEY=$(kept AIRFLOW__CORE__FERNET_KEY fernet)"
	echo "AIRFLOW__API__SECRET_KEY=$(kept AIRFLOW__API__SECRET_KEY hex)"
	echo "AIRFLOW__API_AUTH__JWT_SECRET=$(kept AIRFLOW__API_AUTH__JWT_SECRET hex)"
	echo "SCOOT_IMAGE=$(kept SCOOT_IMAGE echo scoot:dev-servers)"
	echo "SCOOT_PROJECT_DIR=$(pwd)/project"
	echo "SCOOT_ADVENTURE_WORKS_IMAGE=$(kept SCOOT_ADVENTURE_WORKS_IMAGE echo scoot:0.3.1-dev-servers)"
	echo "SCOOT_ADVENTURE_WORKS_PROJECT_DIR=$(pwd)/adventure-works"
} >"$out.new"

servers=$HOME/dev-servers/connection.env
if [ -f "$servers" ]; then
	# shellcheck source=/dev/null  # the file is the owner's, outside the repository
	. "$servers"
	conn() {
		jq -cn --arg host "$2" --arg login "$3" --arg password "$4" --argjson port "$5" \
			'{conn_type: "generic", host: $host, login: $login, password: $password, port: $port}' |
			sed "s/^/AIRFLOW_CONN_$1='/; s/\$/'/"
	}
	{
		conn SCOOT_DEV_TARGET "$SCOOT_DEV_TARGET_HOST" "$SCOOT_DEV_TARGET_USER" "$SCOOT_DEV_TARGET_PASSWORD" "$SCOOT_DEV_TARGET_PORT"
		conn SCOOT_DEV_MSSQL "$SCOOT_DEV_MSSQL_HOST" "$SCOOT_DEV_MSSQL_USER" "$SCOOT_DEV_MSSQL_PASSWORD" "$SCOOT_DEV_MSSQL_PORT"
		conn SCOOT_DEV_ORACLE "$SCOOT_DEV_ORACLE_HOST" "$SCOOT_DEV_ORACLE_USER" "$SCOOT_DEV_ORACLE_PASSWORD" "$SCOOT_DEV_ORACLE_PORT"
	} >>"$out.new"
	echo "wrote $out, with the dev servers' connections"
else
	echo "wrote $out, without the dev servers' connections: $servers is not there"
fi
mv "$out.new" "$out"
