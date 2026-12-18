"""Oracle dates through the generated query (ADR 0008): detecting the values no
SQL Server date type can hold, and how fast one `oracle_query` stream reads
against the attached catalog. Writes out/dates.md.
"""

import statistics

from common import ORA, OUT, Conn, first_line, table, timed, versions_line

N = 2_000_000
REPEATS = 3

# A value scoot cannot load: the relabel has no Gregorian date for it.
UNLOADABLE = "(x IS NOT NULL AND oracle_label_date(x) IS NULL)"

PROBES = [
    "-4712-01-01", "-0001-12-31", "0001-01-01", "0001-01-02", "0100-02-28", "0100-02-29", "0100-03-01",
    "0200-02-29", "0300-02-29", "0400-02-29", "1000-02-29", "1500-02-29", "1582-10-04", "1582-10-15",
    "1600-02-29", "2020-02-29",
]


def build(c: Conn) -> None:
    for name, early in (("RT_DATES_MODERN", False), ("RT_DATES_EARLY", True)):
        if exists(c, name):  # left by spikes/type-round-trip, same definition
            continue
        c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.{name} PURGE")
        c.ora_ddl(f"CREATE TABLE {ORA}.{name} (ID NUMBER(10), D DATE, TS TIMESTAMP(6), D2 DATE, TS2 TIMESTAMP(6)) NOLOGGING")
        # One row in ten before 1582-10-15 in the early table.
        base = "CASE WHEN MOD(n, 10) = 0 THEN DATE '1000-01-01' ELSE DATE '2000-01-01' END" if early else "DATE '2000-01-01'"
        c.ora_dml(
            f"""INSERT /*+ APPEND */ INTO {ORA}.{name}
                SELECT n, {base} + MOD(n, 3650) + MOD(n, 86400) / 86400,
                       CAST({base} + MOD(n, 3650) AS TIMESTAMP(6)) + NUMTODSINTERVAL(MOD(n, 86400000000) / 1000000, 'SECOND'),
                       {base} + MOD(n * 7, 3650), CAST({base} + MOD(n * 7, 3650) AS TIMESTAMP(6))
                FROM (SELECT (a.r - 1) * 2000 + b.r AS n
                      FROM (SELECT LEVEL r FROM dual CONNECT BY LEVEL <= {N // 2000}) a,
                           (SELECT LEVEL r FROM dual CONNECT BY LEVEL <= 2000) b)"""
        )
    c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.RT_DATE_PROBES PURGE")
    c.ora_ddl(f"CREATE TABLE {ORA}.RT_DATE_PROBES (ID NUMBER(4), D DATE, TL TIMESTAMP WITH LOCAL TIME ZONE)")
    for i, p in enumerate(PROBES, start=1):
        c.ora_dml(
            f"INSERT INTO {ORA}.RT_DATE_PROBES VALUES ({i}, TO_DATE('{p} 13:14:15', 'SYYYY-MM-DD HH24:MI:SS'), "
            f"FROM_TZ(TO_TIMESTAMP('{p} 13:14:15', 'SYYYY-MM-DD HH24:MI:SS'), '+00:00'))"
        )


SELECT_PROBES = f'SELECT "ID", "D", SYS_EXTRACT_UTC("TL") AS "TL" FROM "{ORA}"."RT_DATE_PROBES"'


def exists(c: Conn, name: str) -> bool:
    try:
        return int(c.ora_scan(f"SELECT COUNT(*) FROM {ORA}.{name}")[0][0]) == N
    except Exception:  # noqa: BLE001
        return False


