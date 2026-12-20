#!/usr/bin/env bash
# Runs the matrix the README reports. Each run is a fresh process.
set -euo pipefail
bin=${BIN:-./rowsout}
rows=${ROWS:-2000000}
out=${OUT:-results.jsonl}
export GODEBUG=asyncpreemptoff=1   # as scoot runs (ADR 0009)
for rep in 1 2 3; do
  for mech in sql driver raw rawstream arrow udf; do
    for bulk in false true; do
      "$bin" -rows "$rows" -mech "$mech" -bulk="$bulk" >> "$out"
    done
  done
  for readers in 4 8; do
    for mech in raw driver arrow; do
      "$bin" -rows "$rows" -mech "$mech" -bulk=true -readers "$readers" >> "$out"
    done
    "$bin" -rows "$rows" -mech raw -bulk=false -readers "$readers" >> "$out"
  done
done
# Once each at 5M rows: when the first row arrives, and the memory a
# materialized result takes beside the table.
for mech in raw rawstream; do
  "$bin" -rows 5000000 -mech "$mech" >> "$out"
done
"$bin" -rows 5000000 -mech raw -readers 8 >> "$out"
