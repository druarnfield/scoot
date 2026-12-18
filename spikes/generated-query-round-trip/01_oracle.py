"""Oracle types, read through the SELECT scoot generates (ADR 0008).

Each probe table is read twice in the same run: through the attached catalog, as
spikes/type-round-trip did, and through `oracle_query` with the generated SELECT.
Both are staged, loaded on all three write paths and compared with what Oracle
holds. Writes out/oracle.md. Scoot's settings are used throughout:
oracle_unconstrained_number = 'decimal(38,10)', and every date and timestamp
relabelled to the date Oracle prints (ADR 0003).
"""

import re

from common import ORA, OUT, Conn, first_line, lit, norm_num, short, table, versions_line
from roundtrip import Column, diff_forms, report, run_paths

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


def bc_ts(text: str, digits: int) -> str:
    return f"TO_TIMESTAMP('{text}', 'SYYYY-MM-DD HH24:MI:SS.FF{digits}')"


# Cells the catalog could not read, or read wrongly. Read through the generated query only.
FLOAT_VALUES = ["1.5", "1/3", "-1E125", "1E-130", "0.1", "3.14159265358979323846264338327950288", "12345678901234567890123456789"]
EXTRA_TABLES = {
    "RT_ORA_WIDE": [
        ("T7", "TIMESTAMP(7)", "ts", [
            "TIMESTAMP '9999-12-31 23:59:59.9999999'", "TIMESTAMP '0001-01-01 00:00:00.0000001'", "TIMESTAMP '1500-03-01 00:00:00.1234567'",
            "TIMESTAMP '1500-02-29 12:00:00.1234567'", bc_ts("-0044-03-15 12:00:00.1234567", 7), "TIMESTAMP '2020-06-15 01:02:03.9999999'"]),
        ("T9", "TIMESTAMP(9)", "ts", [
            "TIMESTAMP '9999-12-31 23:59:59.999999999'", "TIMESTAMP '0001-01-01 00:00:00'", "TIMESTAMP '1582-10-04 23:59:59.999999999'",
            "TIMESTAMP '0100-02-29 00:00:00.000000001'", bc_ts("-4712-01-01 00:00:00.000000000", 9), "TIMESTAMP '2020-06-15 01:02:03.999999999'"]),
        ("TL", "TIMESTAMP(6) WITH LOCAL TIME ZONE", "tsltz", [
            "TIMESTAMP '9999-12-31 23:59:59.999999 +00:00'", "TIMESTAMP '0001-01-01 00:00:00 +00:00'", "TIMESTAMP '1582-10-04 23:59:59 +00:00'",
            "TIMESTAMP '1500-02-29 12:00:00 +00:00'", "FROM_TZ(" + bc_ts("-0044-03-15 12:00:00.000000", 6) + ", '+00:00')",
            "TIMESTAMP '2020-01-02 03:04:05.123456 +05:00'"]),
    ],
    "RT_ORA_FLT": [
        ("F", "FLOAT", "flt", FLOAT_VALUES),
        ("F1", "FLOAT(1)", "flt", FLOAT_VALUES),
        ("F10", "FLOAT(10)", "flt", FLOAT_VALUES),
        ("F38", "FLOAT(38)", "flt", FLOAT_VALUES),
        ("F39", "FLOAT(39)", "flt", FLOAT_VALUES),
        ("F126", "FLOAT(126)", "flt", FLOAT_VALUES),
        ("X", "XMLTYPE", "xml", ["XMLTYPE('<a x=\"1\">é &amp; €</a>')", "XMLTYPE('<r><b/>  <c>1</c></r>')"]),
    ],
}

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
    # FLOAT is a decimal NUMBER; the nearest double, as Oracle converts it.
    "flt": "RAWTOHEX(UTL_RAW.CAST_FROM_BINARY_DOUBLE(TO_BINARY_DOUBLE({c})))",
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
    "flt": "CONVERT(varchar(20), CAST({c} AS binary(8)), 2)",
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
    if dt == "FLOAT":
        return "float", ""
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
        return (f"datetimeoffset({min(int(m.group(1)), 7)})" if m.group(2) else f"datetime2({min(int(m.group(1)), 7)})"), ""
    return "REFUSED", ""


