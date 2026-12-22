#!/bin/sh
# Builds scoot.exe on Windows with the runner's MinGW-w64 GCC, as a release
# publishes it, and leaves beside it the licence texts of what it links and
# the GCC's version, which the release notes give (ADR 0013).
#
# Usage, in the runner's bash: scripts/build-windows.sh <version> <output directory>
set -eu

[ $# -eq 2 ] || { echo "usage: build-windows.sh <version> <output directory>" >&2; exit 2; }
version=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
cd "$(dirname "$0")/.."

gcc --version | head -n 1 | tr -d '\r' >"$out/gcc.txt"
CGO_ENABLED=1 go build -trimpath -buildvcs=false \
	-ldflags="-s -w -X github.com/druarnfield/scoot/internal/engine.version=$version" \
	-o "$out/scoot.exe" ./cmd/scoot
go run ./internal/tools/licences -goos windows -o "$out/THIRD_PARTY_LICENCES.txt"
cat "$out/gcc.txt"
