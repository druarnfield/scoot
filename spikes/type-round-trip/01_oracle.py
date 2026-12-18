"""Oracle types: read ALL_TAB_COLUMNS, derive the target, round-trip edge values.

Writes out/oracle.md. Scoot's settings are used throughout:
oracle_unconstrained_number = 'decimal(38,10)', and every date and timestamp
relabelled to the date Oracle prints (ADR 0003).
"""

import re

from common import ORA, OUT, Conn, first_line, lit, norm_num, short, table, versions_line
from roundtrip import Column, report, run_paths

UNCONSTRAINED = "decimal(38,10)"

# (name, Oracle type, comparison kind, values as Oracle SQL expressions; row i+1 gets values[i]).
BIG_CLOB = "TO_CLOB('a😀') || RPAD(TO_CLOB('é'), 20000, TO_CLOB('ab€é')) || TO_CLOB('end')"
COLUMNS = [
    ("VC_B", "VARCHAR2(20 BYTE)", "str", ["'a'", "'é€😀'", "RPAD('x', 20, 'x')", "' sp '", "'t' || CHR(9) || 'n' || CHR(10)"]),
    ("VC_C", "VARCHAR2(5 CHAR)", "str", ["'ééééé'", "'€€€€€'", "'a😀'"]),
    ("VC_4K", "VARCHAR2(4000 BYTE)", "str", ["RPAD('x', 4000, 'x')", "RPAD('é', 4000, 'é')"]),
    ("NVC", "NVARCHAR2(10)", "str", ["N'Ωé€'", "RPAD(N'€', 10, N'€')", "N'a😀'"]),
    ("CH", "CHAR(10 BYTE)", "str", ["'a'", "'é'", "RPAD('x', 10, 'x')"]),
    ("CH_C", "CHAR(5 CHAR)", "str", ["'€'", "'abcde'"]),
    ("NCH", "NCHAR(5)", "str", ["N'ab'", "N'Ωé€€€'"]),
    ("CL", "CLOB", "lob", ["TO_CLOB('short é')", BIG_CLOB]),
    ("NCL", "NCLOB", "lob", ["TO_NCLOB(N'Ω€')", "TO_NCLOB(RPAD(N'Ω', 3000, N'€é'))"]),
    ("XML", "XMLTYPE", "xml", ["XMLTYPE('<a x=\"1\">é &amp; €</a>')", "XMLTYPE('<r><b/>  <c>1</c></r>')"]),
    ("JS", "JSON", "json", ["JSON('{\"a\":1,\"b\":[1,2.50,\"é\"]}')", "JSON('[]')", "JSON('{\"big\":12345678901234567890.123}')"]),
    ("I10", "NUMBER(10)", "num", ["9999999999", "-9999999999", "0", "1"]),
    ("I18", "NUMBER(18)", "num", ["999999999999999999", "-999999999999999999"]),
    ("I19", "NUMBER(19)", "num", ["9999999999999999999", "-9999999999999999999"]),
    ("I38", "NUMBER(38)", "num", ["99999999999999999999999999999999999999", "-99999999999999999999999999999999999999"]),
    ("INTG", "INTEGER", "num", ["99999999999999999999999999999999999999", "-1", "0"]),
    ("N9_2", "NUMBER(9,2)", "num", ["9999999.99", "-9999999.99", "0.01", "-0.01"]),
    ("N38_38", "NUMBER(38,38)", "num", ["0.99999999999999999999999999999999999999", "-0.00000000000000000000000000000000000001"]),
    ("NNEG", "NUMBER(10,-2)", "num", ["999999999900", "-123456789012"]),
    ("NSTAR", "NUMBER(*,3)", "num", ["12345678901234567890123456789012345.678", "-0.001"]),
    ("BF", "BINARY_FLOAT", "bf", ["1.1f", "3.40282347E+38f", "1.40129846E-45f", "-0f", "-1.17549435E-38f"]),
    ("BD", "BINARY_DOUBLE", "bd", ["1.1d", "1.7976931348623157E+308d", "4.9E-324d", "-0d", "0.1d"]),
    ("D", "DATE", "ts", [
        "TO_DATE('2020-02-29 12:34:56', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('9999-12-31 23:59:59', 'YYYY-MM-DD HH24:MI:SS')",
        "TO_DATE('0001-01-01', 'YYYY-MM-DD')", "TO_DATE('1582-10-04 23:59:59', 'YYYY-MM-DD HH24:MI:SS')", "TO_DATE('1753-01-01', 'YYYY-MM-DD')"]),
    ("T0", "TIMESTAMP(0)", "ts", ["TIMESTAMP '9999-12-31 23:59:59'", "TIMESTAMP '2020-01-01 00:00:00'"]),
    ("T3", "TIMESTAMP(3)", "ts", ["TIMESTAMP '2020-01-01 12:00:00.999'", "TIMESTAMP '1000-01-01 00:00:00.001'"]),
    ("T6", "TIMESTAMP(6)", "ts", ["TIMESTAMP '9999-12-31 23:59:59.999999'", "TIMESTAMP '0001-01-01 00:00:00.000001'", "TIMESTAMP '2020-06-15 01:02:03.123456'"]),
    ("T7", "TIMESTAMP(7)", "ts", ["TIMESTAMP '2020-06-15 01:02:03.1234567'", "TIMESTAMP '1677-09-22 00:00:00.0000001'"]),
    ("T9", "TIMESTAMP(9)", "ts", ["TIMESTAMP '2020-06-15 01:02:03.123456789'", "TIMESTAMP '2262-04-10 23:59:59.999999999'", "TIMESTAMP '2020-06-15 01:02:03.000000050'"]),
    ("TL", "TIMESTAMP(6) WITH LOCAL TIME ZONE", "tsltz", [
        "TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'", "TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'",
        "TIMESTAMP '0001-01-01 00:00:00 +00:00'", "TIMESTAMP '1000-01-01 12:00:00 -08:00'"]),
    ("BL", "BLOB", "blob", ["HEXTORAW('00FF')", "TO_BLOB(HEXTORAW(RPAD('DEADBEEF', 4000, '0123456789ABCDEF')))", "EMPTY_BLOB()"]),
    ("R", "RAW(16)", "raw", ["HEXTORAW('00112233445566778899AABBCCDDEEFF')", "HEXTORAW('00')"]),
    ("RID", "ROWID", "rowid", []),  # filled from the row's own ROWID after insert
    ("B", "BOOLEAN", "bool", ["TRUE", "FALSE"]),
]
ROWS = 6  # row 6 is all NULL
LONG_TABLES = [
    ("RT_ORA_LONG", "L", "LONG", "lob", ["'long é€ text'", "'" + "long" * 900 + "'"]),
    ("RT_ORA_LRAW", "LR", "LONG RAW", "blob", ["HEXTORAW('CAFE')", "HEXTORAW('" + "AB" * 1500 + "')"]),
]

