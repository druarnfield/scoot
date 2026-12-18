#!/usr/bin/env bash
# Runs the whole spike. Needs uv, and the SCOOT_ORA_* and SCOOT_MS_* environment
# variables described in common.py. Results land in out/.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
mkdir -p out
py() { uv run --quiet --with duckdb==2.0.1 python "$@"; }
py 01_oracle.py > /dev/null
py 02_mssql.py > /dev/null
py 03_checks.py > /dev/null
py 04_dates.py > /dev/null
echo "wrote out/oracle.md, out/mssql.md, out/checks.md and out/dates.md"