# ---- the two read forms ---------------------------------------------------------
WIDE = re.compile(r"TIMESTAMP\([789]\)")
PLAIN_TS = re.compile(r"DATE|TIMESTAMP\([0-6]\)")
LTZ = re.compile(r"TIMESTAMP\(\d\) WITH LOCAL TIME ZONE")
RELABEL = "CASE WHEN {c} >= TIMESTAMP '1582-10-15' THEN {c} ELSE oracle_label_ts({c}) END"


def read_expr(name: str, dt: str) -> str:
    """The Oracle side of the generated SELECT (ADR 0008)."""
    q = f'"{name}"'
    if LTZ.fullmatch(dt):
        return f"SYS_EXTRACT_UTC({q})"
    if dt == "XMLTYPE":
        return f"XMLSERIALIZE(CONTENT {q} AS CLOB NO INDENT)"
    if WIDE.fullmatch(dt):
        return f"TO_CHAR({q}, 'SYYYY-MM-DD HH24:MI:SS.FF9')"
    return q


def generated_select(tname: str, meta: list[tuple]) -> str:
    cols = [f'{read_expr(m[0], m[1])} AS "{m[0]}"' if read_expr(m[0], m[1]) != f'"{m[0]}"' else f'"{m[0]}"' for m in meta]
    return "SELECT " + ", ".join(cols) + f' FROM "{ORA}"."{tname}"'


def stage_expr_query(name: str, dt: str) -> str:
    """The DuckDB side: what scoot does to each column the generated SELECT returns."""
    q = f'"{name}"'
    if LTZ.fullmatch(dt):  # arrives as a plain TIMESTAMP in UTC
        return f"timezone('UTC', {RELABEL.format(c=q)})"
    if WIDE.fullmatch(dt):  # arrives as text; BC years start with '-'; cut to microseconds
        return f"CASE WHEN {q} LIKE '-%' THEN NULL ELSE TRY_CAST(substr(ltrim({q}), 1, 26) AS TIMESTAMP) END"
    if PLAIN_TS.fullmatch(dt):
        return RELABEL.format(c=q)
    if dt == "FLOAT":
        return f"CAST({q} AS DOUBLE)"
    if dt == "JSON":
        return f"CAST({q} AS VARCHAR)"
    return q


def unloadable_expr(name: str, dt: str) -> str | None:
    """True for a value the check before writing must refuse (ADR 0002, ADR 0003)."""
    q = f'"{name}"'
    if WIDE.fullmatch(dt):
        return f"({q} IS NOT NULL AND ({stage_expr_query(name, dt)}) IS NULL)"
    if LTZ.fullmatch(dt) or PLAIN_TS.fullmatch(dt):
        return f"({q} IS NOT NULL AND oracle_label_date({q}) IS NULL)"
    return None


def stage_expr_catalog(col: str, duck_type: str) -> str:
    """What the catalog run did: relabel by DuckDB type."""
    if duck_type.startswith("TIMESTAMP WITH TIME ZONE"):
        return f"timezone('UTC', oracle_label_ts(timezone('UTC', \"{col}\")))"
    if duck_type == "TIMESTAMP_NS":
        return f'"{col}"'
    if duck_type.startswith("TIMESTAMP"):
        return RELABEL.format(c=f'"{col}"')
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
    for tname, columns in EXTRA_TABLES.items():
        c.ora_ddl(f"DROP TABLE IF EXISTS {ORA}.{tname} PURGE")
        c.ora_ddl(f"CREATE TABLE {ORA}.{tname} (ID NUMBER(4) NOT NULL, " + ", ".join(f"{n} {t}" for n, t, _, _ in columns) + ")")
        nrows = max(len(vs) for *_, vs in columns) + 1
        for i in range(1, nrows + 1):
            vals = [(vs[i - 1] if i - 1 < len(vs) else "NULL") for *_, vs in columns]
            c.ora_dml(f"INSERT INTO {ORA}.{tname} VALUES ({i}, {', '.join(vals)})")