# How Oracle renders each kind as text ({c} is the column).
LOB_ORA = (
    "CASE WHEN {c} IS NULL THEN NULL ELSE DBMS_LOB.GETLENGTH({c}) || ':' || "
    "RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR({c}, 1000, 1)), 'SHA256')) || ':' || "
    "RAWTOHEX(STANDARD_HASH(TO_CHAR(DBMS_LOB.SUBSTR({c}, 1000, GREATEST(DBMS_LOB.GETLENGTH({c}) - 999, 1))), 'SHA256')) END"
)
BLOB_ORA = (
    "CASE WHEN {c} IS NULL THEN NULL ELSE DBMS_LOB.GETLENGTH({c}) || ':' || "
    "RAWTOHEX(STANDARD_HASH(DBMS_LOB.SUBSTR({c}, 2000, 1), 'SHA256')) || ':' || "
    "RAWTOHEX(STANDARD_HASH(DBMS_LOB.SUBSTR({c}, 2000, GREATEST(DBMS_LOB.GETLENGTH({c}) - 1999, 1)), 'SHA256')) END"
)
ORA_KIND = {
    # STANDARD_HASH(NULL) is the hash of the empty string, hence the CASE.
    "str": "CASE WHEN {c} IS NOT NULL THEN RAWTOHEX(STANDARD_HASH(TO_CHAR({c}), 'SHA256')) END",
    "lob": LOB_ORA,
    "xml": LOB_ORA.replace("{c}", "XMLSERIALIZE(CONTENT {c} AS CLOB NO INDENT)"),
    "json": LOB_ORA.replace("{c}", "JSON_SERIALIZE({c} RETURNING CLOB)"),
    "num": "TO_CHAR({c}, 'TM9')",
    "bf": "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_FLOAT({c}))",
    "bd": "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_DOUBLE({c}))",
    "ts": "TO_CHAR(CAST({c} AS TIMESTAMP(9)), 'SYYYY-MM-DD HH24:MI:SS.FF9')",
    "tsltz": "TO_CHAR(SYS_EXTRACT_UTC(CAST({c} AS TIMESTAMP(9) WITH TIME ZONE)), 'SYYYY-MM-DD HH24:MI:SS.FF9')",
    "raw": "RAWTOHEX({c})",
    "blob": BLOB_ORA,
    "rowid": "ROWIDTOCHAR({c})",
    "bool": "CASE WHEN {c} THEN '1' WHEN NOT {c} THEN '0' END",
}
# How SQL Server renders the target column as the same text.
UTF8 = "CONVERT(varchar(max), {x} COLLATE Latin1_General_100_BIN2_UTF8)"
SHA = "CONVERT(varchar(64), HASHBYTES('SHA2_256', {x}), 2)"
LOB_MS = (
    "CASE WHEN {c} IS NULL THEN NULL ELSE CONCAT(DATALENGTH({c}) / 2, ':', "
    + SHA.format(x=UTF8.format(x="SUBSTRING({c}, 1, 1000)")) + ", ':', "
    + SHA.format(x=UTF8.format(x="SUBSTRING({c}, CASE WHEN DATALENGTH({c}) / 2 > 999 THEN DATALENGTH({c}) / 2 - 999 ELSE 1 END, 1000)"))
    + ") END"
)
BLOB_MS = (
    "CASE WHEN {c} IS NULL THEN NULL ELSE CONCAT(DATALENGTH({c}), ':', "
    + SHA.format(x="SUBSTRING({c}, 1, 2000)") + ", ':', "
    + SHA.format(x="SUBSTRING({c}, CASE WHEN DATALENGTH({c}) > 1999 THEN DATALENGTH({c}) - 1999 ELSE 1 END, 2000)")
    + ") END"
)
MS_KIND = {
    "str": SHA.format(x=UTF8.format(x="{c}")),
    "lob": LOB_MS,
    "xml": LOB_MS,
    "json": LOB_MS,
    "num": "CONVERT(varchar(100), {c})",
    "bf": "CONVERT(varchar(20), CAST({c} AS binary(4)), 2)",
    "bd": "CONVERT(varchar(20), CAST({c} AS binary(8)), 2)",
    "ts": "CONVERT(varchar(40), {c}, 121)",
    "tsltz": "CONVERT(varchar(40), CAST(SWITCHOFFSET({c}, '+00:00') AS datetime2(7)), 121)",
    "raw": "CONVERT(varchar(max), {c}, 2)",
    "blob": BLOB_MS,
    "rowid": "{c}",
    "bool": "CONVERT(varchar(1), {c})",
}


