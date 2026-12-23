#!/usr/bin/env bash
# land.sh TICKET
#
# Merge a ticket, verify the merged state and close the ticket, stopping at
# the first failure. Nothing is pushed or closed after a failed step.
#   1. checks $INTEG_WORKTREE is the worktree of $INTEGRATION_BRANCH
#   2. merge.sh TICKET (a conflict stops it and lists the files)
#   3. if the merged tree equals the ticket branch's tested head, no new run;
#      otherwise pushes the merged state to the ticket branch, waits for its
#      Actions run, and on failure prints the failed tests and saves the log
#      to $AGENT_STATE/results/<n>-land-<run id>.log
#   4. pushes the integration branch
#   5. closes the ticket with a comment made from the report's "Calls made",
#      "For the merge" and "Still owed" sections, with the run ids
#
# Environment: AGENT_STATE, INTEGRATION_BRANCH and INTEG_WORKTREE (required),
# SCOOT_REPO, LAND_POLL (seconds between run lookups, default 6).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
: "${INTEG_WORKTREE:?set INTEG_WORKTREE to the integration worktree path}"
: "${INTEGRATION_BRANCH:?set INTEGRATION_BRANCH}"
[ $# -ge 1 ] || { sed -n '2,16p' "$0"; exit 2; }
n=${1#t}
poll=${LAND_POLL:-6}
die() { echo "STOP $*" >&2; exit 1; }

# in_integ: every step runs from the integration worktree, on its branch.
in_integ() {
  [ "$(pwd -P)" = "$(cd "$INTEG_WORKTREE" && pwd -P)" ] || die "not in $INTEG_WORKTREE (in $(pwd))"
  [ "$(git rev-parse --show-toplevel)" = "$(pwd -P)" ] || die "not at the worktree root"
  [ "$(git rev-parse --abbrev-ref HEAD)" = "$INTEGRATION_BRANCH" ] ||
    die "$INTEG_WORKTREE is not on $INTEGRATION_BRANCH"
}

br=$(ticket_branch "$n")
[ -n "$br" ] || die "no branch ticket/$n-*"
cd "$INTEG_WORKTREE" || die "no $INTEG_WORKTREE"
in_integ

in_integ
"$here/merge.sh" "$n" || die "merge.sh $n failed"

in_integ
tested=$(git rev-parse "$br")
runs=""
if [ "$(git rev-parse 'HEAD^{tree}')" = "$(git rev-parse "$tested^{tree}")" ]; then
  id=$(gh run list --branch "$br" --commit "$tested" --limit 1 --json databaseId --jq '.[0].databaseId // empty' 2>/dev/null || true)
  runs="run ${id:-unknown} (the ticket branch's own head, same tree as the merge)"
else
  in_integ
  sha=$(git rev-parse HEAD)
  git push origin "HEAD:refs/heads/$br" >/dev/null 2>&1 || die "pushing the merged state to $br failed"
  id=""
  for _ in $(seq 1 20); do
    sleep "$poll"
    id=$(gh run list --branch "$br" --commit "$sha" --limit 1 --json databaseId --jq '.[0].databaseId // empty')
    [ -n "$id" ] && break
  done
  [ -n "$id" ] || die "no Actions run appeared for $br at ${sha:0:7}"
  if ! gh run watch "$id" --exit-status --interval 20 >/dev/null 2>&1; then
    log="$AGENT_STATE/results/$n-land-$id.log"
    gh run view "$id" --log-failed >"$log" 2>/dev/null || true
    echo "FAILED run $id on the merged state; log: $log"
    grep -E -- '--- FAIL|^FAIL' "$log" || true
    die "nothing pushed to $INTEGRATION_BRANCH, ticket $n left open"
  fi
  runs="run $id (merged state ${sha:0:7})"
fi

in_integ
git push origin "$INTEGRATION_BRANCH" >/dev/null 2>&1 || die "pushing $INTEGRATION_BRANCH failed"

rep=$(report_file "$n")
body=$(awk '
  /^#/ { keep = ($0 ~ /^#+[ ]*(Calls made|For the merge|Still owed)/) }
  keep' "$rep" 2>/dev/null || true)
comment=$(printf 'Landed on %s at %s. Verified by %s.\n\n%s\n' \
  "$INTEGRATION_BRANCH" "$(git rev-parse --short HEAD)" "$runs" "$body")
gh issue close "$n" --comment "$comment" || die "closing ticket $n failed"
echo "LANDED #$n on $INTEGRATION_BRANCH; $runs"
