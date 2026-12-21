#!/usr/bin/env bash
# Sets the throwaway server's sqlnet.ora for one native-encryption level
# (accepted, rejected, requested, required), keeps the TCPS listener on 2484,
# and restarts the listener inside the container.
#   ./server-config.sh <level>
set -euo pipefail
level=${1:?level}
wallet=${2:-/wallet}
docker exec -i scoot-tcps-oracle-1 bash -s "$level" "$wallet" <<'IN'
set -e
level=$1
W=$2
A=/opt/oracle/oradata/dbconfig/XE
cat > $A/listener.ora <<L
LISTENER =
  (DESCRIPTION_LIST =
    (DESCRIPTION =
      (ADDRESS = (PROTOCOL = IPC)(KEY = EXTPROC_FOR_XE))
      (ADDRESS = (PROTOCOL = TCP)(HOST = 0.0.0.0)(PORT = 1521))
      (ADDRESS = (PROTOCOL = TCPS)(HOST = 0.0.0.0)(PORT = 2484))
    )
  )
DEFAULT_SERVICE_LISTENER = XE
WALLET_LOCATION = (SOURCE = (METHOD = FILE)(METHOD_DATA = (DIRECTORY = $W)))
SSL_CLIENT_AUTHENTICATION = FALSE
L
cat > $A/sqlnet.ora <<S
NAMES.DIRECTORY_PATH = (EZCONNECT, TNSNAMES)
DISABLE_OOB=ON
BREAK_POLL_SKIP=1000
WALLET_LOCATION = (SOURCE = (METHOD = FILE)(METHOD_DATA = (DIRECTORY = $W)))
SSL_CLIENT_AUTHENTICATION = FALSE
SQLNET.ENCRYPTION_SERVER = $level
SQLNET.CRYPTO_CHECKSUM_SERVER = $level
S
lsnrctl stop >/dev/null 2>&1 || true
lsnrctl start >/dev/null
echo "ALTER SYSTEM REGISTER;" | sqlplus -s / as sysdba >/dev/null
for i in $(seq 1 30); do lsnrctl status | grep -q 'Service "xepdb1"' && break; sleep 1; done
lsnrctl status | grep -E 'PROTOCOL|xepdb1'
IN
