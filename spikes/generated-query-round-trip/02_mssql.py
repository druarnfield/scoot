"""SQL Server types, read through the SELECT scoot generates (ADR 0008).

The probe table is read twice in the same run: through the attached catalog, as
spikes/type-round-trip did, and through `mssql_scan` with a SELECT naming every
column. Both are staged, loaded on all three write paths and compared with the
source. Writes out/mssql.md.

Source and targets are on the same server, so both sides of the comparison are
rendered there: strings as the SHA-256 of their UTF-16 text (so a code-page
change shows), everything else as the hex of its own binary form.
"""

from common import MS, OUT, Conn, first_line, lit, short, table, versions_line
from roundtrip import Column, diff_forms, report, run_paths

SRC = f"{MS}.rt_ms_src"

# (name, SQL Server type, values as T-SQL literals; row i+1 gets values[i]; row 6 all NULL)
COLUMNS = [
    ("c_bit", "bit", ["0", "1"]),
    ("c_tinyint", "tinyint", ["0", "255"]),
    ("c_smallint", "smallint", ["-32768", "32767"]),
    ("c_int", "int", ["-2147483648", "2147483647"]),
    ("c_bigint", "bigint", ["-9223372036854775808", "9223372036854775807"]),
    ("c_dec38", "decimal(38,0)", ["-99999999999999999999999999999999999999", "99999999999999999999999999999999999999"]),
    ("c_dec38_38", "decimal(38,38)", ["0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"]),
    ("c_num18_4", "numeric(18,4)", ["-99999999999999.9999", "0.0001"]),
    ("c_money", "money", ["-922337203685477.5808", "922337203685477.5807", "0.0001"]),
    ("c_smallmoney", "smallmoney", ["-214748.3648", "214748.3647"]),
    ("c_real", "real", ["CAST(3.4028235E38 AS real)", "CAST(1.17549435E-38 AS real)", "CAST(1.1 AS real)", "CAST(-1.5 AS real)"]),
    ("c_float", "float", ["1.7976931348623157E308", "2.2250738585072014E-308", "0.1", "-1.0E-300"]),
    ("c_date", "date", ["'0001-01-01'", "'9999-12-31'", "'1582-10-04'"]),
    ("c_time7", "time(7)", ["'23:59:59.9999999'", "'00:00:00'", "'12:34:56.1234567'"]),
    ("c_time0", "time(0)", ["'23:59:59'"]),
    ("c_datetime", "datetime", ["'1753-01-01 00:00:00'", "'9999-12-31 23:59:59.997'", "'2020-01-01 00:00:00.003'", "'2020-01-01 00:00:00.007'"]),
    ("c_smalldatetime", "smalldatetime", ["'1900-01-01 00:00'", "'2079-06-06 23:59'"]),
    ("c_dt2_7", "datetime2(7)", ["'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.9999999'", "'2020-01-01 00:00:00.0000001'", "'2020-01-01 00:00:00.1234567'"]),
    ("c_dt2_0", "datetime2(0)", ["'0001-01-01 00:00:00'", "'9999-12-31 23:59:59'"]),
    ("c_dt2_3", "datetime2(3)", ["'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.999'"]),
    ("c_dt2_6", "datetime2(6)", ["'0001-01-01 00:00:00'", "'9999-12-31 23:59:59.999999'"]),
    ("c_dto", "datetimeoffset(7)", ["'2020-01-01 12:00:00.1234567 +05:30'", "'9999-12-31 23:59:59.9999999 +00:00'", "'0001-01-01 00:00:00 +00:00'", "'2020-06-15 08:00:00 -08:00'"]),
    ("c_char", "char(10)", ["'a'", "'café'", "'abcdefghij'"]),
    ("c_varchar", "varchar(10)", ["'café €'", "'abcdefghij'", "' sp '"]),
    ("c_varchar_gr", "varchar(10) COLLATE Greek_CI_AS", ["N'Ωμέγα'", "'abc'"]),
    ("c_varchar_utf8", "varchar(10) COLLATE Latin1_General_100_CI_AS_SC_UTF8", ["N'é€'", "N'😀'"]),
    ("c_varchar_max", "varchar(max)", ["REPLICATE(CAST('café ' AS varchar(max)), 4000)", "'x'"]),
    ("c_nchar", "nchar(10)", ["N'Ω'", "N'Ωé€😀'"]),
    ("c_nvarchar", "nvarchar(10)", ["N'Ωé€😀'", "N'abcdefghij'"]),
    ("c_nvarchar_max", "nvarchar(max)", ["REPLICATE(CAST(N'Ωé€😀 ' AS nvarchar(max)), 4000)", "N''"]),
    ("c_text", "text", ["'café text'", "REPLICATE(CAST('t' AS varchar(max)), 9000)"]),
    ("c_ntext", "ntext", ["N'Ω ntext 😀'"]),
    ("c_image", "image", ["0xDEADBEEF", "CAST(REPLICATE(CAST(0xAB AS varbinary(max)), 9000) AS varbinary(max))"]),
    ("c_xml", "xml", ["N'<a x=\"1\">é &amp; €</a>'", "N'<r><b/>  <c>1</c></r>'"]),
    ("c_binary", "binary(8)", ["0x0001", "0xFFFFFFFFFFFFFFFF"]),
    ("c_varbinary", "varbinary(16)", ["0x00112233445566778899AABBCCDDEEFF", "0x", "0x00"]),
    ("c_varbinary_max", "varbinary(max)", ["CAST(REPLICATE(CAST(0x0102 AS varbinary(max)), 20000) AS varbinary(max))"]),
    ("c_guid", "uniqueidentifier", ["'6F9619FF-8B86-D011-B42D-00C04FC964FF'", "'00000000-0000-0000-0000-000000000000'"]),
    ("c_rowversion", "rowversion", []),
]
ROWS = 6
STRINGS = ("char", "varchar", "text", "nchar", "nvarchar", "ntext", "xml")
REFUSED = [("sql_variant", "CAST(1 AS sql_variant)"), ("hierarchyid", "hierarchyid::GetRoot()"),
           ("geography", "geography::Point(1, 2, 4326)"), ("geometry", "geometry::Point(1, 2, 0)")]