def target_type(dt: str, char_len, prec, scale, data_len) -> tuple[str, str]:
    """The mapping decided in 'Type mapping and target DDL rules', from ALL_TAB_COLUMNS.

    Returns (target, note). A note marks a case the decided table does not cover
    and the choice made here to let the spike proceed.
    """
    n = lambda v: None if v is None else int(v)  # noqa: E731
    char_len, prec, scale, data_len = n(char_len), n(prec), n(scale), n(data_len)
    if dt in ("VARCHAR2", "NVARCHAR2"):
        return ("nvarchar(max)" if char_len > 4000 else f"nvarchar({char_len})"), ""
    if dt in ("CHAR", "NCHAR"):
        return f"nchar({char_len})", ""
    if dt in ("CLOB", "NCLOB", "LONG", "XMLTYPE", "JSON"):
        return "nvarchar(max)", ""
    if dt == "NUMBER":
        if prec is None and scale is None:
            return UNCONSTRAINED, ""
        if prec is None:  # NUMBER(*,s), INTEGER = NUMBER(*,0)
            return f"decimal(38,{scale})", "not in the decided table: NUMBER(*,s) taken as decimal(38,s)"
        if scale < 0:
            digits = prec - scale
            t = "bigint" if digits <= 18 else f"decimal({min(digits, 38)},0)"
            return t, f"not in the decided table: negative scale, {digits} integer digits"
        if scale == 0 and prec <= 18:
            return "bigint", ""
        return f"decimal({prec},{scale})", ""
    if dt == "BINARY_FLOAT":
        return "real", ""
    if dt == "BINARY_DOUBLE":
        return "float", ""
    if dt == "DATE":
        return "datetime2(0)", ""
    if dt == "BOOLEAN":
        return "bit", ""
    if dt == "ROWID":
        return "varchar(18)", ""
    if dt in ("BLOB", "LONG RAW"):
        return "varbinary(max)", ""
    if dt == "RAW":
        return f"varbinary({data_len})", ""
    m = re.fullmatch(r"TIMESTAMP\((\d)\)( WITH LOCAL TIME ZONE)?", dt)
    if m:
        return ("datetimeoffset(6)" if m.group(2) else f"datetime2({min(int(m.group(1)), 7)})"), ""
    return "REFUSED", ""


