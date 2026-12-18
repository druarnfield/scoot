#!/usr/bin/env bash
# Runs the spike. Needs uv and the SCOOT_MS_* environment variables described in
# common.py. Results land in out/probe.md. Takes a few minutes.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
mkdir -p out
uv run --quiet --with duckdb==2.0.1 python probe.py > /dev/null
echo "wrote out/probe.md"
