import json,sys,statistics as st,collections
g=collections.OrderedDict()
for l in open(sys.argv[1]):
    d=json.loads(l); k=(d['rows'],d['mech'],d['readers'],d['bulk']); g.setdefault(k,[]).append(d)
print("| rows | mech | readers | bulk row | rows/s median (min-max) | allocs/row | heap B/row | first row s | RSS after create MiB | peak RSS MiB | load start-end |")
print("|---|---|---|---|---|---|---|---|---|---|---|")
for k,v in g.items():
    r=[x['rows_per_s'] for x in v]
    print(f"| {k[0]:,} | {k[1]} | {k[2]} | {'yes' if k[3] else 'no'} | {st.median(r):,.0f} ({min(r):,.0f}-{max(r):,.0f}) | {st.median([x['allocs_per_row'] for x in v]):.1f} | {st.median([x['heap_bytes_per_row'] for x in v]):.0f} | {st.median([x['first_row_s'] for x in v]):.2f} | {st.median([x['rss_after_create_mib'] for x in v]):.0f} | {st.median([x['peak_rss_mib'] for x in v]):.0f} | {min(float(x['loadavg_start'].split()[0]) for x in v):.1f}-{max(float(x['loadavg_end'].split()[0]) for x in v):.1f} |")
s={json.dumps(x['sum'],sort_keys=True) for vv in g.values() for x in vv if x['rows']==2000000}
print("distinct 2M checksums:",len(s))
s={json.dumps(x['sum'],sort_keys=True) for vv in g.values() for x in vv if x['rows']==5000000}
print("distinct 5M checksums:",len(s))
