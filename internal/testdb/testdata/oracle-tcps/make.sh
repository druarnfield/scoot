#!/usr/bin/env bash
# Makes the throwaway certificates and wallets of the test Oracle's TCPS
# listener again. They are committed, because neither CI nor the XE image can
# make a wallet: run this by hand when they expire, and commit the result.
#
#   ca.pem              the CA that signed the server's certificate
#   server/cwallet.sso  the listener's wallet: its key and certificate
#   client/cwallet.sso  a wallet that trusts ca.pem and holds nothing else
#   other/cwallet.sso   a wallet that trusts another CA
#   empty/cwallet.sso   a wallet that holds no certificate
#
# The certificate names localhost, and no address. The keys guard nothing:
# the CA's are thrown away here, and the server's opens a listener on
# loopback. orapki comes from the Oracle Free image compose.yaml pins, in a
# container with no network.
set -euo pipefail
cd "$(dirname "$0")"
here=$PWD
image=$(sed -n 's/^ *image: \(container-registry.oracle.com.*\)$/\1/p' ../../../../compose.yaml)
days=7300
password=Wallet-thr0waway
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

for ca in ca other-ca; do
  openssl req -x509 -newkey rsa:2048 -nodes -days $days -keyout $ca.key -out $ca.pem -subj "/CN=scoot test $ca" 2>/dev/null
done
openssl req -newkey rsa:2048 -nodes -keyout server.key -out server.csr -subj "/CN=localhost" 2>/dev/null
printf 'subjectAltName=DNS:localhost\nextendedKeyUsage=serverAuth\n' >server.ext
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days $days -extfile server.ext -out server.pem 2>/dev/null
openssl pkcs12 -export -inkey server.key -in server.pem -certfile ca.pem -name server -passout "pass:$password" -out server.p12

mkdir out
chmod -R a+rwX .
docker run --rm --network none --entrypoint bash -v "$work:/w" "$image" -c "
set -e
cd /w
for w in server client other empty; do orapki wallet create -wallet out/\$w -auto_login -pwd $password; done
orapki wallet import_pkcs12 -wallet out/server -pkcs12file server.p12 -pkcs12pwd $password -pwd $password
orapki wallet add -wallet out/client -trusted_cert -cert ca.pem -pwd $password
orapki wallet add -wallet out/other -trusted_cert -cert other-ca.pem -pwd $password
orapki wallet display -wallet out/server
chmod -R a+rwX out/*
" >orapki.log || { cat orapki.log; exit 1; }

cp ca.pem "$here/ca.pem"
for w in server client other empty; do
  mkdir -p "$here/$w"
  install -m 644 "out/$w/cwallet.sso" "$here/$w/cwallet.sso"
done
