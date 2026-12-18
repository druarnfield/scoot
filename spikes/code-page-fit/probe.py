"""Which characters fit a varchar column's code page, and how DuckDB can test it."""

import codecs

from common import MS, OUT, Conn, lit, table, timed

# collation -> the Python codec for its code page (a stand-in for a table shipped with scoot)
COLLATIONS = {
    "SQL_Latin1_General_CP1_CI_AS": "cp1252",
    "Latin1_General_CI_AS": "cp1252",
    "SQL_Latin1_General_CP850_CI_AS": "cp850",
    "SQL_Latin1_General_CP437_CI_AS": "cp437",
    "Polish_CI_AS": "cp1250",
    "Cyrillic_General_CI_AS": "cp1251",
    "Greek_CI_AS": "cp1253",
    "Turkish_CI_AS": "cp1254",
    "Hebrew_CI_AS": "cp1255",
    "Arabic_CI_AS": "cp1256",
    "Lithuanian_CI_AS": "cp1257",
    "Vietnamese_CI_AS": "cp1258",
    "Thai_CI_AS": "cp874",
    "Japanese_CI_AS": "cp932",
    "Chinese_PRC_CI_AS": "cp936",
    "Korean_Wansung_CI_AS": "cp949",
    "Chinese_Taiwan_Stroke_CI_AS": "cp950",
    "Latin1_General_100_CI_AS_SC_UTF8": "utf-8",
}
BIN = "Latin1_General_100_BIN2"
SURR = "i NOT BETWEEN 55296 AND 57343"
NUMS = (
    "SELECT TOP (65536) CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) - 1 AS int) AS i "
    "FROM sys.all_columns a CROSS JOIN sys.all_columns b"
)


def fit_query(coll: str) -> str:
    """One row per BMP code point the collation's code page holds exactly, with its byte length."""
    return (
        f"WITH n AS ({NUMS}) SELECT i, CAST(DATALENGTH(v) AS int) AS bytes FROM "
        f"(SELECT i, CAST(NCHAR(i) COLLATE {coll} AS varchar(8)) AS v FROM n WHERE {SURR}) t "
        f"WHERE CAST(v AS nvarchar(8)) COLLATE {BIN} = NCHAR(i)"
    )


def ranges(points: list[int]) -> list[tuple[int, int]]:
    out: list[tuple[int, int]] = []
    for p in sorted(points):
        if out and p == out[-1][1] + 1:
            out[-1] = (out[-1][0], p)
        else:
            out.append((p, p))
    return out


def misfit_regex(points: list[int]) -> str:
    """A regular expression that matches any character outside the set."""
    body = "".join(f"\\x{{{a:x}}}" if a == b else f"\\x{{{a:x}}}-\\x{{{b:x}}}" for a, b in ranges(points))
    return f"[^{body}]"


def codec_fit(codec: str) -> set[int]:
    out = set()
    for i in range(65536):
        if 0xD800 <= i <= 0xDFFF:
            continue
        try:
            if chr(i).encode(codec).decode(codec) == chr(i):
                out.add(i)
        except (UnicodeError, LookupError):
            pass
    return out


def name(i: int) -> str:
    return f"U+{i:04X}"


def sample(points) -> str:
    pts = sorted(points)
    return " ".join(name(p) for p in pts[:8]) + (" …" if len(pts) > 8 else "")


