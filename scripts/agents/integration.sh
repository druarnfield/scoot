#!/usr/bin/env bash
# integration.sh [--wait]
#
# Every full run of the integration branch that failed and is not in the flake
# ledger, with its failed tests. Exits 1 when there is one. A run counts as
# seen when its id is in the ledger, with the test and the error. These are
# the runs that verify a landing: land.sh pushes each merged state here and
# waits for its run, and a ticket branch's own run (ci.sh) is of the ticket
# alone.
#
# --wait first waits for the runs still going. Use it before the pull request.
# land.sh runs it without, before it merges.
#
# --wait also fails when the branch the release merges into has moved on:
# origin/BASE_BRANCH must be an ancestor of origin/INTEGRATION_BRANCH, so that
# what the runs and the hand steps tested is what the merge will make. In the
# run of release 0.3.2 main took another pull request twenty minutes after the
# integration branch was cut, and the pages and the dev-server suite were run
# on a tree that was not the one tagged.
#
# Environment: AGENT_STATE and INTEGRATION_BRANCH (required), LEDGER_FILE,
# SCOOT_REPO, BASE_BRANCH (default main).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
: "${INTEGRATION_BRANCH:?set INTEGRATION_BRANCH}"
case "${1:-}" in ""|--wait) ;; *) sed -n '2,16p' "$0"; exit 2 ;; esac
cd "$repo"

runs() { # runs STATUS: the ids of the integration branch's runs in it
  gh run list --branch "$INTEGRATION_BRANCH" --workflow "$workflow" --status "$1" --limit 100 --json databaseId --jq '.[].databaseId'
}

if [ "${1:-}" = --wait ]; then
  for status in queued in_progress; do
    for id in $(runs "$status"); do
      gh run watch "$id" --interval 20 >/dev/null 2>&1 || true
    done
  done
fi

# Asked for first and on its own, so that a gh that fails stops the script
# rather than reading as no failed run.
failed=$(runs failure)
unseen=0
for id in $failed; do
  if [ -f "$ledger" ] && grep -qw -- "$id" "$ledger"; then continue; fi
  unseen=$((unseen+1))
  save_failure "$id" integration
done
if [ "$unseen" -gt 0 ]; then
  echo "$unseen failed on $INTEGRATION_BRANCH and not in $ledger: add a line for each failed test, with the run id"
  exit 1
fi
if [ "${1:-}" = --wait ]; then
  base=${BASE_BRANCH:-main}
  git fetch -q origin "$base" "$INTEGRATION_BRANCH" ||
    { echo "could not fetch origin/$base and origin/$INTEGRATION_BRANCH: nothing says whether $base has moved on"; exit 1; }
  if ! git merge-base --is-ancestor "origin/$base" "origin/$INTEGRATION_BRANCH"; then
    ahead=$(git rev-list --count "origin/$INTEGRATION_BRANCH..origin/$base")
    echo "origin/$base has $ahead commit(s) that $INTEGRATION_BRANCH lacks: merge origin/$base into it and land that before the hand steps and the pull request"
    exit 1
  fi
fi
passed=$(runs success | wc -l)
echo "no failed run of $INTEGRATION_BRANCH is missing from the ledger: $passed passed, $(wc -w <<<"$failed") failed and in it"
