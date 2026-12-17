"""Shared connection setup for the Oracle early-date spike.

Every connection detail comes from environment variables, so nothing about the
servers lives in this repository:

    SCOOT_ORA_HOST  SCOOT_ORA_PORT  SCOOT_ORA_SERVICE  SCOOT_ORA_USER  SCOOT_ORA_PASSWORD
    SCOOT_MS_HOST   SCOOT_MS_PORT   SCOOT_MS_DATABASE  SCOOT_MS_USER   SCOOT_MS_PASSWORD

The Oracle user and the SQL Server schema are both `scoot_spike`.
"""

import os

import duckdb

MS_SCHEMA = "scoot_spike"

# Turns a value read through oracle_scanner back into the date Oracle printed.
# The value arrives on the right day (same Julian day number) but labelled in the
# proleptic Gregorian calendar; before 1582-10-15 Oracle labels days in the Julian
# calendar. This recomputes the Julian-calendar label from the day number
# (Richards' algorithm) and keeps the time of day. NULL where the Julian label is
# not a date DuckDB has (29 February of years divisible by 100 but not by 400), and
# NULL before Oracle 0001-01-01 (DuckDB 0001-12-30 BC), where it is not defined.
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
"""


def _env(name: str) -> str:
    try:
        return os.environ[name]
    except KeyError:
        raise SystemExit(f"missing environment variable {name}; see common.py") from None


def _q(value: str) -> str:
    return value.replace("'", "''")


def connect(oracle: bool = True, mssql: bool = True) -> duckdb.DuckDBPyConnection:
    con = duckdb.connect()
    if oracle:
        con.execute("INSTALL oracle_scanner FROM community; LOAD oracle_scanner;")
        con.execute(
            f"""CREATE OR REPLACE SECRET ora (TYPE oracle,
                HOST '{_q(_env("SCOOT_ORA_HOST"))}', PORT {int(_env("SCOOT_ORA_PORT"))},
                SERVICE_NAME '{_q(_env("SCOOT_ORA_SERVICE"))}',
                USER '{_q(_env("SCOOT_ORA_USER"))}', PASSWORD '{_q(_env("SCOOT_ORA_PASSWORD"))}')"""
        )
        con.execute("ATTACH 'ora' AS o (TYPE oracle_scanner)")
    if mssql:
        con.execute("INSTALL mssql FROM community; LOAD mssql;")
        con.execute(
            f"""CREATE OR REPLACE SECRET ms_secret (TYPE mssql,
                host '{_q(_env("SCOOT_MS_HOST"))}', port {int(_env("SCOOT_MS_PORT"))},
                database '{_q(_env("SCOOT_MS_DATABASE"))}',
                user '{_q(_env("SCOOT_MS_USER"))}', password '{_q(_env("SCOOT_MS_PASSWORD"))}',
                trust_server_certificate true)"""
        )
        con.execute("ATTACH '' AS ms (TYPE mssql, SECRET ms_secret)")
    return con


def versions(con: duckdb.DuckDBPyConnection) -> str:
    rows = con.execute(
        """SELECT extension_name || ' ' || extension_version FROM duckdb_extensions()
           WHERE loaded AND extension_name IN ('mssql', 'oracle_scanner') ORDER BY 1"""
    ).fetchall()
    return f"DuckDB {duckdb.__version__}, " + ", ".join(r[0] for r in rows)


def table(headers: list[str], rows: list[tuple]) -> str:
    """Render rows as a GitHub-flavoured Markdown table."""
    out = ["| " + " | ".join(headers) + " |", "|" + "---|" * len(headers)]
    for row in rows:
        out.append("| " + " | ".join("NULL" if v is None else str(v) for v in row) + " |")
    return "\n".join(out)
