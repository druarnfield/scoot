#!/usr/bin/env python3
"""Writes big.sql (makes the big files), a4.sql (reading and finding bad cells)
and a5.sql (row numbers). Run big.sql, then the others, in one directory
outside the repo: run-big.sh does it."""
N = 3_000_000
cols = [("id", "BIGINT", "i"), ("qty", "INTEGER", "(i * 7) % 1000"), ("code", "INTEGER", "(i * 13) % 99991"),
        ("big", "BIGINT", "i * 1000003"), ("price", "DECIMAL(18,2)", "((i % 100000) / 100)::DECIMAL(18,2)"),
        ("cost", "DECIMAL(18,4)", "((i % 77777) / 1000)::DECIMAL(18,4)"), ("rate", "DOUBLE", "(i % 1000) / 7.0"),
        ("day", "DATE", "DATE '2020-01-01' + (i % 2000)::INTEGER"), ("due", "DATE", "DATE '2021-01-01' + (i % 900)::INTEGER"),
        ("seen", "TIMESTAMP", "TIMESTAMP '2024-01-01' + to_seconds(i)"), ("sent", "TIMESTAMP", "TIMESTAMP '2025-01-01' + to_minutes(i % 500000)"),
        ("active", "BOOLEAN", "i % 3 = 0")]
cols += [(f"t{k}", "VARCHAR", f"'text {k} ' || (i * {k + 3}) % 5000") for k in range(1, 9)]
assert len(cols) == 20
gen = ", ".join(f"{e} AS {n}" for n, _, e in cols)
bad = ", ".join((f"CASE WHEN i IN (17, 1500000, 2999999) THEN 'oops' ELSE ({e})::VARCHAR END AS {n}" if n == "price" else
                 f"CASE WHEN i = 2000000 THEN '2026-02-30' ELSE ({e})::VARCHAR END AS {n}" if n == "due" else f"{e} AS {n}") for n, _, e in cols)
src = f"FROM range(1, {N + 1}) r(i)"
rn = "i AS id, 'name ' || i AS name, i % 100 AS amount"
br = "i AS id, CASE WHEN i % 5 = 0 THEN 'two' || chr(10) || 'lines, \"' || i || '\"' ELSE 'name ' || i END AS name, i % 100 AS amount"
big = [("wide.csv", f"COPY (SELECT {gen} {src}) TO 'wide.csv' (HEADER)"),
       ("wide_bad.csv", f"COPY (SELECT {bad} {src}) TO 'wide_bad.csv' (HEADER)"),
       ("rn.csv", f"COPY (SELECT {rn} {src}) TO 'rn.csv' (HEADER)"), ("rn.csv.gz", f"COPY (SELECT {rn} {src}) TO 'rn.csv.gz' (HEADER)"),
       ("breaks.csv", f"COPY (SELECT {br} {src}) TO 'breaks.csv' (HEADER)"), ("breaks.csv.gz", f"COPY (SELECT {br} {src}) TO 'breaks.csv.gz' (HEADER)")]

open("big.sql", "w").write("\n".join(f"-- {t}\n{q}\n" for t, q in big))

base = "auto_detect=false, delim=',', quote='\"', escape='\"', header=true"
text = "{" + ", ".join(f"'{n}':'VARCHAR'" for n, _, _ in cols) + "}"
typed = "{" + ", ".join(f"'{n}':'{t}'" for n, t, _ in cols) + "}"
conv = [(n, t) for n, t, _ in cols if t != "VARCHAR"]
casts = ", ".join(f"CAST({n} AS {t}) AS {n}" if t != "VARCHAR" else n for n, t, _ in cols)
staged = f"CREATE TABLE raw AS SELECT row_number() OVER () AS file_row, '%s' AS file_name, * FROM read_csv('%s', {base}, columns={text})"
one = "SELECT file_name, file_row, " + ", ".join(f"CASE WHEN TRY_CAST({n} AS {t}) IS NULL THEN {n} END AS bad_{n}" for n, t in conv) + \
    " FROM raw WHERE " + " OR ".join(f"(TRY_CAST({n} AS {t}) IS NULL AND {n} IS NOT NULL)" for n, t in conv) + " LIMIT 5"
