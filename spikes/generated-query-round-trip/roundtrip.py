"""The round trip itself, shared by the Oracle and SQL Server scripts.

A source table is read through DuckDB into a temp stage table, then written to
three SQL Server targets created from the derived definition, one per write path:

    stmt   INSERT ... SELECT of the probe rows (fewer than 1,000: sent as INSERT statements)
    bulk   INSERT ... SELECT of 250 copies of them (over 1,000: sent as a bulk load)
    bcp    COPY ... (FORMAT 'bcp', CREATE_TABLE false) of the same 250 copies

Each target is then compared with the source cell by cell. Both sides of every
comparison are text produced by their own server (see the KINDS in each script),
so a value is never judged by the path that moved it.
"""

from dataclasses import dataclass, field

from common import MS, Conn, first_line, norm_num, norm_text, norm_ts, short, table, timed

COPIES = 250
NORMALISE = {"num": norm_num, "ts": norm_ts, "tsltz": norm_ts}


@dataclass
class Column:
    name: str
    target: str  # SQL Server type, derived from metadata by the script
    kind: str  # how both sides are rendered to text for comparison
    note: str = ""


@dataclass
class Result:
    path: str
    outcome: str
    seconds: float
    rows: int
    mismatches: dict = field(default_factory=dict)  # column -> list of (id, source, target)


def create_target(c: Conn, name: str, cols: list[Column], clustered: str | None = None) -> str:
    full = f"{MS}.{name}"
    body = ",\n  ".join(["[copy_no] int NOT NULL", "[ID] int NOT NULL"] + [f"[{col.name}] {col.target} NULL" for col in cols])
    ddl = f"CREATE TABLE {full} (\n  {body}\n)"
    c.ms_exec(f"DROP TABLE IF EXISTS {full}")
    c.ms_exec(ddl)
    if clustered:
        c.ms_exec(f"CREATE CLUSTERED INDEX cx_{name} ON {full} ({clustered})")
    return ddl


def load(c: Conn, path: str, name: str, cols: list[Column], stage: str = "stage") -> tuple[str, float]:
    full = f"ms.{MS}.{name}"
    names = ", ".join(f'"{col.name}"' for col in cols)
    one = f"SELECT 0 AS copy_no, ID, {names} FROM {stage}"
    many = f"SELECT g.copy_no, s.ID, {names} FROM {stage} s, (SELECT range::INT AS copy_no FROM range({COPIES})) g"
    sql = {
        "stmt": f"INSERT INTO {full} {one}",
        "bulk": f"INSERT INTO {full} {many}",
        "bcp": f"COPY ({many}) TO '{full}' (FORMAT 'bcp', CREATE_TABLE false)",
    }[path]
    try:
        _, secs = timed(lambda: c.x(sql))
        return "loaded", secs
    except Exception as exc:  # noqa: BLE001
        return "failed: " + first_line(exc), 0.0


def compare(c: Conn, name: str, cols: list[Column], truth: dict, ms_expr) -> dict:
    """truth: {(id, column): text}. Returns {column: [(copy, id, source, target)]}."""
    sel = ", ".join(f"{ms_expr(col)} AS [{col.name}]" for col in cols)
    rows = c.ms_scan(f"SELECT copy_no, ID, {sel} FROM {MS}.{name}")
    out: dict = {}
    seen = set()
    for row in rows:
        copy_no, i = row[0], row[1]
        seen.add((copy_no, i))
        for col, got in zip(cols, row[2:]):
            norm = NORMALISE.get(col.kind, norm_text)
            want = truth[(i, col.name)]
            if norm(want) != norm(got):
                out.setdefault(col.name, []).append((copy_no, i, want, got))
    return out


def run_paths(c: Conn, base: str, cols: list[Column], truth: dict, ms_expr, paths=("stmt", "bulk", "bcp"), stage: str = "stage") -> list[Result]:
    results = []
    for path in paths:
        name = f"{base}_{path}"
        create_target(c, name, cols)
        outcome, secs = load(c, path, name, cols, stage)
        rows = c.ms_count(f"{MS}.{name}")
        mism = compare(c, name, cols, truth, ms_expr) if rows else {}
        results.append(Result(path, outcome, secs, rows, mism))
    return results


def report(results: list[Result], cols: list[Column], stage_text: dict) -> list[str]:
    md = []
    md.append(
        table(
            ["path", "outcome", "rows in target", "seconds", "columns with a mismatch"],
            [(r.path, r.outcome, r.rows, f"{r.seconds:.2f}", ", ".join(sorted(r.mismatches)) or "none") for r in results],
        )
    )
    md.append("\nPer column (a cell counts mismatching rows on that path; `-` means none):\n")
    rows = []
    for col in cols:
        rows.append(
            (col.name, col.target, col.kind, *[len(r.mismatches.get(col.name, [])) or "-" for r in results], col.note)
        )
    md.append(table(["column", "target type", "compared as", *[r.path for r in results], "note"], rows))
    detail = []
    for r in results:
        for colname, items in sorted(r.mismatches.items()):
            done = set()
            for copy_no, i, want, got in items:
                if i in done:
                    continue
                done.add(i)
                detail.append((r.path, colname, i, short(stage_text.get((i, colname))), short(want, 70), short(got, 70)))
    if detail:
        md.append("\nMismatches, one line per path, column and probe row (copies of a row behave alike):\n")
        md.append(table(["path", "column", "row", "DuckDB staged", "source server says", "target server says"], detail))
    return md


def cells(results: list[Result]) -> dict:
    """{(path, column, row): (source text, target text)} for every mismatching probe cell."""
    out = {}
    for r in results:
        for colname, items in r.mismatches.items():
            for _, i, want, got in items:
                out.setdefault((r.path, colname, i), (want, got))
    return out


def diff_forms(catalog: list[Result], query: list[Result]) -> list[str]:
    """Cells whose round-trip result differs between the catalog read and the generated query."""
    ok = {x.path for x, y in zip(catalog, query) if x.outcome == "loaded" and y.outcome == "loaded"}
    a = {k: v for k, v in cells(catalog).items() if k[0] in ok}
    b = {k: v for k, v in cells(query).items() if k[0] in ok}
    rows = []
    for key in sorted(set(a) | set(b)):
        if key in a and key in b and a[key][1] == b[key][1]:
            continue
        want = (a.get(key) or b.get(key))[0]
        rows.append((*key, short(want, 50),
                     short(a[key][1], 50) if key in a else "= source",
                     short(b[key][1], 50) if key in b else "= source"))
    loads = [(x.path, x.outcome, y.outcome) for x, y in zip(catalog, query) if x.outcome != y.outcome or x.rows != y.rows]
    md = []
    if loads:
        md.append("Paths where a load failed are left out of the cell comparison:\n")
        md.append(table(["path", "catalog load", "query load"], loads))
        md.append("")
    if rows:
        md.append(table(["path", "column", "row", "source server says", "target after catalog read", "target after generated query"], rows))
    else:
        md.append("No cell lands differently: both forms give the same target value in every cell on every compared path.")
    return md
