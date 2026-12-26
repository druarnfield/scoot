"""Check the large workbook: every row counted, one row in 50 compared.

    python3 check_large.py <folder>
"""
import csv, datetime as dt, pathlib, re, sys, zipfile

folder = pathlib.Path(sys.argv[1])
CELL = re.compile(rb'<c r="([A-Z]+)\d+"[^>]*?>(?:<f>[^<]*</f>)?(?:<v>([^<]*)</v>|<is><t[^>]*>([^<]*)</t></is>)?</c>')
ROW = re.compile(rb'<row [^>]*?r="(\d+)"[^>]*>(.*?)</row>', re.S)
COLUMNS = [chr(65 + i) for i in range(26)] + ["AA", "AB", "AC", "AD"]


def rows():
    with zipfile.ZipFile(folder / "ledger-2026.xlsx").open("xl/worksheets/sheet1.xml") as f:
        rest = b""
        while chunk := f.read(1 << 22):
            rest += chunk
            end = 0
            for m in ROW.finditer(rest):
                end = m.end()
                yield int(m[1]), m[2]
            rest = rest[end:]


seen = compared = 0
with open(folder / "ledger-2026.expected.csv", newline="") as f:
    want = csv.reader(f)
    next(want)
    for number, body in rows():
        if number < 5 or b">Total<" in body:
            continue
        record = next(want)
        seen += 1
        if seen % 50 and seen > 5:
            continue
        got = {c.decode(): (v or t).decode() for c, v, t in CELL.findall(body)}
        got["B"] = (dt.date(1899, 12, 30) + dt.timedelta(int(got["B"]))).isoformat()
        line = [got.get(c, "") for c in COLUMNS]
        if line != record:
            sys.exit(f"row {number} differs:\n{line}\n{record}")
        compared += 1
    if next(want, None) is not None:
        sys.exit(f"the table has more rows than the sheet's {seen}")
print(f"{seen} rows, {compared} compared, all the same")