def stage_expr(col: str, duck_type: str) -> str:
    """Relabel dates (ADR 0003) and give JSON a plain string type."""
    if duck_type.startswith("TIMESTAMP WITH TIME ZONE"):
        return f"timezone('UTC', oracle_label_ts(timezone('UTC', \"{col}\")))"
    if duck_type == "TIMESTAMP_NS":
        # Holds nothing before 1677, so there is nothing to relabel (and comparing
        # it with a 1582 literal is itself a conversion error).
        return f'"{col}"'
    if duck_type.startswith("TIMESTAMP"):
        # The fast path keeps nanoseconds; oracle_label_ts returns microseconds.
        return f"CASE WHEN \"{col}\" >= TIMESTAMP '1582-10-15' THEN \"{col}\" ELSE oracle_label_ts(\"{col}\") END"
    if duck_type == "JSON":
        return f"CAST(\"{col}\" AS VARCHAR)"
    return f'"{col}"'


def build_source(c: Conn) -> None:
    c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.RT_ORA PURGE")
    cols = ", ".join(f"{name} {typ}" for name, typ, _, _ in COLUMNS)
    c.ora_ddl(f"CREATE TABLE {ORA}.RT_ORA (ID NUMBER(4) NOT NULL, {cols})")
    for i in range(1, ROWS + 1):
        vals = [(vs[i - 1] if i - 1 < len(vs) else "NULL") for _, _, _, vs in COLUMNS]
        c.ora_dml(f"INSERT INTO {ORA}.RT_ORA (ID, {', '.join(n for n, *_ in COLUMNS)}) VALUES ({i}, {', '.join(vals)})")
    c.ora_dml(f"UPDATE {ORA}.RT_ORA SET RID = ROWID WHERE ID < {ROWS}")
    for tname, col, typ, _, vals in LONG_TABLES:
        c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.{tname} PURGE")
        c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.{tname}_T PURGE")
        c.ora_ddl(f"CREATE TABLE {ORA}.{tname} (ID NUMBER(4) NOT NULL, {col} {typ})")
        for i, v in enumerate(vals + ["NULL"], start=1):
            c.ora_dml(f"INSERT INTO {ORA}.{tname} VALUES ({i}, {v})")
        # LONG cannot be passed to functions; TO_LOB copies it for the truth side.
        c.ora_ddl(f"CREATE TABLE {ORA}.{tname}_T AS SELECT ID, TO_LOB({col}) AS {col} FROM {ORA}.{tname}")


