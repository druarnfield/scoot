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
#   ./run.sh py [REPS]       issue #178: the Python routes of ../python-routes beside the
#                            extension, go-mssqldb's bulk copy and the encoder, on all three tables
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
      py)
        # Issue #178. The Python routes load over one connection, so the
        # extension and the Go paths run at one connection beside them, and at
        # eight as scoot loads. go-mssqldb's own bulk copy garbles the text
        # table and is left out of it. The order turns with the repetition.
        [ "$conns" = 1 ] || continue
        pyw=${PYWRITE:-../python-routes/pywrite.py}
        for shape in fact wide text; do
          variants=("ext 1" "ext 8" "enc 1" "encscan 8" "py pyodbc" "py to_sql" "py bcp")
          [ "$shape" = text ] || variants+=("go 1" "go 8")
          n=${#variants[@]}
          for i in $(seq 0 $((n - 1))); do
            v=${variants[$(((i + rep - 1) % n))]}
            kind=${v%% *} arg=${v#* }
            common=(-shape "$shape" -rep "$rep")
            # SCALE is a percentage of each table's full row count.
            full=2000000; [ "$shape" = fact ] && full=5000000
            common+=(-rows $((full * ${SCALE:-100} / 100)))
            case "$kind" in
              ext) ext "${common[@]}" -target heap -conns "$arg" ;;
              enc) enc "${common[@]}" -target heap -conns "$arg" -packet 16383 ;;
              encscan) enc "${common[@]}" -target heap -conns "$arg" -packet 16383 -slicing scan ;;
              go) go_ "${common[@]}" -target heap -conns "$arg" -read raw -packet 16383 ;;
              py)
                extra=()
                # bcp -c refuses the text table's Latin1 columns from a UTF-8 file.
                [ "$arg" = bcp ] && [ "$shape" = text ] && extra=(-utf16)
                $pyw "${common[@]}" -route "$arg" "${extra[@]}" >>"$out" 2>>run.err || echo "failed: py $shape $arg" >&2 ;;
            esac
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
