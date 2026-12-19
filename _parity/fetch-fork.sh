#!/usr/bin/env bash
# fetch-fork.sh [DIRECTORY]
#
# Puts the fork's extension, and the NTLM plugin it logs in through, in
# DIRECTORY (default ~/.cache/scoot-parity/fork), for the parity harness. Needs
# Docker, and installs nothing on the machine.
#
# Both come out of the image the wh2 repository built from the fork, branch
# claude/chunked-execute at cdef590, for the DuckDB version scoot embeds. The
# image is named by its digest and each file is checked against its hash.
set -euo pipefail

image=ghcr.io/druarnfield/wh2-ssas-test@sha256:b0b1ecc5f9850446f58d21c20f4e3a1362c5b533523da99ea3210033bc09c867
extension_sha256=6d21058f0e8716d09f8a50b6a0a95af1f8b3aa615c802e571fb575c375737cbb
plugin_sha256=7340358afa9234839ea775d1cb0203612dc6dcefee636f805eb6a09ed15e30cb

dir=${1:-$HOME/.cache/scoot-parity/fork}
mkdir -p "$dir/lib"
dir=$(cd "$dir" && pwd)

# The plugin's own libraries come too, less those any machine with Kerberos
# and OpenSSL 3 has: two copies of those in one process would not agree.
docker run --rm --network none --entrypoint sh "$image" -c '
  lib=/usr/lib/x86_64-linux-gnu
  tar -chf - -C /opt/xmla xmla.duckdb_extension \
    -C $lib/gssntlmssp gssntlmssp.so \
    -C $lib libwbclient.so.0 libunistring.so.2 libbsd.so.0 libmd.so.0' |
  tar -xf - -C "$dir/lib"
mv "$dir/lib/xmla.duckdb_extension" "$dir/xmla.duckdb_extension"

sha256sum --check --quiet <<SUMS
$extension_sha256  $dir/xmla.duckdb_extension
$plugin_sha256  $dir/lib/gssntlmssp.so
SUMS

printf 'gssntlmssp_v1\t1.3.6.1.4.1.311.2.2.10\t%s\n' "$dir/lib/gssntlmssp.so" > "$dir/mech.conf"
echo "$dir"
