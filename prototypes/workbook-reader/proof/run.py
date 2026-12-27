"""PROTOTYPE for issue #381. Run compare.py over many workbooks.

    python3 -I run.py WBR OUT.jsonl [-w N] [-passwords FILE.tsv] DIR_OR_FILE...

Every .xlsx and .xlsm under each directory is compared. A passwords file has
lines of "file name<TAB>password"; files.tsv of the real files research is
also taken (its name and password columns).
"""
import concurrent.futures, json, os, subprocess, sys

here = os.path.dirname(os.path.abspath(__file__))
args = sys.argv[1:]
wbr, dst = os.path.abspath(args[0]), args[1]
workers, pws, roots = 6, {}, []
i = 2
while i < len(args):
    if args[i] == "-w":
        workers = int(args[i + 1]); i += 2
    elif args[i] == "-passwords":
        for l in open(args[i + 1], encoding="utf-8"):
            p = l.rstrip("\n").split("\t")
            if l.startswith("#") or len(p) < 2:
                continue
            pws[os.path.basename(p[0])] = p[4] if len(p) >= 7 else p[1]
        i += 2
    else:
        roots.append(args[i]); i += 1
files = []
for r in roots:
    if os.path.isfile(r):
        files.append(r)
    for d, _, fs in os.walk(r):
        files += [os.path.join(d, f) for f in fs if f.lower().endswith((".xlsx", ".xlsm"))]
files.sort()


def one(f):
    pw = pws.get(os.path.basename(f))
    p = subprocess.run([sys.executable, "-I", os.path.join(here, "compare.py"), wbr, f] + ([pw] if pw else []), capture_output=True, text=True)
    if p.returncode:
        return json.dumps({"file": f, "failed": p.stderr.strip()[-300:]})
    return p.stdout.strip()


with concurrent.futures.ThreadPoolExecutor(workers) as ex, open(dst, "w") as out:
    for line in ex.map(one, files):
        out.write(line + "\n"); out.flush()
print(len(files), "workbooks")