def metadata(c: Conn, tname: str) -> list[tuple]:
    return c.ora_scan(
        f"""SELECT COLUMN_NAME, DATA_TYPE, DATA_LENGTH, CHAR_LENGTH, CHAR_USED, DATA_PRECISION, DATA_SCALE, NULLABLE
            FROM ALL_TAB_COLUMNS WHERE OWNER = '{ORA}' AND TABLE_NAME = '{tname}' ORDER BY COLUMN_ID"""
    )


def round_trip(c: Conn, md: list[str], tname: str, kinds: dict[str, str], truth_table: str | None = None) -> None:
    meta = metadata(c, tname)
    duck = dict(c.q(f"SELECT column_name, column_type FROM (DESCRIBE o.{ORA}.{tname})"))
    cols = []
    rows = []
    for name, dt, dlen, clen, cused, prec, scale, _ in meta:
        if name == "ID":
            continue
        target, note = target_type(dt, clen, prec, scale, dlen)
        cols.append(Column(name, target, kinds[name], note))
        rows.append((name, dt, dlen, clen, cused, prec, scale, duck[name], target))
    md.append(f"\n### `{tname}`: metadata and derived target\n")
    md.append(
        table(["column", "DATA_TYPE", "DATA_LENGTH", "CHAR_LENGTH", "CHAR_USED", "DATA_PRECISION", "DATA_SCALE", "DuckDB reads", "target"], rows)
    )
    sel = ", ".join(f"{stage_expr(col.name, duck[col.name])} AS \"{col.name}\"" for col in cols)
    c.x(f"CREATE OR REPLACE TEMP TABLE stage AS SELECT CAST(ID AS INT) AS ID, {sel} FROM o.{ORA}.{tname}")
    stage_text = {}
    for row in c.q(f"SELECT ID, {', '.join(f'CAST(\"{col.name}\" AS VARCHAR)' for col in cols)} FROM stage"):
        for col, v in zip(cols, row[1:]):
            stage_text[(row[0], col.name)] = v
    src = truth_table or tname
    tsel = ", ".join(f"{ORA_KIND[col.kind].format(c=col.name)} AS {col.name}" for col in cols)
    truth = {}
    for row in c.ora_scan(f"SELECT ID, {tsel} FROM {ORA}.{src}"):
        for col, v in zip(cols, row[1:]):
            truth[(int(row[0]), col.name)] = v
    results = run_paths(c, tname.lower(), cols, truth, lambda col: MS_KIND[col.kind].format(c=f"[{col.name}]"))
    md.append(f"\n### `{tname}`: round trip\n")
    md.extend(report(results, cols, stage_text))


