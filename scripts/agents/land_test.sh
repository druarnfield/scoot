#!/usr/bin/env bash
# Tests for land.sh, integration.sh, launch.sh and wait-any.sh against a throwaway repository,
# a bare origin and stub gh / herdr commands. Run: scripts/agents/land_test.sh
# Each check is given the status of the command or condition just before it,
# on purpose: the $? that SC2319 and SC2181 flag is what the check reads. A
# command given in single quotes (SC2016) is expanded by the shell that runs it.
# shellcheck disable=SC2319,SC2181,SC2016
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
  "run list") case "$*" in
      *"--status failure"*) [ "${FAKE_GH_DOWN:-}" != 1 ] || exit 1; printf '%s' "${FAKE_FAILED_RUNS:-}" ;;
      *"--status success"*) echo "${FAKE_PASSED_RUN-4242}" ;;
      *) echo "${FAKE_RUN_ID-4242}" ;;
    esac ;;
  "run watch") [ "${FAKE_RUN_RESULT:-pass}" = pass ] ;;
  "run view") case "$*" in
      *"--json conclusion"*) echo "${FAKE_CONCLUSION:-}" ;;
      *"--json status"*) echo in_progress ;;
      *) printf 'ok\n--- FAIL: TestBroken (0.01s)\nFAIL\tscoot/x\n' ;;
    esac ;;
  "run rerun") : ;;
  "issue close") : ;;
esac
GH
  cat >"$T/bin/herdr" <<'H'
#!/usr/bin/env bash
echo "herdr $*" >>"$FAKE_LOG"
case "$1 $2" in
  "worktree create") echo '{"result":{"root_pane":{"pane_id":"w1:p1"}}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list") printf '{"result":{"agents":%s}}\n' "${FAKE_AGENTS:-[]}" ;;
esac
H
  chmod +x "$T/bin/gh" "$T/bin/herdr"
  export FAKE_LOG="$T/log" PATH="$T/bin:$PATH" AGENT_STATE="$T/state" \
    INTEGRATION_BRANCH=feat/int LAND_POLL=0
  unset FAKE_CONCLUSION FAKE_RUN_RESULT FAKE_RUN_ID FAKE_PASSED_RUN FAKE_FAILED_RUNS FAKE_GH_DOWN FAKE_AGENTS LEDGER_FILE KEEP_TABS AFTER_LAND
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

## What an author or operator meets

- a hidden sheet counts

## Calls made
- chose A over B

## Rule amendments
- recorded: the ninth ADR, in the owner's words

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
grep -q 'a hidden sheet counts' "$AGENT_STATE/calls.md"; check "calls.md has what an author meets" $?
grep -q 'the ninth ADR' "$FAKE_LOG"; check "comment has Rule amendments" $?
grep -q 'the ninth ADR' <<<"$(grep -A1 '^### Rule amendments' "$AGENT_STATE/calls.md")"; check "calls.md has the rule amendments under their own heading" $?
[ "$(grep -c '^## #7$' "$AGENT_STATE/calls.md")" = 1 ]; check "calls.md names the ticket once" $?
grep -q 'touches g' "$FAKE_LOG"; check "comment has For the merge" $?
grep -q 'Verification' "$FAKE_LOG"; [ $? -ne 0 ]; check "comment omits other sections" $?

