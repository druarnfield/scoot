#!/usr/bin/env bash
# Runs every case REPS times and appends to out/results.tsv. Usage: ./run.sh [REPS]
# Set the SPIKE_* variables first (see env.sh). The Oracle cases run only if SPIKE_ORA_HOST is set.
set -u
cd "$(dirname "${BASH_SOURCE[0]}")"
. ./env.sh || exit 1
. ./lib.sh
REPS="${1:-3}"

ddb "$SPIKE_DATA" -c "SELECT 1 FROM fact_sales LIMIT 1" >/dev/null 2>&1 || ddb "$SPIKE_DATA" <generate.sql
echo "IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike');" | mssql_q

S=scoot_spike
T=$S.probe
SRC="SELECT * FROM src.fact_sales"
RANGE="WHERE sale_id > {k} * 5000000 / {n} AND sale_id <= ({k} + 1) * 5000000 / {n}"

drop()  { tsql "DROP TABLE IF EXISTS $T; DROP TABLE IF EXISTS $S.probe_old; DROP TABLE IF EXISTS $S.probe_new"; }
heap()  { drop; tsql "CREATE TABLE $T ($DDL_COLS)"; }
pk()    { drop; tsql "CREATE TABLE $T ($DDL_COLS, CONSTRAINT pk_probe PRIMARY KEY CLUSTERED (sale_id))"; }
ncix()  { heap; tsql "CREATE INDEX ix_probe_date ON $T (date_key)"; }
cci()   { heap; tsql "CREATE CLUSTERED COLUMNSTORE INDEX cci_probe ON $T"; }
# What wh2 called an existing table: the shape CREATE TABLE AS gives, emptied.
ctas0() { echo "DROP TABLE IF EXISTS ms.$T; CREATE TABLE ms.$T AS $SRC LIMIT 0;"; }
stage() { echo "DROP TABLE IF EXISTS ms.$S.stage;"; }

for rep in $(seq 1 "$REPS"); do
  echo "# rep $rep" | tee -a "$RESULTS"

  # One statement, one DuckDB connection.
  run_case A  "CREATE TABLE AS, default writers"            "$(stage)" "CREATE TABLE ms.$S.stage AS $SRC;" $S.stage
  run_case B  "CREATE TABLE AS, one writer"                 "$(stage) SET mssql_copy_parallel_writers = 1;" "CREATE TABLE ms.$S.stage AS $SRC;" $S.stage
  run_case C  "INSERT into a CTAS-shaped heap"              "$(ctas0)" "INSERT INTO ms.$T $SRC;" $T
  run_case D  "COPY bcp into a CTAS-shaped heap"            "$(ctas0)" "COPY src.fact_sales TO 'ms.$T' (FORMAT 'bcp');" $T
  run_case E1 "INSERT into a typed heap"                    "$(heap)"  "INSERT INTO ms.$T $SRC;" $T
  run_case E2 "COPY bcp into a typed heap"                  "$(heap)"  "COPY src.fact_sales TO 'ms.$T' (FORMAT 'bcp');" $T
  run_case F1 "INSERT into a clustered primary key"         "$(pk)"    "INSERT INTO ms.$T $SRC;" $T
  run_case G1 "INSERT into a heap with one nonclustered index" "$(ncix)" "INSERT INTO ms.$T $SRC;" $T
  run_case H1 "INSERT into a clustered columnstore"         "$(cci)"   "INSERT INTO ms.$T $SRC;" $T

  # Several DuckDB connections, one writer each, one slice each.
  run_sliced S1 "8 connections into a typed heap"           "$(heap)" 8  "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_sliced S2 "4 connections into a typed heap"           "$(heap)" 4  "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_sliced S3 "16 connections into a typed heap"          "$(heap)" 16 "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_sliced S4 "8 connections into a clustered primary key" "$(pk)"  8  "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_sliced S5 "8 connections into a clustered columnstore" "$(cci)" 8  "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_sliced S6 "8 connections into a heap with one nonclustered index" "$(ncix)" 8 "INSERT INTO ms.$T $SRC $RANGE;" $T

  # Stage with CREATE TABLE AS, then move inside SQL Server. Both steps are timed.
  CTAS="CREATE TABLE ms.$S.stage AS $SRC;"
  MOVE="$(tsql "INSERT INTO $T WITH (TABLOCK) SELECT * FROM $S.stage")"
  run_case T1 "CTAS stage, then server INSERT into a typed heap"           "$(stage) $(heap)" "$CTAS $MOVE" $T
  run_case T2 "CTAS stage, then server INSERT into a clustered primary key" "$(stage) $(pk)"  "$CTAS $MOVE" $T
  run_case T3 "CTAS stage, then server INSERT into a clustered columnstore" "$(stage) $(cci)" "$CTAS $MOVE" $T

  # Load a typed heap fast, then turn it into the designed table and swap it in.
  run_sliced U1 "8 connections into a typed heap (for U2)"  "$(heap)" 8 "INSERT INTO ms.$T $SRC $RANGE;" $T
  run_case U2 "then ADD PRIMARY KEY CLUSTERED on it"        "" "$(tsql "ALTER TABLE $T ADD CONSTRAINT pk_probe PRIMARY KEY CLUSTERED (sale_id)")" $T
  run_case V1 "then swap by partition switch into an empty twin" \
    "$(tsql "CREATE TABLE $S.probe_new ($DDL_COLS, CONSTRAINT pk_probe_new PRIMARY KEY CLUSTERED (sale_id))")" \
    "$(tsql "ALTER TABLE $T SWITCH TO $S.probe_new")" $S.probe_new
  run_case V2 "or swap by two renames in one transaction" "" \
    "$(tsql "SET XACT_ABORT ON; BEGIN TRAN; EXEC sp_rename '$T', 'probe_old'; EXEC sp_rename '$S.probe_new', 'probe'; COMMIT")" $T

  # Oracle, 1,000,000 rows. Is the slow one-statement copy the same cause?
  if [ -n "${SPIKE_ORA_HOST:-}" ]; then
    OT=$S.ora_orders
    run_case O1 "Oracle to SQL Server in one CREATE TABLE AS" "DROP TABLE IF EXISTS ms.$OT;" \
      "CREATE TABLE ms.$OT AS SELECT * FROM o.T_ORDERS;" $OT ora
    run_case O2 "Oracle read only, into a local DuckDB table" "" \
      "CREATE TEMP TABLE orders AS SELECT * FROM o.T_ORDERS;" "" ora
    run_case O3 "Oracle staged in DuckDB, then CREATE TABLE AS" "DROP TABLE IF EXISTS ms.$OT;" \
      "CREATE TEMP TABLE orders AS SELECT * FROM o.T_ORDERS; CREATE TABLE ms.$OT AS SELECT * FROM orders;" $OT ora
  fi
done

{ drop; stage; echo "DROP TABLE IF EXISTS ms.$S.ora_orders;"; } | ddb_ms >/dev/null 2>&1
echo done
