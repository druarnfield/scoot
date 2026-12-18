"""Constraint violations on each write path, and a non-unique clustered target.

Writes out/checks.md.
"""

from common import MS, OUT, Conn, first_line, short, table, timed, versions_line

TARGET = f"{MS}.rt_checks"
DDL = f"""CREATE TABLE {TARGET} (
  id int NOT NULL, nn int NOT NULL, nv nvarchar(5) NULL, v varchar(5) NULL,
  v8 varchar(5) COLLATE Latin1_General_100_CI_AS_SC_UTF8 NULL, vb varbinary(4) NULL)"""

# (case, column, DuckDB expression for the one bad value)
CASES = [
    ("NULL into NOT NULL int", "nn", "NULL::INT"),
    ("6 characters into nvarchar(5)", "nv", "'abcdef'"),
    ("5 emoji (5 code points, 10 UTF-16 units) into nvarchar(5)", "nv", "'😀😀😀😀😀'"),
    ("3 emoji (6 UTF-16 units) into nvarchar(5)", "nv", "'😀😀😀'"),
    ("6 characters into varchar(5)", "v", "'abcdef'"),
    ("5 é into varchar(5), code page 1252 (5 bytes)", "v", "'ééééé'"),
    ("5 € into varchar(5), code page 1252 (5 bytes)", "v", "'€€€€€'"),
    ("Ω (not in code page 1252) into varchar(5)", "v", "'Ω'"),
    ("3 é into UTF-8 varchar(5) (6 bytes)", "v8", "'ééé'"),
    ("5 bytes into varbinary(4)", "vb", "'\\x01\\x02\\x03\\x04\\x05'::BLOB"),
]
GOOD = "SELECT i AS id, 1 AS nn, 'ok' AS nv, 'ok' AS v, 'ok' AS v8, '\\x01'::BLOB AS vb"


def rows_sql(n: int, col: str, bad: str) -> str:
    """n rows, the last of which carries the bad value in col."""
    cols = {"nn": "1", "nv": "'ok'", "v": "'ok'", "v8": "'ok'", "vb": "'\\x01'::BLOB"}
    sel = ", ".join(f"CASE WHEN i = {n} THEN {bad} ELSE {expr} END AS {name}" if name == col else f"{expr} AS {name}"
                    for name, expr in cols.items())
    return f"SELECT CAST(i AS INT) AS id, {sel} FROM range(1, {n + 1}) t(i)"


def main() -> None:
    c = Conn(oracle=False)
    md = [f"# Checks\n\n{versions_line(c)}\n"]

    md.append("## A bad value on each write path\n")
    md.append(
        "Target: `" + " ".join(DDL.split()) + "`. Each case sends good rows with one bad row last: "
        "10 rows by `INSERT` (sent as statements), 1,500 rows by `INSERT` (sent as a bulk load), "
        "1,500 rows by `COPY (FORMAT 'bcp', CREATE_TABLE false)`. `stored` is what SQL Server then holds in the bad row.\n"
    )
    rows = []
    for name, col, bad in CASES:
        cells = []
        for path, n in (("stmt", 10), ("bulk", 1500), ("bcp", 1500)):
            c.ms_exec(f"DROP TABLE IF EXISTS {TARGET}")
            c.ms_exec(DDL)
            src = rows_sql(n, col, bad)
            sql = f"COPY ({src}) TO 'ms.{TARGET}' (FORMAT 'bcp', CREATE_TABLE false)" if path == "bcp" else f"INSERT INTO ms.{TARGET} {src}"
            try:
                c.x(sql)
                outcome = "loaded"
            except Exception as exc:  # noqa: BLE001
                outcome = "error: " + first_line(exc, 90)
            landed = c.ms_count(TARGET)
            stored = c.ms_scan(f"SELECT CONVERT(nvarchar(40), {col}{', 2' if col == 'vb' else ''}) FROM {TARGET} WHERE id = {n}")
            cells.append(f"{outcome}; {landed} rows" + (f"; stored `{stored[0][0]}`" if stored else ""))
        rows.append((name, *cells))
    md.append(table(["case", "statements (10 rows)", "bulk INSERT (1,500 rows)", "COPY bcp (1,500 rows)"], rows))

    md.append("\n## Measuring a string the way SQL Server counts it\n")
    md.append(
        "`nvarchar(n)` counts UTF-16 code units; DuckDB's `length` counts code points. A check before writing "
        "has to count code units, and for a code-page `varchar(n)`, bytes in that code page.\n"
    )
    probes = ["'abcde'", "'ééééé'", "'😀😀😀'", "'a😀'", "'Ω€'"]
    expr = "length(s) + length(regexp_replace(s, '[^\\x{10000}-\\x{10FFFF}]', '', 'g'))"
    mrows = c.q(
        "SELECT s, length(s), strlen(s), " + expr + " FROM (VALUES " + ", ".join(f"({p})" for p in probes) + ") t(s)"
    )
    md.append(table(["value", "length (code points)", "strlen (UTF-8 bytes)", "UTF-16 code units"], mrows))
    md.append(f"\nUTF-16 code units in DuckDB: `{expr}`.\n")

    # ---- non-unique clustered index ---------------------------------------------
    md.append("\n## Loading into a non-unique clustered index\n")
    gen = "SELECT CAST(i AS INT) AS id, CAST(i % 10 AS INT) AS k, 'row ' || i AS s FROM range(1, {n} + 1) t(i)"
    crow = []
    for path, n in (("stmt", 900), ("bulk", 50000), ("bcp", 50000)):
        for shape in ("heap", "clustered (k), non-unique"):
            t = f"{MS}.rt_clustered"
            c.ms_exec(f"DROP TABLE IF EXISTS {t}")
            c.ms_exec(f"CREATE TABLE {t} (id int NOT NULL, k int NOT NULL, s nvarchar(20) NULL)")
            if shape != "heap":
                c.ms_exec(f"CREATE CLUSTERED INDEX cx_rt_clustered ON {t} (k)")
            src = gen.format(n=n)
            sql = f"COPY ({src}) TO 'ms.{t}' (FORMAT 'bcp', CREATE_TABLE false)" if path == "bcp" else f"INSERT INTO ms.{t} {src}"
            try:
                _, secs = timed(lambda: c.x(sql))
                outcome = "loaded"
            except Exception as exc:  # noqa: BLE001
                outcome, secs = "error: " + first_line(exc, 90), 0.0
            got = c.ms_scan(f"SELECT COUNT_BIG(*), COUNT(DISTINCT id), SUM(CAST(id AS bigint)), MIN(s), MAX(k) FROM {t}")[0]
            want = (n, n, n * (n + 1) // 2)
            ok = tuple(got[:3]) == want
            crow.append((path, n, shape, outcome, f"{secs:.2f}", got[0], "yes" if ok else f"no: {got}"))
    md.append("`k` takes 10 values, so every key value repeats. Checked: row count, distinct ids, sum of ids.\n")
    md.append(table(["path", "rows", "target", "outcome", "seconds", "rows in target", "all rows exact"], crow))

    (OUT / "checks.md").write_text("\n".join(md) + "\n")
    print((OUT / "checks.md").read_text())


if __name__ == "__main__":
    main()
