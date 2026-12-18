"""SQL Server types: read sys.columns and sp_describe_first_result_set, derive the
target, round-trip edge values. Writes out/mssql.md.

Source and targets are on the same server, so both sides of the comparison are
rendered there: strings as the SHA-256 of their UTF-16 text (so a code-page
change shows), everything else as the hex of its own binary form.
"""

from common import MS, OUT, Conn, first_line, short, table, versions_line
from roundtrip import Column, report, run_paths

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

    # ---- metadata, two ways -----------------------------------------------------
    syscols = c.ms_scan(
        f"""SELECT c.name AS col, t.name AS typ, c.max_length, c.precision, c.scale, c.collation_name
            FROM sys.columns c JOIN sys.types t ON t.user_type_id = c.user_type_id
            WHERE c.object_id = OBJECT_ID('{SRC}') AND c.name <> 'ID' ORDER BY c.column_id"""
    )
    describe = {
        r[0]: r[1:]
        for r in c.q(
            f"""SELECT name, system_type_name, collation_name FROM mssql_scan('ms',
                'EXEC sp_describe_first_result_set N''SELECT * FROM {SRC}''')"""
        )
    }
    duck = dict(c.q(f"SELECT column_name, column_type FROM (DESCRIBE ms.{SRC})"))
    cols, rows = [], []
    base_of = {}
    for name, tname, ml, prec, scale, coll in syscols:
        src = type_text(tname, ml, prec, scale)
        tgt = target_type(src if tname != "timestamp" else "timestamp")
        base_of[name] = tname
        cols.append(Column(name, tgt, "hex" if tname not in STRINGS else "utf16-sha"))
        d = describe.get(name, (None, None))
        rows.append((name, src, coll, d[0], d[1], duck.get(name), tgt))
    md.append("\n## Metadata and derived target\n")
    md.append(
        "`sys.columns` type text is built from `sys.types.name`, `max_length`, `precision` and `scale`. "
        "`sp_describe_first_result_set` was run through `mssql_scan` for `SELECT * FROM` the table. "
        "The target is the decided mapping applied to the `sys.columns` type, with no collation.\n"
    )
    md.append(table(["column", "sys.columns", "collation", "sp_describe type", "sp_describe collation", "DuckDB reads", "target"], rows))

    q = "SELECT c_int + 1 AS expr_int, CAST(c_varchar AS nvarchar(3)) AS expr_nv, c_dec38_38 * 2 AS expr_dec, SYSDATETIMEOFFSET() AS expr_dto, NULL AS expr_null"
    qrows = c.q(f"""SELECT name, system_type_name, is_nullable FROM mssql_scan('ms',
                    'EXEC sp_describe_first_result_set N''{q} FROM {SRC}''')""")
    md.append("\nA query with computed columns, described the same way:\n")
    md.append(f"`{q} FROM {SRC}`\n")
    md.append(table(["column", "system_type_name", "is_nullable"], qrows))

    # ---- round trip ---------------------------------------------------------------
    c.x(f"CREATE OR REPLACE TEMP TABLE stage AS SELECT * FROM ms.{SRC}")
    stage_text = {}
    for row in c.q(f"SELECT ID, {', '.join(f'CAST(\"{col.name}\" AS VARCHAR)' for col in cols)} FROM stage"):
        for col, v in zip(cols, row[1:]):
            stage_text[(row[0], col.name)] = v
    truth = {}
    sel = ", ".join(f"{canon(f'[{col.name}]', base_of[col.name])} AS [{col.name}]" for col in cols)
    for row in c.ms_scan(f"SELECT ID, {sel} FROM {SRC}"):
        for col, v in zip(cols, row[1:]):
            truth[(row[0], col.name)] = v
    # The target side is rendered from the target's own type.
    tbase = {col.name: (col.target.split("(")[0] if col.target.split("(")[0] in STRINGS else "binary") for col in cols}
    results = run_paths(c, "rt_ms", cols, truth, lambda col: canon(f"[{col.name}]", tbase[col.name]))
    md.append("\n## Round trip\n")
    md.extend(report(results, cols, stage_text))

    # Side by side, as text, for every column with a mismatch on any path.
    bad = sorted({name for r in results for name in r.mismatches})
    if bad:
        md.append("\nThe mismatching columns as SQL Server prints them (`CONVERT(nvarchar(80), x, 121)` for dates and times, plain `CONVERT` otherwise), source then the bulk target:\n")
        trows = []
        for name in bad:
            style = ", 121" if any(k in base_of[name] for k in ("date", "time")) else ""
            for i, s, t in c.ms_scan(
                f"""SELECT s.ID, CONVERT(nvarchar(80), s.[{name}]{style}), CONVERT(nvarchar(80), t.[{name}]{style})
                    FROM {SRC} s JOIN {MS}.rt_ms_bulk t ON t.ID = s.ID AND t.copy_no = 0 ORDER BY s.ID"""
            ):
                if (s or "") != (t or ""):
                    trows.append((name, i, short(s, 60), short(t, 60)))
        md.append(table(["column", "row", "source", "target"], trows))

    # ---- carrying the source collation ---------------------------------------------
    coll = {r[0]: r[5] for r in syscols}
    narrow = [col for col in cols if base_of[col.name] in ("char", "varchar", "text")]
    ccols = [Column(col.name, f"{col.target} COLLATE {coll[col.name]}", col.kind) for col in narrow]
    cres = run_paths(c, "rt_ms_coll", ccols, truth, lambda col: canon(f"[{col.name}]", "varchar"))
    md.append("\n## The non-Unicode string columns again, with the source collation carried\n")
    md.append("Same probe rows; each target column declared `COLLATE <the source column's collation>`.\n")
    md.extend(report(cres, ccols, stage_text))

    # ---- datetime2(7) outside the nanosecond range -------------------------------------
    md.append("\n## `datetime2(7)` outside 1677 to 2262\n")
    md.append("Rows 1 and 2 of `c_dt2_7` hold `0001-01-01 00:00:00` and `9999-12-31 23:59:59.9999999`.\n")
    prow = []
    for how, sql in [
        ("attached table", f"SELECT CAST(c_dt2_7 AS VARCHAR) FROM ms.{SRC} WHERE ID IN (1, 2, 3) ORDER BY ID"),
        ("mssql_scan, bare column", f"SELECT CAST(x AS VARCHAR) FROM mssql_scan('ms', 'SELECT ID, c_dt2_7 AS x FROM {SRC} WHERE ID IN (1, 2, 3)') ORDER BY ID"),
        ("mssql_scan, CAST(c_dt2_7 AS datetime2(6))", f"SELECT CAST(x AS VARCHAR) FROM mssql_scan('ms', 'SELECT ID, CAST(c_dt2_7 AS datetime2(6)) AS x FROM {SRC} WHERE ID IN (1, 2, 3)') ORDER BY ID"),
        ("attached table, datetimeoffset(7)", f"SELECT CAST(c_dto AS VARCHAR) FROM ms.{SRC} WHERE ID IN (1, 2, 3) ORDER BY ID"),
    ]:
        try:
            dtype = c.q(f"SELECT typeof(x) FROM ({sql.replace('CAST(c_dt2_7 AS VARCHAR)', 'c_dt2_7 AS x').replace('CAST(c_dto AS VARCHAR)', 'c_dto AS x').replace('CAST(x AS VARCHAR)', 'x')}) LIMIT 1")[0][0]
            prow.append((how, dtype, "; ".join(str(r[0]) for r in c.q(sql))))
        except Exception as exc:  # noqa: BLE001
            prow.append((how, "", "error: " + first_line(exc, 120)))
    md.append(table(["how it was read", "DuckDB type", "rows 1, 2, 3"], prow))

    # ---- refused types --------------------------------------------------------------
    md.append("\n## Types the mapping refuses\n")
    rrows = []
    for tname, val in REFUSED:
        t = f"{MS}.rt_ms_refused"
        c.ms_exec(f"DROP TABLE IF EXISTS {t}")
        c.ms_exec(f"CREATE TABLE {t} (ID int, v {tname})")
        c.ms_exec(f"INSERT INTO {t} VALUES (1, {val})")
        try:
            d = c.q(f"SELECT column_type FROM (DESCRIBE ms.{t}) WHERE column_name = 'v'")[0][0]
        except Exception as exc:  # noqa: BLE001
            d = "error: " + first_line(exc, 80)
        try:
            v = c.q(f"SELECT CAST(v AS VARCHAR) FROM ms.{t}")[0][0]
            r = f"reads as `{short(v, 40)}`"
        except Exception as exc:  # noqa: BLE001
            r = "error: " + first_line(exc, 100)
        rrows.append((tname, d, r))
        c.ms_exec(f"DROP TABLE IF EXISTS {t}")
    md.append(table(["type", "DuckDB type from the attached catalog", "reading the column"], rrows))

    (OUT / "mssql.md").write_text("\n".join(md) + "\n")
    print((OUT / "mssql.md").read_text())


if __name__ == "__main__":
    main()
