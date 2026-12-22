#!/usr/bin/env bash
# Runs one table through the extension and through every driver build, each
# run a fresh process, and appends one JSON line a run to $OUT. Within a
# repetition the extension and every build run back to back, so they see the
# same machine: compare them within a repetition, never across files.
#
#   ./run.sh fact|wide|text [REPS] [VARIANT...]
#
# A variant is a binary build/readrate-VARIANT that build.sh made; with none
# named, every one there. The table must have been set up first
# (build/readrate-base -db mssql -shape ... -setup). Needs SCOOT_EXTENSION_DIR
# and the SCOOT_TEST_* variables.
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
out=${OUT:-results.jsonl}
shape=${1:?shape}
reps=${2:-3}
shift; shift || true
variants=("$@")
if [ ${#variants[@]} -eq 0 ]; then
  for b in build/readrate-*; do variants+=("${b#build/readrate-}"); done
fi

run() { "$@" -db mssql -shape "$shape" -rep "$rep" >>"$out" 2>>run.err || echo "failed: $shape $*" >&2; }

for rep in $(seq 1 "$reps"); do
  run build/readrate-base -path ext
  for v in "${variants[@]}"; do
    # The read as the spec has it: the driver's own rows, 16 K packets, the
    # table function as built. Then the driver's fetch alone, rows dropped.
    run "build/readrate-$v" -variant "$v" -path go -handoff tf -packet 16383
    run "build/readrate-$v" -variant "$v" -path go -handoff discard -packet 16383
  done
done
echo "$shape done" >&2
