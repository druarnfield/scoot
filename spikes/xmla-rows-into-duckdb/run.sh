#!/bin/bash
# Usage: run.sh <binary> <out.jsonl>. Each run is a fresh process; GODEBUG=asyncpreemptoff=1 as scoot runs.
BIN=$1; OUT=$2
export GODEBUG=asyncpreemptoff=1
TMP=$(mktemp -d)
r() { # label, args...
  label=$1; shift
  for i in 1 2 3; do
    echo "{\"label\":\"$label\",\"load\":\"$(cut -d' ' -f1 /proc/loadavg)\",\"r\":$($BIN "$@" -tmp $TMP)}" >> $OUT
  done
}
for N in 1000000 10000000; do
  s=$([ $N = 1000000 ] && echo 1M || echo 10M)
  r $s-gen -mech gen -rows $N
  r $s-gen-chan -mech gen -chan -rows $N
  r $s-app -mech app -rows $N
  r $s-app-chan -mech app -chan -rows $N
  r $s-chunk -mech chunk -rows $N
  r $s-chunk-chan -mech chunk -chan -rows $N
  r $s-row -mech row -rows $N
  r $s-arrow-122880 -mech arrow -batch 122880 -rows $N
  r $s-arrow-2048 -mech arrow -batch 2048 -rows $N
done
for m in app chunk arrow; do r 10M-2GB-$m -mech $m -rows 10000000 -mem 2GB; done
r 10M-2GB-chunk-chan -mech chunk -chan -rows 10000000 -mem 2GB
rm -rf $TMP
