#!/usr/bin/env bash
# Tests that `make check`'s two lints fail on what they exist to catch: a
# workflow step that reads an output nothing defines, and a script that tests
# an unquoted variable. Run: scripts/lint_test.sh
# Each check is given the status of the command or condition just before it,
# on purpose: the $? that SC2319 and SC2181 flag is what the check reads.
# shellcheck disable=SC2319,SC2181
set -uo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fails=0
check() { # check DESCRIPTION CONDITION-EXIT-STATUS
  if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi
}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/wf" "$T/sh"

cat >"$T/wf/bad.yml" <<'Y'
name: bad
on: push
jobs:
  a:
    runs-on: ubuntu-24.04
    steps:
      - id: one
        run: echo "x=1" >>"$GITHUB_OUTPUT"
      - run: echo "${{ steps.one.outputs.x }} ${{ steps.nope.outputs.y }}"
Y
cat >"$T/wf/good.yml" <<'Y'
name: good
on: push
jobs:
  a:
    runs-on: ubuntu-24.04
    steps:
      - id: one
        run: echo "x=1" >>"$GITHUB_OUTPUT"
      - run: echo "${{ steps.one.outputs.x }}"
Y
cat >"$T/sh/bad.sh" <<'S'
#!/usr/bin/env bash
v=$1
if [ $v = a ]; then echo a; fi
S
cat >"$T/sh/good.sh" <<'S'
#!/usr/bin/env bash
v=$1
if [ "$v" = a ]; then echo a; fi
S

mk() { make -s -C "$root" "$@" >"$T/out" 2>&1; }

mkdir "$T/wf-bad" "$T/wf-good" "$T/sh-bad" "$T/sh-good"
cp "$T/wf/bad.yml" "$T/wf-bad/"; cp "$T/wf/good.yml" "$T/wf-good/"
cp "$T/sh/bad.sh" "$T/sh-bad/"; cp "$T/sh/good.sh" "$T/sh-good/"

mk lint-workflows ACTIONLINT_PATHS="$T/wf-bad/bad.yml"; [ $? -ne 0 ]
check "lint-workflows fails on an undefined step output" $?
mk lint-workflows ACTIONLINT_PATHS="$T/wf-good/good.yml"
check "lint-workflows passes a sound workflow" $?
mk lint-shell SHELL_FILES="$T/sh-bad/bad.sh"; [ $? -ne 0 ]
check "lint-shell fails on an unquoted variable in a test" $?
mk lint-shell SHELL_FILES="$T/sh-good/good.sh"
check "lint-shell passes a sound script" $?
mk lint-workflows ACTIONLINT_PATHS=; [ $? -ne 0 ]
check "lint-workflows fails when it was given nothing to lint" $?
mk lint-shell SHELL_FILES=; [ $? -ne 0 ]
check "lint-shell fails when it was given nothing to lint" $?

[ "$fails" -eq 0 ] || { echo "$fails failed"; exit 1; }
echo pass
