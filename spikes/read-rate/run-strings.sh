#!/usr/bin/env bash
# Ticket #193: the Oracle read through the go-ora copy's raw sink with the
# string and bytes columns handed to DuckDB three ways, each against the
# extension in the same repetition. One JSON line a run is appended to $OUT.
#
#   ./run-strings.sh fact|wide|dates [REPS]
#
# Every run is the raw sink with PREFETCH_ROWS=1000, the fetch the read floor
# is stated at. -strings go is ticket #188's read unchanged: a Go string a
# value. buf packs a column's values in one buffer and still calls DuckDB a
# value; bulk hands the packed column to DuckDB in one call.
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
out=${OUT:-results.jsonl}
shape=${1:?shape}
reps=${2:-5}
run() { "./readrate" -db ora -shape "$shape" -rep "$rep" "$@" >>"$out" 2>>run.err || echo "failed: $shape $*" >&2; }
sink() { run -path go -driver raw -reader bytes -prefetch 1000 "$@"; }

for rep in $(seq 1 "$reps"); do
  run -path ext
  sink -handoff discard
  for strings in go buf bulk; do
    sink -handoff batches -strings "$strings"
    sink -handoff tf -strings "$strings"
  done
  sink -handoff arrow -batch 122880 -strings go
  sink -handoff arrow -batch 122880 -strings buf
  sink -handoff arrow -batch 2048 -strings buf
done
echo "ora $shape done" >&2
