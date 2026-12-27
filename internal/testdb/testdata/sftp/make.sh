#!/usr/bin/env bash
# Makes the throwaway keys of the test SFTP server again. They are committed,
# so that no test run makes any: run this by hand, and commit the result. The
# containers must then be recreated, since they hold the old host keys.
#
#   server/ssh_host_ed25519_key, ssh_host_rsa_key   the server's host keys,
#                                                    each with its .pub
#   server/keys/*.pub     the public keys the user drop logs in with
#   client/id_ed25519     a private key of drop's, in OpenSSH's form
#   client/id_rsa_pem     one in the old PEM form
#   client/id_enc         one encrypted under the passphrase in
#                         client/id_enc.passphrase
#   client/id_stranger    a key the server does not know
#   client/other_host.pub a host key that is not the server's
#   no-penalties.conf     the drop-in that switches OpenSSH's per-source
#                         penalties off: every test connects from one address,
#                         and the logins meant to fail would lock out the rest
#
# The keys guard nothing: they are for a container on loopback that holds only
# what the tests put there.
set -euo pipefail
cd "$(dirname "$0")"
rm -rf server client
mkdir -p server/keys client
ssh-keygen -q -t ed25519 -N '' -C scoot-test-host -f server/ssh_host_ed25519_key
ssh-keygen -q -t rsa -b 2048 -N '' -C scoot-test-host -f server/ssh_host_rsa_key
ssh-keygen -q -t ed25519 -N '' -C drop -f client/id_ed25519
ssh-keygen -q -t rsa -b 2048 -m PEM -N '' -C drop -f client/id_rsa_pem
printf 'Drop-passphrase-0nly' >client/id_enc.passphrase
ssh-keygen -q -t ed25519 -N "$(cat client/id_enc.passphrase)" -C drop -f client/id_enc
ssh-keygen -q -t ed25519 -N '' -C stranger -f client/id_stranger
ssh-keygen -q -t ed25519 -N '' -C not-the-host -f client/other_host
rm client/other_host client/id_stranger.pub
mv client/id_ed25519.pub client/id_rsa_pem.pub client/id_enc.pub server/keys/
printf 'PerSourcePenalties no\n' >no-penalties.conf
# The server runs as root and its users as their own: each must be able to
# read what it is given, and git keeps no other mode.
chmod 644 server/ssh_host_* server/keys/* client/* no-penalties.conf
chmod 755 server/keys
