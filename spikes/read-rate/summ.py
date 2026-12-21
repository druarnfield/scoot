#!/usr/bin/env python3
"""Summarises a results file: one table a database and shape, a row a variant.

The ratio is the variant's seconds over the extension's in the same
repetition, and the figure shown is the median of those ratios with their
range. The provisional read floor is 1.25. Rates are for scale only: compare
ratios within one file, never rates across files."""
import json, statistics, sys
from collections import defaultdict

runs = [json.loads(l) for l in open(sys.argv[1] if len(sys.argv) > 1 else "results.jsonl") if l.strip().startswith("{")]

def variant(r):
    if r["path"] == "ext":
        return "extension"
    v = r["handoff"]
    if r.get("driver"):
        v = r["driver"] + ": " + v
    if r.get("reader") == "bytes":
        v += ", raw bytes"
    if r.get("strings"):
        v += ", strings " + r["strings"]
    if r["handoff"] == "arrow":
        v += " %d" % r["batch_rows"]
    if r.get("reader") == "sql":
        v += ", database/sql"
    if r.get("guard", "none") != "none":
        v += ", guard " + r["guard"]
    if r.get("prefetch_rows"):
        v += ", prefetch %d" % r["prefetch_rows"]
    if r.get("lob_fetch"):
        v += ", LOB " + r["lob_fetch"]
    if r.get("packet_size"):
        v += ", packet %d" % r["packet_size"]
    if r.get("streams", 1) > 1:
        v += ", %d streams" % r["streams"]
    if "asyncpreemptoff=0" in r.get("godebug", ""):
        v += ", preemption on"
    return v

groups = defaultdict(list)
order = defaultdict(list)
for r in runs:
    k = (r["db"], r["shape"])
    v = variant(r)
    if v not in order[k]:
        order[k].append(v)
    groups[k + (v,)].append(r)

def load(rs):
    xs = [float(r[k].split()[0]) for r in rs for k in ("loadavg_start", "loadavg_end") if r.get(k)]
    return "%.1f-%.1f" % (min(xs), max(xs)) if xs else ""

for k in sorted(order):
    ext = {r["rep"]: r["seconds"] for r in groups[k + ("extension",)] if not r.get("error")}
    rows = max((r["rows"] for r in runs if (r["db"], r["shape"]) == k), default=0)
    print("\n### %s %s, %s rows\n" % (k[0], k[1], format(rows, ",")))
    print("| variant | runs | seconds median (min-max) | rows/s median | time / extension, median (min-max) | CPU s | CPU cores | peak RSS MiB | Go allocs/row | same table | 1-min load |")
    print("|---|---|---|---|---|---|---|---|---|---|---|")
    for v in order[k]:
        rs = groups[k + (v,)]
        bad = [r for r in rs if r.get("error")]
        rs = [r for r in rs if not r.get("error")]
        if not rs:
            print("| %s | 0 (%d failed) | | | | | | | | | |" % (v, len(bad)))
            continue
        secs = [r["seconds"] for r in rs]
        ratios = [r["seconds"] / ext[r["rep"]] for r in rs if r["rep"] in ext]
        ratio = ""
        if v != "extension" and ratios:
            m = statistics.median(ratios)
            ratio = "%s%.2f%s (%.2f-%.2f)" % ("**" if m > 1.25 else "", m, "**" if m > 1.25 else "", min(ratios), max(ratios))
        same = {r.get("same_as_extension") for r in rs}
        same = "" if same == {None} else "yes" if same == {True} else "NO: " + "; ".join(sorted({r.get("differs", "") for r in rs}))[:80]
        med = lambda f: statistics.median(r[f] for r in rs)
        print("| %s | %d%s | %.1f (%.1f-%.1f) | %s | %s | %.1f | %.1f | %.0f | %.0f | %s | %s |" % (
            v, len(rs), " (%d failed)" % len(bad) if bad else "", statistics.median(secs), min(secs), max(secs),
            format(round(med("rows_per_s")), ","), ratio, med("cpu_s"), med("cpu_cores"), med("peak_rss_mib"),
            med("go_allocs_per_row"), same, load(rs)))

pk = sorted({(variant(r).split(",")[0] if r["path"] == "go" else "extension", r.get("packet_size", 0), r["server_packet_size"]) for r in runs if r.get("server_packet_size")})
if pk:
    print("\nSQL Server sessions (path, packet size asked, packet size the server reports):", pk)
