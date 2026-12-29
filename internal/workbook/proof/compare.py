"""Compare scoot's format reader with the arbiter on every public workbook.

    python3 -I compare.py FILES DUMPS

FILES holds the workbooks fetch.py fetched, and DUMPS what the reader made of
each (public_test.go writes NAME.dump beside nothing else). The arbiter
(arbiter.py) reads each workbook again, and the two dumps are compared line by
line: every fact of the workbook and every cell's place, kind, number format
and stored value.

A workbook passes if the two dumps are the same bytes, or if they differ only
in why a workbook or a sheet was refused by both. Anything else is a
difference, printed with samples. Exits 1 on any difference, on a workbook the
reader wrote no dump for, and when there was no workbook to compare.
"""
import collections, concurrent.futures, json, os, resource, subprocess, sys, tempfile, time

HERE = os.path.dirname(os.path.abspath(__file__))
LIMIT = 900


def arbiter(path, dst):
    def lim():
        resource.setrlimit(resource.RLIMIT_FSIZE, (4 << 30, 4 << 30))
        resource.setrlimit(resource.RLIMIT_AS, (16 << 30, 16 << 30))
    with open(dst, "wb") as f:
        try:
            p = subprocess.run([sys.executable, "-I", os.path.join(HERE, "arbiter.py"), path], stdout=f,
                               stderr=subprocess.PIPE, timeout=LIMIT, preexec_fn=lim,
                               env={"PATH": "/usr/bin:/bin", "HOME": "/nonexistent"})
            return p.stderr.decode("utf-8", "replace")[-300:] if p.returncode else ""
        except subprocess.TimeoutExpired:
            return f"no answer in {LIMIT} s"


def load(path):
    d = dict(x=None, meta=collections.Counter(), err={}, cells={}, side=collections.Counter())
    with open(path, encoding="utf-8") as f:
        for line in f:
            p = line.rstrip("\n").split("\t")
            k = p[0]
            if k == "X":
                d["x"] = json.loads(p[1])
            elif k == "E":
                d["err"][int(p[1])] = json.loads(p[2])
            elif k == "C":
                d["cells"][(int(p[1]), int(p[2]), int(p[3]))] = tuple(p[4:])
            elif k in ("R", "HC", "M"):
                d["side"][line] += 1
            else:
                d["meta"][line] += 1
    return d


def why(a, b):
    if a[0] != b[0]:
        return f"kind: {a[0]} where the arbiter has {b[0]}"
    if a[1:3] != b[1:3]:
        return "number format"
    return "value"


def diff(reader, other):
    """Returns (verdict, cells compared, differences)."""
    if subprocess.run(["cmp", "-s", reader, other]).returncode == 0:
        a = load(reader) if os.path.getsize(reader) < 1 << 20 else None
        n = len(a["cells"]) if a else int(subprocess.run(["grep", "-c", "^C", reader], capture_output=True, text=True).stdout or 0)
        return "same", n, {}
    a, b = load(reader), load(other)
    out = {}

    def add(kind, sample):
        o = out.setdefault(kind, {"n": 0, "samples": []})
        o["n"] += 1
        if len(o["samples"]) < 3:
            o["samples"].append(sample)
    if a["x"] or b["x"]:
        if a["x"] and b["x"]:
            return "both refuse the workbook", 0, {}
        if a["x"]:
            add("the reader alone refuses the workbook", a["x"])
        else:
            add("the arbiter alone refuses the workbook", b["x"])
        return "DIFFERENT", 0, out
    for line in (a["meta"] - b["meta"]) + (b["meta"] - a["meta"]):
        add("workbook facts differ: " + line.split("\t")[0], line.strip()[:200])
    bad = set(a["err"]) | set(b["err"])
    for i in sorted(bad):
        x, y = a["err"].get(i), b["err"].get(i)
        if x and not y:
            add("the reader alone refuses a sheet", x)
        elif y and not x:
            add("the arbiter alone refuses a sheet", y)
    for line in (a["side"] - b["side"]) + (b["side"] - a["side"]):
        if int(line.split("\t")[1]) not in bad:
            add("sheet facts differ: " + line.split("\t")[0], line.strip())
    n = 0
    for k in sorted(a["cells"].keys() | b["cells"].keys()):
        if k[0] in bad:
            continue
        n += 1
        x, y = a["cells"].get(k), b["cells"].get(k)
        if x == y:
            continue
        if x is None:
            add("a cell the reader does not give", [k, y])
        elif y is None:
            add("a cell only the reader gives", [k, x])
        else:
            add(why(x, y), [k, x, y])
    if out:
        return "DIFFERENT", n, out
    if bad:
        return "the same, but for %d sheet(s) both refuse" % len(bad), n, {}
    return "DIFFERENT", n, {"the same facts in another order": {"n": 1, "samples": []}}


def one(job):
    path, name, dumps, tmp = job
    reader = os.path.join(dumps, name + ".dump")
    if not os.path.exists(reader):
        return name, "DIFFERENT", 0, {"the reader wrote no dump": {"n": 1, "samples": [reader]}}, 0.0
    other = os.path.join(tmp, name.replace("/", "_") + ".arbiter")
    t = time.time()
    err = arbiter(path, other)
    took = time.time() - t
    if err:
        return name, "DIFFERENT", 0, {"the arbiter did not run": {"n": 1, "samples": [err]}}, took
    verdict, cells, out = diff(reader, other)
    os.remove(other)
    return name, verdict, cells, out, took


def main():
    files, dumps = (os.path.abspath(a) for a in sys.argv[1:3])
    names = []
    for d, _, fs in os.walk(files):
        names += [os.path.relpath(os.path.join(d, f), files) for f in fs if f.lower().endswith((".xlsx", ".xlsm"))]
    names.sort()
    if not names:
        sys.exit(f"no workbook under {files}: nothing was compared")
    verdicts, cells, bad = collections.Counter(), 0, 0
    with tempfile.TemporaryDirectory() as tmp, concurrent.futures.ThreadPoolExecutor(4) as ex:
        for name, verdict, n, out, took in ex.map(one, [(os.path.join(files, n), n, dumps, tmp) for n in names]):
            print(f"{verdict:45s} {n:9d} cells {took:6.1f} s  {name}", flush=True)
            verdicts[verdict] += 1
            cells += n
            for kind, o in out.items():
                bad += 1
                print(f"    {o['n']} times: {kind}")
                for s in o["samples"]:
                    print("        " + json.dumps(s, ensure_ascii=True)[:300])
    print()
    print(f"{len(names)} workbooks, {cells} cells compared in place, kind, number format and stored value")
    for v, n in sorted(verdicts.items()):
        print(f"{n:5d}  {v}")
    if bad or verdicts["DIFFERENT"]:
        sys.exit("FAIL: the reader and the arbiter differ")
    print("PASS: no difference")


if __name__ == "__main__":
    main()
