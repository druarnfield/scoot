#!/usr/bin/env python3
"""Prototype for issue #178: the Python routes a team writes a table into SQL
Server by, beside the mssql extension and the Go paths of spikes/go-bulk-write.

Throwaway. One run stages the same table bulkwrite stages (its statement comes
from `bulkwrite -stagesql`), makes the same empty typed heap, loads it by one
route on one connection, and prints one JSON line shaped like bulkwrite's.

    ./pywrite.py -shape fact -route pyodbc    pyodbc executemany, fast_executemany on
    ./pywrite.py -shape fact -route to_sql    pandas to_sql over SQLAlchemy and pyodbc, fast_executemany on
    ./pywrite.py -shape fact -route bcp       a tab-separated file written by DuckDB, then bcp in

The clock starts with the table staged in DuckDB and stops with the rows
committed, as it does for the extension, so it holds the route's own way of
getting rows out of DuckDB (prep_s) and the load proper (load_s).
"""
import argparse, json, os, resource, subprocess, sys, tempfile, time

ap = argparse.ArgumentParser()
ap.add_argument("-shape", default="fact")
ap.add_argument("-rows", type=int, default=0)
ap.add_argument("-route", required=True, choices=["pyodbc", "to_sql", "bcp"])
ap.add_argument("-batch", type=int, default=100_000, help="rows an executemany, a to_sql chunk or a bcp batch")
ap.add_argument("-db", default="scoot_bulkwrite")
ap.add_argument("-stage", default="", help="a file holding the output of `bulkwrite -shape S -stagesql`; default stage-S.json beside this script")
ap.add_argument("-utf16", action="store_true", help="bcp: turn the file into UTF-16 with iconv and load it with -w, not -c -C 65001")
ap.add_argument("-rep", type=int, default=0)
a = ap.parse_args()

host, port = os.environ["SCOOT_TEST_MSSQL_HOST"], os.environ["SCOOT_TEST_MSSQL_PORT"]
user, password = os.environ["SCOOT_TEST_MSSQL_USER"], os.environ["SCOOT_TEST_MSSQL_PASSWORD"]
TABLE = "scoot_spike.probe"
ODBC = (f"DRIVER={{ODBC Driver 18 for SQL Server}};SERVER={host},{port};DATABASE={a.db};"
        f"UID={user};PWD={{{password}}};Encrypt=yes;TrustServerCertificate=yes;APP=scoot-pywrite")

import duckdb, pymssql

sh = json.load(open(a.stage or os.path.join(os.path.dirname(os.path.abspath(__file__)), "stage-%s.json" % a.shape)))
rows = a.rows or sh["rows"]
cols = sh["columns"]
duck = duckdb.connect()
duck.execute(sh["stage"], [rows])

# The DDL and the measurements go over pymssql, apart from the load.
adm = pymssql.connect(server=host, port=int(port), user=user, password=password, database=a.db, autocommit=True)
def q(sql):
    c = adm.cursor(); c.execute(sql)
    try: return c.fetchall()
    except pymssql.OperationalError: return None
q("IF SCHEMA_ID('scoot_spike') IS NULL EXEC('CREATE SCHEMA scoot_spike')")
q("DROP TABLE IF EXISTS " + TABLE)
q(f"CREATE TABLE {TABLE} ({sh['ddl']})")
q("CHECKPOINT")
LOG = "SELECT SUM(num_of_bytes_written) FROM sys.dm_io_virtual_file_stats(DB_ID(), NULL) s JOIN sys.database_files f ON f.file_id = s.file_id WHERE f.type = 1"

def loadavg(): return " ".join(open("/proc/loadavg").read().split()[:3])
def rss(field):
    for l in open("/proc/self/status"):
        if l.startswith(field + ":"): return int(l.split()[1]) / 1024
def cpu():
    s, c = resource.getrusage(resource.RUSAGE_SELF), resource.getrusage(resource.RUSAGE_CHILDREN)
    return s.ru_utime + c.ru_utime, s.ru_stime + c.ru_stime

res = {"rep": a.rep, "shape": a.shape, "target": "heap", "path": "py", "route": a.route, "batch": a.batch,
       "conns": 1, "slices": 1, "rows": rows, "duckdb": duckdb.__version__, "python": sys.version.split()[0]}
