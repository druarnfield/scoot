#!/usr/bin/env bash
# Checks that the committed cases of Microsoft's documents are what the
# harness's program makes: it runs the program into an empty folder and
# compares that folder with the committed one, file for file. The README.md
# and the .gitattributes beside the cases are the repository's and are left
# out.
#
# It also holds the program to the standard library: its module is written by
# an author who is kept from scoot's code, and imports nothing of it. And it
# runs the module's own tests, which the repository's go test does not reach.
#
# It fails when there is no module, when none of its tests ran or when the
# program wrote no case: a check in which nothing ran is not a pass.
#
# Run: scripts/ssas-documents.sh [MODULE [CASES]]
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
module=${1:-$root/harness/ssas-documents}
cases=${2:-$root/internal/xmla/testdata/documents}

if [ ! -f "$module/go.mod" ]; then
  echo "ssas-documents: there is no module at $module" >&2
  exit 1
fi

# GOWORK and GOPROXY are set so that the module stands alone and fetches
# nothing.
outside=$(cd "$module" && GOWORK=off GOPROXY=off go list -deps -f '{{if not .Standard}}{{if not .Module.Main}}{{.ImportPath}}{{end}}{{end}}' ./...)
if [ -n "$outside" ]; then
  echo "ssas-documents: the module imports outside the standard library:" >&2
  echo "$outside" >&2
  exit 1
fi

tested=$(cd "$module" && GOWORK=off GOPROXY=off go test ./... 2>&1) || {
  echo "ssas-documents: the module's own tests fail:" >&2
  echo "$tested" >&2
  exit 1
}
if ! grep '^ok' <<<"$tested" | grep -vF '[no tests to run]' >/dev/null; then
  echo "ssas-documents: the module has no test that ran" >&2
  exit 1
fi

made=$(mktemp -d)
trap 'rm -rf "$made"' EXIT
(cd "$module" && GOWORK=off GOPROXY=off go run . "$made") >/dev/null

count=$(find "$made" -type f | wc -l)
if [ "$count" -eq 0 ]; then
  echo "ssas-documents: the program wrote no case" >&2
  exit 1
fi
if ! diff -r --brief --exclude=README.md --exclude=.gitattributes "$made" "$cases" >&2; then
  echo "ssas-documents: the committed cases under $cases are not what the program makes (shown above: left is made, right is committed)" >&2
  exit 1
fi
echo "ssas-documents: the module's tests pass, and $count files are each as the program makes them"
