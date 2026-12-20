#!/usr/bin/env bash
# Makes ./go-mssqldb-patched: go-mssqldb v1.12.0 from the module cache plus
# driverpatch/bulkraw.go. go.mod's replace points at it. Not committed.
set -eu
cd "$(dirname "${BASH_SOURCE[0]}")"
src=$(GOFLAGS=-mod=mod go mod download -json github.com/microsoft/go-mssqldb@v1.12.0 | sed -n 's/.*"Dir": "\(.*\)".*/\1/p')
rm -rf go-mssqldb-patched
cp -r "$src" go-mssqldb-patched
chmod -R u+w go-mssqldb-patched
cp driverpatch/bulkraw.go go-mssqldb-patched/bulkraw.go
