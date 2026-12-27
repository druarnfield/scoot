#!/usr/bin/env bash
# Puts the fixtures the test databases mount (compose.yaml) into one directory
# outside every worktree, so that the services' definitions, and the hash
# compose compares to decide whether to recreate a container, are the same
# from every tree at the same commit. `make databases` runs it first.
#
#   scripts/databases-fixtures.sh [DIR]
#
# DIR is SCOOT_TEST_FIXTURES, by default ~/.cache/scoot-test: compose.yaml has
# the same default. A file is written only when it differs, and then in place:
# a running container holds each file it mounts by inode, and a file replaced
# by a new one would leave it the old.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
dir=${1:-${SCOOT_TEST_FIXTURES:-$HOME/.cache/scoot-test}}
src=$root/internal/testdb/testdata

# What compose.yaml mounts, relative to the fixtures of the tree and to DIR.
files=(
  mssql-tls/mssql.conf
  mssql-tls/server/server.key
  mssql-tls/server/server.pem
  oracle-tcps/listener.sh
  oracle-tcps/server/cwallet.sso
  sftp/no-penalties.conf
  sftp/server/ssh_host_ed25519_key
  sftp/server/ssh_host_rsa_key
  sftp/server/keys/id_ed25519.pub
  sftp/server/keys/id_enc.pub
  sftp/server/keys/id_rsa_pem.pub
  ftp/files/README
)

for f in "${files[@]}"; do
  mkdir -p "$dir/$(dirname "$f")"
  if ! cmp -s "$src/$f" "$dir/$f"; then
    cat "$src/$f" >"$dir/$f"
  fi
  # The containers read them as users of their own.
  chmod a+r "$dir/$f"
done