def canon(expr: str, base: str) -> str:
    if base in STRINGS:
        inner = f"CAST({expr} AS varchar(max))" if base == "text" else expr
        return f"CONVERT(varchar(64), HASHBYTES('SHA2_256', CONVERT(varbinary(max), CAST({inner} AS nvarchar(max)))), 2)"
    return f"CONVERT(varchar(max), CAST({expr} AS varbinary(max)), 2)"


def type_text(name: str, max_length: int, precision: int, scale: int) -> str:
    if name in ("varchar", "char", "varbinary", "binary"):
        return f"{name}({'max' if max_length == -1 else max_length})"
    if name in ("nvarchar", "nchar"):
        return f"{name}({'max' if max_length == -1 else max_length // 2})"
    if name in ("decimal", "numeric"):
        return f"{name}({precision},{scale})"
    if name in ("datetime2", "time", "datetimeoffset"):
        return f"{name}({scale})"
    return name


def target_type(src: str) -> str:
    """The mapping decided in 'Type mapping and target DDL rules'."""
    return {"text": "varchar(max)", "ntext": "nvarchar(max)", "image": "varbinary(max)", "xml": "nvarchar(max)",
            "timestamp": "binary(8)", "rowversion": "binary(8)"}.get(src, src)


def main() -> None:
    c = Conn(oracle=False)
    md = [f"# SQL Server types\n\n{versions_line(c)}\n"]
    db = c.ms_scan("SELECT DB_NAME(), CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128))")[0]
    md.append(f"Database default collation: `{db[1]}`.\n")

    c.ms_exec(f"DROP TABLE IF EXISTS {SRC}")
    c.ms_exec(f"CREATE TABLE {SRC} (ID int NOT NULL, " + ", ".join(f"[{n}] {t} NULL" for n, t, _ in COLUMNS) + ")")
    names = [n for n, _, _ in COLUMNS if n != "c_rowversion"]
    for i in range(1, ROWS + 1):
        vals = [(vs[i - 1] if i - 1 < len(vs) else "NULL") for n, _, vs in COLUMNS if n != "c_rowversion"]
        c.ms_exec(f"INSERT INTO {SRC} (ID, {', '.join(f'[{n}]' for n in names)}) VALUES ({i}, {', '.join(vals)})")
    md.append("## Probe values\n")
    md.append(table(["column", "source type", "rows 1 to 5 (row 6 is all NULL except rowversion)"],
                    [(n, t, "; ".join(short(v, 50) for v in vs) or "set by the server") for n, t, vs in COLUMNS]))

    # ---- metadata and the two read forms ---------------------------------------------
    syscols = c.ms_scan(
        f"""SELECT c.name AS col, t.name AS typ, c.max_length, c.precision, c.scale, c.collation_name
            FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
            WHERE c.object_id = OBJECT_ID('{SRC}') AND c.name <> 'ID' ORDER BY c.column_id"""
    )
    # ---- the decided form: every column as it is ------------------------------------
    asis = "SELECT [ID], " + ", ".join(f"[{r[0]}]" for r in syscols) + f" FROM [{MS}].[rt_ms_src]"
    md.append("\n## Every column as it is\n")
    md.append("The decided form is a SELECT naming every column, each as it is, through `mssql_scan`. Staging it:\n")
    try:
        c.x(f"CREATE OR REPLACE TEMP TABLE stage_asis AS SELECT * FROM mssql_scan('ms', {lit(asis)})")
        md.append("It staged without error.\n")
    except Exception as exc:  # noqa: BLE001
        md.append(f"**It fails:** `{first_line(exc)}`\n")
    md.append(
        "Each non-Unicode string column on its own, as it is. `staged` is a `CREATE TEMP TABLE AS` in DuckDB. "
        "`written straight through` is `INSERT INTO` a SQL Server table of the column's own type and collation, selecting "
        "from `mssql_scan` with no staging, then compared with the source row by row (hash of the UTF-16 text).\n")
    arows = []
    for name, tname, ml, prec, scale, coll in syscols:
        if tname not in ("char", "varchar", "text"):
            continue
        one = f"SELECT [ID], [{name}] AS v FROM [{MS}].[rt_ms_src]"
        try:
            c.x(f"CREATE OR REPLACE TEMP TABLE one AS SELECT * FROM mssql_scan('ms', {lit(one)})")
            staged = "ok"
        except Exception as exc:  # noqa: BLE001
            staged = "error: " + first_line(exc, 70)
        t = f"{MS}.rt_ms_asis"
        c.ms_exec(f"DROP TABLE IF EXISTS {t}")
        ttype = target_type(type_text(tname, ml, prec, scale))
        c.ms_exec(f"CREATE TABLE {t} (ID int NOT NULL, v {ttype} COLLATE {coll} NULL)")
        try:
            c.x(f"INSERT INTO ms.{t} SELECT * FROM mssql_scan('ms', {lit(one)})")
            cmp = c.ms_scan(
                f"""SELECT s.ID, CONVERT(nvarchar(30), CAST(s.[{name}] AS varchar(max))), CONVERT(nvarchar(30), CAST(t.v AS varchar(max))) FROM {SRC} s JOIN {t} t ON t.ID = s.ID
                    WHERE {canon(f's.[{name}]', tname)} <> {canon('t.v', 'varchar')} ORDER BY s.ID""")
            through = "exact" if not cmp else "**loads, wrong text:** " + "; ".join(f"row {i} `{a}` → `{b}`" for i, a, b in cmp)
        except Exception as exc:  # noqa: BLE001
            through = "error: " + first_line(exc, 110)
        arows.append((name, type_text(tname, ml, prec, scale), coll, staged, through))
        c.ms_exec(f"DROP TABLE IF EXISTS {t}")
    md.append(table(["column", "type", "collation", "staged", "written straight through"], arows))

    # A code-page value whose bytes happen to be valid UTF-8 raises no error.
    t = f"{MS}.rt_ms_cp"
    c.ms_exec(f"DROP TABLE IF EXISTS {t}")
    c.ms_exec(f"DROP TABLE IF EXISTS {t}_out")
    c.ms_exec(f"CREATE TABLE {t} (ID int NOT NULL, v varchar(20) COLLATE SQL_Latin1_General_CP1_CI_AS NULL)")
    c.ms_exec(f"CREATE TABLE {t}_out (ID int NOT NULL, how varchar(10) NOT NULL, v nvarchar(20) NULL)")
    for i, v in enumerate(["N'Ã©'", "N'â‚¬ 5'", "N'plain'"], start=1):
        c.ms_exec(f"INSERT INTO {t} VALUES ({i}, {v})")
    srows = []
    for how, tag, q in [("as it is", "asis", f"SELECT ID, 'asis' AS how, v FROM {t}"),
                        ("`CAST(v AS nvarchar(20))`", "cast", f"SELECT ID, 'cast' AS how, CAST(v AS nvarchar(20)) AS v FROM {t}")]:
        try:
            c.x(f"CREATE OR REPLACE TEMP TABLE cp AS SELECT * FROM mssql_scan('ms', {lit(q)})")
            c.x(f"INSERT INTO ms.{t}_out SELECT * FROM cp")
            res = "; ".join(f"row {i}: `{a}` → `{b}`" + ("" if a == b else " **wrong**") for i, a, b in c.ms_scan(
                f"SELECT s.ID, CAST(s.v AS nvarchar(20)), o.v FROM {t} s JOIN {t}_out o ON o.ID = s.ID AND o.how = '{tag}' ORDER BY s.ID"))
        except Exception as exc:  # noqa: BLE001
            res = "error: " + first_line(exc, 110)
        srows.append((how, res))
    md.append(
        "\nThe error above comes from DuckDB finding bytes that are not UTF-8. A code-page value whose bytes are "
        "also valid UTF-8 raises nothing. Three `varchar(20)` values in a CP1252 column, staged and written to `nvarchar(20)`:\n")
    md.append(table(["read", "source → target"], srows))
    c.ms_exec(f"DROP TABLE IF EXISTS {t}")
    c.ms_exec(f"DROP TABLE IF EXISTS {t}_out")

    # ---- the form used for the rest of this run: non-Unicode strings cast to Unicode on the server
    def read_expr(name: str, tname: str, ml: int) -> str:
        if tname == "char":
            return f"CAST([{name}] AS nchar({ml}))" if ml <= 4000 else f"CAST([{name}] AS nvarchar(max))"
        if tname == "varchar":
            return f"CAST([{name}] AS nvarchar({ml}))" if 0 < ml <= 4000 else f"CAST([{name}] AS nvarchar(max))"
        if tname == "text":
            return f"CAST([{name}] AS nvarchar(max))"
        return f"[{name}]"

    exprs = [read_expr(r[0], r[1], r[2]) for r in syscols]
    sql = "SELECT [ID], " + ", ".join(e if e == f"[{r[0]}]" else f"{e} AS [{r[0]}]" for e, r in zip(exprs, syscols)) + f" FROM [{MS}].[rt_ms_src]"
    md.append("\n## The generated SELECT used below\n")
    md.append("The same SELECT with every `char`, `varchar` and `text` column cast to its Unicode counterpart on the server:\n")
    md.append("```sql\n" + sql.replace(", ", ",\n       ").replace(" FROM ", "\nFROM ") + "\n```\n")
    c.x(f"CREATE OR REPLACE TEMP TABLE stage_q AS SELECT * FROM mssql_scan('ms', {lit(sql)})")
    c.x(f"CREATE OR REPLACE TEMP TABLE stage_c AS SELECT * FROM ms.{SRC}")
    duck_q = dict(c.q("SELECT column_name, column_type FROM (DESCRIBE stage_q)"))
    duck_c = dict(c.q(f"SELECT column_name, column_type FROM (DESCRIBE ms.{SRC})"))
    cols, rows = [], []
    base_of = {}
    for name, tname, ml, prec, scale, coll in syscols:
        src = type_text(tname, ml, prec, scale)
        tgt = target_type(src if tname != "timestamp" else "timestamp")
        base_of[name] = tname
        note = "refused since 'What a SQL Server datetimeoffset lands as'; kept for comparison" if tname == "datetimeoffset" else ""
        cols.append(Column(name, tgt, "hex" if tname not in STRINGS else "utf16-sha", note))
        rows.append((name, src, coll, duck_c.get(name), duck_q.get(name), tgt))
    md.append("## Metadata and derived target\n")
    md.append(table(["column", "sys.columns", "collation", "DuckDB type, catalog", "DuckDB type, generated query", "target"], rows))

    def text_of(stage: str) -> dict:
        out = {}
        for row in c.q(f"SELECT ID, {', '.join(f'CAST(\"{col.name}\" AS VARCHAR)' for col in cols)} FROM {stage}"):
            for col, v in zip(cols, row[1:]):
                out[(row[0], col.name)] = v
        return out

    text_q, text_c = text_of("stage_q"), text_of("stage_c")
    diffs = [(col.name, i, short(text_c[(i, col.name)], 60), short(text_q[(i, col.name)], 60))
             for col in cols for i in range(1, ROWS + 1) if text_c[(i, col.name)] != text_q[(i, col.name)]]
    md.append("\n## Staged values that differ between the two forms\n")
    md.append("Every staged cell cast to text in DuckDB, catalog read against generated query.\n")
    md.append(table(["column", "row", "staged from catalog", "staged from generated query"], diffs) if diffs
              else "None: every staged cell is the same text.")

    # ---- round trip ---------------------------------------------------------------
    truth = {}
    sel = ", ".join(f"{canon(f'[{col.name}]', base_of[col.name])} AS [{col.name}]" for col in cols)
    for row in c.ms_scan(f"SELECT ID, {sel} FROM {SRC}"):
        for col, v in zip(cols, row[1:]):
            truth[(row[0], col.name)] = v
    # The target side is rendered from the target's own type.
    tbase = {col.name: (col.target.split("(")[0] if col.target.split("(")[0] in STRINGS else "binary") for col in cols}
    ms_expr = lambda col: canon(f"[{col.name}]", tbase[col.name])  # noqa: E731
    res_q = run_paths(c, "rt_ms_q", cols, truth, ms_expr, stage="stage_q")
    md.append("\n## Round trip through the generated query\n")
    md.extend(report(res_q, cols, text_q))
    res_c = run_paths(c, "rt_ms_c", cols, truth, ms_expr, stage="stage_c")
    md.append("\n## Round trip through the catalog, same run\n")
    md.append(table(["path", "outcome", "rows in target", "columns with a mismatch"],
                    [(r.path, r.outcome, r.rows, ", ".join(sorted(r.mismatches)) or "none") for r in res_c]))
    md.append("\n## Cells that land differently\n")
    md.extend(diff_forms(res_c, res_q))

    # ---- the same load with one column left out at a time, when a path fails -------------
    failed = [r.path for r in res_q if r.outcome != "loaded"]
    if failed:
        md.append("\n## Which column fails a load\n")
        md.append("For each path that failed, the load repeated once per column with that column left out.\n")
        frows = []
        for path in failed:
            for col in cols:
                rest = [x for x in cols if x is not col]
                r = run_paths(c, "rt_ms_drop", rest, truth, ms_expr, paths=(path,), stage="stage_q")[0]
                if r.outcome == "loaded":
                    frows.append((path, col.name, col.target, f"loads without it ({r.rows} rows)"))
        md.append(table(["path", "column left out", "its target type", "result"], frows) if frows
                  else "No single column, left out, makes the load succeed.")
        c.ms_exec(f"DROP TABLE IF EXISTS {MS}.rt_ms_drop_stmt, {MS}.rt_ms_drop_bulk, {MS}.rt_ms_drop_bcp")

    # ---- the same round trip with datetime2(6) targets ------------------------------------
    if failed:
        seven = [col.name for col in cols if col.target == "datetime2(7)"]
        cols6 = [Column(col.name, "datetime2(6)", "ts", "compared as `CONVERT(varchar(40), x, 121)` text") if col.name in seven else col for col in cols]
        truth6 = dict(truth)
        for name in seven:
            for i, v in c.ms_scan(f"SELECT ID, CONVERT(varchar(40), [{name}], 121) FROM {SRC}"):
                truth6[(i, name)] = v
        expr6 = lambda col: f"CONVERT(varchar(40), [{col.name}], 121)" if col.name in seven else ms_expr(col)  # noqa: E731
        res_6 = run_paths(c, "rt_ms_q6", cols6, truth6, expr6, stage="stage_q")
        md.append("\n## Again, with `datetime2(6)` in place of `datetime2(7)`\n")
        md.append("Same staged rows; only the declared precision of the `datetime2(7)` target columns changes.\n")
        md.extend(report(res_6, cols6, text_q))

    # ---- microsecond timestamps into 7-digit columns ------------------------------------
    md.append("\n## Writing a microsecond timestamp into a 7-digit column\n")
    md.append(
        "Through `mssql_scan`, `datetime2(7)` arrives as a DuckDB `TIMESTAMP` (microseconds) with its full range. "
        "Each value below is written from DuckDB, as the DuckDB type shown, into a one-column table of the target type. "
        "`stmt` is an `INSERT` of one row, `bulk` an `INSERT` of 1,500 copies, `bcp` a `COPY` of 1,500 copies.\n")
    cases = [
        ("TIMESTAMP '0001-01-01 00:00:00'", ["datetime2(7)", "datetime2(6)", "datetime2(0)"]),
        ("TIMESTAMP '9999-12-31 23:59:59.999999'", ["datetime2(7)", "datetime2(6)"]),
        ("TIMESTAMP '1677-09-21 00:00:00'", ["datetime2(7)"]),
        ("TIMESTAMP '2262-04-12 00:00:00'", ["datetime2(7)"]),
        ("TIMESTAMP '2020-01-01 00:00:00.123456'", ["datetime2(7)"]),
        ("'0001-01-01 00:00:00'::VARCHAR", ["datetime2(7)"]),
        ("TIMESTAMPTZ '0001-01-01 00:00:00+00'", ["datetimeoffset(7)", "datetimeoffset(6)"]),
        ("TIMESTAMPTZ '9999-12-31 23:59:59.999999+00'", ["datetimeoffset(7)", "datetimeoffset(6)"]),
        ("TIME '23:59:59.999999'", ["time(7)"]),
    ]
    prow = []
    t = f"{MS}.rt_ms_ts7"
    for expr, targets in cases:
        for tgt in targets:
            cells = []
            for path in ("stmt", "bulk", "bcp"):
                c.ms_exec(f"DROP TABLE IF EXISTS {t}")
                c.ms_exec(f"CREATE TABLE {t} (v {tgt} NULL)")
                n = 1 if path == "stmt" else 1500
                src = f"SELECT {expr} AS v FROM range({n})"
                try:
                    c.x(f"COPY ({src}) TO 'ms.{t}' (FORMAT 'bcp', CREATE_TABLE false)" if path == "bcp" else f"INSERT INTO ms.{t} {src}")
                    got = c.ms_scan(f"SELECT COUNT_BIG(*), MIN(CONVERT(varchar(40), v, 121)), MAX(CONVERT(varchar(40), v, 121)) FROM {t}")[0]
                    cells.append(f"{got[1]}" if got[1] == got[2] and got[0] == n else f"{got[0]} rows, {got[1]} to {got[2]}")
                except Exception as exc:  # noqa: BLE001
                    cells.append("error: " + first_line(exc, 90))
            prow.append((f"`{expr}`", tgt, *cells))
    c.ms_exec(f"DROP TABLE IF EXISTS {t}")
    md.append(table(["DuckDB value", "target column", "stmt", "bulk", "bcp"], prow))

    # ---- carrying the source collation ---------------------------------------------
    coll = {r[0]: r[5] for r in syscols}
    narrow = [col for col in cols if base_of[col.name] in ("char", "varchar", "text")]
    ccols = [Column(col.name, f"{col.target} COLLATE {coll[col.name]}", col.kind) for col in narrow]
    cres = run_paths(c, "rt_ms_coll", ccols, truth, lambda col: canon(f"[{col.name}]", "varchar"), stage="stage_q")
    md.append("\n## The non-Unicode string columns again, with the source collation carried\n")
    md.append("Same probe rows, read through the generated query; each target column declared `COLLATE <the source column's collation>`.\n")
    md.extend(report(cres, ccols, text_q))

    (OUT / "mssql.md").write_text("\n".join(md) + "\n")
    print((OUT / "mssql.md").read_text())


if __name__ == "__main__":
    main()