def cost(md: list[str]) -> None:
    md.append("\n## Read time: the catalog against one `oracle_query` stream\n")
    md.append(
        f"Two Oracle tables of {N:,} rows, each with two `DATE` and two `TIMESTAMP(6)` columns (five columns with the id). "
        f"In `RT_DATES_EARLY` one row in ten is before 1582-10-15. Each read is a `CREATE TEMP TABLE AS` on a fresh "
        f"DuckDB connection, best and median of {REPEATS}. The relabel is "
        "`CASE WHEN x >= TIMESTAMP '1582-10-15' THEN x ELSE oracle_label_ts(x) END` on all four columns. "
    )
    c0 = Conn(mssql=False)
    stats = c0.ora_scan(f"SELECT TABLE_NAME, NUM_ROWS, BLOCKS, TO_CHAR(LAST_ANALYZED, 'YYYY-MM-DD') FROM ALL_TABLES WHERE OWNER = '{ORA}' AND TABLE_NAME LIKE 'RT_DATES_%' ORDER BY 1")
    md.append("Statistics Oracle holds for the two tables (the catalog reads in parallel only when they show at least 500,000 rows and 2,048 blocks, and the grants are there):\n")
    md.append(table(["table", "NUM_ROWS", "BLOCKS", "LAST_ANALYZED"], stats))
    md.append("")
    relabel = "CASE WHEN {c} >= TIMESTAMP '1582-10-15' THEN {c} ELSE oracle_label_ts({c}) END"
    rows = []
    for tname in ("RT_DATES_MODERN", "RT_DATES_EARLY"):
        gen = f'SELECT "ID", "D", "TS", "D2", "TS2" FROM "{ORA}"."{tname}"'
        forms = {
            "catalog, bare": f"SELECT * FROM o.{ORA}.{tname}",
            "generated query, bare": f"SELECT * FROM oracle_query('ora', '{gen}')",
            "generated query, relabelled": "SELECT ID, " + ", ".join(f"{relabel.format(c=x)} AS {x}" for x in ("D", "TS", "D2", "TS2"))
                                           + f" FROM oracle_query('ora', '{gen}')",
        }
        forms["generated query, staged bare, then relabelled from the stage"] = (
            f"SELECT * FROM oracle_query('ora', '{gen}')",
            "SELECT ID, " + ", ".join(f"{relabel.format(c=x)} AS {x}" for x in ("D", "TS", "D2", "TS2")) + " FROM t")
        for how, sql in forms.items():
            times = []
            for _ in range(REPEATS):
                c = Conn(mssql=False)
                if isinstance(sql, tuple):
                    n, secs = timed(lambda: (c.q(f"CREATE TEMP TABLE t AS {sql[0]}"), c.q(f"CREATE TEMP TABLE t2 AS {sql[1]}")))
                else:
                    n, secs = timed(lambda: c.q(f"CREATE TEMP TABLE t AS {sql}"))
                times.append(secs)
            rows.append((tname, how, f"{min(times):.2f}", f"{statistics.median(times):.2f}", f"{N / min(times):,.0f}"))
    md.append(table(["table", "read", "best s", "median s", "rows/s at best"], rows))


