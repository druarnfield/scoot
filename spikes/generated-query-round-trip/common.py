"""Shared setup for the generated-query round-trip spike.

Every connection detail comes from environment variables, so nothing about the
servers lives in this repository:

    SCOOT_ORA_HOST  SCOOT_ORA_PORT  SCOOT_ORA_SERVICE  SCOOT_ORA_USER  SCOOT_ORA_PASSWORD
    SCOOT_MS_HOST   SCOOT_MS_PORT   SCOOT_MS_DATABASE  SCOOT_MS_USER   SCOOT_MS_PASSWORD

Oracle objects are created in the SCOOT_SPIKE schema (the connecting user needs
rights there); SQL Server objects in the scoot_spike schema of SCOOT_MS_DATABASE.
"""

import os
import re
import time
from decimal import Decimal, InvalidOperation
from pathlib import Path

import duckdb

ORA = "SCOOT_SPIKE"
MS = "scoot_spike"
OUT = Path(__file__).parent / "out"

# From spikes/oracle-early-dates: rebuilds the date Oracle prints from the day
# number for anything before 1582-10-15. NULL on the twelve Julian-only leap days
# and before Oracle 0001-01-01.
MACROS = """
CREATE OR REPLACE MACRO oracle_label_date(ts) AS (
  CASE WHEN ts >= TIMESTAMP '1582-10-15' THEN CAST(ts AS DATE)
       WHEN julian(CAST(ts AS DATE)) < 1721424 THEN NULL ELSE (
    SELECT TRY_CAST(format('{:04d}-{:02d}-{:02d}',
             (e // 1461) - 4716 + (14 - mo) // 12, mo, (h % 153) // 5 + 1) AS DATE)
    FROM (SELECT e, h, ((h // 153 + 2) % 12) + 1 AS mo
          FROM (SELECT e, 5 * ((e % 1461) // 4) + 2 AS h
                FROM (SELECT 4 * (CAST(julian(CAST(ts AS DATE)) AS BIGINT) + 1401) + 3 AS e)))
  ) END
);
CREATE OR REPLACE MACRO oracle_label_ts(ts) AS (
  oracle_label_date(ts) + (ts - date_trunc('day', ts))
);

-- Oracle's printed date for any DuckDB value read from Oracle, as text, including
-- BC years (Oracle's -0001 is astronomical year -1; it has no year 0) and the twelve
-- Julian-only 29 Februaries. Same arithmetic as oracle_label_date, without the cast.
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


def _env(name: str) -> str:
    try:
        return os.environ[name]
    except KeyError:
        raise SystemExit(f"missing environment variable {name}; see common.py") from None


def lit(value: str) -> str:
    """A single-quoted SQL literal."""
    return "'" + value.replace("'", "''") + "'"


class Conn:
    """A DuckDB connection with the Oracle and SQL Server catalogs attached."""

    def __init__(self, oracle: bool = True, mssql: bool = True, unconstrained: str | None = None):
        self.con = duckdb.connect()
        c = self.con
        if oracle:
            c.execute("INSTALL oracle_scanner FROM community; LOAD oracle_scanner;")
            if unconstrained:
                c.execute(f"SET oracle_unconstrained_number = {lit(unconstrained)}")
            c.execute(
                f"""CREATE OR REPLACE SECRET ora (TYPE oracle,
                    HOST {lit(_env("SCOOT_ORA_HOST"))}, PORT {int(_env("SCOOT_ORA_PORT"))},
                    SERVICE_NAME {lit(_env("SCOOT_ORA_SERVICE"))},
                    USER {lit(_env("SCOOT_ORA_USER"))}, PASSWORD {lit(_env("SCOOT_ORA_PASSWORD"))})"""
            )
            c.execute("ATTACH 'ora' AS o (TYPE oracle_scanner)")
        if mssql:
            c.execute("INSTALL mssql FROM community; LOAD mssql;")
            c.execute("SET mssql_query_timeout = 0")
            c.execute(
                f"""CREATE OR REPLACE SECRET ms_secret (TYPE mssql,
                    host {lit(_env("SCOOT_MS_HOST"))}, port {int(_env("SCOOT_MS_PORT"))},
                    database {lit(_env("SCOOT_MS_DATABASE"))},
                    user {lit(_env("SCOOT_MS_USER"))}, password {lit(_env("SCOOT_MS_PASSWORD"))},
                    trust_server_certificate true)"""
            )
            c.execute("ATTACH '' AS ms (TYPE mssql, SECRET ms_secret)")
            self.ms_exec(f"IF SCHEMA_ID('{MS}') IS NULL EXEC('CREATE SCHEMA {MS}')")
        c.execute(MACROS)

    def q(self, sql: str, params: list | None = None) -> list[tuple]:
        return self.con.execute(sql, params or []).fetchall()

    def x(self, sql: str, params: list | None = None) -> None:
        self.con.execute(sql, params or [])

    # ---- Oracle ---------------------------------------------------------------
    def ora_ddl(self, sql: str) -> None:
        self.q("SELECT * FROM oracle_execute_admin('ora', ?)", [sql])

    def ora_dml(self, sql: str) -> None:
        self.q("SELECT * FROM oracle_execute('ora', ?)", [sql])

    def ora_scan(self, sql: str) -> list[tuple]:
        return self.q("SELECT * FROM oracle_query('ora', ?)", [sql])

    # ---- SQL Server -----------------------------------------------------------
    def ms_exec(self, sql: str) -> None:
        self.q(f"SELECT mssql_exec('ms', {lit(sql)})")
        self.q("SELECT mssql_invalidate_cache('ms')")

    def ms_scan(self, sql: str) -> list[tuple]:
        return self.q(f"SELECT * FROM mssql_scan('ms', {lit(sql)})")

    def ms_count(self, table: str) -> int:
        return self.ms_scan(f"SELECT COUNT_BIG(*) FROM {table}")[0][0]

    def versions(self) -> str:
        rows = self.q(
            """SELECT extension_name || ' ' || extension_version FROM duckdb_extensions()
               WHERE loaded AND extension_name IN ('mssql', 'oracle_scanner') ORDER BY 1"""
        )
        return f"DuckDB {duckdb.__version__}, " + ", ".join(r[0] for r in rows)


def versions_line(c: Conn) -> str:
    parts = [c.versions()]
    try:
        parts.append(c.ora_scan("SELECT BANNER_FULL FROM V$VERSION")[0][0].splitlines()[0])
    except Exception:  # noqa: BLE001
        pass
    try:
        parts.append(c.ms_scan("SELECT @@VERSION")[0][0].splitlines()[0].strip())
    except Exception:  # noqa: BLE001
        pass
    return ". ".join(parts) + "."


def timed(fn):
    t = time.perf_counter()
    result = fn()
    return result, time.perf_counter() - t


def first_line(exc: BaseException, width: int = 160) -> str:
    text = str(exc).strip().splitlines()[0]
    text = re.sub(r"\s+", " ", text)
    return text[:width] + ("…" if len(text) > width else "")


def table(headers: list[str], rows: list[tuple]) -> str:
    """Render rows as a GitHub-flavoured Markdown table."""
    out = ["| " + " | ".join(headers) + " |", "|" + "---|" * len(headers)]
    for row in rows:
        cells = ["NULL" if v is None else str(v).replace("|", "\\|").replace("\n", " ") for v in row]
        out.append("| " + " | ".join(cells) + " |")
    return "\n".join(out)


def short(v, width: int = 48):
    if v is None:
        return None
    s = str(v)
    return s if len(s) <= width else s[: width - 1] + "…"


# ---- canonical forms ----------------------------------------------------------
# Each side of a comparison is produced as text by its own server, then
# normalised here so that equal values compare equal.


def norm_num(s):
    if s is None:
        return None
    try:
        d = Decimal(s.strip())
    except InvalidOperation:
        return "unparseable:" + s
    if d == 0:
        return "0"
    return format(d.normalize(), "f")


def norm_ts(s):
    """'[-]YYYY-MM-DD HH:MI:SS[.fffffffff]' -> fraction padded to 9 digits."""
    if s is None:
        return None
    s = s.strip()
    m = re.fullmatch(r"(-?\d{4}-\d\d-\d\d) (\d\d:\d\d:\d\d)(?:\.(\d+))?", s)
    if not m:
        return "unparseable:" + s
    return f"{m.group(1)} {m.group(2)}.{(m.group(3) or '').ljust(9, '0')}"


def norm_text(s):
    return None if s is None else s.strip().upper()
