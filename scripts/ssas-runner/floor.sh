#!/usr/bin/env bash
# floor.sh MODE [STATEMENT]
#
# Measures the SSAS read floor (docs/maintainers/benchmarks.md) on a runner
# that setup.ps1 and floor-databases.ps1 set up: builds both sides and the
# .NET driver's program and measures each line of the server mode MODE, or the
# one STATEMENT names, such as dense, or dense at 100 Mbit/s (the lines are in
# internal/tools/ssasfloor/lines.go). Run by make test-ssas-floor.
set -euo pipefail
[ $# -eq 1 ] || [ $# -eq 2 ] || { sed -n '2,8p' "$0"; exit 2; }
mode=$1 statement=${2:-}

cd "$(dirname "$0")/../.."
programs=.cache/ssas-read-floor
scripts/ssas-runner/floor-build.sh "$programs"
pwsh -NoProfile -NonInteractive -File scripts/ssas-runner/floor-driver-build.ps1
go run ./internal/tools/ssasfloor -mode "$mode" -only "$statement" -programs "$programs"