def detect(c: Conn, md: list[str]) -> None:
    md.append("\n## Detecting unloadable dates before writing\n")
    md.append(
        "Probe dates at 13:14:15 in a `DATE` and in a `TIMESTAMP WITH LOCAL TIME ZONE` column, read through the generated SELECT:\n\n"
        f"```sql\n{SELECT_PROBES}\n```\n\n"
        f"Both columns arrive as a plain DuckDB `TIMESTAMP`. A value is unloadable when `{UNLOADABLE}`. "
        "`oracle_printed_date(x)` rebuilds the text Oracle prints from the value DuckDB holds; "
        "the `= Oracle` columns check it against `TO_CHAR(x, 'SYYYY-MM-DD')` from Oracle.\n"
    )
    c.x("CREATE OR REPLACE TEMP TABLE raw AS SELECT * FROM oracle_query('ora', ?)", [SELECT_PROBES])
    md.append("DuckDB types: " + ", ".join(f"{n} `{t}`" for n, t in c.q("SELECT column_name, column_type FROM (DESCRIBE raw)")) + ".\n")
    truth = {int(r[0]): r[1:] for r in c.ora_scan(
        f"SELECT ID, TRIM(TO_CHAR(D, 'SYYYY-MM-DD')), TRIM(TO_CHAR(SYS_EXTRACT_UTC(TL), 'SYYYY-MM-DD')) FROM {ORA}.RT_DATE_PROBES")}
    rows = []
    wrong = 0
    for i, du, tu, dp, tp, dl, tll in c.q(
        f"""SELECT CAST(ID AS INT), {UNLOADABLE.replace('x', 'D')}, {UNLOADABLE.replace('x', 'TL')},
                   oracle_printed_date(D), oracle_printed_date(TL),
                   CAST(oracle_label_date(D) AS VARCHAR), CAST(oracle_label_date(TL) AS VARCHAR)
            FROM raw ORDER BY ID"""
    ):
        od, otl = truth[i]
        wrong += (dl is not None and dl != od) + (tll is not None and tll != otl)
        rows.append((od, dl, "unloadable" if du else "loads", dp, "yes" if dp == od else "NO",
                     otl, tll, "unloadable" if tu else "loads", tp, "yes" if tp == otl else "NO"))
    md.append(table(["D: Oracle prints", "relabelled", "verdict", "printed from DuckDB", "= Oracle",
                     "TL: Oracle prints", "relabelled", "verdict", "printed from DuckDB", "= Oracle"], rows))
    md.append(f"\nLoadable values whose relabelled date is not the date Oracle prints: **{wrong}**.\n")
    md.append("The failure report, as one query over the staged extract:\n")
    report_sql = f"""SELECT col, count(*) AS rows_out_of_range, list(DISTINCT printed ORDER BY printed)[1:5] AS examples
        FROM (SELECT 'D' AS col, oracle_printed_date(D) AS printed FROM raw WHERE {UNLOADABLE.replace('x', 'D')}
              UNION ALL
              SELECT 'TL', oracle_printed_date(TL) FROM raw WHERE {UNLOADABLE.replace('x', 'TL')})
        GROUP BY col ORDER BY col"""
    md.append("```sql\n" + "\n".join(l.rstrip() for l in report_sql.splitlines()) + "\n```\n")
    md.append(table(["column", "rows out of range", "up to five, as Oracle prints them"], c.q(report_sql)))

    # The loadable probes, relabelled and written to datetime2(0) and datetimeoffset(6).
    cm = Conn()
    cm.x("CREATE OR REPLACE TEMP TABLE raw AS SELECT * FROM oracle_query('ora', ?)", [SELECT_PROBES])
    cm.ms_exec("DROP TABLE IF EXISTS scoot_spike.rt_date_probes")
    cm.ms_exec("CREATE TABLE scoot_spike.rt_date_probes (ID int, D datetime2(0), TL datetimeoffset(6))")
    try:
        cm.x(
            f"""INSERT INTO ms.scoot_spike.rt_date_probes
                SELECT CAST(ID AS INT), oracle_label_ts(D), timezone('UTC', oracle_label_ts(TL))
                FROM raw WHERE NOT {UNLOADABLE.replace('x', 'D')} AND NOT {UNLOADABLE.replace('x', 'TL')}"""
        )
        got = {r[0]: r[1:] for r in cm.ms_scan("SELECT ID, CONVERT(varchar(30), D, 121), CONVERT(varchar(40), TL, 121) FROM scoot_spike.rt_date_probes")}
        wrows = [(truth[i][0], *got[i], "yes" if got[i][0].startswith(truth[i][0]) and got[i][1].startswith(truth[i][1]) else "NO") for i in sorted(got)]
        md.append("\nThe loadable probes, relabelled and written to `datetime2(0)` and `datetimeoffset(6)`:\n")
        md.append(table(["Oracle prints", "SQL Server datetime2(0)", "SQL Server datetimeoffset(6)", "both = Oracle"], wrows))
    except Exception as exc:  # noqa: BLE001
        md.append(f"\nWriting the loadable probes failed: {first_line(exc)}\n")


def main() -> None:
    c = Conn(mssql=False)
    md = [f"# Oracle dates through the generated query\n\n{versions_line(c)}\n"]
    build(c)
    detect(c, md)
    if "--skip-cost" not in __import__("sys").argv:
        cost(md)
    (OUT / "dates.md").write_text("\n".join(md) + "\n")
    print((OUT / "dates.md").read_text())


if __name__ == "__main__":
    main()
