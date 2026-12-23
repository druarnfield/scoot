#!/usr/bin/env bash
# Gives the test Oracle's listener a TCPS address beside its TCP one. The
# image runs it once, when the container first starts (compose.yaml mounts it
# in /container-entrypoint-initdb.d); the files it writes stay in the
# container. The healthcheck waits for the address, since the image's own
# answers before this has run.
set -euo pipefail
config=$ORACLE_BASE/oradata/dbconfig/$ORACLE_SID
wallet='WALLET_LOCATION = (SOURCE = (METHOD = FILE)(METHOD_DATA = (DIRECTORY = /tcps-wallet)))
SSL_CLIENT_AUTHENTICATION = FALSE'

sed -i 's/^\( *\)(ADDRESS = (PROTOCOL = TCP).*$/&\n\1(ADDRESS = (PROTOCOL = TCPS)(HOST = 0.0.0.0)(PORT = 2484))/' "$config/listener.ora"
echo "$wallet" >>"$config/listener.ora"
echo "$wallet" >>"$config/sqlnet.ora"

# A new address is read only by a listener that starts.
lsnrctl stop
lsnrctl start
echo 'ALTER SYSTEM REGISTER;' | sqlplus -s / as sysdba
