#!/usr/bin/env bash
# base.sh [REF]
#
# Prints the commit a parity check of HEAD compares it with: where HEAD left
# REF, or with no REF the nearest of main and the integration branches. On
# such a branch itself that is the commit before HEAD, by first parent.
set -euo pipefail
head=$(git rev-parse HEAD)
if [ $# -gt 0 ] && [ -n "$1" ]; then
  refs=$1
else
  refs=$(git for-each-ref --format='%(refname)' refs/remotes/origin/main 'refs/remotes/origin/feat/*')
fi
best='' least=''
for ref in $refs; do
  base=$(git merge-base "$ref" HEAD) || continue
  [ "$base" != "$head" ] || base=$(git rev-parse HEAD^1)
  count=$(git rev-list --count "$base..HEAD")
  if [ -z "$least" ] || [ "$count" -lt "$least" ]; then best=$base least=$count; fi
done
[ -n "$best" ] || { echo "base.sh: nothing to compare HEAD with" >&2; exit 1; }
echo "$best"