each = " UNION ALL ".join(f"(SELECT '{n}' AS col, file_name, file_row, {n} AS value FROM raw WHERE TRY_CAST({n} AS {t}) IS NULL AND {n} IS NOT NULL LIMIT 5)" for n, t in conv)
allv = ", ".join(f"'{n}', TRY_CAST({n} AS {t}) IS NULL AND {n} IS NOT NULL" for n, t in conv)
a4 = []
for f in ("wide.csv", "wide_bad.csv"):
    a4.append(("typed " + f, f"CREATE TABLE typed AS SELECT * FROM read_csv('{f}', {base}, columns={typed})"))
    a4.append(("inline " + f, f"CREATE TABLE typed AS SELECT {casts} FROM read_csv('{f}', {base}, columns={text})"))
    a4.append(("staged " + f + " 1: read as text", staged % (f, f)))
    a4.append(("staged " + f + " 2: find, all columns in one scan", one))
    a4.append(("staged " + f + " 3: find, five for each column", each))
    a4.append(("staged " + f + " 4: convert into a second table", f"CREATE TABLE typed AS SELECT {casts} FROM raw"))
    a4.append(("reread " + f + " find straight from the file", one.replace("FROM raw", f"FROM (SELECT row_number() OVER () AS file_row, '{f}' AS file_name, * FROM read_csv('{f}', {base}, columns={text}))")))
f = "wide.csv"
read = f"FROM read_csv('{f}', {base}, columns={text})"
a4 += [("part text only", f"CREATE TABLE raw AS SELECT * {read}"),
       ("part text and row_number", f"CREATE TABLE raw AS SELECT row_number() OVER () AS file_row, * {read}"),
       ("part text and a sequence", f"CREATE SEQUENCE s; CREATE TABLE raw AS SELECT nextval('s') AS file_row, * {read}"),
       ("part text and a file name", f"CREATE TABLE raw AS SELECT '{f}' AS file_name, * {read}"),
       ("part typed and row_number", f"CREATE TABLE raw AS SELECT row_number() OVER () AS file_row, * FROM read_csv('{f}', {base}, columns={typed})"),
       ("part text, then rowid as the row number", f"CREATE TABLE raw AS SELECT * {read}; SELECT count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM raw")]
open("a4.sql", "w").write("\n".join(f"-- {t}\n{q}\n" for t, q in a4))

a5 = [("built in: file_row_number", "SELECT * FROM read_csv('rn.csv', " + base + ", file_row_number=true, columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}) LIMIT 3")]
rnc = "columns={'id':'VARCHAR','name':'VARCHAR','amount':'VARCHAR'}"
for f in ("rn.csv", "rn.csv.gz", "breaks.csv", "breaks.csv.gz"):
    for th in ("1", "4", "default"):
        for p in ("true", "false"):
            st = "RESET threads" if th == "default" else f"SET threads = {th}"
            read = f"read_csv('{f}', {base}, parallel={p}, {rnc})"
            a5.append((f"table {f} threads={th} parallel={p}", f"{st}; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM {read}; SELECT current_setting('threads') AS threads, count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong, count(*) FILTER (contains(name, chr(10))) AS with_breaks FROM t"))
            if p == "true":
                a5.append((f"sequence {f} threads={th} parallel={p}", f"{st}; CREATE OR REPLACE SEQUENCE s; CREATE OR REPLACE TABLE u AS SELECT nextval('s') AS n, * FROM {read}; SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM u"))
a5.append(("order not kept, rn.csv", f"RESET threads; SET preserve_insertion_order = false; CREATE OR REPLACE TABLE t AS SELECT row_number() OVER () AS n, * FROM read_csv('rn.csv', {base}, {rnc}); SELECT count(*) AS records, count(*) FILTER (n <> id::BIGINT) AS wrong FROM t"))
chk = "count(*) AS records, count(*) FILTER (rowid + 1 <> id::BIGINT) AS wrong FROM v"
for f in ("rn.csv", "rn.csv.gz", "breaks.csv", "breaks.csv.gz", "wide.csv"):
    for th in ("1", "4", "default"):
        st = "RESET threads" if th == "default" else f"SET threads = {th}"
        cc = f"columns={text}" if f == "wide.csv" else rnc
        a5.append((f"rowid {f} threads={th}", f"{st}; SET preserve_insertion_order = true; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('{f}', {base}, {cc}); SELECT {chk}"))
a5.append(("rowid, order not kept, wide.csv", f"RESET threads; SET preserve_insertion_order = false; CREATE OR REPLACE TABLE v AS SELECT * FROM read_csv('wide.csv', {base}, columns={text}); SELECT {chk}"))
open("a5.sql", "w").write("\n".join(f"-- {t}\n{q}\n" for t, q in a5))
