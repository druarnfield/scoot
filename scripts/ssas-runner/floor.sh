#!/usr/bin/env bash
# floor.sh MODE [STATEMENT]
#
# Measures the SSAS read floor (docs/maintainers/benchmarks.md) on a runner
# that setup.ps1 and floor-databases.ps1 set up: builds both sides and reads
# each statement of the server mode MODE with them, or the one STATEMENT
# names, dense or mostly empty. make test-ssas-floor and the workflow "SSAS
# read floor" both run it.
set -euo pipefail
[ $# -eq 1 ] || [ $# -eq 2 ] || { sed -n '2,8p' "$0"; exit 2; }
mode=$1 statement=${2:-}

cd "$(dirname "$0")/../.."
programs=.cache/ssas-read-floor
scripts/ssas-runner/floor-build.sh "$programs"
go run ./internal/tools/ssasfloor -mode "$mode" -only "$statement" -programs "$programs"
