"""Compare the readers' dumps with an independent reading of the same file.

    python3 -I compare.py SPIKE FILE [PASSWORD]  >  one JSON object

The arbiter is Python's zipfile and expat: a third XML parser, sharing no
code with excelize, encoding/xml or the hand tokenizer. It follows ECMA-376:
the workbook is found through _rels/.rels, a shared string's runs are joined
without phonetic runs, _xHHHH_ escapes are decoded, a cell or row with no
reference follows the one before it. It also records which application wrote
the file and which features it carries. Files are untrusted: sizes are
capped, nothing is extracted, nothing in them is run.
"""
import collections, json, os, posixpath, re, subprocess, sys, tempfile, zipfile
from xml.parsers import expat

CAP = 700 << 20  # bytes of any one part
REL = "/relationships/"


def parse(z, name, start=None, end=None, text=None):
    """Stream one part through expat with local names."""
    p = expat.ParserCreate(namespace_separator=" ")
    p.buffer_text = True
    loc = lambda n: n.rsplit(" ", 1)[-1]
    if start:
        p.StartElementHandler = lambda n, a: start(loc(n), {loc(k) if " id" not in k else "r:id": v for k, v in a.items()}, n)
    if end:
        p.EndElementHandler = lambda n: end(loc(n))
    if text:
        p.CharacterDataHandler = text
    if z.getinfo(name).file_size > CAP:
        raise ValueError(f"{name} is over the size cap")
    with z.open(name) as f:
        p.ParseFile(f)


