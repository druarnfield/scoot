#!/usr/bin/env bash
# Runs one phase of the matrix, each run a fresh process, and appends one JSON
# line a run to results.jsonl. The paths are interleaved: within a repetition
# and a connection count the extension and the Go variants run back to back,
# so they see the same machine.
#
#   ./run.sh heap [REPS]     fact table into a typed heap: every variant
#   ./run.sh wide [REPS]     30-column table with strings into a typed heap
#   ./run.sh indexed [REPS]  fact table into a clustered key, an indexed heap, a columnstore
#
# Needs SCOOT_TEST_MSSQL_HOST, _PORT, _USER and _PASSWORD, and the database
# scoot_bulkwrite (see README.md).
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
bin=${BIN:-./bulkwrite}
out=${OUT:-results.jsonl}
phase=${1:?phase}
reps=${2:-3}

ext() { GODEBUG=asyncpreemptoff=1 "$bin" -path ext "$@" >>"$out" 2>>run.err || echo "failed: ext $*" >&2; }   # as scoot runs (ADR 0009)
go_() { "$bin" -path go "$@" >>"$out" 2>>run.err || echo "failed: go $*" >&2; }

for rep in $(seq 1 "$reps"); do
  for conns in 1 4 8; do
    case "$phase" in
      heap)
        ext -shape fact -target heap -conns "$conns"
        go_ -shape fact -target heap -conns "$conns" -read raw
        go_ -shape fact -target heap -conns "$conns" -read raw -packet 16383
        go_ -shape fact -target heap -conns "$conns" -read driver -packet 16383
        [ "$rep" -le 2 ] && go_ -shape fact -target heap -conns "$conns" -read driver -api copyin
        ;;
      wide)
        ext -shape wide -target heap -conns "$conns"
        go_ -shape wide -target heap -conns "$conns" -read raw -packet 16383
        go_ -shape wide -target heap -conns "$conns" -read driver -packet 16383
        ;;
      indexed)
        for target in pk ncix cci; do
          ext -shape fact -target "$target" -conns "$conns"
          go_ -shape fact -target "$target" -conns "$conns" -read raw -packet 16383
        done
        ;;
    esac
  done
done
echo "phase $phase done" >&2