def main() -> None:
    c = Conn()
    OUT.mkdir(exist_ok=True)
    md = ["# Code page fit", "", c.versions(), ""]
    dbcoll = c.ms_scan(
        "SELECT CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128)), "
        "CAST(COLLATIONPROPERTY(CAST(DATABASEPROPERTYEX(DB_NAME(), 'Collation') AS nvarchar(128)), 'CodePage') AS int)"
    )[0]
    md += [f"The database default collation is `{dbcoll[0]}`, code page {dbcoll[1]}, read with `DATABASEPROPERTYEX` and `COLLATIONPROPERTY`.", ""]

    # every BMP code point as a one-character string, for testing each expression exactly
    c.q(f"CREATE TABLE pts AS SELECT i::INT AS i, chr(i::INT) AS s FROM range(1, 65536) t(i) WHERE i NOT BETWEEN 55296 AND 57343")

    # ---- 1. what the server holds, asked with CAST -----------------------------
    fits: dict[str, dict[int, int]] = {}
    rows = []
    for coll, codec in COLLATIONS.items():
        cp = c.ms_scan(f"SELECT CAST(COLLATIONPROPERTY('{coll}', 'CodePage') AS int)")[0][0]
        got, secs = timed(lambda: c.ms_scan(fit_query(coll)))
        fit = dict(got)
        fits[coll] = fit
        by = {b: sum(1 for v in fit.values() if v == b) for b in sorted(set(fit.values()))}
        supp = c.ms_scan(
            f"SELECT CAST(CASE WHEN CAST(CAST(N'😀' COLLATE {coll} AS varchar(8)) AS nvarchar(8)) COLLATE {BIN} = N'😀' THEN 1 ELSE 0 END AS int)"
        )[0][0]
        rows.append((f"`{coll}`", cp, len(fit), len(ranges(list(fit))), ", ".join(f"{n} of {b}" for b, n in by.items()),
                     "fits" if supp else "does not fit", f"{secs * 1000:.0f} ms"))
    md += ["## 1. What each code page holds, asked of the server", "",
           "For every code point U+0000–U+FFFF outside the surrogates, the server casts `NCHAR(i)` to `varchar` in the collation and back, "
           "and keeps the ones that come back unchanged under a binary comparison. One query per collation; the time is the whole query, read into DuckDB.", "",
           table(["Collation", "Code page", "Code points that fit", "Ranges", "Bytes each (code points of n bytes)", "U+1F600", "Query time"], rows), ""]

    # ---- 2. the same question asked through the write path ---------------------
    rows = []
    for k, coll in enumerate(COLLATIONS):
        t = f"{MS}.cpf_{k}"
        c.ms_exec(f"IF OBJECT_ID('{t}') IS NOT NULL DROP TABLE {t}")
        c.ms_exec(f"CREATE TABLE {t} (i int NOT NULL, v varchar(8) COLLATE {coll} NULL)")
        c.q(f"INSERT INTO ms.{t} SELECT i, s FROM pts")
        landed = {r[0] for r in c.ms_scan(f"SELECT i FROM {t} WHERE CAST(v AS nvarchar(8)) COLLATE {BIN} = NCHAR(i)")}
        total = c.ms_scan(f"SELECT CAST(COUNT_BIG(*) AS int) FROM {t}")[0][0]
        cast = set(fits[coll]) - {0}
        changed = c.ms_scan(
            f"SELECT TOP 4 i, CAST(v AS nvarchar(8)) FROM {t} WHERE NOT (CAST(v AS nvarchar(8)) COLLATE {BIN} = NCHAR(i)) "
            f"AND CAST(v AS varbinary(8)) <> 0x3F ORDER BY CASE WHEN i IN (937, 8364, 8211, 65313) THEN 0 ELSE 1 END, i"
        )
        q = c.ms_scan(f"SELECT CAST(COUNT_BIG(*) AS int) FROM {t} WHERE CAST(v AS varbinary(8)) = 0x3F AND i <> 63")[0][0]
        rows.append((f"`{coll}`", total, len(landed), "same" if landed == cast else f"differs: {sample(landed ^ cast)}",
                     total - len(landed), q, "; ".join(f"{name(i)} → `{v}`" for i, v in changed)))
        c.ms_exec(f"DROP TABLE {t}")
    md += ["## 2. The same set through the bulk `INSERT`", "",
           "Every code point U+0001–U+FFFF outside the surrogates was written as a one-character string into a `varchar(8)` column of each collation "
           "with one bulk `INSERT` through the extension. No statement raised an error.", "",
           table(["Collation", "Rows written", "Landed unchanged", "Against the CAST set", "Landed changed", "…of which `?`", "Examples of a lookalike"], rows), ""]

    # ---- 3. a table shipped with scoot, against the server ---------------------
    rows = []
    for coll, codec in COLLATIONS.items():
        server = set(fits[coll])
        py = codec_fit(codec)
        rows.append((f"`{coll}`", codec, len(server), len(py), sample(server - py) or "none", sample(py - server) or "none"))
    md += ["## 3. A code page table from elsewhere, against the server", "",
           "Python's codec for the same code page stands in for a table built into scoot (Go's `x/text` tables were not run). "
           "A code point fits the codec when it encodes and decodes back to itself.", "",
           table(["Collation", "Codec", "Server", "Codec", "Server only", "Codec only"], rows), ""]

    # ---- 4. the test in DuckDB: exact? -----------------------------------------
    rows = []
    patterns = {}
    for coll in COLLATIONS:
        fit = list(fits[coll])
        pat = misfit_regex(fit)
        patterns[coll] = pat
        want = {i for i in range(1, 65536) if not 0xD800 <= i <= 0xDFFF} - set(fit)
        try:
            got = {r[0] for r in c.q("SELECT i FROM pts WHERE regexp_matches(s, ?)", [pat])}
            verdict = "exact" if got == want else f"wrong: {sample(got ^ want)}"
            emoji = c.q("SELECT regexp_matches('a😀b', ?)", [pat])[0][0]
        except Exception as e:  # noqa: BLE001
            verdict, emoji = f"error: {str(e).splitlines()[0][:100]}", None
        rows.append((f"`{coll}`", len(ranges(fit)), len(pat), verdict, emoji))
    md += ["## 4. A regular expression built from the server's set", "",
           "`regexp_matches(col, '[^…]')`, the class listing every range that fits. Tested against every BMP code point one at a time: "
           "it must flag exactly the code points the server does not hold. The last column is whether it flags `a😀b`.", "",
           table(["Collation", "Ranges", "Pattern length", "Flags exactly the misfits", "Flags U+1F600"], rows), ""]

    # ---- 5. cost ---------------------------------------------------------------
    n = 10_000_000
    c.q(f"""CREATE TABLE big AS SELECT
              'Customer ' || i || ' Straße Ünïcödé café ' || (i % 977) AS latin,
              'plain ascii text number ' || i || ' padded to forty ch' AS ascii,
              '顧客番号 ' || i || ' 東京都千代田区 カタカナ' AS cjk
            FROM range({n}) t(i)""")
    c.q(f"UPDATE big SET latin = latin || ' Ω', cjk = cjk || ' Ω' WHERE rowid = {n - 1}")
    rows = []

    def run(label, sql, params=None):
        best = min(timed(lambda: c.q(sql, params))[1] for _ in range(3))
        res = c.q(sql, params)[0]
        rows.append((label, f"{best:.2f} s", res))

    run("baseline: `max(length(col))`, Latin text", "SELECT max(length(latin)) FROM big")
    run("baseline: `max(length(col))`, ASCII text", "SELECT max(length(ascii)) FROM big")
    run("baseline: `max(length(col))`, Japanese text", "SELECT max(length(cjk)) FROM big")
    p1252, p932 = patterns["SQL_Latin1_General_CP1_CI_AS"], patterns["Japanese_CI_AS"]
    find = "SELECT count(*) FILTER (WHERE regexp_matches({col}, ?)), min({col}) FILTER (WHERE regexp_matches({col}, ?)) FROM big"
    run("code page 1252 class, ASCII text", find.format(col="ascii"), [p1252, p1252])
    run("code page 1252 class, Latin text", find.format(col="latin"), [p1252, p1252])
    run("code page 932 class, Japanese text", find.format(col="cjk"), [p932, p932])
    run("code page 932 class, Latin text", find.format(col="latin"), [p932, p932])
    pre = "SELECT count(*) FILTER (WHERE regexp_matches({col}, '[^\\x{{0}}-\\x{{7f}}]') AND regexp_matches({col}, ?)) FROM big"
    run("ASCII pre-filter, then 1252 class, ASCII text", pre.format(col="ascii"), [p1252])
    run("ASCII pre-filter, then 1252 class, Latin text", pre.format(col="latin"), [p1252])
    md += ["## 5. Cost on 10,000,000 rows", "",
           f"Three string columns of about 40 characters, {n:,} rows, in-memory DuckDB, best of three. One row of the Latin and Japanese columns carries `Ω`, "
           "which neither code page 1252 nor the search should miss (932 holds it). The result column is what the query returned.", "",
           table(["Query", "Time", "Result"], rows), ""]

    (OUT / "probe.md").write_text("\n".join(md))
    print("\n".join(md))


if __name__ == "__main__":
    main()
