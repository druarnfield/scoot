#!/usr/bin/env bash
# launch.sh TICKET SLUG [MODEL] [EXTRA]
#
# Create a Herdr worktree on branch ticket/TICKET-SLUG cut from
# $INTEGRATION_BRANCH, start a Claude agent named t<TICKET> in its pane, and
# send it the implementer prompt (prompt-implementer.md, placeholders filled),
# with EXTRA added at its end: what only this ticket needs to know, such as
# which tickets run beside it and which test databases are its own.
#
# TICKET may be a name and not a number, for work that has no ticket, such as
# the fixes after a review: launch.sh fix review-findings "" "<the task>". The
# agent is then told that EXTRA is its task, and land.sh closes nothing. A name
# holds lowercase letters, digits, - and _, at most 31 of them: Herdr starts no
# agent under another, so the script refuses it before it makes a worktree.
#
# Environment: AGENT_STATE and INTEGRATION_BRANCH (required), SCOOT_REPO,
# LEDGER_FILE.
# Needs a Herdr session (HERDR_ENV=1), jq and herdr on PATH.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib.sh
. "$here/lib.sh"
: "${INTEGRATION_BRANCH:?set INTEGRATION_BRANCH}"
[ $# -ge 2 ] || { sed -n '2,18p' "$0"; exit 2; }
n=$1 slug=$2 model=${3:-} extra=${4:-}
branch="ticket/$n-$slug" name="t$n"
log="$AGENT_STATE/logs/launch-$n.json"

# Herdr's own rule for an agent's name, less the t before it.
case $n in "" | *[!a-z0-9_-]*) bad=1 ;; *) bad="" ;; esac
if [ -n "$bad" ] || [ ${#n} -gt 31 ]; then
  echo "'$n' cannot name an agent: use lowercase letters, digits, - and _, 1 to 31 characters" >&2
  exit 2
fi
case $n in *[!0-9]*) [ -n "$extra" ] || { echo "work without a ticket needs EXTRA: it is the task" >&2; exit 2; } ;; esac
herdr worktree create --cwd "$repo" --branch "$branch" --base "$INTEGRATION_BRANCH" \
  --label "#$n $slug" --no-focus >"$log"
pane=$(head -1 "$log" | jq -r '.result.root_pane.pane_id')
sleep 2
herdr agent start "$name" --kind claude --pane "$pane" --timeout 60000 -- \
  --permission-mode auto ${model:+--model "$model"} >>"$log" 2>&1 ||
  echo "agent start not ready; see $log" >&2

prompt=$(sed \
  -e "s|{{TICKET}}|$n|g" \
  -e "s|{{BRANCH}}|$branch|g" \
  -e "s|{{INTEGRATION_BRANCH}}|$INTEGRATION_BRANCH|g" \
  -e "s|{{REPORT_FILE}}|$(report_file "$n")|g" \
  -e "s|{{BRIEF_FILE}}|$AGENT_STATE/brief.md|g" \
  -e "s|{{LEDGER_FILE}}|$ledger|g" \
  "$here/prompt-implementer.md")
case $n in *[!0-9]*)
  prompt="$prompt

There is no ticket #$n: \`gh issue view\` has nothing for it. Your task is what follows, and its criteria are yours to meet as a ticket's would be." ;;
esac
[ -z "$extra" ] || prompt="$prompt

For this ticket: $extra"
prompt_agent "$name" "$prompt"
echo "ticket $n pane $pane status $(agent_status "$name")"
