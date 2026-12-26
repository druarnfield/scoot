# /// script
# requires-python = ">=3.11"
# dependencies = ["openpyxl==3.1.5", "msoffcrypto-tool==5.4.2"]
# ///
"""Read the workbooks with a reader that is not excelize, and compare each with
the table beside it. Every read below is written by hand for its workbook: it
shows that the table can be had from the cells, not how scoot should ask for it.

    uv run check.py [folder]
"""
import csv, datetime as dt, io, pathlib, re, sys, zipfile
import msoffcrypto, openpyxl
from openpyxl.utils.datetime import from_excel

HERE = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else pathlib.Path(__file__).parent / "workbooks")
failures = []


def book(name, values=True):
    return openpyxl.load_workbook(HERE / name, data_only=values)


def text(v):
    if v is None:
        return ""
    if isinstance(v, bool):
        return str(v).lower()
    if isinstance(v, dt.datetime):
        return v.strftime("%Y-%m-%d") if v.time() == dt.time() else v.strftime("%Y-%m-%d %H:%M:%S")
    if isinstance(v, dt.timedelta):
        v = v.total_seconds() / 3600
    if isinstance(v, float):
        return repr(round(v, 6)).removesuffix(".0")
    return str(v)


def compare(expected, rows):
    with open(HERE / f"{expected}.expected.csv", newline="", encoding="utf-8") as f:
        header, *want = csv.reader(f)
    got = [[text(v) for v in r] for r in rows]
    bad = [(i, w, g) for i, (w, g) in enumerate(zip(want, got), 1) if w != g]
    if len(want) != len(got) or bad or not want:
        failures.append(expected)
        print(f"DIFFERS {expected}: {len(want)} rows expected, {len(got)} read; first: {bad[:1]}")
    else:
        print(f"same    {expected}: {len(want)} rows, {len(header)} columns")


def claim(what, ok):
    print(("holds   " if ok else "FAILS   ") + what)
    if not ok:
        failures.append(what)


def cells(ws, r, columns):
    return [ws[f"{c}{r}"].value for c in columns.split()]


NULLS = {"#DIV/0!", "#N/A", "#REF!", "#VALUE!", "-", "n/a", "tbc", "NULL"}


def number(v):
    if v is None or v in NULLS:
        return None
    if isinstance(v, str):
        s = v.strip().replace(",", "").replace("£", "")
        neg = s.startswith("(") or s.endswith("-")
        v = float(s.strip("()-")) * (-1 if neg else 1)
    return int(v) if v == int(v) else v


# finance-pack: a code marks an account line; a name with no figures heads a section
ws, rows, section = book("finance-pack-2026-10.xlsx")["P&L"], [], None
for r in range(9, ws.max_row + 1):
    code, name, actual = cells(ws, r, "B C D")
    if code and name is None and actual is None:
        section = code
    elif code and name:
        rows.append([section, code, name] + [number(v) for v in cells(ws, r, "D E F G I J K L")])
compare("finance-pack-2026-10", rows)
types = {c.coordinate: c.data_type for r in ws.iter_rows() for c in r}
claim("finance-pack: G12 is an error cell, F10 is a number", types["G12"] == "e" and types["F10"] == "n")

# depot-roster
ws, rows, depot, team = book("depot-roster-2026-11.xlsx")["Roster"], [], None, None
for r in range(4, ws.max_row + 1):
    a, b, no = cells(ws, r, "A B C")
    if a == "Depot" or no is None:
        continue
    depot, team = a or depot, b or team
    rows.append([depot, team] + [ws.cell(r, c).value for c in range(3, 21)])
compare("depot-roster-2026-11", rows)
claim("depot-roster: E5 is a date shown as a weekday", ws["E5"].value == dt.datetime(2026, 11, 2) and ws["E5"].number_format == "ddd")
claim("depot-roster: column C is hidden", ws.column_dimensions["C"].hidden)

# department-budgets
wb, rows = book("department-budgets-2027.xlsm"), []
for ws in wb:
    if not ws.title.startswith("Budget - "):
        continue
    head = next(r for r in range(1, 10) if ws.cell(r, 1).value == "Category")
    category = None
    for r in range(head + 1, ws.max_row):
        category = ws.cell(r, 1).value or category
        if ws.cell(r, 2).value:
            rows.append([ws["B2"].value, ws["B3"].value, category, ws.cell(r, 2).value, ws.cell(r, 3).value]
                        + [number(ws.cell(r, c).value) for c in range(4, 16)])
compare("department-budgets-2027", rows)
claim("department-budgets: Lists is very hidden, each sheet has its own Budget_Lines",
      wb["Lists"].sheet_state == "veryHidden" and all("Budget_Lines" in ws.defined_names for ws in wb if ws.title.startswith("Budget")))
with zipfile.ZipFile(HERE / "department-budgets-2027.xlsm") as z:
    claim("department-budgets: declared as a macro workbook", b"macroEnabled" in z.read("[Content_Types].xml"))


