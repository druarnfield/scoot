"""PROTOTYPE for issue #381. Summarise a results file of run.py.

    python3 -I summary.py RESULTS.jsonl [ROOT_TO_STRIP]
"""
import collections, json, sys
strip = sys.argv[2] if len(sys.argv) > 2 else ""
for key in ("tok_vs_arbiter", "tok_vs_xml"):
    kinds, same, cells, n = collections.defaultdict(list), 0, 0, 0
    for l in open(sys.argv[1]):
        r = json.loads(l)
        n += 1
        if "failed" in r:
            kinds["compare.py failed"].append((r["file"], 1, r["failed"])); continue
        cells += r["cells"] if key == "tok_vs_arbiter" else 0
        v = r[key]
        if v == "same":
            same += 1; continue
        if isinstance(v, str):
            kinds[v].append((r["file"], 1, "")); continue
        for k, o in v.items():
            kinds[k].append((r["file"], o["n"], o["samples"][0]))
    print(f"== {key}: {n} workbooks, {same} the same in every line" + (f", {cells} cells read" if cells else ""))
    for k, fs in sorted(kinds.items(), key=lambda x: -len(x[1])):
        print(f"{len(fs):4d} workbooks, {sum(f[1] for f in fs):7d} times: {k}")
        for f, c, s in fs[:int(sys.argv[3]) if len(sys.argv) > 3 else 2]:
            print(f"        {f.replace(strip, '')}: {json.dumps(s, ensure_ascii=True)[:230]}")
