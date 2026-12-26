#!/usr/bin/env bash
# ci.sh TICKET
#
# The full run of a ticket, once its agent has reported: push the branch, find
# the GitHub Actions run for the pushed commit and wait for it. On failure the
# log is saved to $AGENT_STATE/results/<n>-ci-<run id>.log and the agent is
# sent its path. A pass is only printed. The run tests the committed head;
# uncommitted paths in the worktree are reported, not tested.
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
  echo "pushing $br failed; no full run started" >&2; exit 1
fi

id=""
for _ in $(seq 1 20); do
  sleep 6
  id=$(gh run list --branch "$br" --commit "$sha" --workflow "$workflow" --limit 1 --json databaseId --jq '.[0].databaseId // empty')
  [ -n "$id" ] && break
done
[ -n "$id" ] || { echo "no GitHub Actions run appeared for $br at ${sha:0:7}" >&2; exit 1; }

[ "$dirty" -eq 0 ] || echo "$dirty uncommitted paths in $wt were NOT tested"
if gh run watch "$id" --exit-status --interval 20 >/dev/null 2>&1; then
  echo "PASS $n run $id"
  exit 0
fi
found=$(save_failure "$id" "$n-ci")
echo "$found"
say "the full run of your branch at ${sha:0:7} failed on GitHub Actions. $found
Treat every failure as real: fix it, commit, bring your report up to date and say so. The next full run is started for you."
echo "FAIL $n run $id"
exit 1
