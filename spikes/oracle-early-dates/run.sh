#!/usr/bin/env bash
# Runs the whole spike. Needs uv, and the SCOOT_ORA_* and SCOOT_MS_* environment
# variables described in common.py. Results land in out/.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
py() { uv run --quiet --with duckdb==2.0.1 python "$@"; }
py 01_setup_oracle.py
py 02_read.py > /dev/null
py 03_write_mssql.py > /dev/null
echo "wrote out/read.md and out/write.md"
