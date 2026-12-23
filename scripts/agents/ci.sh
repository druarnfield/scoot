#!/usr/bin/env bash
# ci.sh TICKET
#
# Push the ticket branch, find the GitHub Actions run for the pushed commit,
# wait for it, and message the agent the result. On failure the failed-step
# log is saved to $AGENT_STATE/results/<n>-ci-<run id>.log and its path is
# sent to the agent. The run tests the committed head; uncommitted paths in
# the worktree are reported, not tested.
#
# Environment: AGENT_STATE (required), SCOOT_REPO, SSH_AUTH_SOCK if pushes
# go over SSH.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
[ $# -ge 1 ] || { sed -n '2,11p' "$0"; exit 2; }
n=${1#t} name="t$n"
say() { prompt_agent "$name" "Orchestrator: $1" || true; }

wt=$(ticket_worktree "$n") || { echo "no worktree for ticket $n" >&2; exit 1; }
cd "$wt"
br=$(git rev-parse --abbrev-ref HEAD)
sha=$(git rev-parse HEAD)
dirty=$(git status --porcelain | wc -l)

if ! git push origin "$br" >/dev/null 2>&1; then
  say "pushing $br failed; your full run did not start. Carry on and request again later."
  exit 1
fi

id=""
for _ in $(seq 1 20); do
  sleep 6
  id=$(gh run list --branch "$br" --commit "$sha" --limit 1 --json databaseId --jq '.[0].databaseId // empty')
  [ -n "$id" ] && break
done
[ -n "$id" ] || { say "no GitHub Actions run appeared for $br at ${sha:0:7}. Request again."; exit 1; }

log="$AGENT_STATE/results/$n-ci-$id.log"
if gh run watch "$id" --exit-status --interval 20 >/dev/null 2>&1; then
  res=PASS
else
  res=FAIL
  gh run view "$id" --log-failed >"$log" 2>/dev/null || true
fi

msg="full run $res on GitHub Actions (run $id) at your committed head ${sha:0:7}."
[ "$dirty" -eq 0 ] || msg="$msg $dirty uncommitted paths in your worktree were NOT tested."
[ "$res" = PASS ] || msg="$msg Failed-step log: $log (or: gh run view $id --log-failed). Treat every failure as real: fix it, commit, and request another run."
say "$msg"
echo "$res $n run $id"
