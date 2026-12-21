#!/usr/bin/env bash
# PROTOTYPE, throwaway (ticket #203). Starts one short-lived SQL Server with
# TLS settings the compose servers lack, by plain docker run; compose is not
# touched. The owner agreed to each start and to the 2022 pull on 22 December
# 2026: ask again before reusing this.
#
#   ./server.sh up   NAME IMAGE_TAG PORT force|cert|cert-force
#   ./server.sh down NAME
#
# force: the server's own self-signed certificate, Force Encryption on.
# cert:  a certificate with names (localhost, 127.0.0.1) signed by a CA made
#        here; cert-force adds Force Encryption.
# Certificates and keys go in $CERTS (default ./certs, git-ignored): they
# guard nothing and are made afresh when missing.
set -eu
cd "$(dirname "${BASH_SOURCE[0]}")"
CERTS=${CERTS:-$PWD/certs}
cmd=$1 name=scoot-proto203-$2
if [ "$cmd" = down ]; then docker rm -f "$name"; exit; fi
tag=$3 port=$4 kind=$5
mkdir -p "$CERTS"
if [ ! -f "$CERTS/ca.pem" ]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=scoot-proto203 test CA" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -keyout "$CERTS/ca.key" -out "$CERTS/ca.pem" 2>/dev/null
  openssl req -newkey rsa:2048 -nodes -subj "/CN=scoot-proto203-server" -keyout "$CERTS/server.key" -out "$CERTS/server.csr" 2>/dev/null
  printf 'subjectAltName=DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth\nkeyUsage=digitalSignature,keyEncipherment\n' > "$CERTS/ext.cnf"
  openssl x509 -req -in "$CERTS/server.csr" -CA "$CERTS/ca.pem" -CAkey "$CERTS/ca.key" -CAcreateserial -days 30 -extfile "$CERTS/ext.cnf" -out "$CERTS/server.pem" 2>/dev/null
  chmod 644 "$CERTS/server.key"   # the server runs as another user; this key guards nothing
fi
conf="$CERTS/mssql-$kind.conf"
{
  echo "[network]"
  case "$kind" in cert*) echo "tlscert = /certs/server.pem"; echo "tlskey = /certs/server.key";; esac
  case "$kind" in force|cert-force) echo "forceencryption = 1";; esac
} > "$conf"
docker run -d --name "$name" -e ACCEPT_EULA=Y -e MSSQL_PID=Developer \
  -e MSSQL_SA_PASSWORD="${SCOOT_TEST_DB_PASSWORD:-Scoot-test-0nly}" -e MSSQL_MEMORY_LIMIT_MB=2048 \
  -p "127.0.0.1:$port:1433" -v "$CERTS:/certs:ro" -v "$conf:/var/opt/mssql/mssql.conf:ro" \
  "mcr.microsoft.com/mssql/server:$tag" >/dev/null
for i in $(seq 1 60); do
  if docker logs "$name" 2>&1 | grep -q "Recovery is complete"; then echo "$name is up on 127.0.0.1:$port"; exit 0; fi
  sleep 2
done
echo "$name did not come up" >&2; docker logs "$name" 2>&1 | tail -20 >&2; exit 1
