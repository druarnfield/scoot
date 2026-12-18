#!/usr/bin/env bash
# Shared helpers, sourced by the other scripts. Not run directly.
#
# Environment:
#   SCOOT_REPO          the main checkout (default: git rev-parse --show-toplevel)
#   AGENT_STATE         state directory: reports/, queue/, results/, logs (required)
#   INTEGRATION_BRANCH  the branch tickets are cut from and merged into (required where used)

repo=${SCOOT_REPO:-$(git rev-parse --show-toplevel)}
: "${AGENT_STATE:?set AGENT_STATE to the state directory}"
mkdir -p "$AGENT_STATE"/{reports,queue,results,logs}

# agent_status NAME: print the agent's Herdr status (working, idle, ...).
agent_status() {
  herdr agent get "$1" | jq -r '.result.agent.agent_status'
}

# prompt_agent NAME TEXT: submit a prompt and confirm it started.
# A prompt is sometimes left typed but unsubmitted: if the agent is not
# `working` shortly after, send Enter, and check again.
prompt_agent() {
  local name=$1 text=$2 st="" i
  herdr agent prompt "$name" "$text" >/dev/null 2>&1 || true
  for i in 1 2 3; do
    sleep 6
    st=$(agent_status "$name" 2>/dev/null || true)
    [ "$st" = working ] && return 0
    herdr agent send-keys "$name" enter >/dev/null 2>&1 || true
  done
  echo "warning: $name is '$st', not working, after three Enter presses" >&2
  return 1
}

# report_file TICKET: where the implementer writes its report.
report_file() { echo "$AGENT_STATE/reports/$1.md"; }

# ticket_branch TICKET: the local branch named ticket/<n>-*.
ticket_branch() {
  git -C "$repo" branch --list "ticket/$1-*" --format '%(refname:short)' | head -1
}

# ticket_worktree TICKET: path of the worktree that has the ticket's branch checked out.
ticket_worktree() {
  local br
  br=$(ticket_branch "$1")
  [ -n "$br" ] || return 1
  git -C "$repo" worktree list --porcelain |
    awk -v b="refs/heads/$br" '$1=="worktree"{p=$2} $1=="branch" && $2==b {print p}'
}
