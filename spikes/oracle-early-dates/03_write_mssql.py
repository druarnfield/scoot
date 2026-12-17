"""Write what oracle_scanner read into SQL Server and record what is accepted.

Writes out/write.md. Stored values are read back as text produced by CONVERT
inside SQL Server (style 121), fetched through mssql_scan.
"""

from pathlib import Path

from common import MACROS, MS_SCHEMA, connect, table, versions

OUT = Path(__file__).parent / "out" / "write.md"
TARGET = f"{MS_SCHEMA}.early_dates_target"
CTAS = f"{MS_SCHEMA}.early_dates_ctas"
COLUMNS = ["d", "dt2", "dt", "sdt"]  # date, datetime2(6), datetime, smalldatetime


def short(exc: Exception) -> str:
    text = str(exc).splitlines()[0]
    if "outside SQL Server's range" in text:
        return "refused by the extension before sending"
    if "[242]" in text:
        return "refused by SQL Server (error 242, out of range)"
    return "refused: " + text[:120]


def main() -> None:
    con = connect()
    con.execute(MACROS)
    md: list[str] = [f"# Write probe\n\n{versions(con)}\n"]

    def q(sql: str, params: list | None = None) -> list[tuple]:
        return con.execute(sql, params or []).fetchall()

    def ms_exec(sql: str) -> None:
        con.execute("SELECT mssql_exec('ms', ?)", [sql]).fetchall()
        con.execute("SELECT mssql_invalidate_cache('ms')").fetchall()

    md.append("SQL Server: " + q("SELECT * FROM mssql_scan('ms', 'SELECT @@VERSION')")[0][0].splitlines()[0] + "\n")

    con.execute(
        """CREATE TEMP TABLE truth AS SELECT * FROM oracle_query('ora',
             'SELECT ID, TRIM(TO_CHAR(TS, ''SYYYY-MM-DD HH24:MI:SS.FF6'')) AS TS_ORA FROM EARLY_DATES')"""
    )
    # Stage first, as README 3.3 recommends, so every write below starts from the
    # values exactly as oracle_scanner delivered them.
    con.execute("CREATE TEMP TABLE got AS SELECT ID, LABEL, D, TS FROM o.EARLY_DATES")

    # ---- 1. the whole table in one statement -----------------------------------
    md.append("## Whole table, one statement\n")
    whole = []
    ms_exec(f"DROP TABLE IF EXISTS {CTAS}")
    for name, where in [
        ("every row", "TRUE"),
        ("rows that arrive on or after 0001-01-01", "TS >= TIMESTAMP '0001-01-01'"),
    ]:
        try:
            con.execute(f"CREATE OR REPLACE TABLE ms.{CTAS} AS SELECT ID, D, TS FROM got WHERE {where}")
            n = q(f"SELECT * FROM mssql_scan('ms', 'SELECT COUNT(*) FROM {CTAS}')")[0][0]
            whole.append((name, f"succeeded, {n} rows"))
        except Exception as exc:  # noqa: BLE001
            exists = q(f"SELECT * FROM mssql_scan('ms', 'SELECT COUNT(*) FROM sys.tables WHERE object_id = OBJECT_ID(''{CTAS}'')')")[0][0]
            left = "no table created"
            if exists:
                n = q(f"SELECT * FROM mssql_scan('ms', 'SELECT COUNT(*) FROM {CTAS}')")[0][0]
                left = f"a table with {n} rows is left behind"
            whole.append((name, f"failed, {left}: {str(exc).splitlines()[0]}"))
    md.append(table(["CREATE TABLE AS from the staged rows", "result"], whole))
    md.append("\nColumn types the successful CTAS created:\n")
    md.append(
        table(
            ["column", "type", "fractional digits"],
            q(
                f"""SELECT * FROM mssql_scan('ms', 'SELECT c.name AS col, t.name AS typ, c.scale FROM sys.columns c
                      JOIN sys.types t ON t.user_type_id = c.user_type_id
                      WHERE c.object_id = OBJECT_ID(''{CTAS}'') ORDER BY c.column_id')"""
            ),
        )
    )

    # ---- 2. value by value into a designed table -------------------------------
    ms_exec(
        f"""DROP TABLE IF EXISTS {TARGET};
            CREATE TABLE {TARGET} (
              id int NOT NULL, variant varchar(20) NOT NULL,
              d date NULL, dt2 datetime2(6) NULL, dt datetime NULL, sdt smalldatetime NULL)"""
    )
    variants = {
        "as read": "TS",
        "label recovered": "oracle_label_ts(TS)",
    }
    ids = [r[0] for r in q("SELECT ID FROM got ORDER BY ID")]
    outcome: dict[tuple[str, int, str], str] = {}
    for variant, expr in variants.items():
        for i in ids:
            if q(f"SELECT {expr} IS NULL FROM got WHERE ID = ?", [i])[0][0]:
                for col in COLUMNS:
                    outcome[(variant, i, col)] = "no value to send (macro returned NULL)"
                continue
            for col in COLUMNS:
                try:
                    con.execute(
                        f"INSERT INTO ms.{TARGET} (id, variant, {col}) SELECT ID, '{variant}', {expr} FROM got WHERE ID = ?",
                        [i],
                    )
                    outcome[(variant, i, col)] = "stored"
                except Exception as exc:  # noqa: BLE001
                    outcome[(variant, i, col)] = short(exc)
    stored = {
        (r[0], r[1]): r[2:]
        for r in q(
            f"""SELECT * FROM mssql_scan('ms', 'SELECT variant, id,
                  MAX(CONVERT(varchar(40), d, 121)), MAX(CONVERT(varchar(40), dt2, 121)),
                  MAX(CONVERT(varchar(40), dt, 121)), MAX(CONVERT(varchar(40), sdt, 121))
                FROM {TARGET} GROUP BY variant, id')"""
        )
    }
    info = {r[0]: r[1:] for r in q("SELECT g.ID, t.TS_ORA, g.TS::VARCHAR FROM got g JOIN truth t USING (ID)")}

    def cell(variant: str, i: int, col: str) -> str:
        state = outcome[(variant, i, col)]
        if state != "stored":
            return state
        return stored[(variant, i)][COLUMNS.index(col)]

    for variant, expr in variants.items():
        md.append(f"\n## Value by value into a designed table: {variant}\n")
        md.append(
            f"Each cell is one single-row `INSERT` of `{expr}` into a column of that type; "
            "the cell shows what SQL Server then holds.\n"
        )
        md.append(
            table(
                ["id", "Oracle TIMESTAMP says", "DuckDB reads", "date", "datetime2(6)", "datetime", "smalldatetime"],
                [(i, info[i][0], info[i][1], *(cell(variant, i, c) for c in COLUMNS)) for i in ids],
            )
        )

    # ---- 3. one bad value in a batch -------------------------------------------
    md.append("\n## One out-of-range value in a multi-row insert\n")
    batch = []
    for name, col, where in [
        ("datetime2(6), rows from Oracle 0001-01-01 on (ids 3-22)", "dt2", "ID BETWEEN 3 AND 22"),
        ("datetime, rows from Oracle 1500-03-01 on (ids 13-22)", "dt", "ID BETWEEN 13 AND 22"),
    ]:
        before = q(f"SELECT * FROM mssql_scan('ms', 'SELECT COUNT(*) FROM {TARGET}')")[0][0]
        try:
            con.execute(f"INSERT INTO ms.{TARGET} (id, variant, {col}) SELECT ID, 'batch', TS FROM got WHERE {where} ORDER BY ID DESC")
            result = "succeeded"
        except Exception as exc:  # noqa: BLE001
            result = short(exc)
        after = q(f"SELECT * FROM mssql_scan('ms', 'SELECT COUNT(*) FROM {TARGET}')")[0][0]
        batch.append((name, result, after - before))
    md.append(table(["batch (good rows sent first)", "result", "rows that landed"], batch))

    OUT.write_text("\n".join(md) + "\n")
    print(OUT.read_text())


if __name__ == "__main__":
    main()
