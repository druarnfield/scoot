#!/usr/bin/env bash
# Runs the matrix for one table, each run a fresh process, and appends one
# JSON line a run to $OUT. Within a repetition the extension and every Go
# variant run back to back, so they see the same machine: compare them within
# a repetition, never across files.
#
#   ./run.sh ora fact|wide|dates|lob [REPS]
#   ./run.sh mssql fact|wide|text [REPS]
#
# With SET=py (issue #178) the matrix is the short one: the extension, the Go
# driver's fetch and its landed read, and the Python routes of
# ../python-routes, the order turning with the repetition.
#
# The table must have been set up first (./readrate -db ... -shape ... -setup).
# Needs SCOOT_EXTENSION_DIR and the SCOOT_TEST_* variables.
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
bin=${BIN:-./readrate}
out=${OUT:-results.jsonl}
db=${1:?ora or mssql}
shape=${2:?shape}
reps=${3:-3}

# Every process that links scoot's DuckDB package starts again with
# asynchronous preemption off (ADR 0009), so every run has it off, as scoot
# runs today. go_on asks for Go's default back, as a build with no extension
# loaded could run.
run() { "$bin" -db "$db" -shape "$shape" -rep "$rep" "$@" >>"$out" 2>>run.err || echo "failed: $db $shape $*" >&2; }
ext() { run -path ext; }
go_() { run -path go "$@"; }
go_on() { GODEBUG=asyncpreemptoff=0 "$bin" -db "$db" -shape "$shape" -rep "$rep" -path go "$@" >>"$out" 2>>run.err || echo "failed: $db $shape $*" >&2; }

pyr() { ${PYREAD:-../python-routes/pyread.py} -db "$db" -shape "$shape" -rep "$rep" "$@" >>"$out" 2>>run.err || echo "failed: py $db $shape $*" >&2; }
if [ "${SET:-}" = py ]; then
  if [ "$db" = ora ]; then
    variants=("ext" "go_ -handoff discard -prefetch 1000" "go_ -handoff ptf -guard B -prefetch 1000"
      "pyr -route oracledb" "pyr -route oracledb -arraysize 1000" "pyr -route read_sql")
  else
    variants=("ext" "go_ -handoff discard -packet 16383" "go_ -handoff ptf -packet 16383"
      "pyr -route pyodbc" "pyr -route pymssql" "pyr -route read_sql")
  fi
  n=${#variants[@]}
  for rep in $(seq 1 "$reps"); do
    for i in $(seq 0 $((n - 1))); do ${variants[$(((i + rep - 1) % n))]}; done
  done
  echo "$db $shape done" >&2
  exit 0
fi

for rep in $(seq 1 "$reps"); do
  ext
  case "$db" in
    ora)
      if [ "$shape" = lob ]; then
        go_ -handoff discard
        go_ -handoff tf
        go_ -handoff ptf
        go_ -handoff arrow
        # A round trip a LOB: slow enough that once is plenty.
        [ "$rep" = 1 ] && go_ -handoff discard -lob STREAM
        [ "$rep" = 1 ] && go_ -handoff ptf -lob STREAM
        continue
      fi
      # The driver's own fetch, rows dropped in Go.
      go_ -handoff discard
      go_ -handoff discard -reader sql
      go_ -handoff discard -prefetch 1000
      go_ -handoff discard -prefetch 10000
      go_ -handoff batches
      # The hand-offs, dates read as binary with no leap-day guard.
      go_ -handoff tf
      go_ -handoff ptf
      go_ -handoff arrow
      go_ -handoff arrow -batch 122880
      # The leap-day guard options, through the parallel table function.
      go_ -handoff ptf -guard A
      go_ -handoff ptf -guard Atext
      go_ -handoff ptf -guard B
      # Fetch size, streams, and Go's default preemption.
      go_ -handoff ptf -guard B -prefetch 1000
      go_ -handoff ptf -guard B -streams 2
      go_ -handoff ptf -guard B -streams 4
      go_on -handoff ptf -guard B
      ;;
    mssql)
      go_ -handoff discard
      go_ -handoff discard -reader sql
      go_ -handoff discard -packet 16383
      go_ -handoff discard -packet 32767
      go_ -handoff batches -packet 16383
      go_ -handoff tf
      go_ -handoff ptf
      go_ -handoff tf -packet 16383
      go_ -handoff ptf -packet 16383
      go_ -handoff arrow -packet 16383
      go_ -handoff arrow -packet 16383 -batch 122880
      go_ -handoff ptf -packet 16383 -streams 2
      go_ -handoff ptf -packet 16383 -streams 4
      go_on -handoff ptf -packet 16383
      ;;
  esac
done
echo "$db $shape done" >&2
