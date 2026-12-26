"""Run every reader over the fetched set and write results.tsv.

    python3 -I run.py SPIKE DIR [WORKERS]

One line per workbook: who wrote it, its features, and for each reader either
"same" (every non-empty cell as the arbiter has it) or what differed. The
arbiter cannot open an encrypted workbook, so those lines give excelize's
cell count alone.
"""
import concurrent.futures, json, os, subprocess, sys

here = os.path.dirname(os.path.abspath(__file__))
spike, root = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2])
workers = int(sys.argv[3]) if len(sys.argv) > 3 else 4
READERS = ("excelize", "own-xml", "own-tok")


def one(line):
    name, _, _, _, pw, _, _ = line.rstrip("\n").split("\t")
    cmd = [sys.executable, "-I", os.path.join(here, "compare.py"), spike, os.path.join(root, name)] + ([pw] if pw else [])
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode:
        return name, None, p.stderr.strip().splitlines()[-1][:200]
    return name, json.loads(p.stdout), pw


def say(r, k):
    v = r["readers"].get(k)
    if v is None:
        return "not run"
    out = [f"{n} x {w}" for w, n in sorted(v["diff"].items())]
    errs = {}
    for e in v["errors"]:
        e = e.split(": ", 1)[-1] if not e.startswith("open: ") else e
        errs[e] = errs.get(e, 0) + 1
    out += [f"error on {n} sheet(s): {e}" for e, n in errs.items()]
    if "arbiter_error" in r and not v["errors"]:
        return f"{v['cells']} cells, not checked"
    return "; ".join(out) or "same"


lines = [l for l in open(os.path.join(here, "files.tsv"), encoding="utf-8") if not l.startswith("#")]
with concurrent.futures.ThreadPoolExecutor(workers) as ex:
    res = list(ex.map(one, lines))
with open(os.path.join(here, "results.tsv"), "w", encoding="utf-8") as f:
    f.write("\t".join(["# name", "application", "app version", "sheets", "cells", "last row", *READERS, "features"]) + "\n")
    for name, r, x in res:
        if r is None:
            f.write(f"{name}\tFAILED {x}\n"); continue
        a = r.get("app", {})
        feat = ", ".join(f"{k} {v}" for k, v in sorted(r.get("features", {}).items()) if v)
        f.write("\t".join(map(str, [name, a.get("Application", "?"), a.get("AppVersion", "?"), r.get("sheets", "?"), r.get("cells", "?"), r.get("max_row", "?"), *(say(r, k) for k in READERS), feat])) + "\n")
print(f"{len(res)} workbooks, {sum(r is None for _, r, _ in res)} failed to run")
sys.exit(any(r is None for _, r, _ in res) or not res)
