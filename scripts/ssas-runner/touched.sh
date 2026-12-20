#!/usr/bin/env bash
# touched.sh BASE
#
# Prints true when the commits since HEAD left BASE touch the XMLA client, the
# SSAS source code, or what the SSAS runner job is made of; false otherwise.
# The workflow reads the answer in a job-level condition.
set -euo pipefail
[ $# -eq 1 ] || { sed -n '2,6p' "$0"; exit 2; }

paths=$(git diff --name-only --no-renames "$1...HEAD")
if grep -qE \
  -e '^internal/(xmla|ssas)/' \
  -e '(^|/)ssas[^/]*\.go$' \
  -e '^scripts/ssas-runner/' \
  -e '^\.github/workflows/(ssas|pull-request)\.yml$' \
  -e '^go\.(mod|sum)$' \
  <<<"$paths"; then
  echo true
else
  echo false
fi