try: open("/proc/self/clear_refs", "w").write("5")
except OSError: pass
res["rss_before_mib"] = rss("VmRSS")
log0 = q(LOG)[0][0]
res["loadavg_start"] = loadavg()
u0, s0 = cpu()
child_peak = 0
err = ""
t0 = time.perf_counter()
try:
    select = "SELECT %s FROM stage" % ", ".join(cols)
    if a.route == "pyodbc":
        import pyodbc
        res["driver"] = "pyodbc " + pyodbc.version
        data = duck.execute(select).fetchall()
        t1 = time.perf_counter()
        cn = pyodbc.connect(ODBC, autocommit=False)
        cur = cn.cursor()
        cur.fast_executemany = True
        ins = "INSERT INTO %s (%s) VALUES (%s)" % (TABLE, ", ".join(cols), ", ".join("?" * len(cols)))
        for i in range(0, len(data), a.batch):
            cur.executemany(ins, data[i:i + a.batch])
        cn.commit(); cn.close()
    elif a.route == "to_sql":
        import pandas, sqlalchemy, urllib.parse
        res["driver"] = "pandas %s, sqlalchemy %s" % (pandas.__version__, sqlalchemy.__version__)
        df = duck.execute(select).df()
        t1 = time.perf_counter()
        eng = sqlalchemy.create_engine("mssql+pyodbc:///?odbc_connect=" + urllib.parse.quote_plus(ODBC), fast_executemany=True)
        df.to_sql("probe", eng, schema="scoot_spike", if_exists="append", index=False, chunksize=a.batch)
        eng.dispose()
    else:
        # Character mode cannot tell an empty string from NULL, wants a bit as
        # 0 or 1 and binary as hex; the file is written to suit.
        types = {r[0]: r[1] for r in duck.execute("SELECT column_name, data_type FROM information_schema.columns WHERE table_name = 'stage'").fetchall()}
        def item(c):
            t = types[c]
            if t == "BOOLEAN": return f"CAST({c} AS TINYINT) AS {c}"
            if t == "BLOB": return f"hex({c}) AS {c}"
            return c
        tmp = tempfile.mkdtemp(prefix="scoot-bcp-")
        f = os.path.join(tmp, "probe.tsv")
        duck.execute("COPY (SELECT %s FROM stage) TO '%s' (FORMAT csv, DELIMITER '\t', HEADER false, NULL '', QUOTE '')" % (", ".join(item(c) for c in cols), f))
        mode = ["-c", "-C", "65001"]
        if a.utf16:
            # -c counts a varchar column's length in the file's UTF-8 bytes and
            # refuses a value that fits the column; -w does not.
            subprocess.run(["iconv", "-f", "UTF-8", "-t", "UTF-16LE", "-o", f + ".w", f], check=True)
            os.remove(f); f += ".w"; mode = ["-w"]
            res["bcp_mode"] = "utf16"
        res["file_mib"] = os.path.getsize(f) / (1 << 20)
        t1 = time.perf_counter()
        p = subprocess.run(["bcp", f"{a.db}.{TABLE}", "in", f, *mode, "-t", "\\t", "-S", f"{host},{port}", "-U", user, "-P", password,
                            "-u", "-b", str(a.batch), "-h", "TABLOCK", "-a", "16384", "-e", os.path.join(tmp, "bcp.err")],
                           capture_output=True, text=True)
        res["driver"] = "bcp"
        if p.returncode != 0 or "Error" in p.stdout:
            err = (p.stdout + p.stderr)[-600:]
        try:
            bad = open(os.path.join(tmp, "bcp.err"), errors="replace").read()
            if bad.strip(): err = err or bad[:600]
        except OSError: pass
        os.remove(f)
        child_peak = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss / 1024
except Exception as e:  # the run still reports what landed
    err = "%s: %s" % (type(e).__name__, str(e)[:600])
    t1 = locals().get("t1", time.perf_counter())
t2 = time.perf_counter()
u1, s1 = cpu()
res.update(seconds=t2 - t0, prep_s=t1 - t0, load_s=t2 - t1, rows_per_s=rows / (t2 - t0), user_s=u1 - u0, sys_s=s1 - s0,
           cpu_s=u1 - u0 + s1 - s0, cpu_cores=(u1 - u0 + s1 - s0) / (t2 - t0), peak_rss_mib=max(rss("VmHWM"), child_peak),
           loadavg_end=loadavg(), log_mib=(q(LOG)[0][0] - log0) / (1 << 20))
res["rows_landed"], res["checksum"] = q(f"SELECT COUNT_BIG(*), ISNULL(CHECKSUM_AGG(BINARY_CHECKSUM(*)), 0) FROM {TABLE}")[0]
# A checksum a column, and how many empty strings landed in each text column
# (BINARY_CHECKSUM does not tell an empty string from NULL).
res["col_checksums"] = dict(zip(cols, q("SELECT %s FROM %s" % (", ".join("ISNULL(CHECKSUM_AGG(BINARY_CHECKSUM(%s)), 0)" % c for c in cols), TABLE))[0]))
text = [r[0] for r in q("SELECT name FROM sys.columns WHERE object_id = OBJECT_ID('%s') AND system_type_id IN (167, 231, 175, 239)" % TABLE)]
if text:
    res["empty_strings"] = dict(zip(text, q("SELECT %s FROM %s" % (", ".join("SUM(CASE WHEN %s = '' THEN 1 ELSE 0 END)" % c for c in text), TABLE))[0]))
    res["empty_strings_staged"] = dict(zip(text, duck.execute("SELECT %s FROM stage" % ", ".join("count(*) FILTER (%s = '')" % c for c in text)).fetchall()[0]))
res["recovery"] = q("SELECT recovery_model_desc FROM sys.databases WHERE database_id = DB_ID()")[0][0]
if err: res["error"] = err
if not os.environ.get("KEEP"): q("DROP TABLE IF EXISTS " + TABLE)
print(json.dumps(res))
sys.exit(1 if err or res["rows_landed"] != rows else 0)
