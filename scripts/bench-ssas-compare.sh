#!/usr/bin/env bash
# bench-ssas-compare.sh BASE BENCH COUNT
#
# Runs the SSAS benchmarks that the pattern BENCH names on the commit BASE and
# on the working tree, COUNT times each and by turns, and prints the benchstat
# table. By turns, so that a machine that slows down slows both. BASE is built
# in a worktree of its own, removed at the end, and nothing is kept.
set -euo pipefail
[ $# -eq 3 ] || { sed -n '2,7p' "$0"; exit 2; }
base=$1 pattern=$2 count=$3

benchstat=golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce
root=$(git rev-parse --show-toplevel)
git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null \
  || { echo "no commit $base to compare with" >&2; exit 1; }

work=$(mktemp -d)
trap 'git -C "$root" worktree remove --force "$work/base" 2>/dev/null || true; rm -rf "$work"' EXIT
git -C "$root" worktree add --quiet --detach "$work/base" "$base"

packages=(xmla ssas)
for package in "${packages[@]}"; do
  [ -f "$work/base/internal/$package/bench_test.go" ] \
    || { echo "$base has no benchmark in internal/$package: name a later commit, BENCH_BASE=<commit>" >&2; exit 1; }
  (cd "$work/base" && go test -c -o "$work/base-$package.test" "./internal/$package")
  (cd "$root" && go test -c -o "$work/tree-$package.test" "./internal/$package")
done

for turn in $(seq "$count"); do
  echo "turn $turn of $count" >&2
  for package in "${packages[@]}"; do
    for side in base tree; do
      dir=$root
      [ "$side" = tree ] || dir=$work/base
      (cd "$dir/internal/$package" && "$work/$side-$package.test" \
        -test.run '^$' -test.bench "$pattern" -test.benchtime 1x -test.timeout 0) >>"$work/$side.txt" \
        || { cat "$work/$side.txt" >&2; exit 1; }
    done
  done
done

# A pattern that matches nothing is no failure to go test, and benchstat
# prints nothing for it.
for side in base tree; do
  grep -q '^Benchmark' "$work/$side.txt" \
    || { echo "no benchmark of the $side ran for '$pattern': it is matched a level at a time, as Client/narrow" >&2; exit 1; }
done

(cd "$root" && go run "$benchstat" "$base=$work/base.txt" "working tree=$work/tree.txt")
