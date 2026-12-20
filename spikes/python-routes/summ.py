#!/usr/bin/env python3
"""Issue #178: summarises a results file of either harness run with the Python
routes in it (go-bulk-write's `run.sh py`, read-rate's run.sh under SET=py).

A row a route. First its time as a multiple of the extension's in the same
repetition (median, with the range), then rows a second. Compare multiples
within one file, never rates across files."""
import json, statistics, sys
from collections import defaultdict

runs = [json.loads(l) for l in open(sys.argv[1]) if l.strip().startswith("{")]
write = "target" in runs[0] if runs else False
med = statistics.median

def name(r):
    if r["path"] == "ext":
        return "extension" + (", %d connections" % r["conns"] if write and r["conns"] > 1 else "")
    if r["path"] == "py":
        v = {"pyodbc": "pyodbc fast_executemany" if write else "pyodbc fetch, rows dropped", "to_sql": "pandas to_sql (fast_executemany)",
             "bcp": "bcp from a file DuckDB wrote", "pymssql": "pymssql fetch, rows dropped", "oracledb": "python-oracledb thin fetch, rows dropped",
             "read_sql": "pandas read_sql, frame kept"}[r["route"]]
        if r.get("bcp_mode"): v += ", UTF-16 file"
        if r.get("arraysize"): v += ", arraysize %d" % r["arraysize"]
        return "Python: " + v
    if write:
        if r["path"] == "enc":
            return "Go: vector encoder%s, %d connection%s" % (", one scan" if r.get("slicing") == "scan" else "", r["conns"], "s" if r["conns"] > 1 else "")
        return "Go: go-mssqldb bulk copy, %d connection%s" % (r["conns"], "s" if r["conns"] > 1 else "")
    return "Go: " + ("driver fetch, rows dropped" if r["handoff"] == "discard" else "landed in DuckDB (%s)" % r["handoff"])

def failed(r): return bool(r.get("error")) or (write and r.get("rows_landed") != r["rows"])
def load(rs):
    xs = [float(r[k].split()[0]) for r in rs for k in ("loadavg_start", "loadavg_end") if r.get(k)]
    return "%.1f-%.1f" % (min(xs), max(xs)) if xs else ""
def ratio(rs, base):
    xs = [r["seconds"] / base[r["rep"]] for r in rs if r.get("rep") in base]
    return "%.2f (%.2f-%.2f)" % (med(xs), min(xs), max(xs)) if xs else ""

groups, order = defaultdict(list), defaultdict(list)
for r in runs:
    k = (r.get("db", "mssql"), r["shape"])
    if name(r) not in order[k]: order[k].append(name(r))
    groups[k + (name(r),)].append(r)

for k in sorted(order):
    rows = max(r["rows"] for r in runs if (r.get("db", "mssql"), r["shape"]) == k)
    print("\n### %s %s, %s rows, %s\n" % (k[0], k[1], format(rows, ","), "written to a typed heap" if write else "read"))
    ok = lambda v: [r for r in groups[k + (v,)] if not failed(r)]
    base1 = {r["rep"]: r["seconds"] for r in ok("extension")}
    base8 = {r["rep"]: r["seconds"] for r in ok("extension, 8 connections")}
    sums = {r["checksum"] for r in ok("extension")} if write else set()
    head = ["route", "runs", "time / extension (1 connection)"] + (["time / extension at 8 connections"] if write else []) + \
           ["rows/s", "seconds median (min-max)"] + (["of which getting rows out of DuckDB", "same checksum as the extension", "log MiB"] if write else []) + \
           ["CPU s", "peak RSS MiB", "1-min load"]
    print("| " + " | ".join(head) + " |"); print("|" + "---|" * len(head))
    names = sorted(order[k], key=lambda v: (not v.startswith("extension"), v.startswith("Python"), v))
    for v in names:
        rs, bad = ok(v), [r for r in groups[k + (v,)] if failed(r)]
        if not rs:
            print("| %s | 0 (%d failed: %s) |%s" % (v, len(bad), (bad[0].get("error") or "rows landed %s" % bad[0].get("rows_landed")).replace("\n", " ").replace("|", "/")[:160], " |" * (len(head) - 2)))
            continue
        secs = [r["seconds"] for r in rs]
        cells = [v, "%d%s" % (len(rs), " (%d failed)" % len(bad) if bad else ""), "" if v == "extension" else ratio(rs, base1)]
        if write: cells.append("" if v == "extension, 8 connections" else ratio(rs, base8))
        cells += [format(round(med(r["rows_per_s"] for r in rs)), ","), "%.1f (%.1f-%.1f)" % (med(secs), min(secs), max(secs))]
        if write:
            cells.append("%.1f s" % med(r["prep_s"] for r in rs) if "prep_s" in rs[0] else "")
            cells.append("yes" if {r["checksum"] for r in rs} <= sums else "NO")
            cells.append("%.0f" % med(r["log_mib"] for r in rs))
        cells += ["%.1f" % med(r["cpu_s"] for r in rs), "%.0f" % med(r["peak_rss_mib"] for r in rs), load(rs)]
        print("| " + " | ".join(cells) + " |")
    if write:
        ref = next((r["col_checksums"] for r in ok("extension") if r.get("col_checksums")), None)
        for v in names:
            for r in ok(v)[:1]:
                if ref and r.get("col_checksums"):
                    d = [c for c in ref if r["col_checksums"].get(c) != ref[c]]
                    if d: print("\n%s lands other values than the extension in: %s" % (v, ", ".join(d)))
                e = {c: (n, r["empty_strings_staged"][c]) for c, n in (r.get("empty_strings") or {}).items() if n != r["empty_strings_staged"][c]}
                if e: print("\n%s, empty strings landed against staged: %s" % (v, ", ".join("%s %s of %s" % (c, n, m) for c, (n, m) in e.items())))
    if not write:
        for v in names:
            ts = {json.dumps(r["types"]) for r in ok(v) if r.get("types")}
            if ts: print("\n%s returns: %s" % (v, "; ".join(sorted(ts)).replace('"', "")))