class Book:
    def __init__(self, path):
        self.z = zipfile.ZipFile(path)
        self.parts = {}
        for n in self.z.namelist():
            self.parts.setdefault(n.replace("\\", "/").lstrip("/").lower(), n)
        self.feat = collections.Counter()
        self.app = {}
        root = self.rels("")
        main = [t for ty, t in root.values() if ty.endswith(REL + "officeDocument")]
        self.main = main[0] if main else "xl/workbook.xml"
        if self.main != "xl/workbook.xml":
            self.feat["workbook part not xl/workbook.xml"] += 1
        self.wbrels = self.rels(self.main)
        self.sheets, self.names, self.date1904 = [], [], False
        self.read_app(root)
        self.read_workbook()
        self.sst = self.read_sst()

    def part(self, name):
        return self.parts[name.lower()]

    def rels(self, name):
        d, b = posixpath.split(name)
        r = posixpath.join(d, "_rels", b + ".rels")
        out = {}

        def start(n, a, _):
            if n == "Relationship":
                t = a["Target"]
                if a.get("TargetMode") != "External":
                    t = t[1:] if t.startswith("/") else posixpath.normpath(posixpath.join(d, t))
                out[a.get("Id")] = (a.get("Type", ""), t)
        if r.lower() in self.parts:
            parse(self.z, self.part(r), start)
        return out

    def read_app(self, root):
        cur = [None]

        def start(n, a, _):
            cur[0] = n

        def text(t):
            if cur[0] in ("Application", "AppVersion", "lastModifiedBy", "modified") and cur[0] != "lastModifiedBy":
                self.app[cur[0]] = self.app.get(cur[0], "") + t.strip()

        def end(_):
            cur[0] = None
        for ty, t in root.values():
            if ty.endswith(("extended-properties", "extendedProperties", "core-properties")) and t.lower() in self.parts:
                parse(self.z, self.part(t), start, end, text)

    def read_workbook(self):
        cur = [None]

        def start(n, a, full):
            if n == "workbook":
                if "purl.oclc.org" in full:
                    self.feat["strict"] += 1
            if n == "sheet":
                self.sheets.append((a["name"], a.get("state", "visible"), a.get("r:id")))
            elif n == "workbookPr" and a.get("date1904") in ("1", "true"):
                self.date1904 = True
                self.feat["date1904"] += 1
            elif n == "definedName":
                self.feat["defined names (Excel's own)" if a["name"].startswith("_xlnm") else "defined names"] += 1
            elif n == "fileVersion":
                self.app["fileVersion"] = " ".join(f"{k}={a[k]}" for k in ("appName", "lastEdited", "rupBuild") if k in a)
        parse(self.z, self.part(self.main), start)
        for _, st, _ in self.sheets:
            if st != "visible":
                self.feat[st + " sheets"] += 1
        if any(n.endswith("vbaproject.bin") for n in self.parts):
            self.feat["macros"] += 1
        with self.z.open(self.part(self.main)) as f:
            if re.search(rb"<\w+:workbook\b", f.read(4096)):
                self.feat["namespace prefix on elements"] += 1

    def read_sst(self):
        out, buf, st = [], [], {"t": False, "ph": False, "r": 0}
        for ty, t in self.wbrels.values():
            if ty.endswith(REL + "sharedStrings") and t.lower() in self.parts:
                def start(n, a, _):
                    if n == "si":
                        buf.clear(); st["r"] = 0
                    elif n == "t":
                        st["t"] = True
                    elif n == "rPh":
                        st["ph"] = True; self.feat["phonetic runs"] += 1
                    elif n == "r":
                        st["r"] += 1

                def end(n):
                    if n == "si":
                        out.append("".join(buf))
                        self.feat["rich text strings"] += st["r"] > 0
                    elif n == "t":
                        st["t"] = False
                    elif n == "rPh":
                        st["ph"] = False

                def text(s):
                    if st["t"] and not st["ph"]:
                        buf.append(s)
                parse(self.z, self.part(t), start, end, text)
        return out

    def cells(self, rid):
        """{(row, col): raw text} for one sheet, and features counted."""
        ty, target = self.wbrels[rid]
        F = self.feat
        if not ty.endswith(REL + "worksheet"):
            F["sheets that are not worksheets"] += 1
            return None
        name = self.part(target)
        out = {}
        s = dict(row=0, col=0, t="", v=None, inv=False, ist=False, ph=False, f=False, seen=False)

        def start(n, a, full):
            if "spreadsheetml" not in full and n != "AlternateContent":
                return  # a drawing anchor in a sheet has <xdr:row> and <xdr:col>
            if n == "row":
                s["row"] = int(a["r"]) if "r" in a else s["row"] + 1
                if "r" not in a: F["rows with no reference"] += 1
                s["col"] = 0
                if a.get("hidden") in ("1", "true"): F["hidden rows"] += 1
            elif n == "c":
                if "r" in a:
                    s["col"] = col(a["r"])
                else:
                    s["col"] += 1; F["cells with no reference"] += 1
                s["t"], s["v"], s["f"], s["seen"] = a.get("t", "n"), None, False, False
            elif n == "v" and not s["seen"]:
                s["inv"], s["v"] = True, ""
            elif n == "rPh":
                s["ph"] = True
            elif n == "t" and s["t"] == "inlineStr":
                # <is> holds an inline string's text; a <v> beside it is not part of it
                if not s["seen"]: s["v"], s["seen"] = "", True
                s["ist"] = True
            elif n == "f":
                s["f"] = True
                F["shared formula cells" if a.get("t") == "shared" else "array formula cells" if a.get("t") == "array" else "data table cells" if a.get("t") == "dataTable" else "plain formula cells"] += 1
            elif n == "mergeCell": F["merges"] += 1
            elif n == "autoFilter": F["autofilters"] += 1
            elif n == "tablePart": F["excel tables"] += 1
            elif n == "col" and a.get("hidden") in ("1", "true"): F["hidden column spans"] += 1
            elif n == "AlternateContent": F["mc:AlternateContent in sheet"] += 1
            elif n == "sheetProtection": F["protected sheets"] += 1

        def end(n):
            if n == "v": s["inv"] = False
            elif n == "t": s["ist"] = False
            elif n == "rPh": s["ph"] = False
            elif n == "c":
                t, v = s["t"], s["v"]
                F["cells t=" + t] += 1
                if s["f"] and not v:
                    F["formulas with no saved value" if t != "str" else "formulas saved as empty text"] += 1
                if v is None: return
                if t == "s": v = self.sst[int(v)] if v.strip() else ""
                if t in ("s", "str", "inlineStr"):
                    d = decode(v)
                    if d != v: F["_xHHHH_ escapes"] += 1
                    v = d
                if v != "": out[(s["row"], s["col"])] = v

        def text(x):
            if s["inv"] or (s["ist"] and not s["ph"]): s["v"] += x
        parse(self.z, name, start, end, text)
        return out


