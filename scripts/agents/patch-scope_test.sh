#!/usr/bin/env bash
# Tests for patch-scope.sh against a throwaway repository.
# Run: scripts/agents/patch-scope_test.sh
# Each check is given the status of the command or condition just before it,
# on purpose: the $? that SC2319 and SC2181 flag is what the check reads.
# shellcheck disable=SC2319,SC2181
set -uo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fails=0
check() { # check DESCRIPTION CONDITION-EXIT-STATUS
  if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi
}

T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
export SCOOT_REPO="$T/repo"
git init -q -b main "$SCOOT_REPO"
cd "$SCOOT_REPO" || exit 1
git config user.email t@t; git config user.name t
mkdir -p internal/state third_party/go-ora .github/workflows scripts cmd
cat >internal/state/migrate.go <<'GO'
package state

var migrations = [][]string{
	{"CREATE TABLE a (x int)"},
}

func lockWait() int { return 60 }
GO
cat >go.mod <<'MOD'
module scoot

require (
	github.com/duckdb/duckdb-go/v2 v2.20001.0
	golang.org/x/text v0.1.0
)

replace github.com/sijms/go-ora/v3 => ./third_party/go-ora
MOD
echo FROM base >Dockerfile
echo on: push >.github/workflows/release.yml
echo on: push >.github/workflows/pull-request.yml
echo build >scripts/build-image.sh
echo driver >third_party/go-ora/conn.go
echo code >cmd/main.go
git add -A; git commit -q -m base

# branch NAME: a branch from main, checked out.
branch() { git checkout -q -b "$1" main; }
# commit: all that is changed, on the branch checked out.
commit() { git add -A; git commit -q -m change; }
scope() { "$here/patch-scope.sh" main "$@" 2>&1; }

branch fix; echo fixed >cmd/main.go; echo on: pull_request >.github/workflows/pull-request.yml
sed -i 's/return 60/return 90/' internal/state/migrate.go
sed -i 's/v0.1.0/v0.2.0/' go.mod; commit
out=$(scope fix); check "a fix to code, another module and the pull request workflow is in scope" $?
[ "$out" = "IN SCOPE fix" ]; check "and it says so in one line" $?

branch migration; sed -i 's/^}$/\t{"ALTER TABLE a ADD y int"},\n}/' internal/state/migrate.go; commit
out=$(scope migration); [ $? -eq 1 ]; check "a new migration is out of scope" $?
grep -q "a migration" <<<"$out"; check "and the migration is named" $?

branch duckdb; sed -i 's/v2.20001.0/v2.20002.0/' go.mod; commit
out=$(scope duckdb); [ $? -eq 1 ]; check "a moved DuckDB is out of scope" $?
grep -q "a pinned module" <<<"$out"; check "and the pin is named" $?

branch driver; echo changed >third_party/go-ora/conn.go; commit
out=$(scope driver); [ $? -eq 1 ]; check "a changed driver is out of scope" $?

branch dockerfile; echo FROM other >Dockerfile; commit
out=$(scope dockerfile); [ $? -eq 1 ]; check "a changed Dockerfile is out of scope" $?
grep -q "Dockerfile" <<<"$out"; check "and the file is named" $?

branch release; echo on: tag >.github/workflows/release.yml; commit
scope release >/dev/null; [ $? -eq 1 ]; check "a changed Release workflow is out of scope" $?

out=$(scope fix driver); [ $? -eq 1 ]; check "one branch out of scope among several fails the call" $?
grep -q "IN SCOPE fix" <<<"$out"; check "and the branch in scope is still reported" $?

# main moves on after the branch was cut: what main gained is not the branch's.
git checkout -q main; echo FROM newer >Dockerfile; commit
scope fix >/dev/null; check "a change main made after the branch was cut is not counted against it" $?

"$here/patch-scope.sh" main >/dev/null 2>&1; [ $? -eq 2 ]; check "no ref to check is a usage error" $?

if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
