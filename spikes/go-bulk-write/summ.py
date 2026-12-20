#!/usr/bin/env python3
"""Summarises results.jsonl: one table a shape and target, a row a variant and
connection count. The ratio is the variant's median seconds over the
extension's at the same connection count; the provisional floor is 1.25."""
import json, statistics, sys
from collections import defaultdict

runs = [json.loads(l) for l in open(sys.argv[1] if len(sys.argv) > 1 else "results.jsonl") if l.strip()]

def variant(r):
    if r["path"] == "ext":
        return "extension"
    if r["path"] == "enc" and r.get("slicing"):
        v = "encoder, " + ("one scan" if r["slicing"] == "scan" else "a query a slice")
        if r.get("load_threads"):
            v += ", %d threads around the load" % r["load_threads"]
        return v + " (DuckDB at %d)" % r["duckdb_threads"]
    if r["path"] == "enc":
        return "encoder, " + r["read"] + " read" + (", packet %d" % r["packet_size_asked"] if r.get("packet_size_asked") else "")
    v = "go " + r["api"] + ", " + r["read"] + " read"
    if r.get("packet_size_asked"):
        v += ", packet %d" % r["packet_size_asked"]
    return v

groups = defaultdict(list)
for r in runs:
    groups[(r["shape"], r["target"], r["conns"], variant(r))].append(r)

def med(rs, k): return statistics.median(r[k] for r in rs)
def load(rs):
    xs = [float(r[k].split()[0]) for r in rs for k in ("loadavg_start", "loadavg_end")]
    return "%.1f-%.1f" % (min(xs), max(xs))

tables = sorted({(s, t) for (s, t, _, _) in groups}, key=lambda x: (x[0], ["heap", "pk", "ncix", "cci"].index(x[1])))
for shape, target in tables:
    print("\n### %s into %s\n" % (shape, target))
    print("| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |")
    print("|---|---|---|---|---|---|---|---|---|---|---|---|---|")
    for conns in sorted({c for (s, t, c, _) in groups if (s, t) == (shape, target)}):
        base = groups.get((shape, target, conns, "extension"))
        names = sorted({v for (s, t, c, v) in groups if (s, t, c) == (shape, target, conns)}, key=lambda v: (v != "extension", v))
        for v in names:
            rs = groups[(shape, target, conns, v)]
            bad = [r for r in rs if r.get("error") or r["rows_landed"] != r["rows"]]
            rs = [r for r in rs if r not in bad]
            if not rs:
                print("| %d | %s | 0 (%d failed) | | | | | | | | | | |" % (conns, v, len(bad)))
                continue
            secs = [r["seconds"] for r in rs]
            ratio = "%.2f" % (statistics.median(secs) / med(base, "seconds")) if base and v != "extension" else ""
            n = "%d" % len(rs) + (" (%d failed)" % len(bad) if bad else "")
            print("| %d | %s | %s | %.1f (%.1f-%.1f) | %s | %s | %.1f | %.1f | %.0f | %.0f | %.0f | %d / %.1f | %s |" % (
                conns, v, n, statistics.median(secs), min(secs), max(secs), format(round(med(rs, "rows_per_s")), ","), ratio,
                med(rs, "cpu_s"), med(rs, "cpu_cores"), med(rs, "rss_before_mib"), med(rs, "peak_rss_mib"), med(rs, "log_mib"),
                max(r["writers_open"] for r in rs), med(rs, "writers_busy"), load(rs)))

sums = defaultdict(set)
for r in runs:
    if not r.get("error"):
        sums[(r["shape"], r["rows"])].add(r["checksum"])
print()
for k, v in sorted(sums.items()):
    print("distinct checksums of what landed, %s at %d rows: %d" % (k[0], k[1], len(v)))
enc = {(variant(r).split(",")[0], r["server_encrypt_option"], r["server_packet_size"]) for r in runs}
print("connections as the server saw them (variant, encrypted, packet size):", sorted(enc))
