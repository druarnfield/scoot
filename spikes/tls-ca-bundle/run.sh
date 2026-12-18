#!/usr/bin/env bash
# Runs every case in the README against two throwaway SQL Server 2019
# containers on a private docker network, then removes them. Certificates,
# keys and the sa password are generated into ./work (git-ignored) and are
# worthless outside this run. Needs docker and openssl.
#
#   ./run.sh          build, start servers, run cases, tear down
#   KEEP=1 ./run.sh   leave the servers up afterwards
set -euo pipefail
cd "$(dirname "$0")"

IMAGE=scoot-spike-tls:local
SQL_IMAGE=mcr.microsoft.com/mssql/server:2019-latest
NET=scoot-tls-spike
W=$PWD/work

cleanup() {
  docker rm -f scoot-tls-ca scoot-tls-self >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
cleanup
rm -rf "$W"; mkdir -p "$W/ca-dir"

docker build -q -t "$IMAGE" . >/dev/null

# --- a private CA, a server certificate it issued, and an unrelated CA ------
PW="Sp1ke-$(openssl rand -hex 12)"
q() { openssl "$@" 2>/dev/null; }
q req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=scoot spike CA" \
  -keyout "$W/ca.key" -out "$W/ca.pem"
q req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=unrelated CA" \
  -keyout "$W/other.key" -out "$W/other-ca.pem"
q req -newkey rsa:2048 -nodes -subj "/CN=sql.scoot.test" \
  -keyout "$W/server.key" -out "$W/server.csr"
q x509 -req -in "$W/server.csr" -CA "$W/ca.pem" -CAkey "$W/ca.key" -CAcreateserial \
  -days 2 -out "$W/server.pem" \
  -extfile <(printf 'subjectAltName=DNS:sql.scoot.test\nextendedKeyUsage=serverAuth\n')
cp "$W/ca.pem" "$W/ca-dir/$(openssl x509 -hash -noout -in "$W/ca.pem").0"
chmod 644 "$W"/*.pem "$W/server.key" "$W"/ca-dir/*
cat > "$W/mssql.conf" <<CONF
[network]
tlscert = /certs/server.pem
tlskey = /certs/server.key
tlsprotocols = 1.2
CONF

# --- servers ----------------------------------------------------------------
docker network create "$NET" >/dev/null
# CA-issued certificate, reachable under the name on it and under another name.
docker run -d --name scoot-tls-ca --network "$NET" \
  --network-alias sql.scoot.test --network-alias alias.scoot.test \
  -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD="$PW" \
  -v "$W/mssql.conf:/var/opt/mssql/mssql.conf:ro" \
  -v "$W/server.pem:/certs/server.pem:ro" -v "$W/server.key:/certs/server.key:ro" \
  "$SQL_IMAGE" >/dev/null
# No certificate configured: SQL Server generates its self-signed fallback.
docker run -d --name scoot-tls-self --network "$NET" --network-alias self.scoot.test \
  -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD="$PW" "$SQL_IMAGE" >/dev/null

conn() { # host, extra connection-string keys
  echo "Server=$1,1433;Database=master;User Id=sa;Password=$PW;${2:-}"
}
probe() { # label, connection string, docker args...
  local label=$1 c=$2; shift 2
  printf '%-4s %s\n' "$label" "$(docker run --rm --network "$NET" -e PROBE_CONN="$c" "$@" "$IMAGE" 2>&1 | tail -1 | sed "s/${IP//./\\.}/<ip>/g")"
}
for h in sql.scoot.test self.scoot.test; do
  for i in $(seq 60); do
    out=$(docker run --rm --network "$NET" -e PROBE_CONN="$(conn $h 'TrustServerCertificate=yes')" "$IMAGE" 2>&1 || true)
    [[ $out == OK* ]] && break; sleep 2
  done
  [[ $out == OK* ]] || { echo "server $h did not come up: $out"; exit 1; }
done
IP=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$NET\").IPAddress}}" scoot-tls-ca)

CA=(-v "$W/ca.pem:/ca/ca.pem:ro" -e SSL_CERT_FILE=/ca/ca.pem)
NO="TrustServerCertificate=no"

echo "== A. CA-issued certificate, no bundle"
probe A1 "$(conn sql.scoot.test)"
probe A2 "$(conn sql.scoot.test "$NO")"
probe A3 "$(conn sql.scoot.test 'TrustServerCertificate=yes')"
probe A4 "$(conn sql.scoot.test "Encrypt=no;$NO")"

echo "== B. CA-issued certificate, ways of supplying the CA"
probe B1 "$(conn sql.scoot.test "$NO")" "${CA[@]}"
probe B2 "$(conn sql.scoot.test "$NO")" -v "$W/ca-dir:/ca-dir:ro" -e SSL_CERT_DIR=/ca-dir
probe B3 "$(conn sql.scoot.test "$NO")" -v "$W/ca.pem:/etc/ssl/cert.pem:ro"
probe B4 "$(conn sql.scoot.test "$NO")" -v "$W/ca.pem:/etc/ssl/certs/ca-certificates.crt:ro"
probe B5 "$(conn sql.scoot.test "$NO")" -v "$W/other-ca.pem:/ca/ca.pem:ro" -e SSL_CERT_FILE=/ca/ca.pem
probe B6 "$(conn sql.scoot.test "$NO")" -e SSL_CERT_FILE=/ca/missing.pem
probe B7 "$(conn sql.scoot.test)" "${CA[@]}"
probe B8 "$(conn sql.scoot.test "$NO")" -v "$W/ca.pem:/etc/ssl/cert.pem:ro" -e SSL_CERT_FILE=
probe B9 "$(conn sql.scoot.test "$NO")" -v "$W/ca-dir:/etc/ssl/certs:ro"

echo "== C. Host name"
probe C1 "$(conn alias.scoot.test "$NO")" "${CA[@]}"
probe C2 "$(conn alias.scoot.test "$NO;HostNameInCertificate=sql.scoot.test")" "${CA[@]}"
probe C3 "$(conn "$IP" "$NO")" "${CA[@]}"
probe C4 "$(conn sql.scoot.test "$NO;HostNameInCertificate=wrong.scoot.test")" "${CA[@]}"
probe C5 "$(conn alias.scoot.test 'TrustServerCertificate=yes')" "${CA[@]}"

echo "== D. SQL Server's self-signed fallback certificate"
probe D1 "$(conn self.scoot.test "$NO")"
probe D2 "$(conn self.scoot.test "$NO")" "${CA[@]}"
probe D3 "$(conn self.scoot.test 'TrustServerCertificate=yes')"

echo "== E. The same options given as a secret"
S=(-e PROBE_SECRET=1 -e PROBE_PORT=1433 -e PROBE_USER=sa -e PROBE_PASSWORD="$PW")
probe E1 "" "${S[@]}" -e PROBE_HOST=sql.scoot.test
probe E2 "" "${S[@]}" -e PROBE_HOST=sql.scoot.test "${CA[@]}"
probe E3 "" "${S[@]}" -e PROBE_HOST=sql.scoot.test -e PROBE_TRUST=true
probe E4 "" "${S[@]}" -e PROBE_HOST=alias.scoot.test "${CA[@]}"
probe E5 "" "${S[@]}" -e PROBE_HOST=alias.scoot.test -e PROBE_CERT_HOST=sql.scoot.test "${CA[@]}"

[[ ${KEEP:-} == 1 ]] || cleanup
