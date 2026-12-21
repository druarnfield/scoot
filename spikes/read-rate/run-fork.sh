#!/usr/bin/env bash
# Ticket #188: the Oracle read through three go-oras, each against the
# extension in the same repetition. One JSON line a run is appended to $OUT.
#
#   ./run-fork.sh fact|wide|dates|lob [REPS]
#
# readrate-pinned is built with go-ora v3 at 827975e unchanged (-tags
# pristine, the copy checked out at its first commit); readrate is built with
# the copy as it stands, whose changes are the three small ones and the raw
# sink. The small changes alone are that binary reading the driver's rows
# (-reader raw); the raw path is -reader bytes.
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
out=${OUT:-results.jsonl}
shape=${1:?shape}
reps=${2:-3}
run() { local bin=$1; shift; "./$bin" -db ora -shape "$shape" -rep "$rep" "$@" >>"$out" 2>>run.err || echo "failed: $bin $shape $*" >&2; }
pinned() { run readrate-pinned -path go -driver pinned "$@"; }
small() { run readrate -path go -driver small "$@"; }
bytes_() { run readrate -path go -driver raw -reader bytes "$@"; }

for rep in $(seq 1 "$reps"); do
  run readrate -path ext
  if [ "$shape" = lob ]; then
    # The raw sink does not take a LOB in this spike.
    pinned -handoff tf
    small -handoff discard
    small -handoff tf
    continue
  fi
  # go-ora as pinned: the fetch alone, then landed with no guard and guard B.
  pinned -handoff discard
  pinned -handoff tf
  pinned -handoff tf -guard B -prefetch 1000
  # The three small changes.
  small -handoff discard
  small -handoff tf
  small -handoff tf -guard B
  small -handoff tf -guard B -prefetch 1000
  # The raw sink and scoot's decoders, with the companion column (guard C).
  bytes_ -handoff discard
  bytes_ -handoff batches
  bytes_ -handoff tf
  bytes_ -handoff tf -prefetch 1000
  bytes_ -handoff tf -prefetch 10000
  bytes_ -handoff ptf
  bytes_ -handoff arrow -batch 122880
done
echo "ora $shape done" >&2
