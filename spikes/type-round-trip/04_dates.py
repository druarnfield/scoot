"""The Oracle date relabel (ADR 0003): its cost at volume, and detecting the
values no SQL Server date type can hold. Writes out/dates.md.
"""

import statistics

from common import ORA, OUT, Conn, first_line, table, timed, versions_line

N = 2_000_000
REPEATS = 3

# Oracle's printed date for any DuckDB value read from Oracle, as text, including
# BC years (Oracle's -0001 is astronomical year -1; it has no year 0) and the twelve Julian-only 29 Februaries.
# Same arithmetic as oracle_label_date, without the final cast to DATE.
PRINT_MACRO = """
CREATE OR REPLACE MACRO oracle_printed_date(ts) AS (
  CASE WHEN ts >= TIMESTAMP '1582-10-15' THEN strftime(ts, '%Y-%m-%d') ELSE (
    SELECT CASE WHEN y > 0 THEN lpad(y::VARCHAR, 4, '0') ELSE '-' || lpad((-y)::VARCHAR, 4, '0') END
           || '-' || lpad(mo::VARCHAR, 2, '0') || '-' || lpad(((h % 153) // 5 + 1)::VARCHAR, 2, '0')
    FROM (SELECT h, mo, (e // 1461) - 4716 + (14 - mo) // 12 AS y
          FROM (SELECT e, h, ((h // 153 + 2) % 12) + 1 AS mo
                FROM (SELECT e, 5 * ((e % 1461) // 4) + 2 AS h
                      FROM (SELECT 4 * (CAST(julian(CAST(ts AS DATE)) AS BIGINT) + 1401) + 3 AS e))))
  ) END
);
"""
# A value scoot cannot load: the relabel has no Gregorian date for it.
UNLOADABLE = "(x IS NOT NULL AND oracle_label_date(x) IS NULL)"

PROBES = [
    "-4712-01-01", "-0001-12-31", "0001-01-01", "0001-01-02", "0100-02-28", "0100-02-29", "0100-03-01",
    "0200-02-29", "0300-02-29", "0400-02-29", "1000-02-29", "1500-02-29", "1582-10-04", "1582-10-15",
    "1600-02-29", "2020-02-29",
]


def build(c: Conn) -> None:
    for name, early in (("RT_DATES_MODERN", False), ("RT_DATES_EARLY", True)):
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


def cost(md: list[str]) -> None:
    md.append(f"## Cost of the relabel\n")
    md.append(
        f"Two Oracle tables of {N:,} rows, each with two `DATE` and two `TIMESTAMP(6)` columns. In `RT_DATES_MODERN` every "
        f"value is after 2000; in `RT_DATES_EARLY` one row in ten is before 1582-10-15. Each read is a "
        f"`CREATE TEMP TABLE AS` on a fresh DuckDB connection, best and median of {REPEATS}.\n\n"
        "- **bare**: the columns as read.\n"
        "- **macro**: `oracle_label_ts(x)` on all four columns.\n"
        "- **guarded**: `CASE WHEN x >= TIMESTAMP '1582-10-15' THEN x ELSE oracle_label_ts(x) END`.\n"
    )
    exprs = {
        "bare": "{c}",
        "macro": "oracle_label_ts({c})",
        "guarded": "CASE WHEN {c} >= TIMESTAMP '1582-10-15' THEN {c} ELSE oracle_label_ts({c}) END",
    }
    rows = []
    for tname in ("RT_DATES_MODERN", "RT_DATES_EARLY"):
        local = {}
        for how, e in exprs.items():
            sel = ", ".join(f"{e.format(c=c)} AS {c}" for c in ("D", "TS", "D2", "TS2"))
            times = []
            for _ in range(REPEATS):
                c = Conn(mssql=False)
                _, secs = timed(lambda: c.x(f"CREATE TEMP TABLE t AS SELECT ID, {sel} FROM o.{ORA}.{tname}"))
                times.append(secs)
            # The relabel alone, on data already in DuckDB.
            c = Conn(mssql=False)
            c.x(f"CREATE TEMP TABLE raw AS SELECT * FROM o.{ORA}.{tname}")
            ltimes = []
            for _ in range(REPEATS):
                _, secs = timed(lambda: c.x(f"CREATE OR REPLACE TEMP TABLE t AS SELECT ID, {sel} FROM raw"))
                ltimes.append(secs)
            local[how] = min(ltimes)
            rows.append((tname, how, f"{min(times):.2f}", f"{statistics.median(times):.2f}", f"{min(ltimes):.3f}",
                         f"{N * 4 / min(ltimes) / 1e6:.0f}"))
    md.append(table(["table", "expression", "read best s", "read median s", "on staged data, best s", "million values/s on staged data"], rows))


