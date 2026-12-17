"""Read the probe tables through oracle_scanner and measure the shift.

Writes out/read.md. "Oracle says" is always text produced by TO_CHAR inside
Oracle and fetched through oracle_query, so no date conversion touches it.
"""

from pathlib import Path

from common import MACROS, connect, table, versions

OUT = Path(__file__).parent / "out" / "read.md"

def main() -> None:
    con = connect(mssql=False)
    con.execute(MACROS)
    md: list[str] = [f"# Read probe\n\n{versions(con)}\n"]

    def q(sql: str, params: list | None = None) -> list[tuple]:
        return con.execute(sql, params or []).fetchall()

    # ---- 1. hand-picked probes -------------------------------------------------
    con.execute(
        """CREATE TEMP TABLE truth AS SELECT * FROM oracle_query('ora',
             'SELECT ID, LABEL,
                     TRIM(TO_CHAR(D,  ''SYYYY-MM-DD HH24:MI:SS''))      AS D_ORA,
                     TRIM(TO_CHAR(TS, ''SYYYY-MM-DD HH24:MI:SS.FF6'')) AS TS_ORA,
                     TO_NUMBER(TO_CHAR(D, ''J''))                       AS JDN_ORA
              FROM EARLY_DATES')"""
    )
    con.execute("CREATE TEMP TABLE got AS SELECT ID, D, TS FROM o.EARLY_DATES")
    md.append("## Column types\n")
    md.append(table(["column", "DuckDB type"], q("SELECT column_name, column_type FROM (DESCRIBE o.EARLY_DATES)")))
    md.append("\n## Hand-picked values\n")
    md.append(
        "`JDN` is the Julian day number: Oracle's from `TO_CHAR(d, 'J')`, DuckDB's from "
        "`julian(d::DATE)`. `shift` is DuckDB's printed date minus Oracle's printed date, in days.\n"
    )
    md.append(
        table(
            ["id", "probe", "Oracle DATE says", "DuckDB reads", "Oracle JDN", "DuckDB JDN", "shift", "label recovered by macro"],
            q(
                """SELECT t.ID, t.LABEL, t.D_ORA, g.D::VARCHAR, t.JDN_ORA::BIGINT,
                          julian(g.D::DATE)::BIGINT,
                          CASE WHEN t.D_ORA NOT LIKE '-%' THEN g.D::DATE - TRY_CAST(left(t.D_ORA, 10) AS DATE) END,
                          oracle_label_ts(g.D)::VARCHAR
                   FROM truth t JOIN got g USING (ID) ORDER BY t.ID"""
            ),
        )
    )
    md.append(
        "\nNo shift is given for the BC rows (Oracle writes them with a signed year, where -0001 is "
        "2 BC) or for the Julian-only leap day; their day numbers still match. The macro is defined "
        "from Oracle 0001-01-01 onward and returns NULL before it.\n"
    )
    md.append("\n### TIMESTAMP(6) column\n")
    md.append(
        table(
            ["id", "Oracle TIMESTAMP says", "DuckDB reads", "same as the DATE column's shift"],
            q(
                """SELECT t.ID, t.TS_ORA, g.TS::VARCHAR, g.TS::DATE = g.D::DATE
                   FROM truth t JOIN got g USING (ID) ORDER BY t.ID"""
            ),
        )
    )

    # ---- 2. every day from 0001-01-01 to 1600-01-01 ----------------------------
    con.execute(
        """CREATE TEMP TABLE sweep AS
           SELECT s.N, s.D_ORA, e.D::DATE AS D_DUCK, s.JDN_ORA::BIGINT AS JDN_ORA
           FROM oracle_query('ora',
                  'SELECT N, TO_CHAR(D, ''YYYY-MM-DD'') AS D_ORA,
                          TO_NUMBER(TO_CHAR(D, ''J'')) AS JDN_ORA FROM EVERY_DAY') s
           JOIN o.EVERY_DAY e ON e.N = s.N"""
    )
    md.append("\n## Every day from Oracle 0001-01-01 to 1600-01-01\n")
    rows, jdn_ok = q("SELECT count(*), count(*) FILTER (julian(D_DUCK)::BIGINT = JDN_ORA) FROM sweep")[0]
    md.append(f"{rows:,} days read. Julian day number identical on {jdn_ok:,} of them.\n")
    md.append("Runs of consecutive days with the same shift (DuckDB's printed date minus Oracle's):\n")
    md.append(
        table(
            ["Oracle from", "Oracle to", "days", "shift in days", "DuckDB from", "DuckDB to"],
            q(
                """WITH s AS (SELECT *, D_DUCK - TRY_CAST(D_ORA AS DATE) AS shift FROM sweep),
                        g AS (SELECT *, N - row_number() OVER (PARTITION BY shift ORDER BY N) AS grp
                              FROM s WHERE shift IS NOT NULL)
                   SELECT min(D_ORA), max(D_ORA), count(*), shift, min(D_DUCK)::VARCHAR, max(D_DUCK)::VARCHAR
                   FROM g GROUP BY shift, grp ORDER BY min(N)"""
            ),
        )
    )
    md.append(
        "\nOracle dates with no Gregorian counterpart (the shift cannot be stated as a number "
        "because DuckDB has no such date):\n"
    )
    md.append(
        table(
            ["Oracle says", "DuckDB reads"],
            q("SELECT D_ORA, D_DUCK::VARCHAR FROM sweep WHERE TRY_CAST(D_ORA AS DATE) IS NULL ORDER BY N"),
        )
    )
    md.append("\nDistribution of the shift:\n")
    md.append(
        table(
            ["shift in days", "days"],
            q(
                """SELECT coalesce((D_DUCK - TRY_CAST(D_ORA AS DATE))::VARCHAR, 'no Gregorian counterpart'), count(*)
                   FROM sweep GROUP BY ALL ORDER BY min(N)"""
            ),
        )
    )
    ok, total, unrep = q(
        """SELECT count(*) FILTER (oracle_label_date(D_DUCK::TIMESTAMP) = TRY_CAST(D_ORA AS DATE)),
                  count(*),
                  count(*) FILTER (oracle_label_date(D_DUCK::TIMESTAMP) IS NULL)
           FROM sweep"""
    )[0]
    md.append(
        f"\nThe `oracle_label_date` macro (in `common.py`) recovers Oracle's printed date on {ok:,} of "
        f"{total:,} days and returns NULL on {unrep:,}.\n"
    )

    # ---- 3. can a cast in the Oracle query avoid it? ---------------------------
    md.append("\n## Does anything in the query sent to Oracle avoid it?\n")
    md.append("One value, Oracle `1000-01-01 00:00:00` (id 12), read each way:\n")
    attempts = [
        ("attached table", "SELECT D FROM o.EARLY_DATES WHERE ID = 12"),
        ("oracle_query, bare column", "SELECT * FROM oracle_query('ora', 'SELECT D FROM EARLY_DATES WHERE ID = 12')"),
        ("oracle_query, CAST(D AS TIMESTAMP)", "SELECT * FROM oracle_query('ora', 'SELECT CAST(D AS TIMESTAMP) X FROM EARLY_DATES WHERE ID = 12')"),
        ("oracle_query, CAST(D AS TIMESTAMP WITH TIME ZONE)", "SELECT * FROM oracle_query('ora', 'SELECT CAST(D AS TIMESTAMP WITH TIME ZONE) X FROM EARLY_DATES WHERE ID = 12')"),
        ("oracle_query, TRUNC(D)", "SELECT * FROM oracle_query('ora', 'SELECT TRUNC(D) X FROM EARLY_DATES WHERE ID = 12')"),
        ("oracle_query, TO_CHAR(D, 'YYYY-MM-DD HH24:MI:SS')", "SELECT * FROM oracle_query('ora', 'SELECT TO_CHAR(D, ''YYYY-MM-DD HH24:MI:SS'') X FROM EARLY_DATES WHERE ID = 12')"),
        ("the same, cast to TIMESTAMP in DuckDB", "SELECT X::TIMESTAMP FROM oracle_query('ora', 'SELECT TO_CHAR(D, ''YYYY-MM-DD HH24:MI:SS'') X FROM EARLY_DATES WHERE ID = 12')"),
        ("oracle_query, TO_CHAR(D, 'J') (day number)", "SELECT * FROM oracle_query('ora', 'SELECT TO_CHAR(D, ''J'') X FROM EARLY_DATES WHERE ID = 12')"),
        ("attached table, then oracle_label_ts(D) in DuckDB", "SELECT oracle_label_ts(D) FROM o.EARLY_DATES WHERE ID = 12"),
    ]
    res = []
    for name, sql in attempts:
        try:
            r = con.execute(f"SELECT typeof(c), c::VARCHAR FROM ({sql}) t(c)").fetchone()
            res.append((name, r[0], r[1]))
        except Exception as exc:  # noqa: BLE001
            res.append((name, "error", str(exc).splitlines()[0]))
    md.append(table(["how it was read", "DuckDB type", "value"], res))
    md.append("\nSettings the extension exposes (none concerns dates or calendars):\n")
    md.append(table(["setting", "default"], q("SELECT name, value FROM duckdb_settings() WHERE name LIKE 'oracle%' ORDER BY 1")))

    # ---- 4. filters ------------------------------------------------------------
    md.append("\n## Filters on an attached table\n")
    md.append(
        "Oracle row id 12 prints as `1000-01-01` in Oracle and reads as `1000-01-06` in DuckDB. "
        "Which literal finds it?\n"
    )
    frows = []
    for push in ("true", "false"):
        con.execute(f"SET oracle_filter_pushdown = {push}")
        for lit in ("1000-01-01", "1000-01-06"):
            n = q(f"SELECT count(*) FROM o.EARLY_DATES WHERE D = TIMESTAMP '{lit} 00:00:00'")[0][0]
            frows.append((push, f"D = TIMESTAMP '{lit} 00:00:00'", n))
        n = q("SELECT count(*) FROM o.EARLY_DATES WHERE D < TIMESTAMP '0001-01-01 00:00:00'")[0][0]
        frows.append((push, "D < TIMESTAMP '0001-01-01 00:00:00'", n))
    con.execute("SET oracle_filter_pushdown = true")
    md.append(table(["oracle_filter_pushdown", "DuckDB predicate", "rows found"], frows))
    md.append(
        "\nWhat Oracle was sent for `D = TIMESTAMP '1000-01-06 00:00:00'` with pushdown on "
        "(from `EXPLAIN ANALYZE`):\n\n```"
    )
    plan = q("EXPLAIN ANALYZE SELECT ID FROM o.EARLY_DATES WHERE D = TIMESTAMP '1000-01-06 00:00:00'")
    text = "\n".join(r[1] for r in plan).splitlines()
    md.append("\n".join(line.strip("│ ").rstrip() for line in text if "Oracle SQL" in line or "SELECT " in line))
    md.append("```\n")
    md.append("MIN and MAX pushed to Oracle:\n")
    md.append(table(["min(D)", "max(D)"], q("SELECT min(D)::VARCHAR, max(D)::VARCHAR FROM o.EARLY_DATES WHERE ID BETWEEN 3 AND 13")))

    OUT.write_text("\n".join(md) + "\n")
    print(OUT.read_text())


if __name__ == "__main__":
    main()