def metadata(c: Conn, tname: str) -> list[tuple]:
    return c.ora_scan(
        f"""SELECT COLUMN_NAME, DATA_TYPE, DATA_LENGTH, CHAR_LENGTH, CHAR_USED, DATA_PRECISION, DATA_SCALE, NULLABLE
            FROM ALL_TAB_COLUMNS WHERE OWNER = '{ORA}' AND TABLE_NAME = '{tname}' ORDER BY COLUMN_ID"""
    )


def stage_text_of(c: Conn, stage: str, cols: list[Column]) -> dict:
    out = {}
    for row in c.q(f"SELECT ID, {', '.join(f'CAST(\"{col.name}\" AS VARCHAR)' for col in cols)} FROM {stage}"):
        for col, v in zip(cols, row[1:]):
            out[(row[0], col.name)] = v
    return out


def round_trip(c: Conn, md: list[str], tname: str, kinds: dict[str, str], truth_table: str | None = None,
               catalog: bool = True) -> None:
    meta = metadata(c, tname)
    types = {m[0]: m[1] for m in meta}
    sql = generated_select(tname, meta)
    md.append(f"\n## `{tname}`\n")
    md.append("The generated SELECT:\n")
    md.append("```sql\n" + sql.replace(", ", ",\n       ").replace(" FROM ", "\nFROM ") + "\n```\n")

    # ---- read through the generated query ----
    c.x("CREATE OR REPLACE TEMP TABLE raw AS SELECT * FROM oracle_query('ora', ?)", [sql])
    duck_q = dict(c.q("SELECT column_name, column_type FROM (DESCRIBE raw)"))
    cols = []
    for name, dt, dlen, clen, cused, prec, scale, _ in meta:
        if name == "ID":
            continue
        target, note = target_type(dt, clen, prec, scale, dlen)
        cols.append(Column(name, target, kinds[name], note))
    sel = ", ".join(f"{stage_expr_query(col.name, types[col.name])} AS \"{col.name}\"" for col in cols)
    c.x(f"CREATE OR REPLACE TEMP TABLE stage_q AS SELECT CAST(ID AS INT) AS ID, {sel} FROM raw")
    text_q = stage_text_of(c, "stage_q", cols)

    # ---- read through the attached catalog, as the earlier spike did ----
    duck_c, text_c, cat_error = {}, {}, None
    if catalog:
        try:
            duck_c = dict(c.q(f"SELECT column_name, column_type FROM (DESCRIBE o.{ORA}.{tname})"))
            csel = ", ".join(f"{stage_expr_catalog(col.name, duck_c[col.name])} AS \"{col.name}\"" for col in cols)
            c.x(f"CREATE OR REPLACE TEMP TABLE stage_c AS SELECT CAST(ID AS INT) AS ID, {csel} FROM o.{ORA}.{tname}")
            text_c = stage_text_of(c, "stage_c", cols)
        except Exception as exc:  # noqa: BLE001
            cat_error = first_line(exc)
            catalog = False

    md.append("### Metadata, read expression and derived target\n")
    md.append(table(
        ["column", "DATA_TYPE", "read as", "DuckDB type, catalog", "DuckDB type, generated query", "staged as", "target"],
        [(col.name, types[col.name],
          "the column" if read_expr(col.name, types[col.name]) == f'"{col.name}"' else f"`{read_expr(col.name, types[col.name])}`",
          duck_c.get(col.name, "not read"), duck_q[col.name],
          "as read" if stage_expr_query(col.name, types[col.name]) == f'"{col.name}"' else f"`{stage_expr_query(col.name, types[col.name])}`",
          col.target) for col in cols]))
    if cat_error:
        md.append(f"\nThe catalog read failed: {cat_error}\n")

    # ---- staged values: catalog against generated query ----
    if catalog:
        diffs = [(col.name, i, short(text_c.get((i, col.name)), 60), short(text_q.get((i, col.name)), 60))
                 for col in cols for i in sorted({k[0] for k in text_q}) if text_c.get((i, col.name)) != text_q.get((i, col.name))]
        md.append("\n### Staged values that differ between the two forms\n")
        md.append("Every staged cell cast to text in DuckDB, catalog read against generated query.\n")
        md.append(table(["column", "row", "staged from catalog", "staged from generated query"], diffs) if diffs
                  else "None: every staged cell is the same text.")

    # ---- the check before writing ----
    bad_rows: set[int] = set()
    crow = []
    for col in cols:
        e = unloadable_expr(col.name, types[col.name])
        if not e:
            continue
        printed = f'trim("{col.name}")' if WIDE.fullmatch(types[col.name]) else f'oracle_printed_date("{col.name}")'
        for i, p in c.q(f"SELECT CAST(ID AS INT), {printed} FROM raw WHERE {e} ORDER BY 1"):
            bad_rows.add(i)
            crow.append((col.name, i, p))
    if crow:
        truth_dates = {}
        dsel = ", ".join(f"TRIM(TO_CHAR({col.name}, 'SYYYY-MM-DD')) AS {col.name}" for col in cols if unloadable_expr(col.name, types[col.name]))
        dcols = [col.name for col in cols if unloadable_expr(col.name, types[col.name])]
        for row in c.ora_scan(f"SELECT ID, {dsel} FROM {ORA}.{tname}"):
            for n, v in zip(dcols, row[1:]):
                truth_dates[(int(row[0]), n)] = v
        md.append("\n### Values the check before writing refuses\n")
        md.append("A pipeline run would fail here. These rows are left out of the load below so the rest can be compared.\n")
        md.append(table(["column", "row", "reported as", "Oracle prints (date part)"], [(n, i, p, truth_dates[(i, n)]) for n, i, p in crow]))
        c.x(f"DELETE FROM stage_q WHERE ID IN ({', '.join(str(i) for i in sorted(bad_rows))})")

    # ---- round trip ----
    src = truth_table or tname
    tsel = ", ".join(f"{ORA_KIND[col.kind].format(c=col.name)} AS {col.name}" for col in cols)
    truth = {}
    for row in c.ora_scan(f"SELECT ID, {tsel} FROM {ORA}.{src}"):
        for col, v in zip(cols, row[1:]):
            truth[(int(row[0]), col.name)] = v
    ms_expr = lambda col: MS_KIND[col.kind].format(c=f"[{col.name}]")  # noqa: E731
    res_q = run_paths(c, tname.lower() + "_q", cols, truth, ms_expr, stage="stage_q")
    md.append("\n### Round trip through the generated query\n")
    md.extend(report(res_q, cols, text_q))
    if any(r.outcome != "loaded" for r in res_q):
        cols6 = [Column(col.name, col.target.replace("datetime2(7)", "datetime2(6)"), col.kind, col.note) for col in cols]
        res_6 = run_paths(c, tname.lower() + "_q6", cols6, truth, ms_expr, stage="stage_q")
        md.append("\n### Again, with `datetime2(6)` in place of `datetime2(7)`\n")
        md.append("Same staged rows; only the target columns' declared precision changes.\n")
        md.extend(report(res_6, cols6, text_q))
    if catalog:
        res_c = run_paths(c, tname.lower() + "_c", cols, truth, ms_expr, stage="stage_c")
        md.append("\n### Round trip through the catalog, same run\n")
        md.append(table(["path", "outcome", "rows in target", "columns with a mismatch"],
                        [(r.path, r.outcome, r.rows, ", ".join(sorted(r.mismatches)) or "none") for r in res_c]))
        md.append("\n### Cells that land differently\n")
        md.extend(diff_forms(res_c, res_q))


