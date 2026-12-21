#!/usr/bin/env bash
# Builds readrate (the go-ora copy as it stands) and readrate-pinned (the
# copy at its first commit, go-ora v3 at 827975e unchanged). Run from the
# repository root with a clean work tree.
set -euo pipefail
pristine=4265835
dir=spikes/read-rate/go-ora-v3
go build -tags duckdb_arrow -o spikes/read-rate/readrate ./spikes/read-rate
rm -rf "$dir"
git checkout -q "$pristine" -- "$dir"
go build -tags "duckdb_arrow pristine" -o spikes/read-rate/readrate-pinned ./spikes/read-rate
rm -rf "$dir"
git checkout -q HEAD -- "$dir"
git status --short "$dir"
