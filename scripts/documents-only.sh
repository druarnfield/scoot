#!/usr/bin/env bash
# documents-only.sh BASE
#
# Prints true when every path the commits since HEAD left BASE touch is a
# document, on the list below; false otherwise, and false when they touch
# nothing. The Pull request workflow reads the answer and skips the databases,
# the image build, the rebuild check of the changed drivers and Windows for a
# change to documents alone (docs/maintainers/testing.md).
#
# The list is of what may skip, so that a path nobody thought of starts the
# full run. A file under a testdata/ is not a document, wherever it is, nor is
# one a build, a script or a release reads: LICENSE, NOTICE,
# internal/xmla/ATTRIBUTION.md, scripts/agents/prompt-implementer.md. Nor is
# a page a database test reads: docs/tutorials/, whose page and project the
# tutorial's run test runs (internal/engine/local/tutorial_test.go), and
# docs/how-to/repair-a-collation-changed-by-hand.md, whose statements
# internal/engine/local/collation_changed_test.go runs. A file moved off the
# list or onto it counts under both its names.
set -euo pipefail
[ $# -eq 1 ] || { sed -n '2,18p' "$0"; exit 2; }

paths=$(git diff --name-only --no-renames "$1...HEAD")
if [ -z "$paths" ]; then
  echo false
elif grep -qE \
  -e '(^|/)testdata/' \
  -e '^docs/tutorials/' \
  -e '^docs/how-to/repair-a-collation-changed-by-hand\.md$' \
  <<<"$paths"; then
  echo false
elif grep -qvE \
  -e '^docs/' \
  -e '^(GLOSSARY|README|CLAUDE|CODING_STANDARDS)\.md$' \
  <<<"$paths"; then
  echo false
else
  echo true
fi
