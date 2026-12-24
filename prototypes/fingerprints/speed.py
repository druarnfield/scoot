import duckdb, time, os
c = duckdb.connect(); c.execute("SET threads=16"); c.execute("SET memory_limit='16GB'")
def best(sql, n=2):
    b=1e9
    for _ in range(n):
        t=time.time(); c.execute("CREATE OR REPLACE TEMP TABLE o AS "+sql); b=min(b,time.time()-t)
    return b
print("load", os.getloadavg())
def cols(k): # a third each: numbers, decimals/dates, text
    out=[]
    for j in range(k):
        out.append([f"(i*{j+3})::BIGINT", f"((i*{j+7})%1000003)::DECIMAL(18,4)", f"DATE '2000-01-01'+((i*{j+1})%9000)::INTEGER", f"'value '||((i*{j+11})%100003)"][j%4]+f" AS c{j}")
    return ", ".join(out)
def enc(j): return [f"CAST(c{j} AS VARCHAR)",f"CAST(c{j} AS VARCHAR)",f"CAST(datediff('day', DATE '1970-01-01', c{j}) AS VARCHAR)",f"strlen(c{j})||':'||c{j}"][j%4]
def row(k): return "concat_ws('|',"+",".join(f"coalesce({enc(j)},'n')" for j in range(k))+")"
md5=lambda k:f"sum(md5_number_lower({row(k)})) a, sum(md5_number_upper({row(k)})) b"
N=1_000_000
for k in (10,30,100):
    n = N if k<100 else 300_000
    c.execute(f"CREATE OR REPLACE TABLE s AS SELECT i%10000 AS g, {cols(k)} FROM range({n}) r(i)")
    r=row(k); per=1e6/n
    res={'count only':best("SELECT g,count(*) n FROM s GROUP BY g"),
     'md5':best(f"SELECT g,count(*) n,{md5(k)} FROM s GROUP BY g"),
     'sha256':best(f"SELECT g,count(*) n,sum(('0x'||substr(h,1,16))::UBIGINT) a,sum(('0x'||substr(h,17,16))::UBIGINT) b FROM (SELECT g,sha256({r}) h FROM s) GROUP BY g"),
     'hash()':best(f"SELECT g,count(*) n,sum(hash({','.join(f'c{j}' for j in range(k))})) a FROM s GROUP BY g"),
     'md5+sha256 at once':best(f"SELECT g,count(*) n,sum(md5_number_lower(t)) a,sum(md5_number_upper(t)) b,sum(('0x'||substr(h,1,16))::UBIGINT) d,sum(('0x'||substr(h,17,16))::UBIGINT) e FROM (SELECT g,t,sha256(t) h FROM (SELECT g,{r} t FROM s)) GROUP BY g"),
     'md5 sorted list':best(f"SELECT g,count(*) n,md5(string_agg(h,'' ORDER BY h)) a FROM (SELECT g,md5({r}) h FROM s) GROUP BY g",1)}
    print(k,"columns, s per million rows:",{a:round(b*per,3) for a,b in res.items()},flush=True)
N=2_000_000
c.execute(f"CREATE OR REPLACE TABLE s AS SELECT i AS i, {cols(10)} FROM range({N}) r(i)")
for g in (100,10_000,1_000_000):
    print(g,"groups, 2M rows x 10 cols, s total:",{'md5 sum':round(best(f"SELECT i%{g} g,count(*) n,{md5(10)} FROM s GROUP BY 1",2),2),'sorted list':round(best(f"SELECT i%{g} g,md5(string_agg(h,'' ORDER BY h)) a FROM (SELECT i,md5({row(10)}) h FROM s) GROUP BY 1",1),2)},flush=True)
print("load", os.getloadavg())
