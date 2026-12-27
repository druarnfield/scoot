#!/usr/bin/env bash
# Open a new Herdr tab in the caller's workspace and start Claude in it with one prompt.
# The prompt is Claude's own argument, so it is the session's first user message and a
# leading slash command runs. Text sent in afterwards is taken as a paste when it is long,
# and a pasted slash command does not run.
# Usage: spawn.sh <tab-label> <agent-name> <prompt>
#   agent-name must match [a-z][a-z0-9_-]{0,31} and be unique among live agents.
# The user's focus is left where it is. Prints the agent's name, status, tab id and title.
set -euo pipefail
label="${1:?usage: spawn.sh <tab-label> <agent-name> <prompt>}"
name="${2:?agent name}"
prompt="${3:?prompt}"

if [ "${HERDR_ENV:-}" != 1 ]; then
  echo "not running inside Herdr (HERDR_ENV is not 1); nothing started" >&2
  exit 3
fi

pane="$(herdr tab create --workspace "$HERDR_WORKSPACE_ID" --cwd "$PWD" --label "$label" --no-focus |
  python3 -c 'import sys, json; print(json.load(sys.stdin)["result"]["root_pane"]["pane_id"])')"
# A session that starts on a prompt is working at once and may never be seen ready for
# input, so a timeout here is not a failure: the status printed below is the evidence.
herdr agent start "$name" --kind claude --pane "$pane" --timeout 20000 -- "$prompt" >/dev/null 2>&1 || true
# When the start timed out the session is running but was never given its name.
herdr agent get "$name" >/dev/null 2>&1 || herdr agent rename "$pane" "$name" >/dev/null
sleep 8
herdr agent get "$name" | python3 -c '
import sys, json
a = json.load(sys.stdin)["result"]["agent"]
print(a["name"], a["agent_status"], a["tab_id"], a.get("terminal_title_stripped", ""))'
