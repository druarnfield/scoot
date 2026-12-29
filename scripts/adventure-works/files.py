# /// script
# requires-python = ">=3.11"
# dependencies = ["duckdb==1.1.3", "XlsxWriter==3.2.0", "msoffcrypto-tool==5.4.2"]
# ///
"""Make the forms Adventure Works lacks, from the CSV files of FOLDER/tables.

    uv run files.py TABLES FOLDER

TABLES is tables.txt. Run by scripts/adventure-works-dataset.sh, which makes
the CSV files first.

FOLDER/parquet/NAME.parquet: each table with its types: a flag as BOOLEAN,
money as DECIMAL(19,4), a GUID as UUID, a date and time as TIMESTAMP in
milliseconds.

FOLDER/workbooks/sales-by-territory-YEAR.xlsx, one for each calendar year of
the sales orders: a report laid out as a person lays one out, with a title
above the header, a subtotal after each territory and a total row. The
subtotals and the total are formulas, saved with their results as Excel saves
them.

FOLDER/workbooks/pay-rates.xlsx: the employees' pay rates under a title,
encrypted with a password the way Excel has encrypted since 2010 ("agile").
The password is made up and is PASSWORD below. Its encryption is salted, so
other bytes come out each time it is made.
"""
import datetime
import io
import pathlib
import re
import sys

import duckdb
import msoffcrypto.format.ooxml
import xlsxwriter

PASSWORD = "Touring-3000-Blue"
COMPANY = "Adventure Works Cycles"
# A workbook says when it was made: a fixed time, so that the same bytes come out.
MADE = datetime.datetime(2026, 12, 29)

TYPES = {
    "int": "INTEGER",
    "smallint": "SMALLINT",
    "flag": "BOOLEAN",
    "money": "DECIMAL(19,4)",
    "guid": "UUID",
    "datetime": "TIMESTAMP_MS",
}


def read_tables(path):
    """tables.txt as {name: [(column, DuckDB type)]}."""
    tables, columns = {}, None
    for line in pathlib.Path(path).read_text().splitlines():
        words = line.split()
        if not words or words[0].startswith("#"):
            continue
        if words[0] == "table":
            columns = tables.setdefault(words[2], [])
        elif words[0] == "backup":
            columns = None
        elif columns is not None:
            kind = words[1]
            if kind.startswith("decimal("):
                kind = kind.upper()
            elif kind.startswith("text("):
                kind = "VARCHAR"
            else:
                kind = TYPES[kind]
            columns.append((words[0], kind))
    return tables


def load(db, folder, tables):
    for name, columns in tables.items():
        # A flag is 0 or 1 in the file, which reads as a number first.
        read = ", ".join(f"'{c}': '{'TINYINT' if t == 'BOOLEAN' else t}'" for c, t in columns)
        cast = ", ".join(f'"{c}"::BOOLEAN AS "{c}"' if t == "BOOLEAN" else f'"{c}"' for c, t in columns)
        db.execute(
            f"CREATE TABLE {name} AS SELECT {cast} FROM read_csv('{folder / 'tables' / (name + '.csv')}', "
            f"header = true, auto_detect = false, delim = ',', quote = '\"', escape = '\"', columns = {{{read}}})"
        )


def parquet(db, folder, tables):
    out = folder / "parquet"
    out.mkdir()
    for name in tables:
        db.execute(f"COPY {name} TO '{out / (name + '.parquet')}' (FORMAT PARQUET)")


def book(path):
    wb = xlsxwriter.Workbook(path)
    wb.set_properties({"author": COMPANY, "created": MADE})
    return wb


