#!/usr/bin/env bash
# Runs one phase of the matrix, each run a fresh process, and appends one JSON
# line a run to results.jsonl. The paths are interleaved: within a repetition
# and a connection count the extension and the Go variants run back to back,
# so they see the same machine.
#
#   ./run.sh heap [REPS]     fact table into a typed heap: every variant
#   ./run.sh wide [REPS]     30-column table with strings into a typed heap
#   ./run.sh indexed [REPS]  fact table into a clustered key, an indexed heap, a columnstore
#   ./run.sh slice8 [REPS]   issue #175: the slice reads at eight connections
#   ./run.sh encfact|encwide|enctext [REPS]   issue #172: the vector encoder against the
#                            extension (and go-mssqldb's own bulk copy where it can load the shape)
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
enc() { "$bin" -path enc "$@" >>"$out" 2>>run.err || echo "failed: enc $*" >&2; }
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
      encfact|encwide)
        shape=${phase#enc}
        ext -shape "$shape" -target heap -conns "$conns"
        enc -shape "$shape" -target heap -conns "$conns" -packet 16383
        enc -shape "$shape" -target heap -conns "$conns"
        go_ -shape "$shape" -target heap -conns "$conns" -read raw -packet 16383
        ;;
      enctext)
        ext -shape text -target heap -conns "$conns"
        enc -shape text -target heap -conns "$conns" -packet 16383
        ;;
      types185)
        # Issue #185: the text table with char and varchar declared nvarchar
        # on the wire, against the extension and against the encoder's own
        # code page 1252 encoding. One scan hands out the chunks (issue #175).
        variants=("ext" "enc -wire nvarchar" "enc -wire native")
        for i in 0 1 2; do
          v=${variants[$(((i + rep - 1) % 3))]}
          if [ "$v" = ext ]; then ext -shape text -target heap -conns "$conns"
          else ${v%% *} ${v#* } -shape text -target heap -conns "$conns" -packet 16383 -slicing scan; fi
        done
        ;;
      slice8)
        # Issue #175: the slice reads at eight connections, each against the
        # extension, on all three tables. The order turns with the repetition
        # so no variant always follows the same neighbour.
        [ "$conns" = 8 ] || continue
        for shape in fact wide text; do
          variants=("ext" "enc -slicing query" "enc -slicing query -loadthreads 1" "enc -slicing query -loadthreads 2" "enc -slicing scan")
          if [ "$(nproc)" -gt 4 ]; then
            variants+=("enc -slicing query -loadthreads 4")
          else
            # A small machine: DuckDB made to fan out as a 16-core one does.
            variants+=("enc -slicing query -duckthreads 16" "enc -slicing scan -duckthreads 16")
          fi
          n=${#variants[@]}
          for i in $(seq 0 $((n - 1))); do
            v=${variants[$(((i + rep - 1) % n))]}
            if [ "$v" = ext ]; then ext -shape "$shape" -target heap -conns 8
            else ${v%% *} ${v#* } -shape "$shape" -target heap -conns 8 -packet 16383; fi
          done
        done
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
