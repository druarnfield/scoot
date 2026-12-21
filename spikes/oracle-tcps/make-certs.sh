#!/usr/bin/env bash
# Throwaway keys, certificates and wallets for the TCPS probe (ticket 202).
# Everything lands in gen/, which is not committed. The wallets are built by
# orapki from the Oracle Free image compose already pins, in a one-off
# container with no network: the slim XE image has orapki but no Java.
set -euo pipefail
cd "$(dirname "$0")"
FREE=container-registry.oracle.com/database/free@sha256:f5a1791bf5628fd1a97e07584ff5ac5537da5021c23e70f5083f48c8fcd6476e
PW=Wallet-thr0waway
rm -rf gen && mkdir -p gen && cd gen
# The CA the server's certificate is signed by, and a second CA that signs nothing.
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -keyout ca.key -out ca.pem -subj "/CN=scoot tcps probe CA" 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -keyout other-ca.key -out other-ca.pem -subj "/CN=scoot tcps probe other CA" 2>/dev/null
# The server's certificate names localhost and nothing else: 127.0.0.1 is the
# address it does not name.
openssl req -newkey rsa:2048 -nodes -keyout server.key -out server.csr -subj "/CN=localhost" 2>/dev/null
printf 'subjectAltName=DNS:localhost\nextendedKeyUsage=serverAuth\n' > server.ext
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 30 -extfile server.ext -out server.pem 2>/dev/null
openssl pkcs12 -export -inkey server.key -in server.pem -certfile ca.pem -name server -passout "pass:$PW" -out server.p12
mkdir -p wallet-server wallet-ca wallet-other-ca wallet-empty
chmod -R a+rwX .
docker run --rm --network none --entrypoint bash -v "$PWD:/w" "$FREE" -c "
set -e
cd /w
orapki wallet create -wallet wallet-server -auto_login -pwd $PW
orapki wallet import_pkcs12 -wallet wallet-server -pkcs12file server.p12 -pkcs12pwd $PW -pwd $PW
orapki wallet add -wallet wallet-server -trusted_cert -cert ca.pem -pwd $PW || true
orapki wallet create -wallet wallet-ca -auto_login -pwd $PW
orapki wallet add -wallet wallet-ca -trusted_cert -cert ca.pem -pwd $PW
orapki wallet create -wallet wallet-other-ca -auto_login -pwd $PW
orapki wallet add -wallet wallet-other-ca -trusted_cert -cert other-ca.pem -pwd $PW
orapki wallet create -wallet wallet-empty -auto_login -pwd $PW
orapki wallet display -wallet wallet-server
orapki wallet display -wallet wallet-ca
chmod -R a+rX .
"
