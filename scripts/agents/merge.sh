#!/usr/bin/env bash
# merge.sh TICKET
#
# Merge ticket/TICKET-* into the integration worktree, then build and vet.
#   - refuses to run when the integration worktree is dirty
#   - on conflict: aborts the merge and lists the conflicting files (exit 1)
#   - after a clean merge: go build and go vet; on success removes the
#     ticket's Herdr workspace
# Conflicts are resolved by a merger agent in the integration worktree, not here.
#
# Environment: AGENT_STATE and INTEG_WORKTREE (path of the worktree with the
# integration branch checked out) are required; SCOOT_REPO.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
: "${INTEG_WORKTREE:?set INTEG_WORKTREE to the integration worktree path}"
[ $# -ge 1 ] || { sed -n '2,12p' "$0"; exit 2; }
n=${1#t}
br=$(ticket_branch "$n")
[ -n "$br" ] || { echo "no branch ticket/$n-*" >&2; exit 1; }
out="$AGENT_STATE/logs/merge-$n.log"

cd "$INTEG_WORKTREE"
if [ -n "$(git status --porcelain)" ]; then
  echo "BUSY integration worktree is not clean"; exit 1
fi
if ! git merge --no-ff --no-edit -m "Merge $br" "$br" >"$out" 2>&1; then
  files=$(git diff --name-only --diff-filter=U)
  git merge --abort
  echo "CONFLICT $br"; echo "$files"
  exit 1
fi
if ! { go build ./... && go vet ./...; } >>"$out" 2>&1; then
  echo "MERGED-BUT-BROKEN $br: build or vet fails on the merge commit; see $out"
  exit 1
fi
echo "MERGED $br at $(git rev-parse --short HEAD)"
ws=$(herdr agent list | jq -r --arg a "t$n" '.result.agents[] | select(.name==$a) | .workspace_id')
if [ -n "$ws" ]; then herdr worktree remove --workspace "$ws" >/dev/null || true; fi
