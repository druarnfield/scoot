#!/usr/bin/env bash
# land.sh TICKET...
#
# Merge one ticket or several, verify the merged state with one full run and
# close them, stopping at the first failure. Nothing is closed after a failed
# step. The one run is the integration branch's own: the merged state is
# pushed there and its run waited for, so a landing is tested once and not on
# a ticket branch and then again on the integration branch.
#   0. waits for a landing that is still going: one at a time
#   1. checks $INTEG_WORKTREE is the worktree of $INTEGRATION_BRANCH, and that
#      every failed run of that branch is in the flake ledger (integration.sh)
#   2. merge.sh for each ticket, in the order given (a conflict stops it and
#      lists the files). A ticket already merged by hand is passed over
#   3. pushes the integration branch. If the merged tree equals the last
#      ticket's head and that head has a full run that passed (ci.sh), that
#      run stands and none is waited for; otherwise waits for the run of the
#      push, and on failure prints the failed tests, saves the logs to
#      $AGENT_STATE/results/ and stops with the tickets open: the merged state
#      stays on the integration branch, and the next landing waits until the
#      failed run has its line in the flake ledger. A run of that state that
#      failed before and is in the ledger has its failed jobs run again, once
#   4. closes each ticket with a comment made from its report's "Owner
#      decisions", "What an author or operator meets", "Calls made", "Rule
#      amendments", "For the merge" and "Still owed" sections, with the run
#      ids, appends the second and the fourth of those to
#      $AGENT_STATE/calls.md under the ticket's number, and removes its
#      Herdr workspace. With KEEP_TABS=1 the workspaces of this landing stay,
#      for an agent that still has a side job, and the command that removes
#      each is printed. Work launched under a name and not a ticket number has
#      no ticket to close
#   5. with AFTER_LAND set, runs it for each ticket once that ticket is landed
#      and closed, with the ticket's number or name added at the end. It is run
#      by `bash -c` from the directory land.sh was called in. Its failure is
#      printed and does not fail the landing
#
# Environment: AGENT_STATE, INTEGRATION_BRANCH and INTEG_WORKTREE (required),
# SCOOT_REPO, LEDGER_FILE, LAND_POLL (seconds between run lookups, default 6),
# KEEP_TABS (1 keeps the agents' Herdr workspaces), AFTER_LAND (a command).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
: "${INTEG_WORKTREE:?set INTEG_WORKTREE to the integration worktree path}"
: "${INTEGRATION_BRANCH:?set INTEGRATION_BRANCH}"
[ $# -ge 1 ] || { sed -n '2,/^# KEEP_TABS/p' "$0"; exit 2; }
poll=${LAND_POLL:-6}
die() { echo "STOP $*" >&2; exit 1; }

# in_integ: every step runs from the integration worktree, on its branch.
in_integ() {
  [ "$(pwd -P)" = "$(cd "$INTEG_WORKTREE" && pwd -P)" ] || die "not in $INTEG_WORKTREE (in $(pwd))"
  [ "$(git rev-parse --show-toplevel)" = "$(pwd -P)" ] || die "not at the worktree root"
  [ "$(git rev-parse --abbrev-ref HEAD)" = "$INTEGRATION_BRANCH" ] ||
    die "$INTEG_WORKTREE is not on $INTEGRATION_BRANCH"
}

tickets=("${@#t}")
for n in "${tickets[@]}"; do
  [ -n "$(ticket_branch "$n")" ] || die "no branch ticket/$n-*"
done

# The lock goes with this process, however it ends.
exec 9>"$AGENT_STATE/land.lock"
flock --nonblock 9 || { echo "waiting for the landing before this one"; flock 9; }

called_from=$PWD
cd "$INTEG_WORKTREE" || die "no $INTEG_WORKTREE"
in_integ
"$here/integration.sh" || die "a run of $INTEGRATION_BRANCH failed and nobody has looked at it"

for n in "${tickets[@]}"; do
  in_integ
  "$here/merge.sh" "$n" || die "merge.sh $n failed"
done

in_integ
n=${tickets[-1]}
br=$(ticket_branch "$n")
tested=$(git rev-parse "$br")
id=""
if [ "$(git rev-parse 'HEAD^{tree}')" = "$(git rev-parse "$tested^{tree}")" ]; then
  id=$(gh run list --branch "$br" --commit "$tested" --workflow "$workflow" --status success --limit 1 --json databaseId --jq '.[0].databaseId // empty')
fi
if [ -n "$id" ]; then
  runs="run $id (the ticket branch's own head, same tree as the merge)"
  in_integ
  git push origin "$INTEGRATION_BRANCH" >/dev/null 2>&1 || die "pushing $INTEGRATION_BRANCH failed"
else
  in_integ
  sha=$(git rev-parse HEAD)
  git push origin "$INTEGRATION_BRANCH" >/dev/null 2>&1 || die "pushing $INTEGRATION_BRANCH failed"
  for _ in $(seq 1 20); do
    sleep "$poll"
    id=$(gh run list --branch "$INTEGRATION_BRANCH" --commit "$sha" --workflow "$workflow" --limit 1 --json databaseId --jq '.[0].databaseId // empty')
    [ -n "$id" ] && break
  done
  [ -n "$id" ] || die "no Actions run appeared for $INTEGRATION_BRANCH at ${sha:0:7}"
  # A run of this very state that failed and is in the ledger is a failure
  # somebody has looked at and called a flake: only a second run tells.
  if [ "$(gh run view "$id" --json conclusion --jq .conclusion 2>/dev/null)" = failure ] &&
    [ -f "$ledger" ] && grep -qw -- "$id" "$ledger"; then
    echo "run $id failed before and is in the ledger: its failed jobs are run again"
    gh run rerun "$id" --failed >/dev/null 2>&1 || die "running the failed jobs of run $id again failed"
    for _ in $(seq 1 20); do
      sleep "$poll"
      [ "$(gh run view "$id" --json status --jq .status 2>/dev/null)" = completed ] || break
    done
  fi
  if ! gh run watch "$id" --exit-status --interval 20 >/dev/null 2>&1; then
    save_failure "$id" "$n-land"
    die "run $id of the merged state failed on $INTEGRATION_BRANCH, left open: ${tickets[*]}; add its line to the ledger before the next landing"
  fi
  runs="run $id (merged state ${sha:0:7}, on $INTEGRATION_BRANCH)"
fi

for n in "${tickets[@]}"; do
  body=$(awk '
    /^#/ { keep = ($0 ~ /^#+[ ]*(Owner decisions|What an author or operator meets|Calls made|Rule amendments|For the merge|Still owed)/) }
    keep' "$(report_file "$n")" 2>/dev/null || true)
  met=$(awk '
    /^#/ { keep = ($0 ~ /^#+[ ]*What an author or operator meets/); next }
    keep' "$(report_file "$n")" 2>/dev/null || true)
  amended=$(awk '
    /^#/ { keep = ($0 ~ /^#+[ ]*Rule amendments/); next }
    keep' "$(report_file "$n")" 2>/dev/null || true)
  if [ -n "${met//[[:space:]]/}${amended//[[:space:]]/}" ]; then
    printf '\n## #%s\n%s\n' "$n" "$met" >>"$AGENT_STATE/calls.md"
  fi
  # The owner reads amendments where he reads calls: in the run of release
  # 0.3.2 five recorded ones were in the reports alone.
  if [ -n "${amended//[[:space:]]/}" ]; then
    printf '\n### Rule amendments\n%s\n' "$amended" >>"$AGENT_STATE/calls.md"
  fi
  comment=$(printf 'Landed on %s at %s. Verified by %s.\n\n%s\n' \
    "$INTEGRATION_BRANCH" "$(git rev-parse --short HEAD)" "$runs" "$body")
  case $n in
    *[!0-9]*) ;; # launched under a name: there is no ticket
    *) gh issue close "$n" --comment "$comment" || die "closing ticket $n failed" ;;
  esac
  ws=$(herdr agent list | jq -r --arg a "t$n" '.result.agents[] | select(.name==$a) | .workspace_id')
  if [ -n "$ws" ] && [ "${KEEP_TABS:-}" = 1 ]; then
    echo "kept t$n's workspace; when it is done: herdr worktree remove --workspace $ws"
  elif [ -n "$ws" ]; then
    herdr worktree remove --workspace "$ws" >/dev/null || true
  fi
  echo "LANDED #$n on $INTEGRATION_BRANCH; $runs"
  if [ -n "${AFTER_LAND:-}" ]; then
    # 9>&-: what the command leaves running must not hold the landing lock.
    (cd "$called_from" && exec bash -c "$AFTER_LAND \"\$@\"" AFTER_LAND "$n") </dev/null 9>&- ||
      echo "warning: AFTER_LAND failed (exit $?) for #$n: $AFTER_LAND" >&2
  fi
done
