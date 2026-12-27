"""PROTOTYPE for issue #381. Compare the reader with the arbiter on one workbook.

    python3 -I compare.py WBR FILE [PASSWORD]  >  one JSON object

Three dumps are made: the tokenizer's, the encoding/xml reading's and the
arbiter's (arbiter.py). Where two dumps are the same bytes the answer is
"same"; otherwise the differences are counted by kind, with samples.
"""
import collections, json, os, re, resource, subprocess, sys, tempfile, time

HERE = os.path.dirname(os.path.abspath(__file__))
LIMIT = 600


def run(cmd, dst):
    def lim():
        resource.setrlimit(resource.RLIMIT_FSIZE, (4 << 30, 4 << 30))
        resource.setrlimit(resource.RLIMIT_AS, (24 << 30, 24 << 30))
    t = time.time()
    with open(dst, "wb") as f:
        try:
            p = subprocess.run(cmd, stdout=f, stderr=subprocess.PIPE, timeout=LIMIT, preexec_fn=lim,
                               env={"PATH": "/usr/bin:/bin", "GOMAXPROCS": "2", "GOMEMLIMIT": "8GiB", "HOME": "/nonexistent"})
            err = p.stderr.decode("utf-8", "replace")[-300:] if p.returncode else ""
        except subprocess.TimeoutExpired:
            err = f"no answer in {LIMIT} s"
    return err, round(time.time() - t, 2)


def load(path):
    d = dict(x=None, meta=collections.Counter(), err={}, cells={}, side=collections.Counter(), n=0)
    with open(path, encoding="utf-8") as f:
        for line in f:
            p = line.rstrip("\n").split("\t")
            k = p[0]
            if k == "X":
                d["x"] = json.loads(p[1])
            elif k == "E":
                d["err"][int(p[1])] = json.loads(p[2])
            elif k == "C":
                d["cells"][(int(p[1]), int(p[2]), int(p[3]))] = (p[4], p[5], p[6])
                d["n"] += 1
            elif k in ("R", "HC", "M"):
                d["side"][line] += 1
            else:
                d["meta"][line] += 1
    return d


def why(a, b):
    if a[0] != b[0]:
        return f"kind: {a[0]} where the other has {b[0]}"
    if a[1] != b[1]:
        return "number format"
    x, y = json.loads(a[2]), json.loads(b[2])
    n = lambda s: s.replace("\r\n", "\n").replace("\r", "\n")
    if n(x) == n(y):
        return "value: line ending"
    if x.strip() == y.strip():
        return "value: outer whitespace"
    return "value"


def short(msg):
    msg = re.sub(r'^workbook "[^"]*"(, part [^,:]+)?(, )?', "", msg or "")
    return re.sub(r"\d+", "N", msg)[:160]


def diff(pa, pb, ea, eb):
    """pa is the reader's dump, pb the other's."""
    if ea or eb:
        return {"did not run": {"n": 1, "samples": [ea or eb]}}
    if open(pa, "rb").read(1 << 16) == open(pb, "rb").read(1 << 16) and os.path.getsize(pa) == os.path.getsize(pb):
        if subprocess.run(["cmp", "-s", pa, pb]).returncode == 0:
            return "same"
    a, b = load(pa), load(pb)
    out = {}

    def add(kind, sample):
        o = out.setdefault(kind, {"n": 0, "samples": []})
        o["n"] += 1
        if len(o["samples"]) < 3:
            o["samples"].append(sample)
    if a["x"] or b["x"]:
        if a["x"] and b["x"]:
            add("both refuse the workbook", [a["x"], b["x"]])
        elif a["x"]:
            add("reader refuses the workbook: " + short(a["x"]), a["x"])
        else:
            add("only the reader opens the workbook", b["x"])
        return out
    for line in (a["meta"] - b["meta"]) + (b["meta"] - a["meta"]):
        add("workbook facts differ: " + line.split("\t")[0], line.strip()[:200])
    bad = set(a["err"]) | set(b["err"])
    for i in sorted(bad):
        x, y = a["err"].get(i), b["err"].get(i)
        if x and y:
            add("both refuse a sheet", [x, y])
        elif x:
            add("reader refuses a sheet: " + short(x), x)
        else:
            add("only the reader reads a sheet", y)
    for line in (a["side"] - b["side"]) + (b["side"] - a["side"]):
        if int(line.split("\t")[1]) not in bad:
            add("sheet facts differ: " + line.split("\t")[0], line.strip())
    for k in sorted(a["cells"].keys() | b["cells"].keys()):
        if k[0] in bad:
            continue
        x, y = a["cells"].get(k), b["cells"].get(k)
        if x == y:
            continue
        if x is None:
            add("cell missing from the reader", [k, y])
        elif y is None:
            add("cell only the reader has", [k, x])
        else:
            add(why(x, y), [k, x, y])
    return out or "same cells in another order"


def main():
    wbr, path = sys.argv[1:3]
    pw = sys.argv[3:4]
    r = {"file": path, "bytes": os.path.getsize(path)}
    with tempfile.TemporaryDirectory() as tmp:
        t, x, a = (os.path.join(tmp, n) for n in ("tok", "xml", "arb"))
        pwa = ["-password", pw[0]] if pw else []
        et, r["tok_s"] = run([wbr, "dump", *pwa, path], t)
        ex, r["xml_s"] = run([wbr, "dump", "-xml", *pwa, path], x)
        ea, r["arbiter_s"] = run([sys.executable, "-I", os.path.join(HERE, "arbiter.py"), path, *pw], a)
        r["cells"] = int(subprocess.run(["grep", "-c", "^C", t], capture_output=True, text=True).stdout or 0)
        r["tok_vs_arbiter"] = diff(t, a, et, ea)
        r["tok_vs_xml"] = diff(t, x, et, ex)
    print(json.dumps(r, ensure_ascii=True))


if __name__ == "__main__":
    main()
