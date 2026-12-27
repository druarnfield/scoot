#!/usr/bin/env bash
# Makes the small files and runs every set of statements over them. The Arrow
# files need the Go modules arrowfiles/go.mod names to be in the module cache.
set -euo pipefail
cd "$(dirname "$0")"
python3 make-fixtures.py
for g in gen_a.py gen_a3.py gen_a2b.py gen_b7many.py; do python3 "$g"; done
(cd ../arrowfiles && GOPROXY=off GOFLAGS=-mod=mod go run . ../declared/files)
go build -o files/declared .
for s in a1 a1b a2 a2b a3 a4b a6 b1 b7; do ./files/declared $s.sql files; done
./files/declared b7many-write.sql files > /dev/null
./files/declared -time b7many.sql files
