"""An independent reading of a workbook, to hold scoot's format reader to.

    python3 -I arbiter.py FILE  >  dump

Python's zipfile and expat, with namespaces on: it shares no code with scoot's
reader, its tokenizer, Go's encoding/xml or excelize. It writes the lines the
reader's own dump writes (public_test.go), so the two can be compared byte
for byte:

    B  date system
    S  sheet index, name, state, kind
    N  defined name, local sheet or -1, hidden, what it refers to
    T  sheet index, table name, display name, the ref's corners, header rows, totals rows, columns
    R  sheet index, row            a hidden row that holds a cell
    C  sheet index, row, column, kind, number format id, number format code, stored value
    HC sheet index, first and last hidden column
    M  sheet index, a merged block's corners
    E  sheet index, why the sheet could not be read
    X  why the workbook could not be read

Workbooks are untrusted: sizes are capped, nothing is extracted or run. An
encrypted workbook is refused, as the reader refuses one until it decrypts.
"""
import json, posixpath, re, sys, zipfile
from xml.parsers import expat

CAP = 5 << 30
MAINS = ("http://schemas.openxmlformats.org/spreadsheetml/2006/main",
         "http://purl.oclc.org/ooxml/spreadsheetml/main")
BUILTIN = {0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
           5: '"$"#,##0_);("$"#,##0)', 6: '"$"#,##0_);[Red]("$"#,##0)',
           7: '"$"#,##0.00_);("$"#,##0.00)', 8: '"$"#,##0.00_);[Red]("$"#,##0.00)',
           9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
           14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM",
           19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: "m/d/yy h:mm",
           37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)",
           40: "#,##0.00;[Red](#,##0.00)",
           41: r'_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)',
           42: r'_("$"* #,##0_);_("$"* \(#,##0\);_("$"* "-"_);_(@_)',
           43: r'_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)',
           44: r'_("$"* #,##0.00_);_("$"* \(#,##0.00\);_("$"* "-"??_);_(@_)',
           45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@"}
NUMBER = re.compile(r"[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?")
TRUE = ("1", "true", "on")
J = lambda s: json.dumps(s, ensure_ascii=True)


def parse(z, name, start=None, end=None, text=None):
    """Stream a part through expat. Handlers get (namespace, local name)."""
    p = expat.ParserCreate(namespace_separator="\x01")
    p.buffer_text = True
    sp = lambda n: tuple(n.split("\x01")) if "\x01" in n else ("", n)
    if start:
        p.StartElementHandler = lambda n, a: start(sp(n), a)
    if end:
        p.EndElementHandler = lambda n: end(sp(n))
    if text:
        p.CharacterDataHandler = text
    if z.getinfo(name).file_size > CAP:
        raise ValueError(f"{name} is over the size cap")
    with z.open(name) as f:
        p.ParseFile(f)


def decode(s):
    if "_x" not in s:
        return s
    s = re.sub(r"_x([0-9A-Fa-f]{4})_", lambda m: chr(int(m[1], 16)), s)
    return s.encode("utf-16", "surrogatepass").decode("utf-16", "replace")


def ref(r):
    m = re.fullmatch(r"\$?([A-Za-z]{1,3})\$?([0-9]{1,7})", r)
    if not m:
        raise ValueError(f"bad reference {r!r}")
    c = 0
    for ch in m[1].upper():
        c = c * 26 + ord(ch) - 64
    return int(m[2]), c


def corners(r):
    x, _, y = r.partition(":")
    r1, c1 = ref(x)
    r2, c2 = ref(y or x)
    return r1, c1, r2, c2