def sales_by_territory(db, folder, year):
    rows = db.execute(
        """
        SELECT t.name, date_trunc('month', o.order_date)::DATE AS month, count(*) AS orders,
               sum(o.sub_total)::DOUBLE, sum(o.tax_amt)::DOUBLE, sum(o.freight)::DOUBLE, sum(o.total_due)::DOUBLE
        FROM sales_order_header o JOIN sales_territory t USING (territory_id)
        WHERE year(o.order_date) = ?
        GROUP BY t.territory_id, t.name, month ORDER BY t.territory_id, month
        """,
        [year],
    ).fetchall()
    wb = book(folder / "workbooks" / f"sales-by-territory-{year}.xlsx")
    ws = wb.add_worksheet("Sales by territory")
    title = wb.add_format({"bold": True, "font_size": 16})
    head = wb.add_format({"bold": True, "bottom": 1})
    bold = wb.add_format({"bold": True})
    month = wb.add_format({"num_format": "mmm yyyy"})
    money = wb.add_format({"num_format": "#,##0.00"})
    bold_money = wb.add_format({"num_format": "#,##0.00", "bold": True, "top": 1})
    bold_count = wb.add_format({"num_format": "#,##0", "bold": True, "top": 1})
    ws.set_column(0, 0, 24)
    ws.set_column(1, 6, 14)
    ws.merge_range(0, 0, 0, 6, COMPANY, title)
    ws.write(1, 0, f"Sales by territory and month, {year}")
    ws.write(2, 0, "US dollars, from the sales orders by their order date")
    ws.write_row(4, 0, ["Territory", "Month", "Orders", "Subtotal", "Tax", "Freight", "Total due"], head)
    letters = "CDEFG"
    at = 5  # the next row, counted from 0
    subtotal_rows, grand = [], [0, 0.0, 0.0, 0.0, 0.0]
    territories = list(dict.fromkeys(r[0] for r in rows))
    for territory in territories:
        first = at
        sums = [0, 0.0, 0.0, 0.0, 0.0]
        for r in (r for r in rows if r[0] == territory):
            ws.write(at, 0, territory)
            ws.write_datetime(at, 1, r[1], month)
            ws.write(at, 2, r[2])
            for i in range(3, 7):
                ws.write(at, i, r[i], money)
            sums = [s + v for s, v in zip(sums, r[2:])]
            at += 1
        ws.write(at, 0, f"{territory} total", bold)
        for i, letter in enumerate(letters):
            ws.write_formula(at, 2 + i, f"=SUM({letter}{first + 1}:{letter}{at})", bold_count if i == 0 else bold_money, round(sums[i], 4))
        subtotal_rows.append(at + 1)
        grand = [g + s for g, s in zip(grand, sums)]
        at += 1
    ws.write(at, 0, "Grand total", bold)
    for i, letter in enumerate(letters):
        cells = "+".join(f"{letter}{n}" for n in subtotal_rows)
        ws.write_formula(at, 2 + i, f"={cells}", bold_count if i == 0 else bold_money, round(grand[i], 4))
    ws.freeze_panes(5, 0)
    wb.close()


def pay_rates(db, folder):
    rows = db.execute(
        "SELECT business_entity_id, rate_change_date::DATE, rate::DOUBLE, pay_frequency "
        "FROM employee_pay_history ORDER BY 1, 2"
    ).fetchall()
    plain = io.BytesIO()
    wb = book(plain)
    ws = wb.add_worksheet("Pay rates")
    title = wb.add_format({"bold": True, "font_size": 16})
    head = wb.add_format({"bold": True, "bottom": 1})
    day = wb.add_format({"num_format": "d mmm yyyy"})
    money = wb.add_format({"num_format": "#,##0.0000"})
    ws.set_column(0, 3, 18)
    ws.merge_range(0, 0, 0, 3, COMPANY, title)
    ws.write(1, 0, "Employee pay rates. Confidential: payroll only")
    ws.write_row(3, 0, ["Employee", "Rate change date", "Hourly rate", "Pay frequency"], head)
    for at, r in enumerate(rows, start=4):
        ws.write(at, 0, r[0])
        ws.write_datetime(at, 1, r[1], day)
        ws.write(at, 2, r[2], money)
        ws.write(at, 3, r[3])
    wb.close()
    plain.seek(0)
    with open(folder / "workbooks" / "pay-rates.xlsx", "wb") as out:
        msoffcrypto.format.ooxml.OOXMLFile(plain).encrypt(PASSWORD, out)


def main():
    if len(sys.argv) != 3:
        sys.exit("usage: files.py TABLES FOLDER")
    tables, folder = read_tables(sys.argv[1]), pathlib.Path(sys.argv[2])
    if not all(re.fullmatch(r"[a-z_]+", name) for name in tables):
        sys.exit("tables.txt: a table's name is lower-case letters and underscores")
    db = duckdb.connect()
    load(db, folder, tables)
    parquet(db, folder, tables)
    (folder / "workbooks").mkdir()
    first, last = db.execute("SELECT min(year(order_date)), max(year(order_date)) FROM sales_order_header").fetchone()
    for year in range(first, last + 1):
        sales_by_territory(db, folder, year)
    pay_rates(db, folder)


main()