def unconstrained(c: Conn, md: list[str]) -> None:
    """NUMBER with no precision, and FLOAT(p), under each oracle_unconstrained_number setting."""
    vals = [
        "1.1", "1/3", "3.14159265358979323846264338327950288", "12345678901.12345678901",
        "0.00000000001", "0.000000000049", "0.000000000051", "1234567890123456789012345678",
        "12345678901234567890123456789", "-1E125", "1E-130",
    ]
    c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.RT_ORA_NUM PURGE")
    c.ora_ddl(f"CREATE TABLE {ORA}.RT_ORA_NUM (ID NUMBER(4), N NUMBER, F FLOAT, F10 FLOAT(10), F63 FLOAT(63), F126 FLOAT(126))")
    for i, v in enumerate(vals, start=1):
        c.ora_dml(f"INSERT INTO {ORA}.RT_ORA_NUM VALUES ({i}, {v}, {v}, {v}, {v}, {v})")
    cols = ["N", "F", "F10", "F63", "F126"]
    oracle = {
        r[0]: r[1:]
        for r in c.ora_scan(f"SELECT ID, {', '.join(f'TO_CHAR({x}, {lit('TM9')})' for x in cols)} FROM {ORA}.RT_ORA_NUM")
    }
    md.append("\n## NUMBER with no precision, and FLOAT\n")
    md.append(
        "Each value was inserted into all five columns. `Oracle holds` is `TO_CHAR(x, 'TM9')` from Oracle. "
        "FLOAT(p) has p binary digits, so Oracle itself rounds the value on insert.\n"
    )
    md.append(table(["row", "inserted", *[f"Oracle holds in {x}" for x in cols]], [(i, v, *oracle[i]) for i, v in enumerate(vals, 1)]))
    for setting in ("varchar", "double", UNCONSTRAINED):
        cc = Conn(mssql=False, unconstrained=setting)
        types = dict(cc.q(f"SELECT column_name, column_type FROM (DESCRIBE o.{ORA}.RT_ORA_NUM)"))
        md.append(f"\n### `oracle_unconstrained_number = '{setting}'`\n")
        md.append("DuckDB types: " + ", ".join(f"{x} `{types[x]}`" for x in cols) + "\n")
        md.append(
            "Each column read whole on a fresh connection; where that failed, each row on its own fresh "
            "connection (a failure can invalidate the DuckDB database). `=` the value equals what Oracle "
            "holds, `≠` it does not.\n"
        )
        grid = {}
        for k, x in enumerate(cols):
            try:
                got = dict(Conn(mssql=False, unconstrained=setting).q(
                    f"SELECT CAST(ID AS INT), CAST({x} AS VARCHAR) FROM o.{ORA}.RT_ORA_NUM"))
                for i in range(1, len(vals) + 1):
                    g = got[i]
                    grid[(i, k)] = ("= " if norm_num(g) == norm_num(oracle[i][k]) else "≠ ") + str(short(g, 44))
            except Exception as exc:  # noqa: BLE001
                whole = first_line(exc, 70)
                for i in range(1, len(vals) + 1):
                    try:
                        g = Conn(mssql=False, unconstrained=setting).q(
                            f"SELECT CAST({x} AS VARCHAR) FROM o.{ORA}.RT_ORA_NUM WHERE ID = {i}")[0][0]
                        grid[(i, k)] = ("= " if norm_num(g) == norm_num(oracle[i][k]) else "≠ ") + str(short(g, 44))
                    except Exception as exc2:  # noqa: BLE001
                        grid[(i, k)] = "error: " + first_line(exc2, 60)
                md.append(f"- whole-column read of {x} failed: {whole}\n")
        md.append(table(["row", *cols], [(i, *[grid[(i, k)] for k in range(len(cols))]) for i in range(1, len(vals) + 1)]))
    # Into the decided target, value by value and all at once.
    cc = Conn(unconstrained=UNCONSTRAINED)
    cc.ms_exec("DROP TABLE IF EXISTS scoot_spike.rt_ora_num")
    cc.ms_exec("CREATE TABLE scoot_spike.rt_ora_num (ID int NOT NULL, N decimal(38,10) NULL)")
    per = []
    for i in range(1, len(vals) + 1):
        try:
            cc.x(f"INSERT INTO ms.scoot_spike.rt_ora_num SELECT CAST(ID AS INT), N FROM o.{ORA}.RT_ORA_NUM WHERE ID = {i}")
            stored = cc.ms_scan(f"SELECT CONVERT(varchar(60), N) FROM scoot_spike.rt_ora_num WHERE ID = {i}")[0][0]
            per.append((i, oracle[i][0], "stored", stored))
        except Exception as exc:  # noqa: BLE001
            per.append((i, oracle[i][0], "failed", first_line(exc, 120)))
    md.append("\n### Plain `NUMBER` into `decimal(38,10)`, one row per statement\n")
    md.append(table(["row", "Oracle holds", "result", "SQL Server holds / error"], per))
    cc.ms_exec("TRUNCATE TABLE scoot_spike.rt_ora_num")
    try:
        cc.x(f"INSERT INTO ms.scoot_spike.rt_ora_num SELECT CAST(ID AS INT), N FROM o.{ORA}.RT_ORA_NUM")
        res = "loaded"
    except Exception as exc:  # noqa: BLE001
        res = "failed: " + first_line(exc, 140)
    md.append(f"\nAll {len(vals)} rows in one statement: {res}; {cc.ms_count('scoot_spike.rt_ora_num')} rows landed.\n")


