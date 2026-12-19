#!/usr/bin/env bash
# Open a new Herdr tab in the caller's workspace, start Claude in it and send one prompt.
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
herdr agent start "$name" --kind claude --pane "$pane" --timeout 60000 >/dev/null
# No --wait: a wayfinder session runs for a long time, and submission is all we need to confirm.
herdr agent prompt "$name" "$prompt" >/dev/null
sleep 8
herdr agent get "$name" | python3 -c '
import sys, json
a = json.load(sys.stdin)["result"]["agent"]
print(a["name"], a["agent_status"], a["tab_id"], a.get("terminal_title_stripped", ""))'
