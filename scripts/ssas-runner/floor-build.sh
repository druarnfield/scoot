#!/usr/bin/env bash
# floor-build.sh OUTPUT [split]
#
# Builds the two sides of the SSAS read floor (docs/maintainers/benchmarks.md)
# for the machine it runs on, into the folder OUTPUT: read-0.3.2, the release
# the floor is measured against, and read-this-build, this checkout. Both are
# the one program internal/tools/ssasfloor/read, laid over a copy of the
# release's tag for the first. With split a third is built, read-split: this
# checkout with the build tag scoot_readsplit, which says where a read's time
# goes and records a reply, and which no ratio is of. The release's is built
# with the tag scoot_floor_release, which leaves out the one file of the
# program that names a key the release does not have, response_encoding
# (asks.go). It needs a C compiler, as scoot does.
set -euo pipefail
{ [ $# -eq 1 ] || { [ $# -eq 2 ] && [ "$2" = split ]; }; } || { sed -n '2,13p' "$0"; exit 2; }
release=v0.3.2
program=internal/tools/ssasfloor/read

mkdir -p "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/../.."
root=$PWD

# A runner's checkout has no tags.
git rev-parse --quiet --verify "$release^{commit}" >/dev/null || git fetch --quiet --depth 1 origin tag "$release"

copy=$(mktemp -d)
trap 'rm -rf "$copy"' EXIT
git archive "$release" | tar -x -C "$copy"
mkdir -p "$copy/$program"
cp "$program"/*.go "$copy/$program/"
rm "$copy/$program"/*_test.go

# build CHECKOUT NAME COMMIT [TAGS]: as scripts/build-windows.sh builds scoot.exe.
build() {
  (cd "$1" && CGO_ENABLED=1 go build -trimpath -buildvcs=false -tags "${4:-}" -ldflags="-s -w -X main.commit=$3" -o "$out/$2$(go env GOEXE)" "./$program")
  echo "$2 is built of $3"
}
build "$copy" "read-${release#v}" "$(git rev-parse --short=12 "$release^{commit}")" scoot_floor_release
build "$root" read-this-build "$(git describe --always --abbrev=12 --exclude='*' --dirty)"
if [ $# -eq 2 ]; then
  build "$root" read-split "$(git describe --always --abbrev=12 --exclude='*' --dirty)" scoot_readsplit
fi
