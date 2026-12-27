#!/bin/sh
# Creates the database `scoot_dev` on the target if it is not there, which the
# project in project/ loads into. Run it once after the dev servers are built.
# It borrows sqlcmd from the SQL Server image the test databases use.
set -eu
[ -f "$HOME/dev-servers/connection.env" ] || { echo "no ~/dev-servers/connection.env" >&2; exit 2; }
# shellcheck source=/dev/null  # the file is the owner's, outside the repository
. "$HOME/dev-servers/connection.env"
# sqlcmd reads these three itself, so no value is on a command line.
export SQLCMDSERVER="$SCOOT_DEV_TARGET_HOST,$SCOOT_DEV_TARGET_PORT" SQLCMDUSER="$SCOOT_DEV_TARGET_USER" SQLCMDPASSWORD="$SCOOT_DEV_TARGET_PASSWORD"
docker run --rm --env SQLCMDSERVER --env SQLCMDUSER --env SQLCMDPASSWORD \
	mcr.microsoft.com/mssql/server:2019-latest \
	/opt/mssql-tools18/bin/sqlcmd -C -b -Q "IF DB_ID('scoot_dev') IS NULL CREATE DATABASE scoot_dev"
echo "scoot_dev is on the target"