# 2. Integration moved on: merged tree differs. The merged state goes to the
# integration branch, and its run there is the one waited for: one run a
# landing, and none on the ticket branch.
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
out=$("$here/land.sh" 7 2>&1); rc=$?
check "merged landing exits 0" $rc
[ "$(pushed feat/int)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "merged state pushed to the integration branch" $?
[ -z "$(pushed ticket/7-x)" ]; check "merged state not pushed to the ticket branch" $?
grep -q "run list --branch feat/int --commit $(git -C "$T/integ" rev-parse HEAD)" "$FAKE_LOG"; check "the run looked for is the integration branch's" $?
grep -q 'run watch 4242' "$FAKE_LOG"; check "run watched" $?
[ "$(grep -c 'run watch' "$FAKE_LOG")" = 1 ]; check "one run a landing" $?
grep -q '4242' <(grep 'issue close' "$FAKE_LOG"); check "comment carries run id" $?

# 3. Failed run: the merged state is on the integration branch, where it ran;
# the ticket stays open, and the log is saved with the failed tests.
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
out=$(FAKE_RUN_RESULT=fail "$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "failed run exits non-zero" $?
[ "$(pushed feat/int)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "failed run: the merged state is on the integration branch" $?
[ -z "$(pushed ticket/7-x)" ]; check "failed run: nothing pushed to the ticket branch" $?
grep -q 'left open: 7; add its line to the ledger' <<<"$out"; check "failed run: says the ticket is open and the ledger wants a line" $?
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

# 6. Same tree, but the ticket's head has no run that passed: it is run.
setup
commit_on "$T/tk" f
out=$(FAKE_PASSED_RUN="" "$here/land.sh" 7 2>&1); rc=$?
check "untested head: lands after a run" $rc
grep -q 'run watch 4242' "$FAKE_LOG"; check "untested head: a run is waited for" $?

# 7. A failed run of the integration branch stops the landing until the
# ledger has it.
setup
commit_on "$T/tk" f
before=$(pushed feat/int)
out=$(FAKE_FAILED_RUNS=9001 "$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "unseen failed run: stops" $?
grep -q 'TestBroken' <<<"$out"; check "unseen failed run: its failed tests are printed" $?
[ "$(git -C "$T/integ" rev-parse HEAD)" = "$before" ]; check "unseen failed run: nothing merged" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "unseen failed run: not closed" $?
echo '| TestBroken | why | run 90011 |' >"$AGENT_STATE/flake-ledger.md"
FAKE_FAILED_RUNS=9001 "$here/integration.sh" >/dev/null 2>&1; [ $? -ne 0 ]; check "another run's id in the ledger does not count" $?
echo '| TestBroken | why | run 9001 |' >>"$AGENT_STATE/flake-ledger.md"
out=$(FAKE_FAILED_RUNS=9001 "$here/land.sh" 7 2>&1); rc=$?
check "failed run in the ledger: lands" $rc
FAKE_GH_DOWN=1 "$here/integration.sh" >/dev/null 2>&1; [ $? -ne 0 ]; check "a gh that fails is not a branch with no failed run" $?

# 8. Two tickets at once: one run, both closed, each with its own report.
setup
git -C "$T/main" worktree add -q -b ticket/8-y "$T/tk8" feat/int
commit_on "$T/tk" f; commit_on "$T/tk8" h
printf 'DONE #8\n\n## Owner decisions\n- the owner chose C\n\n## Built\nMore.\n' >"$AGENT_STATE/reports/8.md"
out=$("$here/land.sh" 7 8 2>&1); rc=$?
check "two tickets: exits 0" $rc
[ "$(grep -c 'run watch' "$FAKE_LOG")" = 1 ]; check "two tickets: one run" $?
grep -q 'issue close 7' "$FAKE_LOG" && grep -q 'issue close 8' "$FAKE_LOG"; check "two tickets: both closed" $?
grep -q 'the owner chose C' "$FAKE_LOG"; check "comment has Owner decisions" $?
[ -e "$T/integ/h" ] && [ "$(pushed feat/int)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "two tickets: both pushed" $?

# 9. One landing at a time: the second waits until the first lets go.
setup
commit_on "$T/tk" f
( exec 9>"$AGENT_STATE/land.lock"; flock 9; sleep 2; touch "$T/first-done" ) &
sleep 0.5
out=$("$here/land.sh" 7 2>&1); rc=$?
check "second landing goes on afterwards" $rc
grep -q 'waiting for the landing before this one' <<<"$out" && [ -e "$T/first-done" ]; check "second landing waited" $?
wait

# 10. The merged state's run failed before. In the ledger: its failed jobs are
# run again and the landing goes on. Not in the ledger: no second run.
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
out=$(FAKE_CONCLUSION=failure FAKE_RUN_RESULT=fail "$here/land.sh" 7 2>&1); rc=$?
[ $rc -ne 0 ]; check "failed before, not in the ledger: stops" $?
grep -q 'run rerun' "$FAKE_LOG"; [ $? -ne 0 ]; check "failed before, not in the ledger: no second run" $?
echo '| TestBroken | why | run 4242 |' >"$AGENT_STATE/flake-ledger.md"
out=$(FAKE_CONCLUSION=failure "$here/land.sh" 7 2>&1); rc=$?
check "failed before, in the ledger: lands" $rc
grep -q 'run rerun 4242 --failed' "$FAKE_LOG"; check "failed before, in the ledger: its failed jobs are run again" $?
grep -q 'issue close 7' "$FAKE_LOG"; check "failed before, in the ledger: ticket closed" $?

# 11. Work launched under a name has no ticket: it lands, and nothing is closed.
setup
git -C "$T/main" worktree add -q -b ticket/fix-y "$T/tkfix" feat/int
commit_on "$T/tkfix" h
printf 'DONE #fix\n\n## Built\nA fix.\n' >"$AGENT_STATE/reports/fix.md"
out=$("$here/land.sh" fix 2>&1); rc=$?
check "a name for a ticket: lands" $rc
[ "$(pushed feat/int)" = "$(git -C "$T/integ" rev-parse HEAD)" ]; check "a name for a ticket: integration branch pushed" $?
grep -q 'issue close' "$FAKE_LOG"; [ $? -ne 0 ]; check "a name for a ticket: no ticket closed" $?
grep -q 'LANDED #fix' <<<"$out"; check "a name for a ticket: says it landed" $?

# 12. Before the pull request the branch the release merges into must not
# have moved on: what was run and followed by hand is then what is merged.
setup
git -C "$T/main" push -q origin feat/int:main
commit_on "$T/integ" f; git -C "$T/integ" push -q origin feat/int
out=$("$here/integration.sh" --wait 2>&1); rc=$?
check "main is an ancestor: passes" $rc
git -C "$T/spare" checkout -q -b elsewhere origin/main
commit_on "$T/spare" z; git -C "$T/spare" push -q origin elsewhere:main
out=$("$here/integration.sh" --wait 2>&1); rc=$?
[ $rc -ne 0 ]; check "main moved on: fails" $?
grep -q 'origin/main has 1 commit(s) that feat/int lacks' <<<"$out"; check "main moved on: says by how much" $?
"$here/integration.sh" >/dev/null 2>&1; check "main moved on: a landing is not stopped by it" $?
git -C "$T/integ" fetch -q origin main; git -C "$T/integ" merge -q --no-edit origin/main; git -C "$T/integ" push -q origin feat/int
"$here/integration.sh" --wait >/dev/null 2>&1; check "main merged in: passes" $?
out=$(BASE_BRANCH=nowhere "$here/integration.sh" --wait 2>&1); rc=$?
[ $rc -ne 0 ]; check "a base that is not there is not a base that has not moved" $?

# 13. launch.sh refuses a name that Herdr gives no agent, before it makes a
# worktree: a name with a capital letter did not start, and nothing said so.
setup
# In a folder of its own: $T/bin stays on the PATH of the cases after it.
mkdir "$T/fast"; printf '#!/usr/bin/env bash\n' >"$T/fast/sleep"; chmod +x "$T/fast/sleep"
for bad in Fix 'fix it' fix.1 "$(printf 'a%.0s' {1..32})" ""; do
  out=$(PATH="$T/fast:$PATH" "$here/launch.sh" "$bad" x "" "the task" 2>&1); rc=$?
  [ $rc -eq 2 ]; check "launch '$bad': exits 2" $?
  grep -q 'lowercase letters, digits' <<<"$out"; check "launch '$bad': says what a name may hold" $?
done
[ ! -s "$FAKE_LOG" ]; check "a refused name: nothing asked of Herdr" $?
for good in 615 fix-2_b "$(printf 'a%.0s' {1..31})"; do
  out=$(PATH="$T/fast:$PATH" "$here/launch.sh" "$good" x "" "the task" 2>&1); rc=$?
  check "launch '$good': exits 0" $rc
  grep -q "^herdr agent start t$good " "$FAKE_LOG"; check "launch '$good': its agent is started" $?
done

# 14. wait-any.sh returns a report that is there when it starts. A request
# that is there has most likely been answered: it is passed over, and said.
setup
printf 'x\n' >"$AGENT_STATE/reports/8-ready.md"; touch -d '1 hour ago' "$AGENT_STATE/reports/8-ready.md"
out=$(WAIT_SECONDS=0 "$here/wait-any.sh" 8 7 2>&1); rc=$?
check "a report there at the start: exits 0" $rc
grep -qx "REPORT $AGENT_STATE/reports/7.md" <<<"$out"; check "a report there at the start: returned" $?
out=$(WAIT_SECONDS=0 "$here/wait-any.sh" 8 2>&1); rc=$?
[ $rc -ne 0 ]; check "a request there at the start: not returned" $?
grep -q "passed over.*$AGENT_STATE/reports/8-ready.md" <<<"$out"; check "a request there at the start: said" $?
# What comes while it waits: the stand-in for sleep writes it.
mkdir "$T/later"
cat >"$T/later/sleep" <<'S'
#!/usr/bin/env bash
echo "DONE #8" >"$AGENT_STATE/reports/8.md"
echo new >"$AGENT_STATE/reports/9-ready.md"
S
chmod +x "$T/later/sleep"
echo 'a draft' >"$AGENT_STATE/reports/8.md"
out=$(PATH="$T/later:$PATH" WAIT_SECONDS=20 timeout 20 "$here/wait-any.sh" 8 2>/dev/null); rc=$?
check "a report begun before the start and finished after: returned" $rc
echo old >"$AGENT_STATE/reports/9-ready.md"; touch -d '1 hour ago' "$AGENT_STATE/reports/9-ready.md"
out=$(PATH="$T/later:$PATH" WAIT_SECONDS=20 timeout 20 "$here/wait-any.sh" 9 2>/dev/null); rc=$?
[ $rc -eq 0 ] && [ "$out" = "READY $AGENT_STATE/reports/9-ready.md
new" ]; check "a request rewritten after the start: returned" $?

# 15. A landing removes the agent's Herdr workspace, unless it is told to keep
# it for an agent that still has a side job.
setup
commit_on "$T/tk" f
export FAKE_AGENTS='[{"name":"t7","workspace_id":"w9"},{"name":"t70","workspace_id":"w10"}]'
out=$("$here/land.sh" 7 2>&1); rc=$?
check "a landing with an agent: exits 0" $rc
[ "$(grep '^herdr worktree remove' "$FAKE_LOG")" = 'herdr worktree remove --workspace w9' ]; check "a landing with an agent: its workspace is removed" $?
setup
commit_on "$T/tk" f
export FAKE_AGENTS='[{"name":"t7","workspace_id":"w9"}]'
out=$(KEEP_TABS=1 "$here/land.sh" 7 2>&1); rc=$?
check "KEEP_TABS=1: exits 0" $rc
grep -q '^herdr worktree remove' "$FAKE_LOG"; [ $? -ne 0 ]; check "KEEP_TABS=1: the workspace stays" $?
grep -q 'issue close 7' "$FAKE_LOG"; check "KEEP_TABS=1: the ticket is closed all the same" $?
grep -q 'kept.*herdr worktree remove --workspace w9' <<<"$out"; check "KEEP_TABS=1: says how to remove it later" $?

# 16. wait-any.sh --or waits on a command beside the files, and says which
# came. The command is left running; if it exits with a failure it is started
# again at the next look.
setup
export T # the commands below write under it
mkdir "$T/fast"; printf '#!/usr/bin/env bash\nexec /bin/sleep 0.1\n' >"$T/fast/sleep"; chmod +x "$T/fast/sleep"
waits() { PATH="$T/fast:$PATH" WAIT_SECONDS=${SECS:-20} timeout 20 "$here/wait-any.sh" "$@"; }
out=$(waits --or 'echo 28' 8 2>&1); rc=$?
check "a command that succeeds: exits 0" $rc
[ "$out" = "COMMAND echo 28
28" ]; check "a command that succeeds: says which, and prints its output" $?
out=$(waits 8 --or 'echo 28' 2>&1); rc=$?
check "--or after the names: taken all the same" $rc
out=$(waits --or 'echo try >>"$T/tries"; echo "look $(wc -l <"$T/tries")"; [ "$(wc -l <"$T/tries")" -ge 3 ]' 8 2>&1); rc=$?
check "a command that fails first: run again until it succeeds" $rc
grep -qx 'look 3' <<<"$out" && ! grep -qx 'look 1' <<<"$out"; check "a command that fails first: only the output of the run that succeeded" $?
out=$(waits --or 'echo start >>"$T/starts"; /bin/sleep 1' 8 2>&1); rc=$?
check "a command that takes a while: waited for" $rc
[ "$(wc -l <"$T/starts")" = 1 ]; check "a command that takes a while: left running, not started again" $?
out=$(waits --or '/bin/sleep 60' 7 2>&1); rc=$?
check "a report beside a command that has not ended: exits 0" $rc
grep -qx "REPORT $AGENT_STATE/reports/7.md" <<<"$out"; check "a report beside a command: returned" $?
# A report written while the command runs. What the command started is stopped
# with it: a process left behind would hold the caller's pipe open.
out=$(waits --or '/bin/sleep 60 & echo $! >"$T/child"; echo "DONE #8" >"$AGENT_STATE/reports/8.md"; wait' 8 2>&1); rc=$?
check "a report written while the command runs: exits 0" $rc
grep -qx "REPORT $AGENT_STATE/reports/8.md" <<<"$out"; check "a report written while the command runs: returned" $?
! kill -0 "$(cat "$T/child")" 2>/dev/null; check "a report written while the command runs: what the command started is stopped" $?
rm "$AGENT_STATE/reports/8.md" "$T/child"
out=$(SECS=1 waits --or '/bin/sleep 60 & echo $! >"$T/child"; wait' 8 2>&1); rc=$?
[ $rc -eq 1 ] && grep -q 'timed out' <<<"$out"; check "neither comes: times out" $?
! kill -0 "$(cat "$T/child")" 2>/dev/null; check "neither comes: what the command started is stopped" $?
rm "$T/child"
PATH="$T/fast:$PATH" "$here/wait-any.sh" --or '/bin/sleep 60 & echo $! >"$T/child"; wait' 8 >/dev/null 2>&1 &
waiter=$!
for _ in {1..50}; do [ -s "$T/child" ] && break; /bin/sleep 0.1; done
kill "$waiter"; wait "$waiter" 2>/dev/null
/bin/sleep 0.2
[ -s "$T/child" ] && ! kill -0 "$(cat "$T/child")" 2>/dev/null; check "the wait is stopped: what the command started is stopped" $?
out=$(waits --or 'no-such-command-622' 8 2>&1); rc=$?
[ $rc -eq 2 ] && grep -q 'cannot be run.*no-such-command-622' <<<"$out"; check "a command that is not there: refused, not waited on" $?
out=$(waits 8 --or 2>&1); [ $? -eq 2 ]; check "--or with no command: exits 2" $?
out=$(waits --or '' 8 2>&1); [ $? -eq 2 ]; check "--or with an empty command: exits 2" $?
out=$(waits --or true --or true 8 2>&1); [ $? -eq 2 ]; check "--or twice: exits 2" $?
out=$(waits --or true 2>&1); [ $? -eq 2 ]; check "--or and no name: exits 2" $?

# 17. AFTER_LAND is run once for each ticket that has landed and is closed,
# with its number or name. Its failure does not fail the landing.
setup
git -C "$T/main" worktree add -q -b ticket/8-y "$T/tk8" feat/int
commit_on "$T/tk" f; commit_on "$T/tk8" h
printf 'DONE #8\n' >"$AGENT_STATE/reports/8.md"
printf '#!/usr/bin/env bash\necho "after $*" >>"$FAKE_LOG"\n' >"$T/bin/after"; chmod +x "$T/bin/after"
out=$(AFTER_LAND=after "$here/land.sh" 7 8 2>&1); rc=$?
check "AFTER_LAND: exits 0" $rc
[ "$(grep -E '^(after|gh issue close) ' "$FAKE_LOG" | grep -oE '^(after|gh issue close) [0-9]+' | tr '\n' ,)" = 'gh issue close 7,after 7,gh issue close 8,after 8,' ]
check "AFTER_LAND: once for each ticket, after it is closed, with its number" $?
setup
git -C "$T/main" worktree add -q -b ticket/8-y "$T/tk8" feat/int
commit_on "$T/tk" f; commit_on "$T/tk8" h
printf 'DONE #8\n' >"$AGENT_STATE/reports/8.md"
out=$(AFTER_LAND='echo "labelled $1"; false' "$here/land.sh" 7 8 2>&1); rc=$?
check "AFTER_LAND fails: the landing does not" $rc
grep -q 'AFTER_LAND failed (exit 1) for #7' <<<"$out" && grep -q 'AFTER_LAND failed (exit 1) for #8' <<<"$out"; check "AFTER_LAND fails: said for each ticket" $?
grep -qx 'labelled 7' <<<"$out"; check "AFTER_LAND: a command with words of its own takes the number after them" $?
grep -q 'LANDED #8' <<<"$out"; check "AFTER_LAND fails: the next ticket lands" $?
setup
git -C "$T/main" worktree add -q -b ticket/fix-y "$T/tkfix" feat/int
commit_on "$T/tkfix" h
printf 'DONE #fix\n' >"$AGENT_STATE/reports/fix.md"
out=$(AFTER_LAND='/bin/sleep 5 >/dev/null 2>&1 & echo got' "$here/land.sh" fix 2>&1)
grep -qx 'got fix' <<<"$out"; check "AFTER_LAND: work under a name is given the name" $?
flock --nonblock "$AGENT_STATE/land.lock" true; check "AFTER_LAND: what it leaves running does not hold the landing lock" $?
setup
commit_on "$T/tk" f
commit_on "$T/integ" g; git -C "$T/integ" push -q origin feat/int
out=$(AFTER_LAND='echo ran' FAKE_RUN_RESULT=fail "$here/land.sh" 7 2>&1)
grep -q '^ran' <<<"$out"; [ $? -ne 0 ]; check "AFTER_LAND: not run when the landing fails" $?

echo; if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
