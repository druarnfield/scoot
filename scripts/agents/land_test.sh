#!/usr/bin/env bash
# Tests for land.sh against a throwaway repository, a bare origin and stub
# gh / herdr commands. Run: scripts/agents/land_test.sh
# Each check is given the status of the command or condition just before it,
# on purpose: the $? that SC2319 and SC2181 flag is what the check reads.
# shellcheck disable=SC2319,SC2181
set -uo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fails=0
check() { # check DESCRIPTION CONDITION-EXIT-STATUS
  if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fails=$((fails+1)); fi
}

# setup: a fresh sandbox with origin, integration worktree, ticket branch ticket/7-x
setup() {
  T=$(mktemp -d)
  mkdir -p "$T/bin" "$T/state/reports"
  cat >"$T/bin/gh" <<'GH'
#!/usr/bin/env bash
echo "gh $*" >>"$FAKE_LOG"
case "$1 $2" in
  "run list") echo "${FAKE_RUN_ID-4242}" ;;
  "run watch") [ "${FAKE_RUN_RESULT:-pass}" = pass ] ;;
  "run view") printf 'ok\n--- FAIL: TestBroken (0.01s)\nFAIL\tscoot/x\n' ;;
  "issue close") : ;;
esac
GH
  cat >"$T/bin/herdr" <<'H'
#!/usr/bin/env bash
echo '{"result":{"agents":[]}}'
H
  chmod +x "$T/bin/gh" "$T/bin/herdr"
  export FAKE_LOG="$T/log" PATH="$T/bin:$PATH" AGENT_STATE="$T/state" \
    INTEGRATION_BRANCH=feat/int LAND_POLL=0
  unset FAKE_RUN_RESULT FAKE_RUN_ID
  : >"$FAKE_LOG"
  git init -q --bare "$T/origin.git"
  git init -q -b feat/int "$T/main"
  git -C "$T/main" config user.email t@t; git -C "$T/main" config user.name t
  git -C "$T/main" remote add origin "$T/origin.git"
  echo base >"$T/main/f"; echo base >"$T/main/g"
  printf 'go 1.0\n' >"$T/main/x"
  git -C "$T/main" add -A; git -C "$T/main" commit -qm base
  git -C "$T/main" push -q origin feat/int
  export SCOOT_REPO="$T/main" INTEG_WORKTREE="$T/integ"
  git -C "$T/main" worktree add -q -b ticket/7-x "$T/tk" feat/int
  git -C "$T/main" worktree add -q --detach "$T/spare" feat/int
  # integration branch checked out in its own worktree: move main checkout off it
  git -C "$T/main" checkout -q --detach
  git -C "$T/main" worktree add -q "$T/integ" feat/int
  mkdir -p "$T/stubgo"
  printf '#!/usr/bin/env bash\nexit 0\n' >"$T/bin/go"; chmod +x "$T/bin/go"
  cat >"$T/state/reports/7.md" <<'R'
DONE #7

## Built
Things.

## Calls made
- chose A over B

## For the merge
- touches g

## Verification
run 1
R
}
commit_on() { # commit_on DIR FILE
  echo "$RANDOM" >"$1/$2"; git -C "$1" add -A; git -C "$1" commit -qm "change $2"
}
pushed() { git -C "$T/origin.git" rev-parse --verify -q "refs/heads/$1" 2>/dev/null; }

# 1. Branch cut from the integration tip: no run, integration pushed, ticket closed.
setup
commit_on "$T/tk" f
out=$("$here/land.sh" 7 2>&1); rc=$?
check "clean landing exits 0" $rc
[ "$(pushed feat/int)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "integration branch pushed" $?
grep -q 'run watch' "$FAKE_LOG"; [ $? -ne 0 ]; check "no run waited for when trees match" $?
grep -q 'issue close 7' "$FAKE_LOG"; check "ticket closed" $?
grep -q 'chose A over B' "$FAKE_LOG"; check "comment has Calls made" $?
grep -q 'touches g' "$FAKE_LOG"; check "comment has For the merge" $?
grep -q 'Verification' "$FAKE_LOG"; [ $? -ne 0 ]; check "comment omits other sections" $?

# 2. Integration moved on: merged tree differs, run is waited for.
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
out=$("$here/land.sh" 7 2>&1); rc=$?
check "merged landing exits 0" $rc
[ "$(pushed ticket/7-x)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "merged state pushed to ticket branch" $?
grep -q 'run watch 4242' "$FAKE_LOG"; check "run watched" $?
grep -q '4242' <(grep 'issue close' "$FAKE_LOG"); check "comment carries run id" $?

# 3. Failed run: nothing on integration, ticket open, log saved with failed tests.
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
before=$(pushed feat/int)
out=$(FAKE_RUN_RESULT=fail "$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "failed run exits non-zero" $?
[ "$(pushed feat/int)" = "$before" ]; check "failed run: integration not pushed" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "failed run: ticket not closed" $?
grep -q 'TestBroken' <<<"$out"; check "failed tests printed" $?
ls "$AGENT_STATE"/results/7-land-4242.log >/dev/null 2>&1; check "log saved under results/" $?

# 4. Conflict: stops, lists files, pushes and closes nothing.
setup
commit_on "$T/tk" f; echo tk >"$T/tk/g"; git -C "$T/tk" commit -qam tkg
echo integ >"$T/integ/g"; git -C "$T/integ" commit -qam ig; git -C "$T/integ" push -q origin feat/int
before=$(pushed feat/int)
out=$("$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "conflict exits non-zero" $?
grep -q CONFLICT <<<"$out"; check "conflict listed" $?
[ "$(pushed feat/int)" = "$before" ] && ! pushed ticket/7-x >/dev/null; check "conflict: nothing pushed" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "conflict: not closed" $?

# 5. Wrong directory / wrong branch: stops before merging.
setup
commit_on "$T/tk" f
out=$(INTEG_WORKTREE="$T/spare" "$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "wrong worktree exits non-zero" $?
[ "$(git -C "$T/integ" rev-parse HEAD)" = "$(git -C "$T/tk" rev-parse HEAD~1)" ]; check "wrong worktree: nothing merged" $?
[ -z "$(pushed ticket/7-x)" ]; check "wrong worktree: nothing pushed" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "wrong worktree: not closed" $?
setup
commit_on "$T/tk" f
git -C "$T/integ" checkout -q -b other
out=$("$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "integration worktree on another branch: stops" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "other branch: not closed" $?

echo; if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
