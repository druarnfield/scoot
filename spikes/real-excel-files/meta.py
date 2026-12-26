"""Compare what excelize says about workbooks (names, date system, sheet
visibility, merges, Excel tables) with the parts as Python's expat reads them.

    python3 -I meta.py SPIKE FILE...
"""
import importlib.util, json, os, subprocess, sys

spec = importlib.util.spec_from_file_location("compare", os.path.join(os.path.dirname(os.path.abspath(__file__)), "compare.py"))
c = importlib.util.module_from_spec(spec); spec.loader.exec_module(c)
spike, files = sys.argv[1], sys.argv[2:]
tot = dict(files=0, agree=0, merges=0, tables=0, names=0, date1904=0)
for path in files:
    try:
        b = c.Book(path)
        want = []
        for name, state, rid in b.sheets:
            ty, target = b.wbrels[rid]
            merges, tables = [], []
            if ty.endswith("/worksheet"):
                c.parse(b.z, b.part(target), lambda n, a, _: merges.append(a["ref"]) if n == "mergeCell" else None)
                for ty2, t2 in b.rels(target).values():
                    if ty2.endswith("/table"):
                        c.parse(b.z, b.part(t2), lambda n, a, _: tables.append(f'{a.get("displayName")}={a["ref"]}') if n == "table" else None)
            want.append((name, state == "visible", sorted(merges), sorted(tables)))
        names = b.feat["defined names"] + b.feat["defined names (Excel's own)"]
    except Exception as e:
        print("- arbiter", os.path.basename(path), type(e).__name__, str(e)[:80]); continue
    tot["files"] += 1
    try:
        p = subprocess.run([spike, "meta", path], capture_output=True, text=True, timeout=50, env={"GOMAXPROCS": "2", "GOMEMLIMIT": "3GiB", "TMPDIR": "/tmp"})
        g = json.loads(p.stdout)
    except Exception as e:
        print("*", os.path.basename(path), "excelize", type(e).__name__); continue
    if "err" in g: print("*", os.path.basename(path), "error:", g["err"][:120]); continue
    tot["merges"] += sum(len(w[2]) for w in want); tot["tables"] += sum(len(w[3]) for w in want)
    tot["names"] += names; tot["date1904"] += b.date1904
    bad = []
    if g["names"] != names: bad.append(f"names {names} v {g['names']}")
    if g["date1904"] != b.date1904: bad.append(f"date1904 {b.date1904} v {g['date1904']}")
    for w, s in zip(want, g["sheets"]):
        if w[0] != s["name"]: bad.append(f"sheet {w[0]!r} v {s['name']!r}"); continue
        if w[1] != s["visible"]: bad.append(f"{w[0]}: visible {w[1]} v {s['visible']}")
        one = lambda r: r if ":" in r else r + ":" + r
        if "merge_err" in s: bad.append(f"{w[0]}: merges {len(w[2])} v error {s['merge_err'][:60]}")
        elif sorted(map(one, w[2])) != sorted(s["merges"]): bad.append(f"{w[0]}: merges {len(w[2])} v {len(s['merges'])} {sorted(set(map(one, w[2])) ^ set(s['merges']))[:3]}")
        if "table_err" in s: bad.append(f"{w[0]}: tables {w[3][:2]} v error {s['table_err'][:60]}")
        elif w[3] != sorted(s["tables"]): bad.append(f"{w[0]}: tables {w[3][:3]} v {s['tables'][:3]}")
    if bad: print("*", os.path.basename(path), b.app.get("Application"), bad[:3])
    else: tot["agree"] += 1
print(json.dumps(tot))
