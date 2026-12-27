-- wide.csv
COPY (SELECT i AS id, (i * 7) % 1000 AS qty, (i * 13) % 99991 AS code, i * 1000003 AS big, ((i % 100000) / 100)::DECIMAL(18,2) AS price, ((i % 77777) / 1000)::DECIMAL(18,4) AS cost, (i % 1000) / 7.0 AS rate, DATE '2020-01-01' + (i % 2000)::INTEGER AS day, DATE '2021-01-01' + (i % 900)::INTEGER AS due, TIMESTAMP '2024-01-01' + to_seconds(i) AS seen, TIMESTAMP '2025-01-01' + to_minutes(i % 500000) AS sent, i % 3 = 0 AS active, 'text 1 ' || (i * 4) % 5000 AS t1, 'text 2 ' || (i * 5) % 5000 AS t2, 'text 3 ' || (i * 6) % 5000 AS t3, 'text 4 ' || (i * 7) % 5000 AS t4, 'text 5 ' || (i * 8) % 5000 AS t5, 'text 6 ' || (i * 9) % 5000 AS t6, 'text 7 ' || (i * 10) % 5000 AS t7, 'text 8 ' || (i * 11) % 5000 AS t8 FROM range(1, 3000001) r(i)) TO 'wide.csv' (HEADER)

-- wide_bad.csv
COPY (SELECT i AS id, (i * 7) % 1000 AS qty, (i * 13) % 99991 AS code, i * 1000003 AS big, CASE WHEN i IN (17, 1500000, 2999999) THEN 'oops' ELSE (((i % 100000) / 100)::DECIMAL(18,2))::VARCHAR END AS price, ((i % 77777) / 1000)::DECIMAL(18,4) AS cost, (i % 1000) / 7.0 AS rate, DATE '2020-01-01' + (i % 2000)::INTEGER AS day, CASE WHEN i = 2000000 THEN '2026-02-30' ELSE (DATE '2021-01-01' + (i % 900)::INTEGER)::VARCHAR END AS due, TIMESTAMP '2024-01-01' + to_seconds(i) AS seen, TIMESTAMP '2025-01-01' + to_minutes(i % 500000) AS sent, i % 3 = 0 AS active, 'text 1 ' || (i * 4) % 5000 AS t1, 'text 2 ' || (i * 5) % 5000 AS t2, 'text 3 ' || (i * 6) % 5000 AS t3, 'text 4 ' || (i * 7) % 5000 AS t4, 'text 5 ' || (i * 8) % 5000 AS t5, 'text 6 ' || (i * 9) % 5000 AS t6, 'text 7 ' || (i * 10) % 5000 AS t7, 'text 8 ' || (i * 11) % 5000 AS t8 FROM range(1, 3000001) r(i)) TO 'wide_bad.csv' (HEADER)

-- rn.csv
COPY (SELECT i AS id, 'name ' || i AS name, i % 100 AS amount FROM range(1, 3000001) r(i)) TO 'rn.csv' (HEADER)

-- rn.csv.gz
COPY (SELECT i AS id, 'name ' || i AS name, i % 100 AS amount FROM range(1, 3000001) r(i)) TO 'rn.csv.gz' (HEADER)

-- breaks.csv
COPY (SELECT i AS id, CASE WHEN i % 5 = 0 THEN 'two' || chr(10) || 'lines, "' || i || '"' ELSE 'name ' || i END AS name, i % 100 AS amount FROM range(1, 3000001) r(i)) TO 'breaks.csv' (HEADER)

-- breaks.csv.gz
COPY (SELECT i AS id, CASE WHEN i % 5 = 0 THEN 'two' || chr(10) || 'lines, "' || i || '"' ELSE 'name ' || i END AS name, i % 100 AS amount FROM range(1, 3000001) r(i)) TO 'breaks.csv.gz' (HEADER)