def col(ref):
    n = 0
    for c in ref:
        if not c.isalpha(): break
        n = n * 26 + ord(c.upper()) - 64
    return n


def decode(s):
    if "_x" not in s: return s
    s = re.sub(r"_x([0-9A-Fa-f]{4})_", lambda m: chr(int(m[1], 16)), s)
    return s.encode("utf-16", "surrogatepass").decode("utf-16", "replace")


def kind(a, b):
    """Why do arbiter a and reader b differ?"""
    if a is None: return "empty text given for a blank" if b == "" else "extra"
    if b is None: return "missing"
    try:
        if float(a) == float(b): return "same number, other text"
    except ValueError: pass
    if decode(b) == a: return "_xHHHH_ left as written"
    if b.replace("\r\n", "\n").replace("\r", "\n") == a.replace("\r\n", "\n").replace("\r", "\n"): return "line ending"
    if b.strip() == a.strip(): return "outer whitespace"
    return "other value"


def main():
    spike, path = sys.argv[1:3]
    pw = sys.argv[3] if len(sys.argv) > 3 else ""
    r = {"file": path, "bytes": os.path.getsize(path), "readers": {}}
    book = None
    try:
        book = Book(path)
    except Exception as e:
        r["arbiter_error"] = f"{type(e).__name__}: {e}"
    with tempfile.TemporaryDirectory() as tmp:
        cmd = [spike, "dump", "-out", tmp, "-password", pw]
        if book: cmd += ["-sheets", json.dumps([s[0] for s in book.sheets])]
        p = subprocess.run(cmd + [path], capture_output=True, text=True, timeout=170, env={"TMPDIR": tmp, "GOMAXPROCS": "2", "GOMEMLIMIT": "4GiB", "PATH": "/usr/bin"})
        if p.returncode: r["spike_died"] = p.stderr[:300]
        lines = [json.loads(l) for l in p.stdout.splitlines()]
        truth = {}
        for l in lines:
            rd = r["readers"].setdefault(l["reader"], {"cells": 0, "seconds": 0, "errors": [], "diff": {}, "samples": {}})
            if l["sheet"] == 0:
                r["excelize_sheets"] = json.loads(l["name"]); continue
            if l["sheet"] == -1:
                rd["errors"].append(l["err"]); continue
            rd["cells"] += l["cells"]; rd["seconds"] += l["seconds"]
            if l.get("err"): rd["errors"].append(f"{l['name']}: {l['err']}")
            if not book: continue
            i = l["sheet"]
            if i not in truth:
                try: truth = {i: book.cells(book.sheets[i - 1][2])}
                except Exception as e:
                    truth = {i: None}; r.setdefault("arbiter_sheet_errors", []).append(f"{l['name']}: {type(e).__name__}: {e}")
                r["cells"] = r.get("cells", 0) + len(truth[i] or {})
                r["max_row"] = max([r.get("max_row", 0)] + [k[0] for k in truth[i] or {}])
            t = truth[i]
            if t is None: continue
            got = {}
            with open(os.path.join(tmp, f"{i}.{l['reader']}.tsv")) as f:
                for x in f:
                    a, b, v = x.rstrip("\n").split("\t", 2)
                    k = (int(a), int(b))
                    if k in got: rd["diff"]["same cell twice"] = rd["diff"].get("same cell twice", 0) + 1
                    got[k] = json.loads(v)
            if got == t: continue
            for k in sorted(t.keys() | got.keys()):
                a, b = t.get(k), got.get(k)
                if a != b:
                    w = kind(a, b)
                    rd["diff"][w] = rd["diff"].get(w, 0) + 1
                    sm = rd["samples"].setdefault(w, [])
                    if len(sm) < 3: sm.append([l["name"], k[0], k[1], a and a[:80], b and b[:80]])
    if book:
        r.update(app=book.app, features=dict(book.feat), sheets=len(book.sheets))
    print(json.dumps(r, ensure_ascii=True))


if __name__ == "__main__":
    main()
