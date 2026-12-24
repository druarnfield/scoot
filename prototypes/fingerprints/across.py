import duckdb, json, sys
c = duckdb.connect()
c.execute("SET threads=4"); c.execute("SET TimeZone='UTC'")
c.execute("""CREATE TABLE s AS SELECT
 (i%50)::INTEGER AS g,
 CASE WHEN i%11=0 THEN NULL ELSE i END::BIGINT AS big,
 (i%2=0) AS b, (i%200)::UTINYINT AS tiny,
 (i*1234567.8912)::DECIMAL(38,10) AS dec38, (i*1.5)::DECIMAL(9,2) AS dec9,
 (i*1e15/7)::DOUBLE AS dbl, (i/3.0)::FLOAT AS flt,
 (CASE WHEN i%3=0 THEN -0.0 ELSE i*0.1 END)::DOUBLE AS small,
 DATE '1750-01-01' + (i*7)::INTEGER AS d,
 TIMESTAMP '1899-12-31 23:59:59.123456' + to_seconds(i*86399) AS ts,
 (TIMESTAMP '2020-02-29 10:00:00.5' + to_seconds(i))::TIMESTAMPTZ AS tz,
 TIME '10:00:00.000001' + to_seconds(i%3600) AS t,
 md5(i::VARCHAR)::UUID AS u,
 encode('x' || i) AS bl,
 CASE i%5 WHEN 0 THEN 'n' WHEN 1 THEN '' WHEN 2 THEN 'Ærø|' || i WHEN 3 THEN '😀' ELSE NULL END AS v
 FROM range(20000) r(i)""")
col = [(n, t) for n, t, *_ in c.execute("DESCRIBE s").fetchall()]
def enc(n, t):
    if t == 'BOOLEAN': e = f"CASE WHEN {n} THEN '1' ELSE '0' END"
    elif t in ('FLOAT', 'DOUBLE'): e = f"CAST(CAST({n} + 0 AS BIT) AS VARCHAR)"
    elif t == 'DATE': e = f"CAST(datediff('day', DATE '1970-01-01', {n}) AS VARCHAR)"
    elif t.startswith('TIME'): e = f"CAST(epoch_us({n}) AS VARCHAR)"
    elif t == 'BLOB': e = f"hex({n})"
    elif t == 'VARCHAR': e = f"strlen({n}) || ':' || {n}"
    else: e = f"CAST({n} AS VARCHAR)"
    return f"coalesce({e}, 'n')"
def run(label, sql):
    try: return str(c.execute(sql).fetchone()[0])
    except Exception as e: return "ERR " + str(e).split("\n")[0][:90]
out = {}
row = "concat_ws('|', " + ", ".join(enc(n, t) for n, t in col) + ")"
plain = " || '|' || ".join(f"coalesce(CAST({n} AS VARCHAR), 'n')" for n, _ in col)
allc = ", ".join(n for n, _ in col)
def fold(h): return f"SELECT md5(string_agg(g || '=' || x, ',' ORDER BY g)) FROM (SELECT g, {h} AS x FROM s GROUP BY g)"
out['pinned md5'] = run('', fold(f"count(*) || '/' || sum(md5_number_lower({row})) || '/' || sum(md5_number_upper({row}))"))
out['pinned sha256'] = run('', fold(f"count(*) || '/' || sum(('0x' || substr(sha256({row}), 1, 16))::UBIGINT) || '/' || sum(('0x' || substr(sha256({row}), 17, 16))::UBIGINT)"))
out['md5 of CAST AS VARCHAR'] = run('', fold(f"sum(md5_number_lower({plain}))"))
out['built-in hash()'] = run('', fold(f"sum(hash({allc}))"))
for n, t in col:
    out['  hash() ' + t] = run('', fold(f"sum(hash({n}))"))
    out['  pinned ' + t+' '+n] = run('', fold(f"sum(md5_number_lower({enc(n,t)}))"))
    out['  cast ' + t+' '+n] = run('', fold(f"sum(md5_number_lower(coalesce(CAST({n} AS VARCHAR),'n')))"))
print(json.dumps(out))
