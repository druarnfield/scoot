#!/usr/bin/env bash
# Builds one benchmark binary a variant of the driver, each from go-mssqldb
# v1.12.0 as the Go proxy serves it with a chosen set of the patches applied:
#
#   build/readrate-base    no patch
#   build/readrate-pN      patch N alone
#   build/readrate-small   patches 1 to 4, the ones that leave the driver's rows as they are
#   build/readrate-all     every patch
#
# A build with patch 5 (the raw row sink) carries the harness's raw read,
# under the build tag rawsink.
#
# and fails unless every patch together gives the go-mssqldb directory
# committed here, file for file.
#
#   ./build.sh            every variant
#   ./build.sh base all   the named ones
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
here=$PWD
root=$(cd ../.. && pwd)
version=v1.12.0

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
(cd "$scratch" && go mod init scratch >/dev/null 2>&1)
pristine=$(cd "$scratch" && go mod download -json "github.com/microsoft/go-mssqldb@$version" | python3 -c 'import json,sys; print(json.load(sys.stdin)["Dir"])')

patches=(patches/*.patch)
variants=("$@")
if [ ${#variants[@]} -eq 0 ]; then
  variants=(base)
  for i in "${!patches[@]}"; do variants+=("p$((i + 1))"); done
  variants+=(small all)
fi

mkdir -p build
for v in "${variants[@]}"; do
  dir=build/src-$v
  rm -rf "$dir"
  mkdir -p "$dir"
  cp -r "$pristine" "$dir/go-mssqldb"
  chmod -R u+w "$dir"
  case "$v" in
    base) use=() ;;
    small) use=("${patches[@]:0:4}") ;;
    all) use=("${patches[@]}") ;;
    p*) use=("${patches[$((${v#p} - 1))]}") ;;
    *) echo "unknown variant $v" >&2; exit 2 ;;
  esac
  for p in "${use[@]}"; do
    (cd "$dir/go-mssqldb" && patch -p1 -s --no-backup-if-mismatch <"$here/$p")
  done
  if [ "$v" = all ]; then
    diff -r "$dir/go-mssqldb" go-mssqldb || { echo "the patches do not give the committed directory" >&2; exit 1; }
  fi
  tags=duckdb_arrow
  case " ${use[*]:-} " in *0005-*) tags="duckdb_arrow rawsink" ;; esac
  cp "$root/go.mod" "$dir/go.mod"
  cp "$root/go.sum" "$dir/go.sum"
  (cd "$root" && go mod edit -modfile="$here/$dir/go.mod" -replace="github.com/microsoft/go-mssqldb=$here/$dir/go-mssqldb" \
    && go build -modfile="$here/$dir/go.mod" -tags "$tags" -o "$here/build/readrate-$v" ./spikes/read-rate)
  echo "built build/readrate-$v (${use[*]:-no patch})" >&2
done
