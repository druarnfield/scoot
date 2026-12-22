#!/usr/bin/env bash
# base.sh [REF]
#
# Prints the commit a parity check of HEAD compares it with: where HEAD left
# REF. With no REF it is the nearest of where HEAD left main, where it left
# an integration branch, and the last merge it was made on: an integration
# branch grows by merges, and a ticket can be cut from one that is not pushed
# yet. When HEAD is itself that commit, it is the one before HEAD.
set -euo pipefail
head=$(git rev-parse HEAD)
if [ -n "${1:-}" ]; then
  candidates=$(git merge-base "$1" HEAD)
else
  candidates=$(
    git for-each-ref --format='%(refname)' refs/remotes/origin/main 'refs/remotes/origin/feat/*' |
      while read -r ref; do git merge-base "$ref" HEAD || true; done
    git rev-list --first-parent --min-parents=2 --max-count=1 HEAD
  )
fi
best='' least=''
for base in $candidates; do
  [ "$base" != "$head" ] || base=$(git rev-parse HEAD^1)
  count=$(git rev-list --count "$base..HEAD")
  if [ -z "$least" ] || [ "$count" -lt "$least" ]; then best=$base least=$count; fi
done
[ -n "$best" ] || { echo "base.sh: nothing to compare HEAD with" >&2; exit 1; }
echo "$best"
