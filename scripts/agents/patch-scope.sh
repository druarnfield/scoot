#!/usr/bin/env bash
# patch-scope.sh BASE REF...
#
# Whether each REF, set against BASE, still meets the conditions of a patch
# release that a diff can show (docs/maintainers/releasing.md, "A patch
# release"): no migration, no move of DuckDB, go-ora or go-mssqldb, and no
# change to the build or to the Release workflow. Prints `IN SCOPE <ref>`, or
# `OUT OF SCOPE <ref>` with a line for each condition broken, and exits 1 when
# any REF is out of scope.
#
# It cannot see a new strategy or source kind, or a new key, flag, exit code
# or result field: those are read by the observer.
#
# Run it on each reported ticket branch before land.sh, and on the integration
# branch before the pull request. BASE is what the release is cut from,
# origin/main as a rule.
set -euo pipefail
[ $# -ge 2 ] || { sed -n '2,16p' "$0"; exit 2; }
repo=${SCOOT_REPO:-$(git rev-parse --show-toplevel)}
cd "$repo"
base=$1
shift

# The files that are the build and the Release workflow.
build_files=(Dockerfile .github/workflows/release.yml scripts/build-image.sh
  scripts/build-windows.sh scripts/pack-release.sh scripts/release.sh
  scripts/release-github.sh)
migrations_file=internal/state/migrate.go

# migrations_of REV: the list of migrations as REV has it, from its opening
# line to the first line that is a closing brace alone.
migrations_of() {
  git show "$1:$migrations_file" 2>/dev/null | awk '/^var migrations = /{on=1} on{print} on&&/^}$/{exit}'
}

status=0
for ref in "$@"; do
  from=$(git merge-base "$base" "$ref")
  broken=()

  if [ "$(migrations_of "$from")" != "$(migrations_of "$ref")" ]; then
    broken+=("a migration: the list of migrations in $migrations_file differs")
  fi

  pins=$(git diff "$from" "$ref" -- go.mod | grep -E '^[+-][^+-]' | grep -E 'duckdb|go-ora|go-mssqldb' || true)
  if [ -n "$pins" ]; then
    broken+=("a pinned module: go.mod differs in $(echo "$pins" | wc -l) line(s) that name DuckDB, go-ora or go-mssqldb")
  fi

  drivers=$(git diff --name-only "$from" "$ref" -- third_party)
  if [ -n "$drivers" ]; then
    broken+=("the changed drivers: $(echo "$drivers" | wc -l) file(s) under third_party/ differ")
  fi

  build=$(git diff --name-only "$from" "$ref" -- "${build_files[@]}")
  if [ -n "$build" ]; then
    broken+=("the build or the Release workflow: $(echo "$build" | tr '\n' ' ')")
  fi

  if [ ${#broken[@]} -eq 0 ]; then
    echo "IN SCOPE $ref"
  else
    echo "OUT OF SCOPE $ref"
    printf '  %s\n' "${broken[@]}"
    status=1
  fi
done
exit $status
