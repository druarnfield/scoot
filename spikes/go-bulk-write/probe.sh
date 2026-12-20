#!/usr/bin/env bash
# One-off diagnostic runs: prints a short line a run. Args go to bulkwrite.
. ./env.sh
"$@" | python3 -c 'import sys,json
r=json.loads(sys.stdin.read()); print(r["path"],r.get("read",""),r.get("duckdb_set",""),"conns",r["conns"],"s=%.1f"%r["seconds"],"user=%.1f"%r["user_s"],"sys=%.1f"%r["sys_s"],"faults=%d"%r["minor_faults"],"busy=%.1f"%r["writers_busy"],"rss=%d"%r["peak_rss_mib"],"load",r["loadavg_start"])'
