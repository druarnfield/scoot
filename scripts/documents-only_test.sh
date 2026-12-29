#!/usr/bin/env bash
# Tests documents-only.sh against a throwaway repository: which changes count
# as documents alone, and so skip the heavy jobs of the Pull request workflow.
# Needs git. Run: scripts/documents-only_test.sh
set -uo pipefail
script=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/documents-only.sh
fails=0
ran=0
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT

git init -q -b main "$T"
cd "$T" || exit 1
git config user.name test
git config user.email test@example.com
mkdir -p docs/adr internal/x/testdata scripts
echo a >README.md; echo a >docs/guide.md; echo a >docs/adr/0001.md
echo a >main.go; echo a >internal/x/testdata/golden.md; echo a >NOTICE
git add . && git commit -q -m base

# expect WANT DESCRIPTION PATH...: on a branch cut from main, a commit that
# changes each PATH (a path that is there is rewritten, "rm:PATH" removes
# one, "mv:FROM:TO" moves one), then what the script says of it.
expect() {
  local want=$1 what=$2 got p from to
  shift 2
  ran=$((ran+1))
  git checkout -q -B case main
  for p in "$@"; do
    case "$p" in
      rm:*) git rm -q "${p#rm:}" ;;
      mv:*) p=${p#mv:}; from=${p%%:*}; to=${p#*:}
            mkdir -p "$(dirname "$to")"; git mv "$from" "$to" ;;
      *) mkdir -p "$(dirname "$p")"; echo changed >>"$p"; git add "$p" ;;
    esac
  done
  git commit -q --allow-empty -m "$what"
  got=$("$script" main 2>&1)
  if [ "$got" = "$want" ]; then echo "ok   $what: $got"
  else echo "FAIL $what: got '$got', want '$want'"; fails=$((fails+1)); fi
}

expect true  "a guide" docs/guide.md
expect true  "a new ADR" docs/adr/0002.md
expect true  "every document on the list" docs/guide.md GLOSSARY.md README.md CLAUDE.md CODING_STANDARDS.md
expect true  "a document removed" rm:docs/guide.md
expect true  "a file under docs/ that is not Markdown" docs/figure.svg
expect false "a Go file" main.go
expect false "a guide and a Go file" docs/guide.md main.go
expect false "a workflow" .github/workflows/pull-request.yml
expect false "a script" scripts/build.sh
expect false "a golden file that is Markdown" internal/x/testdata/golden.md
expect false "testdata at the root" testdata/golden.md
expect false "testdata under docs/" docs/testdata/golden.md
expect false "NOTICE, which the image carries" NOTICE
expect false "a README beside code" internal/x/README.md
expect false "a Markdown file at the root that is not on the list" NOTES.md
expect false "a file whose name only ends like a listed one" internal/README.md
expect false "a Go file moved into docs/" mv:main.go:docs/main.go
expect false "a guide moved out of docs/" mv:docs/guide.md:internal/x/guide.md
expect false "a path git quotes" "docs/caf"$'\303\251'".md"
# The pages a database test reads are not on the list: the tutorial's run
# test reads its page and its project, and the collation test one how-to page.
expect false "the tutorial's page" docs/tutorials/load-your-first-csv-file.md
expect false "a file of the tutorial's project" docs/tutorials/first-csv-file/scoot_project.yaml
expect false "a guide and the tutorial's page" docs/guide.md docs/tutorials/load-your-first-csv-file.md
expect false "the how-to page the collation test reads" docs/how-to/repair-a-collation-changed-by-hand.md
expect false "a guide moved into docs/tutorials/" mv:docs/guide.md:docs/tutorials/guide.md
expect true  "another how-to page" docs/how-to/install-scoot.md
expect true  "a page whose name only begins like the tutorials folder" docs/tutorials-to-come.md
expect false "nothing" 

# Two commits, the first a Go file and the second a guide: everything since
# the base counts, not the last commit.
ran=$((ran+1))
git checkout -q -B case main
echo changed >>main.go; git commit -q -am code
echo changed >>docs/guide.md; git commit -q -am guide
got=$("$script" main 2>&1)
if [ "$got" = false ]; then echo "ok   a Go file, then a guide in a later commit: $got"
else echo "FAIL a Go file, then a guide in a later commit: got '$got', want 'false'"; fails=$((fails+1)); fi

# A base that has moved on since the branch was cut: what the base gained is
# not the branch's change.
ran=$((ran+1))
git checkout -q -B case main
echo changed >>docs/guide.md; git commit -q -am guide
git checkout -q main; echo changed >>main.go; git commit -q -am "main moves on"
git checkout -q case
got=$("$script" main 2>&1)
if [ "$got" = true ]; then echo "ok   a guide, on a base that gained a Go file since: $got"
else echo "FAIL a guide, on a base that gained a Go file since: got '$got', want 'true'"; fails=$((fails+1)); fi

ran=$((ran+1))
if "$script" >/dev/null 2>&1; then echo "FAIL no base given: exit 0"; fails=$((fails+1))
else echo "ok   no base given: refused"; fi
ran=$((ran+1))
if "$script" no-such-ref >/dev/null 2>&1; then echo "FAIL a base that is not there: exit 0"; fails=$((fails+1))
else echo "ok   a base that is not there: refused"; fi

echo
[ "$ran" -gt 0 ] || { echo "no case ran"; exit 1; }
if [ "$fails" -eq 0 ]; then echo "pass: $ran cases"; else echo "$fails of $ran cases failed"; exit 1; fi
