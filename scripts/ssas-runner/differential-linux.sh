#!/usr/bin/env bash
# differential-linux.sh MODE
#
# Runs the differential test (docs/maintainers/testing.md) from Linux, under
# WSL 2, against the server of the mode MODE that setup.ps1 installed on this
# runner, and the same tests from Windows beside it. It needs wsl.ps1 run
# before, and the tests of internal/xmla built for Linux, with go test -c, at
# .cache/ssas-differential/linux/xmla.test. It fails when WSL 2 did not come
# up, when a test fails or did not run on either side, and when the two sides
# do not say the same, but for what plain, below, takes out. What each side
# said is left in .cache/ssas-differential/, and the verdict in the job's
# summary.
set -euo pipefail
[ $# -eq 1 ] || { sed -n '2,12p' "$0"; exit 2; }
mode=$1

cd "$(dirname "$0")/../.."
work=$PWD/.cache/ssas-differential
# The differential test, that it can fail, and a large result.
names='TestLiveTheTwoReadersHandOnTheSameValues TestLiveTheComparisonFailsWithTheRulingsSwitchedOff TestLiveALargeResultIsTheSameReadAsTextAndAsBinaryXML'
tests="^(${names// /|})\$"

# The verdict goes to the job's log and to its summary.
say() { tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"; }
echo "### The differential test from Linux ($mode)" | say

if [ -z "${SCOOT_TEST_SSAS_WSL_HOST:-}" ]; then
  why=${SCOOT_TEST_SSAS_WSL_FAILED:-scripts/ssas-runner/wsl.ps1 did not set up WSL 2}
  echo "The differential test was not run from Linux: $why" | say
  echo "::error::The differential test was not run from Linux: $why"
  exit 1
fi

# Git's bash would rewrite /opt/... into a Windows path, and may rewrite a
# variable that looks like a list of paths, as WSLENV does.
in_linux() { MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' MSYS2_ENV_CONV_EXCL='*' WSL_UTF8=1 wsl --distribution scoot --exec "$@"; }

# Onto the distribution's own disk: a program on a Windows drive is slow to
# load, and may not be one Linux will run.
in_linux cp -rT .cache/ssas-differential/linux /opt/scoot-differential
in_linux chmod +x /opt/scoot-differential/xmla.test
kernel=$(in_linux uname -sr | tr -d '\r')

# From Windows first, as the live suite reads: at localhost.
status_windows=0
CGO_ENABLED=0 go test -count=1 -v -run "$tests" ./internal/xmla >"$work/windows.log" 2>&1 || status_windows=$?

# From Linux, at the address wsl.ps1 found. Windows hands over the variables
# WSLENV names: the reader's account and where the server is, and no
# administrator. The tests run in their own folder, as go test runs them.
status_linux=0
(
  cd internal/xmla
  export SCOOT_TEST_SSAS_HOST=$SCOOT_TEST_SSAS_WSL_HOST
  export WSLENV=SCOOT_TEST_SSAS_HOST:SCOOT_TEST_SSAS_USER:SCOOT_TEST_SSAS_PASSWORD:SCOOT_TEST_SSAS_REQUIRE:SCOOT_TEST_SSAS_TABULAR_PORT:SCOOT_TEST_SSAS_TABULAR_DATABASE:SCOOT_TEST_SSAS_MULTIDIMENSIONAL_INSTANCE:SCOOT_TEST_SSAS_MULTIDIMENSIONAL_PORT:SCOOT_TEST_SSAS_MULTIDIMENSIONAL_DATABASE
  in_linux /opt/scoot-differential/xmla.test -test.count=1 -test.v -test.run "$tests"
) >"$work/linux.log" 2>&1 || status_linux=$?

echo "::group::From Windows"
cat "$work/windows.log"
echo "::endgroup::"
echo "::group::From Linux"
cat "$work/linux.log"
echo "::endgroup::"

# passed SIDE NAME: the test passed against this mode's server. A test that
# was skipped, or never started, did not.
passed() { grep -qE "^    --- PASS: $2/$mode " "$work/$1.log"; }
# A side's words with what may rightly differ between two passes over one
# server taken out, and nothing else: how long each test took; the lines that
# are go's own and not the tests' (a module's download, the package's verdict
# and the bare PASS or FAIL that go test says a second time); and the figure
# the differential test logs for a column it names as one that may move, which
# the server keeps about the database's use and every connection raises: in
# "which may move: ..." and, with the rulings switched off, in "handed on ...,
# which is not a 4-byte real widened", which the test says of such a column
# alone. The column's name stays, and so does the rest of its line.
plain() {
  tr -d '\r' <"$work/$1.log" | sed -E \
    -e 's/ \([0-9.]+s\)$//' \
    -e '/^go: /d' -e '/^(ok|FAIL)[[:space:]]/d' -e '/^(PASS|FAIL)$/d' \
    -e 's/(, which may move: )[^;]*/\1a figure/g' \
    -e 's/(the (text|binary) read handed on )[^,]*(, which is not )/\1a figure\3/' >"$work/$1.plain"
}

{
  echo
  echo "From Linux the tests ran on $kernel, under WSL 2."
  echo
  echo "| Test | From Windows | From Linux |"
  echo "|---|---|---|"
  for name in $names; do
    row="| \`$name\` |"
    for side in windows linux; do
      if passed "$side" "$name"; then row+=" passed |"; else row+=" **did not pass** |"; fi
    done
    echo "$row"
  done
  echo
  if [ "$status_windows" -ne 0 ]; then
    echo "The tests ended with exit code $status_windows from Windows."
  fi
  if [ "$status_linux" -ne 0 ]; then
    echo "The tests ended with exit code $status_linux from Linux."
  fi
  for side in windows linux; do
    if grep -q -- '--- FAIL: ' "$work/$side.log"; then
      echo "What failed from ${side^}:"
      echo
      echo '```'
      # Each failed test with what it said: go test prints that above its verdict.
      grep -E -B 12 -- '^ *--- FAIL: ' "$work/$side.log" | tr -d '\r' | head -n 200
      echo '```'
    fi
  done
  grep -hE 'statements, [0-9]+ of them skipped|rows, [0-9]+ cells compared' "$work/linux.log" | tr -d '\r' | sed -E 's/^ *[a-z_]+\.go:[0-9]+: /- From Linux: /' || true
  echo
  plain windows
  plain linux
  if difference=$(diff "$work/windows.plain" "$work/linux.plain"); then
    echo "The two sides say the same, but for the times and a figure that may move: $(wc -l <"$work/linux.plain" | tr -d ' ') lines each."
  else
    echo "The two sides do not say the same. Windows is \`<\`, Linux is \`>\`:"
    echo
    echo '```'
    head -n 100 <<<"$difference"
    echo '```'
  fi
} | say
# The subshell's verdict: say's pipe hides the variable.
passed_all() {
  [ "$status_windows" -eq 0 ] && [ "$status_linux" -eq 0 ] || return 1
  for name in $names; do
    passed windows "$name" && passed linux "$name" || return 1
  done
  cmp -s "$work/windows.plain" "$work/linux.plain"
}
if ! passed_all; then
  echo "::error::The differential test from Linux ($mode) failed: see the job's summary"
  exit 1
fi
