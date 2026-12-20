#!/usr/bin/env python3
"""Prototype for issue #178: the Python routes a team reads a table by, beside
the extensions and the Go drivers of spikes/read-rate.

Throwaway. One run reads one of read-rate's tables (set up by `readrate
-setup`) by one route on one connection and prints one JSON line shaped like
readrate's.

    ./pyread.py -db mssql -shape fact -route pyodbc     cursor.fetchmany, rows dropped
    ./pyread.py -db mssql -shape fact -route pymssql    the same over pymssql
    ./pyread.py -db mssql -shape fact -route read_sql   pandas.read_sql over SQLAlchemy and pyodbc, the frame kept
    ./pyread.py -db ora -shape fact -route oracledb     python-oracledb thin, cursor.fetchmany, rows dropped
    ./pyread.py -db ora -shape fact -route read_sql     pandas.read_sql over SQLAlchemy and python-oracledb thin

A row fetch drops each batch once fetched, as readrate's `discard` does, so it
is the driver's fetch alone and lands nothing; read_sql ends with the whole
table in a DataFrame. The extension ends with the table in DuckDB.
"""
import argparse, json, os, resource, sys, time

ap = argparse.ArgumentParser()
ap.add_argument("-db", required=True, choices=["mssql", "ora"])
ap.add_argument("-shape", default="fact")
ap.add_argument("-route", required=True, choices=["pyodbc", "pymssql", "oracledb", "read_sql"])
ap.add_argument("-fetch", type=int, default=10_000, help="rows a fetchmany")
ap.add_argument("-arraysize", type=int, default=0, help="oracledb: cursor.arraysize and prefetchrows; 0 is the driver's default (100)")
ap.add_argument("-rep", type=int, default=0)
a = ap.parse_args()
env = os.environ.get

if a.db == "mssql":
    host, port = env("SCOOT_TEST_MSSQL_HOST", "127.0.0.1"), env("SCOOT_TEST_MSSQL_PORT", "11433")
    user, password = env("SCOOT_TEST_MSSQL_USER", "sa"), os.environ["SCOOT_TEST_MSSQL_PASSWORD"]
    query = "SELECT * FROM scoot_rr." + a.shape
    ODBC = (f"DRIVER={{ODBC Driver 18 for SQL Server}};SERVER={host},{port};DATABASE=scoot_readrate;"
            f"UID={user};PWD={{{password}}};Encrypt=yes;TrustServerCertificate=yes;APP=scoot-pyread")
else:
    host, port = env("SCOOT_TEST_ORACLE_HOST", "127.0.0.1"), int(env("SCOOT_TEST_ORACLE_PORT", "11521"))
    service, user = env("SCOOT_TEST_ORACLE_SERVICE", "XEPDB1"), env("SCOOT_TEST_ORACLE_USER", "system")
    password = os.environ["SCOOT_TEST_ORACLE_PASSWORD"]
    query = "SELECT * FROM SCOOT_RR." + a.shape.upper()

def loadavg(): return " ".join(open("/proc/loadavg").read().split()[:3])
def rss(field):
    for l in open("/proc/self/status"):
        if l.startswith(field + ":"): return int(l.split()[1]) / 1024

res = {"rep": a.rep, "db": a.db, "shape": a.shape, "path": "py", "route": a.route, "python": sys.version.split()[0]}
if a.arraysize: res["arraysize"] = a.arraysize

def drain(cur):
    """Fetches every row and drops it; keeps the Python type of each column's first value."""
    n, types = 0, None
    while True:
        batch = cur.fetchmany(a.fetch)
        if not batch: break
        if types is None: types = [None] * len(batch[0])
        if None in types or "LOB" in types:
            for row in batch:
                for i, v in enumerate(row):
                    if types[i] is None and v is not None: types[i] = type(v).__name__
                    if types[i] == "LOB" and v is not None: v.read()  # a locator is not the value
        n += len(batch)
    return n, types

try: open("/proc/self/clear_refs", "w").write("5")
except OSError: pass
res["rss_before_mib"] = rss("VmRSS")
res["loadavg_start"] = loadavg()
ru0 = resource.getrusage(resource.RUSAGE_SELF)
t0 = time.perf_counter()
n, types = 0, None
try:
    if a.route == "pyodbc":
        import pyodbc
        res["driver"] = "pyodbc " + pyodbc.version
        cn = pyodbc.connect(ODBC); res["connect_s"] = time.perf_counter() - t0
        cur = cn.cursor(); cur.execute(query)
        n, types = drain(cur)
    elif a.route == "pymssql":
        import pymssql
        res["driver"] = "pymssql " + pymssql.__version__
        cn = pymssql.connect(server=host, port=int(port), user=user, password=password, database="scoot_readrate")
        res["connect_s"] = time.perf_counter() - t0
        cur = cn.cursor(); cur.execute(query)
        n, types = drain(cur)
    elif a.route == "oracledb":
        import oracledb
        res["driver"] = "oracledb %s thin" % oracledb.__version__
        cn = oracledb.connect(user=user, password=password, host=host, port=port, service_name=service)
        res["connect_s"] = time.perf_counter() - t0
        cur = cn.cursor()
        if a.arraysize: cur.arraysize = cur.prefetchrows = a.arraysize
        cur.execute(query)
        n, types = drain(cur)
    else:
        import pandas, sqlalchemy, urllib.parse
        res["driver"] = "pandas %s, sqlalchemy %s" % (pandas.__version__, sqlalchemy.__version__)
        if a.db == "mssql":
            eng = sqlalchemy.create_engine("mssql+pyodbc:///?odbc_connect=" + urllib.parse.quote_plus(ODBC))
        else:
            eng = sqlalchemy.create_engine(sqlalchemy.engine.URL.create("oracle+oracledb", username=user, password=password,
                                                                         host=host, port=port, query={"service_name": service}))
        with eng.connect() as cn:
            df = pandas.read_sql(sqlalchemy.text(query), cn)
        n, types = len(df), [str(t) for t in df.dtypes]
        res["frame_mib"] = float(df.memory_usage(deep=False).sum()) / (1 << 20)
except Exception as e:
    res["error"] = "%s: %s" % (type(e).__name__, str(e)[:600])
seconds = time.perf_counter() - t0
ru1 = resource.getrusage(resource.RUSAGE_SELF)
res.update(rows=n, seconds=seconds, rows_per_s=n / seconds, user_s=ru1.ru_utime - ru0.ru_utime, sys_s=ru1.ru_stime - ru0.ru_stime,
           peak_rss_mib=rss("VmHWM"), loadavg_end=loadavg(), types=types)
res["cpu_s"] = res["user_s"] + res["sys_s"]
res["cpu_cores"] = res["cpu_s"] / seconds
print(json.dumps(res))
sys.exit(1 if "error" in res else 0)