class Book:
    def __init__(self, data):
        self.z = zipfile.ZipFile(data)
        self.parts = {}
        for n in self.z.namelist():
            self.parts.setdefault(n.replace("\\", "/").lstrip("/").lower(), n)
        root = self.rels("")
        main = [t for ty, t in root.values() if ty.endswith("/relationships/officeDocument")]
        if not main:
            raise ValueError("no workbook part")
        self.main = main[0]
        self.wrels = self.rels(self.main)
        self.sheets, self.names, self.date1904 = [], [], False
        self.workbook()
        self.fmts = self.styles()
        self.sst = self.strings()

    def part(self, name):
        return self.parts[name.lower()]

    def rels(self, of):
        d, b = posixpath.split(of)
        r = posixpath.join(d, "_rels", b + ".rels")
        res = {}

        def start(n, a):
            if n[1] == "Relationship":
                t = a["Target"]
                if a.get("TargetMode") != "External":
                    t = posixpath.normpath(t)[1:] if t.startswith("/") else posixpath.normpath(posixpath.join(d, t))
                    res[a.get("Id")] = (a.get("Type", ""), t)
                else:
                    res[a.get("Id")] = ("external", t)
        if r.lower() in self.parts:
            parse(self.z, self.part(r), start)
        return res

    def workbook(self):
        cur = [None]

        def start(n, a):
            if n[1] == "workbook" and n[0] not in MAINS:
                raise ValueError("workbook in namespace " + n[0])
            if n[1] == "workbookPr" and n[0] in MAINS:
                self.date1904 = a.get("date1904") in TRUE
            elif n[1] == "sheet" and n[0] in MAINS:
                rid = [v for k, v in a.items() if k.endswith("\x01id")]
                ty, target = self.wrels[rid[0]]
                kind = "other"
                for k in ("worksheet", "chartsheet", "dialogsheet"):
                    if ty.endswith("/relationships/" + k):
                        kind = k
                if ty.lower().endswith("macrosheet"):
                    kind = "macrosheet"
                self.sheets.append((a["name"], a.get("state", "visible"), kind, target))
            elif n[1] == "definedName":
                cur[0] = [a["name"], int(a.get("localSheetId", -1)), a.get("hidden") in TRUE, ""]

        def end(n):
            if n[1] == "definedName":
                self.names.append(cur[0])
                cur[0] = None

        def text(t):
            if cur[0]:
                cur[0][3] += t
        parse(self.z, self.part(self.main), start, end, text)

    def styles(self):
        """The (id, code) of each cell style's number format, or None with no styles part."""
        custom, xfs, inx, skip = {}, [], [False], [0]
        for ty, t in self.wrels.values():
            if ty.endswith("/relationships/styles"):
                def start(n, a):
                    if skip[0] or n[1] == "Choice":
                        skip[0] += 1
                    elif n[1] == "numFmt" and "numFmtId" in a:
                        custom[int(a["numFmtId"])] = a.get("formatCode", "")
                    elif n[1] == "cellXfs":
                        inx[0] = True
                    elif n[1] == "xf" and inx[0]:
                        xfs.append(int(a.get("numFmtId", 0)))

                def end(n):
                    if skip[0]:
                        skip[0] -= 1
                    elif n[1] == "cellXfs":
                        inx[0] = False
                parse(self.z, self.part(t), start, end)
                return [(i, custom[i] if i in custom else BUILTIN.get(i, "")) for i in xfs]
        return None

    def strings(self):
        res, buf, st = [], [], {"t": False, "ph": 0}
        for ty, t in self.wrels.values():
            if ty.endswith("/relationships/sharedStrings"):
                def start(n, a):
                    if n[1] == "si":
                        buf.clear()
                    elif n[1] == "t":
                        st["t"] = True
                    elif n[1] == "rPh":
                        st["ph"] += 1

                def end(n):
                    if n[1] == "si":
                        res.append(decode("".join(buf)))
                    elif n[1] == "t":
                        st["t"] = False
                    elif n[1] == "rPh":
                        st["ph"] -= 1

                def text(s):
                    if st["t"] and not st["ph"]:
                        buf.append(s)
                parse(self.z, self.part(t), start, end, text)
        return res

    def tables(self, i):
        res = []
        for ty, t in self.rels(self.sheets[i][3]).values():
            if ty.endswith("/relationships/table"):
                tb = {"cols": [], "h": 1, "t": 0}

                def start(n, a):
                    if n[1] == "table" and "ref" in a and "name" not in tb:
                        tb.update(name=a.get("name", ""), dn=a.get("displayName", ""), ref=corners(a["ref"].replace("$", "")),
                                  h=int(a.get("headerRowCount", 1)), t=int(a.get("totalsRowCount", 0)))
                    elif n[1] == "tableColumn":
                        tb["cols"].append(decode(a.get("name", "")))
                parse(self.z, self.part(t), start)
                res.append(tb)
        return sorted(res, key=lambda t: t["name"].encode())

    def sheet(self, i, w):
        """Write the sheet's lines. Buffers nothing but the row in hand."""
        stack = []
        s = dict(row=0, col=0, hidden=False, cells=[], t="n", fmt=(0, "General"), v=None, inl=None, f=False,
                 grab=None, ph=0)
        lines, tail = [], []

        def start(n, a):
            stack.append(n)
            if n[0] not in MAINS:
                return
            d, name = len(stack), n[1]
            if name == "row" and d == 3 and stack[1][1] == "sheetData":
                s["row"] = int(a["r"]) if "r" in a else s["row"] + 1
                s["col"], s["hidden"], s["cells"] = 0, a.get("hidden") in TRUE, []
            elif name == "c" and d == 4 and stack[2][1] == "row":
                if "r" in a:
                    r, c = ref(a["r"])
                    if r != s["row"]:
                        raise ValueError(f"cell {a['r']} in row {s['row']}")
                    s["col"] = c
                else:
                    s["col"] += 1
                s["t"], s["v"], s["inl"], s["f"] = a.get("t", "n"), None, None, False
                st = a.get("s")
                s["fmt"] = (0, "General") if st is None or self.fmts is None else self.fmts[int(st)]
            elif d == 5 and stack[3][1] == "c":
                if name == "v" and s["v"] is None:
                    s["v"] = []
                    s["grab"] = s["v"]
                elif name == "f":
                    s["f"] = True
                elif name == "is" and s["inl"] is None:
                    s["inl"] = []
            elif d > 5 and stack[3][1] == "c" and stack[4][1] == "is" and s["inl"] is not None:
                if name == "rPh":
                    s["ph"] += 1
                elif name == "t" and not s["ph"]:
                    s["grab"] = s["inl"]
            elif name == "col" and d == 3 and stack[1][1] == "cols" and a.get("hidden") in TRUE:
                tail.append(f"HC\t{i}\t{int(a['min'])}\t{int(a['max'])}\n")
            elif name == "mergeCell" and d == 3 and stack[1][1] == "mergeCells":
                tail.append("M\t%d\t%d\t%d\t%d\t%d\n" % ((i,) + corners(a["ref"].replace("$", ""))))

        def cell():
            t = s["t"]
            v = "".join(s["v"]) if s["v"] is not None else None
            if t == "inlineStr":
                if s["inl"] is not None and s["t"] == "inlineStr":
                    return "text", decode("".join(s["inl"]))
                return ("formula", "") if s["f"] else None
            if t == "str":
                if v is not None:
                    return "text", decode(v)
                return ("formula", "") if s["f"] else None
            v = (v or "").strip(" \t\r\n")
            if v == "":
                return ("formula", "") if s["f"] else None
            if t == "s":
                return "text", self.sst[int(v)]
            if t == "n":
                if not NUMBER.fullmatch(v):
                    raise ValueError(f"number cell holding {v!r}")
                return "number", v
            if t == "b":
                return "boolean", {"1": "1", "true": "1", "0": "0", "false": "0"}[v]
            if t == "e":
                return "error", v
            if t == "d":
                return "isodate", v
            raise ValueError(f"cell type {t!r}")

        def end(n):
            stack.pop()
            if n[0] not in MAINS:
                return
            d, name = len(stack) + 1, n[1]
            if name in ("v", "t"):
                s["grab"] = None
            elif name == "rPh" and s["ph"]:
                s["ph"] -= 1
            elif name == "c" and d == 4:
                got = cell()
                if got:
                    s["cells"].append(f"C\t{i}\t{s['row']}\t{s['col']}\t{got[0]}\t{s['fmt'][0]}\t{J(s['fmt'][1])}\t{J(got[1])}\n")
            elif name == "row" and d == 3:
                if s["cells"]:
                    if s["hidden"]:
                        lines.append(f"R\t{i}\t{s['row']}\n")
                    lines.extend(s["cells"])
                    if len(lines) > 50000:
                        w("".join(lines))
                        lines.clear()

        def text(x):
            if s["grab"] is not None:
                s["grab"].append(x)
        try:
            parse(self.z, self.part(self.sheets[i][3]), start, end, text)
        except Exception as e:
            w("".join(lines))
            w(f"E\t{i}\t{J(type(e).__name__ + ': ' + str(e))}\n")
            return
        w("".join(lines))
        w("".join(tail))