def wide_timestamps(c: Conn, md: list[str]) -> None:
    """TIMESTAMP(7) to (9) arrive as TIMESTAMP_NS, which holds only 1677-09-21 to 2262-04-11."""
    vals = ["2020-06-15 01:02:03.123456789", "9999-12-31 23:59:59.9999999", "1500-03-01 00:00:00.123456789", "0001-01-01 00:00:00"]
    c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.RT_ORA_TSN PURGE")
    c.ora_ddl(f"CREATE TABLE {ORA}.RT_ORA_TSN (ID NUMBER(4), T7 TIMESTAMP(7), T9 TIMESTAMP(9))")
    for i, v in enumerate(vals, start=1):
        c.ora_dml(f"INSERT INTO {ORA}.RT_ORA_TSN VALUES ({i}, TIMESTAMP '{v}', TIMESTAMP '{v}')")
    md.append("\n## TIMESTAMP(7) to TIMESTAMP(9) outside 1677 to 2262\n")
    md.append("Rows: " + "; ".join(f"{i} = `{v}`" for i, v in enumerate(vals, 1)) + ".\n")
    attempts = [
        ("attached table, row 1 only", f"SELECT CAST(T9 AS VARCHAR) FROM o.{ORA}.RT_ORA_TSN WHERE ID = 1"),
        ("attached table, all rows", f"SELECT CAST(T9 AS VARCHAR) FROM o.{ORA}.RT_ORA_TSN ORDER BY ID"),
        ("attached table, rows 1 and 2, T7", f"SELECT CAST(T7 AS VARCHAR) FROM o.{ORA}.RT_ORA_TSN WHERE ID <= 2 ORDER BY ID"),
        ("oracle_query, bare column", f"SELECT CAST(T9 AS VARCHAR) FROM oracle_query('ora', 'SELECT ID, T9 FROM {ORA}.RT_ORA_TSN') ORDER BY ID"),
        ("oracle_query, CAST(T9 AS TIMESTAMP(6))", f"SELECT CAST(T AS VARCHAR) FROM oracle_query('ora', 'SELECT ID, CAST(T9 AS TIMESTAMP(6)) T FROM {ORA}.RT_ORA_TSN') ORDER BY ID"),
        ("oracle_query, TO_CHAR(T9, 'SYYYY-MM-DD HH24:MI:SS.FF9')", f"SELECT T FROM oracle_query('ora', 'SELECT ID, TO_CHAR(T9, ''SYYYY-MM-DD HH24:MI:SS.FF9'') T FROM {ORA}.RT_ORA_TSN') ORDER BY ID"),
    ]
    rows = []
    for name, sql in attempts:
        try:
            got = [r[0] for r in c.q(sql)]
            types = c.q(f"SELECT column_type FROM (DESCRIBE {sql.replace('CAST(T9 AS VARCHAR)', 'T9').replace('CAST(T7 AS VARCHAR)', 'T7').replace('CAST(T AS VARCHAR)', 'T')})")[0][0]
            rows.append((name, types, "; ".join(str(g) for g in got)))
        except Exception as exc:  # noqa: BLE001
            rows.append((name, "", "error: " + first_line(exc, 140)))
    md.append(table(["how it was read", "DuckDB type", "values"], rows))


