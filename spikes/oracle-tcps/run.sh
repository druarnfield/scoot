#!/usr/bin/env bash
# Runs every case of ticket 202 against the throwaway server and writes
# out/<server level>.txt. The server is reconfigured between levels.
set -uo pipefail
cd "$(dirname "$0")"
G=$PWD/gen
mkdir -p out
p=./tcpsprobe
case_() { # title, then env assignments and the command
  echo; echo "## $1"; shift
  env "$@" 2>&1 | sed "s#$G#gen#g"
}
certs() { # items 1, 2, 3 and 7: certificates and wallets, server at its defaults
  case_ "1a tcps, CA in SSL_CERT_FILE, host localhost" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true
  case_ "1b tcps, CA absent (SSL_CERT_FILE names another CA)" SSL_CERT_FILE=$G/other-ca.pem $p -port 11532 SSL=true
  case_ "1b' tcps, CA absent (system CAs, SSL_CERT_FILE unset)" -u SSL_CERT_FILE $p -port 11532 SSL=true
  case_ "1c tcps, CA trusted, host written 127.0.0.1" SSL_CERT_FILE=$G/ca.pem $p -host 127.0.0.1 -port 11532 SSL=true
  case_ "2a trust_server_certificate, CA absent" SSL_CERT_FILE=$G/other-ca.pem $p -port 11532 SSL=true "SSL VERIFY=false"
  case_ "2b trust_server_certificate, CA absent, host 127.0.0.1" SSL_CERT_FILE=$G/other-ca.pem $p -host 127.0.0.1 -port 11532 SSL=true "SSL VERIFY=false"
  case_ "3a wallet holding only the CA; SSL_CERT_FILE names another CA" SSL_CERT_FILE=$G/other-ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-ca
  case_ "3b wallet holding only the CA, host 127.0.0.1" SSL_CERT_FILE=$G/other-ca.pem $p -host 127.0.0.1 -port 11532 SSL=true WALLET=$G/wallet-ca
  case_ "3c wallet holding another CA; SSL_CERT_FILE names the right CA" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-other-ca
  case_ "3d wallet with no certificate; SSL_CERT_FILE names the right CA" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-empty
  case_ "3e wallet with no certificate; SSL_CERT_FILE names another CA" SSL_CERT_FILE=$G/other-ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-empty
  case_ "3f wallet directory missing" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/no-such-wallet
  case_ "3g wallet directory with no cwallet.sso" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-nofile
  case_ "3h wallet unreadable (mode 000)" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-unreadable
  case_ "3i cwallet.sso is not a wallet" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true WALLET=$G/wallet-garbage
  case_ "3j wallet given without tcps, on the TCP port" SSL_CERT_FILE=$G/ca.pem $p -port 11531 WALLET=$G/wallet-other-ca
  case_ "3k trust_server_certificate with a wallet holding another CA" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true "SSL VERIFY=false" WALLET=$G/wallet-other-ca
  case_ "7a tcps asked of the plain TCP port" SSL_CERT_FILE=$G/ca.pem $p -port 11531 SSL=true
  case_ "7b plain TCP asked of the TCPS port" SSL_CERT_FILE=$G/ca.pem $p -port 11532
  case_ "7c tcps asked of a port nothing listens on" SSL_CERT_FILE=$G/ca.pem $p -port 11539 SSL=true
}
levels() { # items 4, 5 and 6: every client level, over TCPS and over TCP
  for proto in tcps tcp; do
    for e in ACCEPTED REJECTED REQUESTED REQUIRED; do
      if [ $proto = tcps ]; then
        case_ "tcps + native_encryption and data_integrity $e" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true ENCRYPTION=$e "DATA INTEGRITY=$e"
      else
        case_ "tcp + native_encryption and data_integrity $e" SSL_CERT_FILE=$G/ca.pem $p -port 11531 ENCRYPTION=$e "DATA INTEGRITY=$e"
      fi
    done
  done
  # The two keys set apart, so a refusal can be laid to one of them.
  case_ "tcp + native_encryption REQUIRED, data_integrity REJECTED" $p -port 11531 ENCRYPTION=REQUIRED "DATA INTEGRITY=REJECTED"
  case_ "tcp + native_encryption REJECTED, data_integrity REQUIRED" $p -port 11531 ENCRYPTION=REJECTED "DATA INTEGRITY=REQUIRED"
  case_ "tcps + native_encryption REQUIRED, data_integrity REJECTED" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true ENCRYPTION=REQUIRED "DATA INTEGRITY=REJECTED"
  case_ "tcps + native_encryption REJECTED, data_integrity REQUIRED" SSL_CERT_FILE=$G/ca.pem $p -port 11532 SSL=true ENCRYPTION=REJECTED "DATA INTEGRITY=REQUIRED"
}
mkdir -p $G/wallet-nofile $G/wallet-unreadable $G/wallet-garbage
cp $G/wallet-ca/cwallet.sso $G/wallet-unreadable/ 2>/dev/null; chmod 000 $G/wallet-unreadable/cwallet.sso
head -c 600 /dev/urandom > $G/wallet-garbage/cwallet.sso
for level in accepted rejected requested required; do
  ./server-config.sh $level >/dev/null
  { echo "# Server: SQLNET.ENCRYPTION_SERVER and SQLNET.CRYPTO_CHECKSUM_SERVER = $level"
    [ $level = accepted ] && certs
    levels; } > out/server-$level.txt
done
./server-config.sh accepted >/dev/null
grep -c RESULT out/*.txt
