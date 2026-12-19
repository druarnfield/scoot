#!/usr/bin/env bash
# Print the state of a wayfinder map's tickets, frontier first.
# Usage: frontier.sh <map-issue-number>
# Columns: status, number, type, open blockers, assignee, title.
#   FRONTIER = open, no open blocker, no assignee (takeable now)
#   CLAIMED  = open with an assignee (someone is on it)
#   BLOCKED  = open with at least one open blocker
set -euo pipefail
map="${1:?usage: frontier.sh <map-issue-number>}"
repo="$(gh repo view --json nameWithOwner --jq .nameWithOwner)"

gh api "repos/$repo/issues/$map/sub_issues" --paginate --jq '
  .[] | select(.state == "open") |
  [ (if .issue_dependencies_summary.blocked_by > 0 then "2 BLOCKED"
     elif (.assignees | length) > 0 then "1 CLAIMED"
     else "0 FRONTIER" end),
    "#\(.number)",
    ((.labels | map(.name | select(startswith("wayfinder:")) | sub("wayfinder:"; "")) | join(",")) // "-"),
    "blockers=\(.issue_dependencies_summary.blocked_by)",
    ((.assignees | map(.login) | join(",")) | if . == "" then "-" else . end),
    .title
  ] | @tsv' | sort | cut -c3-

closed="$(gh api "repos/$repo/issues/$map/sub_issues" --paginate --jq '[.[] | select(.state == "closed")] | length' | paste -sd+ | bc)"
echo "closed: $closed"