def dump(path, out):
    w = out.write
    try:
        data = open(path, "rb")
        if data.read(8) == b"\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1":
            raise ValueError("the workbook is encrypted")
        book = Book(data)
        tables = [book.tables(i) if s[2] == "worksheet" else [] for i, s in enumerate(book.sheets)]
    except Exception as e:
        w(f"X\t{J(type(e).__name__ + ': ' + str(e))}\n")
        return
    w(f"B\t{'1904' if book.date1904 else '1900'}\n")
    for i, (name, state, kind, _) in enumerate(book.sheets):
        w(f"S\t{i}\t{J(name)}\t{state}\t{kind}\n")
    for name, local, hidden, refers in book.names:
        w(f"N\t{J(name)}\t{local}\t{'true' if hidden else 'false'}\t{J(refers)}\n")
    for i, ts in enumerate(tables):
        for t in ts:
            w("\t".join([f"T\t{i}", J(t["name"]), J(t["dn"])] + [str(n) for n in t["ref"]] + [str(t["h"]), str(t["t"])] + [J(c) for c in t["cols"]]) + "\n")
    for i, s in enumerate(book.sheets):
        if s[2] == "worksheet":
            book.sheet(i, w)


if __name__ == "__main__":
    dump(sys.argv[1], sys.stdout)