def orders(name):
    ws = book(name)["Export"]

    def when(v):
        if isinstance(v, str):
            for f in ("%d/%m/%Y", "%Y-%m-%d", "%Y-%m-%d %H:%M:%S", "%d %b %Y"):
                try:
                    return dt.datetime.strptime(v, f)
                except ValueError:
                    pass
            raise ValueError(v)
        if isinstance(v, dt.time):
            return None  # openpyxl's reading of 0
        return from_excel(v) if isinstance(v, int) else v

    for r in range(2, 12):
        no, day, sent, customer, qty, price, amount, gbp, paid, ean, region = cells(ws, r, "A B C D F G H I J K L")
        no = f"{no:07d}" if isinstance(no, int) else no
        paid = {None: None, True: "true", False: "false"}[paid if not isinstance(paid, str) else paid[0] == "Y"]
        yield [no, when(day), when(sent), customer.strip("\u00a0 "), number(qty), number(price), number(amount),
               number(gbp), paid, None if ean == "NULL" else ean, None if region == "#N/A" else region]


compare("order-export-touched", orders("order-export-touched.xlsx"))
ws = book("order-export-touched.xlsx")["Export"]
claim("order-export: errors are error cells", all(ws[c].data_type == "e" for c in ("L4", "H10", "I10", "I14")))
claim("order-export: rows 3, 5 and 10 are hidden", [r for r in range(1, 12) if ws.row_dimensions[r].hidden] == [3, 5, 10])
bad = book("order-export-bad-cells.xlsx")["Export"]
claim("order-export-bad-cells: B5 and F8 are the bad ones", (bad["B5"].value, bad["F8"].value) == ("31/11/2026", "forty"))

# regional-sales, by header
NAMES = {"Region": 0, "Cust No": 1, "Customer Number": 1, "Customer": 2, "Product": 3, "Channel": 4,
         "Units": 5, "Net Sales": 6, "Net Sales (£)": 6, "Invoice Date": 7}
for month in ("09", "10", "11", "12"):
    ws = book(f"regional-sales-2026-{month}.xlsx").worksheets[0]
    head = next(r for r in range(1, 10) if ws.cell(r, 2).value)
    place = {NAMES[c.value]: c.column for c in ws[head]  if c.value}
    if month == "12":
        claim("regional-sales-2026-12: no Units column, header on row 5", 5 not in place and head == 5)
        continue
    compare(f"regional-sales-2026-{month}", [[ws.cell(r, place[i]).value if i in place else None for i in range(8)]
                                             for r in range(head + 1, ws.max_row)])

# operations-dashboard
ws, stem = book("operations-dashboard-week-45.xlsx").active, "operations-dashboard-week-45"
compare(f"{stem}.depots", [cells(ws, r, "B C D E") for r in range(5, 8)])
compare(f"{stem}.incidents", [cells(ws, r, "G H I J") for r in range(5, 11)])
rows, region = [], None
for r in range(14, ws.max_row + 1):
    name, parcels, cost = cells(ws, r, "B C D")
    if name and parcels is None:
        region = name
    elif name and name != "Carrier":
        rows.append([region, name, parcels, cost])
compare(f"{stem}.carriers", rows)

# price-list
wb = book("price-list-1904.xlsx")
ws = wb["Price list"]
compare("price-list-1904.price-list", [[c.value for c in r] for r in ws["A4:D8"]])
compare("price-list-1904.freight-rates", [[c.value for c in r] for r in wb["Rates"]["B5:D8"]])
t = ws.tables["PriceList"]
claim("price-list: dates from 1904, table A3:D9 with a totals row, old sheet hidden, FreightRates named",
      wb.epoch.year == 1904 and t.ref == "A3:D9" and t.totalsRowCount == 1
      and wb["Price list (old)"].sheet_state == "hidden" and wb.defined_names["FreightRates"].attr_text == "Rates!$B$4:$D$8")

# payroll, locked both ways
for name in ("payroll-2026-10-protected", "payroll-2026-10-protected-agile"):
    with open(HERE / f"{name}.xlsx", "rb") as f:
        office, opened = msoffcrypto.OfficeFile(f), io.BytesIO()
        claim(f"{name}: encrypted, {office.type}", office.type == ("agile" if "agile" in name else "standard"))
        office.load_key(password="Harbour-Lane-26")
        office.decrypt(opened)
    ws = openpyxl.load_workbook(opened, data_only=True).active
    compare(name, [cells(ws, r, "A B C D E F") for r in range(4, 9)])

# stock-count
ws, rows, aisle = book("stock-count-2026-10.xlsx").active, [], None
for r in range(3, ws.max_row + 1):
    line = cells(ws, r, "B C D E F")
    if (line[0] or "").startswith("Aisle"):
        aisle = line[0]
    elif re.match(r"\d\d-", line[0] or ""):
        rows.append([aisle] + line)
compare("stock-count-2026-10", rows)
for name in ("stock-count-truncated", "stock-count-empty", "stock-count-really-html", "~$stock-count-2026-10"):
    try:
        book(f"{name}.xlsx")
        claim(f"{name}: does not open", False)
    except (zipfile.BadZipFile, KeyError):
        claim(f"{name}: does not open", True)

# rebates
claim("rebates: D2 is a formula with no saved value",
      book("rebates-never-calculated.xlsx").active["D2"].value is None
      and book("rebates-never-calculated.xlsx", False).active["D2"].value == "=B2*C2")

unread = [p.name for p in HERE.glob("*.xls?") if not list(HERE.glob(f"{p.stem.replace('[', '[[]')}*.expected*"))]
claim(f"every workbook has its expectation {unread or ''}", not unread)
print(f"\n{len(failures)} failures")
sys.exit(bool(failures))
