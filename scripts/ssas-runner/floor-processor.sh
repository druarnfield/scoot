#!/usr/bin/env bash
# floor-processor.sh
#
# The first thing a job of the SSAS read floor does on its runner
# (docs/maintainers/benchmarks.md): looks at the processor it drew, and ends
# the job at once, before SSAS is installed, where that is one of the slow ones
# listed here. With ANY_PROCESSOR=true it only says which one it is.
set -euo pipefail

# The processors that read slowly, a part of the name of each. This is the one place they
# are listed.
slow=("AMD EPYC 7763")

name=$(powershell -NoProfile -NonInteractive -Command '(Get-CimInstance Win32_Processor | Select-Object -First 1).Name' | tr -d '\r' | sed 's/ *$//') || name=
[ -n "$name" ] || { echo "::error::The name of this runner's processor could not be read, and nothing was measured."; exit 1; }
echo "This runner's processor is $name."
[ "${ANY_PROCESSOR:-}" != true ] || exit 0
for s in "${slow[@]}"; do
  case $name in
    *"$s"*)
      echo "::error::This job drew a processor that reads slowly, $name, and nothing was measured. Once the run's other jobs have ended, start it again on another runner: gh run rerun ${GITHUB_RUN_ID:-<id>} --failed"
      exit 1
      ;;
  esac
done