def float_precisions(c: Conn, md: list[str]) -> None:
    ps = [1, 18, 19, 20, 30, 38, 39, 40, 63, 126]
    c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.RT_FLOATP PURGE")
    c.ora_ddl(f"CREATE TABLE {ORA}.RT_FLOATP (ID NUMBER(4), " + ", ".join(f"F{p} FLOAT({p})" for p in ps) + ")")
    c.ora_dml(f"INSERT INTO {ORA}.RT_FLOATP VALUES (1, " + ", ".join("1.5" for _ in ps) + ")")
    c.ora_dml(f"INSERT INTO {ORA}.RT_FLOATP VALUES (2, " + ", ".join("7" for _ in ps) + ")")
    md.append("\n### Which FLOAT(p) can be read\n")
    md.append("Values 1.5 and 7 in each column, read on a fresh connection each time.\n")
    rows = []
    for p in ps:
        cells = []
        for how, sql in [
            ("attached", f"SELECT CAST(F{p} AS VARCHAR) FROM o.{ORA}.RT_FLOATP ORDER BY ID"),
            ("oracle_query", f"SELECT CAST(X AS VARCHAR) FROM oracle_query('ora', 'SELECT ID, F{p} X FROM {ORA}.RT_FLOATP') ORDER BY ID"),
        ]:
            try:
                cells.append(", ".join(r[0] for r in Conn(mssql=False, unconstrained=UNCONSTRAINED).q(sql)))
            except Exception as exc:  # noqa: BLE001
                cells.append("error: " + first_line(exc, 70))
        rows.append((f"FLOAT({p})", *cells))
    md.append(table(["column", "attached table", "oracle_query"], rows))


def query_path(c: Conn, md: list[str]) -> None:
    md.append("\n## The same table read as a query\n")
    md.append(
        "For a `query` or `query_file` pipeline only the DuckDB type of the result is known. "
        "What `oracle_query` reports for `SELECT * FROM RT_ORA`:\n"
    )
    rows = []
    for name, typ, _, _ in COLUMNS:
        try:
            t = c.q(f"SELECT column_type FROM (DESCRIBE SELECT * FROM oracle_query('ora', 'SELECT {name} FROM {ORA}.RT_ORA'))")[0][0]
            v = c.q(f"SELECT CAST({name} AS VARCHAR) FROM oracle_query('ora', 'SELECT {name} FROM {ORA}.RT_ORA WHERE ID = 2')")[0][0]
            rows.append((name, typ, t, short(v, 50)))
        except Exception as exc:  # noqa: BLE001
            rows.append((name, typ, "error: " + first_line(exc, 100), ""))
    md.append("Each column was read alone, since one unreadable column fails the whole query. Value from row 2.\n")
    md.append(table(["column", "Oracle type", "DuckDB type", "row 2 value"], rows))


def main() -> None:
    c = Conn(unconstrained=UNCONSTRAINED)
    md = [f"# Oracle types\n\n{versions_line(c)}\n"]
    build_source(c)
    kinds = {name: kind for name, _, kind, _ in COLUMNS}
    md.append("## Probe values\n")
    md.append(
        table(["column", "Oracle type", "rows 1 to 5 (row 6 is all NULL)"],
              [(n, t, "; ".join(short(v, 60) for v in vs) or "the row's own ROWID") for n, t, _, vs in COLUMNS])
    )
    round_trip(c, md, "RT_ORA", kinds)
    for tname, col, _, kind, _ in LONG_TABLES:
        round_trip(c, md, tname, {col: kind}, truth_table=f"{tname}_T")
    wide_timestamps(c, md)
    query_path(c, md)
    unconstrained(c, md)
    float_precisions(c, md)
    (OUT / "oracle.md").write_text("\n".join(md) + "\n")
    print((OUT / "oracle.md").read_text())


if __name__ == "__main__":
    main()
