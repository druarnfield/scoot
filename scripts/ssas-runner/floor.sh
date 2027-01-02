#!/usr/bin/env bash
# floor.sh MODE [PART [STATEMENT]]
#
# Measures the SSAS read floor (docs/maintainers/benchmarks.md) on a runner
# that setup.ps1 and floor-databases.ps1 set up: builds both sides and the
# .NET driver's program and measures each line of the server mode MODE: both
# parts, or with PART floor the floor's own statements and with reported what
# is held to nothing; or the one line STATEMENT names, such as dense, or dense
# at 100 Mbit/s (they are in internal/tools/ssasfloor/lines.go). The line from
# Linux needs wsl.ps1 run before, and the Linux binaries, which floor-build.sh
# makes on Linux, in .cache/ssas-read-floor/linux. Run by make test-ssas-floor.
set -euo pipefail
[ $# -ge 1 ] && [ $# -le 3 ] || { sed -n '2,11p' "$0"; exit 2; }
mode=$1 part=${2:-} statement=${3:-}

cd "$(dirname "$0")/../.."
programs=.cache/ssas-read-floor
scripts/ssas-runner/floor-build.sh "$programs"
# No statement of the floor is read by the driver.
[ "$part" = floor ] || pwsh -NoProfile -NonInteractive -File scripts/ssas-runner/floor-driver-build.ps1
# Onto the distribution's own disk: a program on a Windows drive is slow to load.
if [ "$part" != floor ] && [ -n "${SCOOT_TEST_SSAS_WSL_HOST:-}" ]; then
  MSYS_NO_PATHCONV=1 wsl --distribution scoot --exec cp -rT "$programs/linux" /opt/ssas-read-floor
fi
go run ./internal/tools/ssasfloor -mode "$mode" -part "$part" -only "$statement" -programs "$programs"
