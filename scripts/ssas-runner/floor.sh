#!/usr/bin/env bash
# [STATEMENT=LINE] floor.sh MODE [PART]
#
# Measures the SSAS read floor (docs/maintainers/benchmarks.md) on a runner
# that setup.ps1 and floor-databases.ps1 set up: builds both sides and the
# .NET driver's program and measures each line of the server mode MODE: both
# parts, or with PART floor the floor's own statements, each under each
# response encoding and each beside its playback, and with reported what is
# held to nothing; or the one line STATEMENT names, such as dense, or dense
# at 100 Mbit/s (they are in internal/tools/ssasfloor/lines.go). The line
# from Linux needs wsl.ps1 run before, and the Linux binaries, which
# floor-build.sh makes on Linux, in .cache/ssas-read-floor/linux. Run by
# make test-ssas-floor.
set -euo pipefail
[ $# -ge 1 ] && [ $# -le 2 ] || { sed -n '2,13p' "$0"; exit 2; }
mode=$1 part=${2:-} statement=${STATEMENT:-}

cd "$(dirname "$0")/../.."
programs=.cache/ssas-read-floor
# The build that measures is read by the lines beside a playback alone, which
# are in the part of the floor's own statements.
if [ "$part" = reported ]; then
  scripts/ssas-runner/floor-build.sh "$programs"
else
  scripts/ssas-runner/floor-build.sh "$programs" split
fi
# No statement of the floor is read by the driver.
[ "$part" = floor ] || pwsh -NoProfile -NonInteractive -File scripts/ssas-runner/floor-driver-build.ps1
# Onto the distribution's own disk: a program on a Windows drive is slow to load.
# The copy starts WSL's virtual machine. Where it does not start, the line from
# Linux says that it was not measured, and why, and every other line is measured.
in_linux() { MSYS_NO_PATHCONV=1 WSL_UTF8=1 wsl --distribution scoot --exec "$@" 2>&1; }
if [ "$part" != floor ] && [ -n "${SCOOT_TEST_SSAS_WSL_HOST:-}" ]; then
  # Written out to the disk, since the shutdown waits for nothing.
  if ! said=$(in_linux cp -rT "$programs/linux" /opt/ssas-read-floor && in_linux sync); then
    unset SCOOT_TEST_SSAS_WSL_HOST
    SCOOT_TEST_SSAS_WSL_FAILED="the Linux binaries were not copied into WSL 2: $(tr -s '[:space:]' ' ' <<<"$said" | sed 's/ $//')"
    export SCOOT_TEST_SSAS_WSL_FAILED
    echo "$SCOOT_TEST_SSAS_WSL_FAILED"
  fi
  # So that it runs beside no line but its own, whose first read starts it again.
  wsl --shutdown || echo "WSL 2 was not shut down: its virtual machine may run beside the first lines"
fi
go run ./internal/tools/ssasfloor -mode "$mode" -part "$part" -only "$statement" -programs "$programs"
