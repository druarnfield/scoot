#!/usr/bin/env bash
# PROTOTYPE (#163): throwaway. Cross-compiles scoot for windows-amd64 in a
# Debian 13 container and runs the duck and ssas tests under Wine.
# Run from the repository root: spikes/native-windows-build/cross.sh <out-dir>
set -euo pipefail
out=$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)
docker run --rm -v "$PWD":/src:ro -v "$(go env GOMODCACHE)":/go/pkg/mod:ro -v "$out":/out \
  -e GOFLAGS="-buildvcs=false -mod=mod" -e GOPROXY=off -w /src golang:1.27.5-trixie bash -c '
set -e
apt-get update -qq >/dev/null && apt-get install -y -qq g++-mingw-w64-ucrt64 wine >/dev/null 2>&1
export CC=x86_64-w64-mingw32ucrt-gcc CXX=x86_64-w64-mingw32ucrt-g++ CGO_ENABLED=1 GOOS=windows GOARCH=amd64 WINEDEBUG=-all
$CC --version | head -1
go vet ./...
time go build -trimpath -ldflags "-s -w" -o /out/scoot.exe ./cmd/scoot
ls -l /out/scoot.exe
x86_64-w64-mingw32ucrt-objdump -p /out/scoot.exe | grep "DLL Name"
for p in duck ssas; do go test -c -o /out/$p.test.exe ./internal/$p; done
(cd internal/duck && wine /out/duck.test.exe -test.v -test.run Prototype)
(cd internal/duck && wine /out/duck.test.exe) || true
(cd internal/ssas && wine /out/ssas.test.exe) || true
(cd internal/ssas && GODEBUG=asyncpreemptoff=1 wine /out/ssas.test.exe) || true
'
