#!/usr/bin/env bash
# Makes the throwaway certificates of the test SQL Server 2017 again. They are
# committed, so that no test run makes any: run this by hand when they expire,
# and commit the result.
#
#   ca.pem, ca.der     the CA that signed the server's certificate
#   other-ca.pem       a CA that did not
#   empty.pem          a file that holds no certificate
#   server/server.pem  the server's certificate, and server.key its key
#
# The certificate names localhost, 127.0.0.1 and ::1. The keys guard nothing:
# the CAs' are thrown away here, and the server's is for a container on
# loopback.
set -euo pipefail
cd "$(dirname "$0")"
here=$PWD
days=7300
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

for ca in ca other-ca; do
  openssl req -x509 -newkey rsa:2048 -nodes -days $days -keyout $ca.key -out $ca.pem -subj "/CN=scoot test $ca" 2>/dev/null
done
openssl x509 -in ca.pem -outform DER -out ca.der
openssl req -newkey rsa:2048 -nodes -keyout server.key -out server.csr -subj "/CN=localhost" 2>/dev/null
printf 'subjectAltName=DNS:localhost,IP:127.0.0.1,IP:::1\nextendedKeyUsage=serverAuth\n' >server.ext
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days $days -extfile server.ext -out server.pem 2>/dev/null
echo "This file holds no certificate." >empty.pem

mkdir -p "$here/server"
# The server runs as a user of its own, which must be able to read the key.
install -m 644 ca.pem ca.der other-ca.pem empty.pem "$here/"
install -m 644 server.pem server.key "$here/server/"