def detect(c: Conn, md: list[str]) -> None:
    c.x(PRINT_MACRO)
    md.append("\n## Detecting unloadable dates before writing\n")
    md.append(
        "Probe dates at 13:14:15 in a `DATE` and in a `TIMESTAMP WITH LOCAL TIME ZONE` column (session time zone `+00:00`). "
        f"A value is unloadable when `{UNLOADABLE}`: the relabel has no Gregorian date for it. "
        "`oracle_printed_date(x)` rebuilds the text Oracle prints from the value DuckDB holds; "
        "the last column checks it against `TO_CHAR(D, 'SYYYY-MM-DD')` from Oracle.\n"
    )
    truth = {r[0]: r[1:] for r in c.ora_scan(
        f"SELECT ID, TRIM(TO_CHAR(D, 'SYYYY-MM-DD')), TRIM(TO_CHAR(TL, 'SYYYY-MM-DD')) FROM {ORA}.RT_DATE_PROBES")}
    rows = []
    for i, d, tl, du, tu, dp, tp, dl, tll in c.q(
        f"""SELECT CAST(ID AS INT), CAST(D AS VARCHAR), CAST(timezone('UTC', TL) AS VARCHAR),
                   {UNLOADABLE.replace('x', 'D')}, {UNLOADABLE.replace('x', "timezone('UTC', TL)")},
                   oracle_printed_date(D), oracle_printed_date(timezone('UTC', TL)),
                   CAST(oracle_label_date(D) AS VARCHAR), CAST(oracle_label_date(timezone('UTC', TL)) AS VARCHAR)
            FROM o.{ORA}.RT_DATE_PROBES ORDER BY ID"""
    ):
        od, otl = truth[i]
        rows.append((od, d.split(" ")[0] if " (BC)" not in d else d.rsplit(" ", 1)[0], dl, "unloadable" if du else "loads",
                     dp, "yes" if dp == od else "NO",
                     otl, tl.rsplit(" ", 1)[0], tll, "unloadable" if tu else "loads", tp, "yes" if tp == otl else "NO"))
    md.append(table(["D: Oracle prints", "DuckDB reads", "relabelled", "verdict", "printed from DuckDB", "= Oracle",
                     "TL: Oracle prints", "DuckDB reads (UTC)", "relabelled", "verdict", "printed from DuckDB", "= Oracle"], rows))
    # Does reading TL as a plain TIMESTAMP (converted in Oracle) avoid the one-day slip?
    alt = c.q(
        f"""SELECT o.J, julian(CAST(x.T AS DATE))::BIGINT, oracle_printed_date(x.T), o.P
            FROM oracle_query('ora', 'SELECT ID, SYS_EXTRACT_UTC(TL) AS T FROM {ORA}.RT_DATE_PROBES') x
            JOIN oracle_query('ora', 'SELECT ID, TO_NUMBER(TO_CHAR(TL, ''J'')) AS J, TRIM(TO_CHAR(TL, ''SYYYY-MM-DD'')) AS P
                                      FROM {ORA}.RT_DATE_PROBES') o ON o.ID = x.ID
            WHERE o.P LIKE '%-02-29' ORDER BY x.ID"""
    )
    md.append(
        "\nThe same `TL` leap days read instead as `SYS_EXTRACT_UTC(TL)` through `oracle_query` (a plain `TIMESTAMP`, "
        "converted in Oracle):\n"
    )
    md.append(table(["Oracle day number", "DuckDB day number", "printed from DuckDB", "Oracle prints"], alt))
    md.append("\nThe failure report, as one query over a staged extract (columns `D` and `TL`):\n")
    report_sql = f"""SELECT col, count(*) AS rows_out_of_range, list(DISTINCT printed ORDER BY printed)[1:5] AS examples
        FROM (SELECT 'D' AS col, oracle_printed_date(D) AS printed FROM o.{ORA}.RT_DATE_PROBES WHERE {UNLOADABLE.replace('x', 'D')}
              UNION ALL
              SELECT 'TL', oracle_printed_date(timezone('UTC', TL)) FROM o.{ORA}.RT_DATE_PROBES WHERE {UNLOADABLE.replace('x', "timezone('UTC', TL)")})
        GROUP BY col ORDER BY col"""
    md.append("```sql\n" + "\n".join(l.rstrip() for l in report_sql.splitlines()) + "\n```\n")
    md.append(table(["column", "rows out of range", "up to five, as Oracle prints them"], c.q(report_sql)))

    # The relabelled TL values written to datetimeoffset(6).
    cm = Conn()
    cm.x(PRINT_MACRO)
    cm.ms_exec("DROP TABLE IF EXISTS scoot_spike.rt_date_probes")
    cm.ms_exec("CREATE TABLE scoot_spike.rt_date_probes (ID int, D datetime2(0), TL datetimeoffset(6))")
    try:
        cm.x(
            f"""INSERT INTO ms.scoot_spike.rt_date_probes
                SELECT CAST(ID AS INT), oracle_label_ts(D), timezone('UTC', oracle_label_ts(timezone('UTC', TL)))
                FROM o.{ORA}.RT_DATE_PROBES WHERE NOT {UNLOADABLE.replace('x', 'D')}"""
        )
        got = {r[0]: r[1:] for r in cm.ms_scan("SELECT ID, CONVERT(varchar(30), D, 121), CONVERT(varchar(40), TL, 121) FROM scoot_spike.rt_date_probes")}
        wrows = [(truth[i][0], *got[i]) for i in sorted(got)]
        md.append("\nThe probes whose `D` is loadable, relabelled and written to `datetime2(0)` and `datetimeoffset(6)`:\n")
        md.append(table(["Oracle prints", "SQL Server datetime2(0)", "SQL Server datetimeoffset(6)"], wrows))
    except Exception as exc:  # noqa: BLE001
        md.append(f"\nWriting the loadable probes failed: {first_line(exc)}\n")


def main() -> None:
    c = Conn(mssql=False)
    md = [f"# Oracle dates at volume\n\n{versions_line(c)}\n"]
    build(c)
    detect(c, md)
    if "--skip-cost" not in __import__("sys").argv:
        cost(md)
    (OUT / "dates.md").write_text("\n".join(md) + "\n")
    print((OUT / "dates.md").read_text())


if __name__ == "__main__":
    main()
