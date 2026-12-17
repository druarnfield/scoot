#!/usr/bin/env bash
# Runs the join-based group replace spike against a SQL Server database that has a scoot_spike schema.
#
# Connection details stay outside the repository. Either export sqlcmd's own variables
# (SQLCMDSERVER, SQLCMDUSER, SQLCMDPASSWORD, SQLCMDDBNAME) or point SQLCMD_BIN at a wrapper
# that reads a script on stdin and passes its arguments through to sqlcmd.
#
#   ./run.sh setup        create objects and the base table (ROWS, default 10,000,000)
#   ./run.sh matrix       the core cases: 3 group counts x 3 shares x heap/clustered
#   ./run.sh refresh      full-refresh alternatives
#   ./run.sh variants     null-safe predicates, no TABLOCK, indexed key table
#   ./run.sh export       write results/results.csv (every pass)
#   ./run.sh cleanup      drop every jgr_ object
set -euo pipefail
cd "$(dirname "$0")"
SQLCMD_BIN="${SQLCMD_BIN:-sqlcmd}"
ROWS="${ROWS:-10000000}"
LABEL="${LABEL:-run}"

sql() { "$SQLCMD_BIN" -b -I -W -s'|' "$@"; }
case_() { echo "EXEC scoot_spike.jgr_case $*, @label='$LABEL';" | sql | sed -n '1p;3p'; }

case "${1:-}" in
setup)
    sql < sql/01_setup.sql
    sql < sql/02_case.sql
    echo "EXEC scoot_spike.jgr_build_base $ROWS;" | sql
    ;;
matrix)
    for G in 100 10000 1000000; do for pct in 1 10 100; do for st in heap ci; do
        case_ "@G=$G, @pct=$pct, @storage='$st'"
    done; done; done
    ;;
refresh)
    for st in heap ci; do for m in truncate_load swap_rename swap_switch; do
        case_ "@G=10000, @pct=100, @storage='$st', @method='$m'"
    done; done
    ;;
variants)
    # null-safe predicate forms, plus the non-null-safe control
    for G in 10000 1000000; do for st in heap ci; do for m in or isnull equals; do
        case_ "@G=$G, @pct=10, @storage='$st', @match='$m'"
    done; done; done
    # a unique clustered index on the key table
    for st in heap ci; do
        case_ "@G=1000000, @pct=10, @storage='$st', @keys_indexed=1"
    done
    # no TABLOCK on the delete or the insert
    for pct in 1 10 100; do for st in heap ci; do
        case_ "@G=10000, @pct=$pct, @storage='$st', @tablock=0"
    done; done
    ;;
export)
    mkdir -p results
    echo "SET NOCOUNT ON; SELECT * FROM scoot_spike.jgr_results ORDER BY run_id;" \
        | "$SQLCMD_BIN" -b -I -W -s',' | sed '2d' > results/results.csv
    wc -l results/results.csv
    ;;
cleanup)
    sql <<'SQL'
DROP PROCEDURE IF EXISTS scoot_spike.jgr_case, scoot_spike.jgr_prepare, scoot_spike.jgr_build_target,
    scoot_spike.jgr_build_base, scoot_spike.jgr_create_table;
DROP FUNCTION IF EXISTS scoot_spike.jgr_gcols, scoot_spike.jgr_numbers;
DROP TABLE IF EXISTS scoot_spike.jgr_base, scoot_spike.jgr_target, scoot_spike.jgr_target_new,
    scoot_spike.jgr_target_old, scoot_spike.jgr_stage, scoot_spike.jgr_keys, scoot_spike.jgr_changed,
    scoot_spike.jgr_state, scoot_spike.jgr_results;
SQL
    ;;
*)
    sed -n '2,13p' "$0"; exit 2 ;;
esac
