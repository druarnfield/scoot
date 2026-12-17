#!/usr/bin/env bash
# Timing driver. Source after env.sh.
#
#   run_case ID "label" "prep sql" "timed sql" [target_table] [ora]
#
# Runs "prep sql" untimed, then "timed sql" with the DuckDB timer on, in one fresh DuckDB process
# with SQL Server attached as `ms` and the generated data attached read-only as `src`.
# While the timed part runs, a second session on the server samples how many requests are doing a
# bulk load, every 100 ms. The last column is three numbers, open/busy/dop:
#   open  peak number of bulk-load sessions the extension had open
#   busy  average number of those actually running (not waiting on the client) while any was open
#   dop   peak degree of parallelism of a server-side INSERT, SELECT INTO or index build
# Appends one line to out/results.tsv: id, label, seconds, rows, rows/sec, open/busy/dop.

RESULTS="$SPIKE_DIR/out/results.tsv"
ROWS_EXPECTED="${ROWS_EXPECTED:-5000000}"

DDL_COLS="sale_id bigint NOT NULL, date_key int NOT NULL, customer_key int NOT NULL,
  product_key int NOT NULL, store_key int NOT NULL, quantity int NOT NULL,
  unit_price decimal(12,2) NOT NULL, discount decimal(5,4) NOT NULL,
  net_amount decimal(18,4) NOT NULL, sold_at datetime2(0) NOT NULL"

# T-SQL passthrough from DuckDB. Single quotes in the argument are doubled.
tsql() { printf "SELECT mssql_exec('ms', '%s');\n" "$(_sq "$1")"; }

sampler_start() {
  mssql_q >/dev/null 2>&1 <<'SQL' &
SET NOCOUNT ON;
DROP TABLE IF EXISTS scoot_spike.sampler_stop;
DROP TABLE IF EXISTS scoot_spike.sampler;
CREATE TABLE scoot_spike.sampler (n int NOT NULL, busy int NOT NULL, dop int NULL);
WHILE OBJECT_ID('scoot_spike.sampler_stop') IS NULL
BEGIN
  INSERT scoot_spike.sampler (n, busy, dop)
  SELECT COUNT(CASE WHEN command LIKE 'BULK INSERT%' THEN 1 END),
         COUNT(CASE WHEN command LIKE 'BULK INSERT%' AND status IN ('running', 'runnable') THEN 1 END),
         MAX(CASE WHEN command IN ('INSERT', 'SELECT INTO', 'CREATE INDEX', 'ALTER TABLE') THEN dop END)
  FROM sys.dm_exec_requests WHERE session_id <> @@SPID;
  WAITFOR DELAY '00:00:00.100';
END
SQL
  SAMPLER_PID=$!
  sleep 0.7
}

sampler_stop() {
  echo "CREATE TABLE scoot_spike.sampler_stop (x int);" | mssql_q >/dev/null
  wait "$SAMPLER_PID" 2>/dev/null
  echo "SET NOCOUNT ON; SELECT CONCAT(ISNULL(MAX(n),0), '/', CAST(ISNULL(AVG(CASE WHEN n > 0 THEN 1.0 * busy END),0) AS decimal(4,1)), '/', ISNULL(MAX(dop),0)) FROM scoot_spike.sampler;
        DROP TABLE scoot_spike.sampler; DROP TABLE scoot_spike.sampler_stop;" | mssql_q | head -1
}

run_case() {
  local id="$1" label="$2" prep="$3" timed="$4" target="${5:-}" mode="${6:-ms}"
  local runner=ddb_ms log secs rows peak rate
  [ "$mode" = ora ] && runner=ddb_all
  log="$SPIKE_DIR/out/$id.log"
  set +m
  sampler_start
  $runner >"$log" 2>&1 <<SQL
ATTACH '$SPIKE_DATA' AS src (READ_ONLY);
$prep
.print ---TIMED---
.timer on
$timed
SQL
  peak="$(sampler_stop)"
  if grep -q -E 'Error' "$log"; then
    printf '%s\t%s\tERROR\t\t\t%s\n' "$id" "$label" "$peak" | tee -a "$RESULTS"
    grep -E 'Error' "$log" | head -3 >&2
    return 0
  fi
  secs="$(sed -n '/---TIMED---/,$p' "$log" | sed -n 's/^Run Time (s): real \([0-9.]*\).*/\1/p' | paste -sd+ | bc)"
  rows=""
  [ -n "$target" ] && rows="$(echo "SET NOCOUNT ON; SELECT COUNT_BIG(*) FROM $target;" | mssql_q | head -1)"
  rate="$(echo "scale=0; ${rows:-$ROWS_EXPECTED} / $secs" | bc)"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$id" "$label" "$secs" "$rows" "$rate" "$peak" | tee -a "$RESULTS"
}

# run_sliced ID "label" "prep sql" N "insert sql with {k} and {n}" target
#
# N DuckDB processes at once, each with its own connection and one writer, each loading one slice.
# Stands in for what a Go engine would do with N connections. Timed by wall clock around all N,
# so it includes about half a second of process start and ATTACH that an engine would not pay.
run_sliced() {
  local id="$1" label="$2" prep="$3" n="$4" tmpl="$5" target="$6"
  local log="$SPIKE_DIR/out/$id.log" k t0 t1 secs rows peak rate pids=()
  ddb_ms >"$log" 2>&1 <<SQL
$prep
SQL
  sampler_start
  t0="$(date +%s.%N)"
  for k in $(seq 0 $((n - 1))); do
    ddb_ms >>"$log.$k" 2>&1 <<SQL &
ATTACH '$SPIKE_DATA' AS src (READ_ONLY);
SET mssql_copy_parallel_writers = 1;
$(printf '%s' "$tmpl" | sed "s/{k}/$k/g; s/{n}/$n/g")
SQL
    pids+=($!)
  done
  wait "${pids[@]}"
  t1="$(date +%s.%N)"
  peak="$(sampler_stop)"
  cat "$log".[0-9]* >>"$log"; rm -f "$log".[0-9]*
  if grep -q -E 'Error' "$log"; then
    printf '%s\t%s\tERROR\t\t\t%s\n' "$id" "$label" "$peak" | tee -a "$RESULTS"
    grep -E 'Error' "$log" | head -3 >&2
    return 0
  fi
  secs="$(echo "scale=3; ($t1 - $t0) / 1" | bc)"
  rows="$(echo "SET NOCOUNT ON; SELECT COUNT_BIG(*) FROM $target;" | mssql_q | head -1)"
  rate="$(echo "scale=0; $rows / $secs" | bc)"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$id" "$label" "$secs" "$rows" "$rate" "$peak" | tee -a "$RESULTS"
}
