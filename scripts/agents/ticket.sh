#!/usr/bin/env bash
# Print a ticket whole: its title, its body and every comment, oldest first.
#
#   scripts/agents/ticket.sh <issue or pull request number>
#
# `gh issue view <n>` prints the body without the comments, and with
# --comments, when its output is not a terminal, the comments without the
# body. An agent's output is never a terminal, so either one alone loses half:
# the owner's decisions are often in the comments.
set -euo pipefail

[[ $# -eq 1 && $1 =~ ^[0-9]+$ ]] || { echo "usage: ticket.sh <number>" >&2; exit 2; }

format='"# #\(.number) \(.title)\n\n\(.body)\n" + (.comments | map("\n--- comment by \(.author.login), \(.createdAt) ---\n\n\(.body)\n") | join(""))'
fields=number,title,body,comments

# One number space holds issues and pull requests.
gh issue view "$1" --json "$fields" --jq "$format" 2>/dev/null ||
	gh pr view "$1" --json "$fields" --jq "$format"