def probes(c: Conn, md: list[str]) -> None:
    """Read expressions on their own, where a failure would otherwise take a whole table with it."""
    t = f"{ORA}.RT_ORA_LTZ9"
    c.ora_ddl(f"DROP TABLE IF EXISTS {t} PURGE")
    c.ora_ddl(f"CREATE TABLE {t} (ID NUMBER(4), TL7 TIMESTAMP(7) WITH LOCAL TIME ZONE, TL9 TIMESTAMP(9) WITH LOCAL TIME ZONE)")
    vals = ["2020-06-15 01:02:03.123456789", "9999-12-31 23:59:59.999999999", "1500-03-01 00:00:00.123456789", "0001-01-01 00:00:00"]
    for i, v in enumerate(vals, start=1):
        # TL7 gets seven digits: nine would round 9999-12-31 into year 10000.
        e7, e9 = (f"FROM_TZ(TIMESTAMP '{x}', '+00:00')" for x in (v[:27], v))
        c.ora_dml(f"INSERT INTO {t} VALUES ({i}, {e7}, {e9})")
    md.append("\n## `TIMESTAMP(7–9) WITH LOCAL TIME ZONE`\n")
    md.append(
        "The decided expressions cover `TIMESTAMP WITH LOCAL TIME ZONE` and `TIMESTAMP(7–9)` separately. A local-time-zone "
        "column with 7 to 9 fractional digits is both. Rows: " + "; ".join(f"{i} = `{v} +00:00`" for i, v in enumerate(vals, 1)) + ".\n")
    rows = []
    for how, inner in [
        ("`SYS_EXTRACT_UTC(TL9)`, row 1 only", f"SELECT ID, SYS_EXTRACT_UTC(TL9) T FROM {t} WHERE ID = 1"),
        ("`SYS_EXTRACT_UTC(TL9)`, all rows", f"SELECT ID, SYS_EXTRACT_UTC(TL9) T FROM {t}"),
        ("`SYS_EXTRACT_UTC(TL7)`, all rows", f"SELECT ID, SYS_EXTRACT_UTC(TL7) T FROM {t}"),
        ("`TO_CHAR(SYS_EXTRACT_UTC(TL9), 'SYYYY-MM-DD HH24:MI:SS.FF9')`, all rows",
         f"SELECT ID, TO_CHAR(SYS_EXTRACT_UTC(TL9), 'SYYYY-MM-DD HH24:MI:SS.FF9') T FROM {t}"),
    ]:
        try:
            cc = Conn(mssql=False, unconstrained=UNCONSTRAINED)
            typ = cc.q("SELECT column_type FROM (DESCRIBE SELECT T FROM oracle_query('ora', ?))", [inner])[0][0]
            got = [r[0] for r in cc.q("SELECT CAST(T AS VARCHAR) FROM oracle_query('ora', ?) ORDER BY ID", [inner])]
            rows.append((how, typ, "; ".join(str(g) for g in got)))
        except Exception as exc:  # noqa: BLE001
            rows.append((how, "", "error: " + first_line(exc, 140)))
    md.append(table(["read as, through `oracle_query`", "DuckDB type", "values"], rows))


