"""Shared setup for the code-page-fit spike.

Every connection detail comes from environment variables, so nothing about the
server lives in this repository:

    SCOOT_MS_HOST  SCOOT_MS_PORT  SCOOT_MS_DATABASE  SCOOT_MS_USER  SCOOT_MS_PASSWORD

SQL Server objects are created in the scoot_spike schema of SCOOT_MS_DATABASE.
"""

import os
import time
from pathlib import Path

import duckdb

MS = "scoot_spike"
OUT = Path(__file__).parent / "out"


def _env(name: str) -> str:
    try:
        return os.environ[name]
    except KeyError:
        raise SystemExit(f"missing environment variable {name}; see common.py") from None


def lit(value: str) -> str:
    """A single-quoted SQL literal."""
    return "'" + value.replace("'", "''") + "'"


class Conn:
    """A DuckDB connection with the SQL Server catalog attached."""

    def __init__(self):
        self.con = duckdb.connect()
        c = self.con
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

    def q(self, sql: str, params: list | None = None) -> list[tuple]:
        return self.con.execute(sql, params or []).fetchall()

    def ms_exec(self, sql: str) -> None:
        self.q(f"SELECT mssql_exec('ms', {lit(sql)})")
        self.q("SELECT mssql_invalidate_cache('ms')")

    def ms_scan(self, sql: str) -> list[tuple]:
        return self.q(f"SELECT * FROM mssql_scan('ms', {lit(sql)})")

    def versions(self) -> str:
        ext = self.q("SELECT extension_version FROM duckdb_extensions() WHERE extension_name = 'mssql'")[0][0]
        server = self.ms_scan("SELECT @@VERSION")[0][0].splitlines()[0].strip()
        return f"DuckDB {duckdb.__version__}, mssql {ext}. {server}."


def timed(fn):
    t = time.perf_counter()
    result = fn()
    return result, time.perf_counter() - t


def table(headers: list[str], rows: list[tuple]) -> str:
    """Render rows as a GitHub-flavoured Markdown table."""
    out = ["| " + " | ".join(headers) + " |", "|" + "---|" * len(headers)]
    for row in rows:
        cells = ["NULL" if v is None else str(v).replace("|", "\\|").replace("\n", " ") for v in row]
        out.append("| " + " | ".join(cells) + " |")
    return "\n".join(out)