def main() -> None:
    c = Conn(unconstrained=UNCONSTRAINED)
    md = [f"# Oracle types through the generated query\n\n{versions_line(c)}\n"]
    build_source(c)
    kinds = {name: kind for name, _, kind, _ in COLUMNS}
    md.append("## Probe values\n")
    md.append("`RT_ORA` holds the same probe values as the catalog run.\n")
    md.append(
        table(["column", "Oracle type", "rows 1 to 5 (row 6 is all NULL)"],
              [(n, t, "; ".join(short(v, 60) for v in vs) or "the row's own ROWID") for n, t, _, vs in COLUMNS])
    )
    for tname, columns in EXTRA_TABLES.items():
        md.append(f"\n`{tname}` holds the cells the catalog could not read or read wrongly (the last row is all NULL):\n")
        md.append(table(["column", "Oracle type", "rows"], [(n, t, "; ".join(short(v, 70) for v in vs)) for n, t, _, vs in columns]))
    round_trip(c, md, "RT_ORA", kinds)
    for tname, col, _, kind, _ in LONG_TABLES:
        round_trip(c, md, tname, {col: kind}, truth_table=f"{tname}_T")
    for tname, columns in EXTRA_TABLES.items():
        # No catalog read: FLOAT(p <= 38) breaks the connection, and one wide timestamp outside 1677-2262 fails the read.
        round_trip(Conn(unconstrained=UNCONSTRAINED), md, tname, {n: k for n, _, k, _ in columns}, catalog=False)
    probes(c, md)
    (OUT / "oracle.md").write_text("\n".join(md) + "\n")
    print((OUT / "oracle.md").read_text())


if __name__ == "__main__":
    main()
