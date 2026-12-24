# GAP: one short group under group replace

    sql> CREATE TABLE demo.src (month int NOT NULL, id int NOT NULL)

    sql> INSERT INTO demo.src SELECT m, n FROM (VALUES (1), (2)) AS a(m) CROSS JOIN (SELECT TOP (500) ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns) AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    checks:
      - min_rows: 500

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 1,000 rows in <duration>
    exit 0

    sql> DELETE FROM demo.src WHERE month = 2 AND id > 1

Month 2 has 1 row of 500. The extract as a whole still has 501, and passes.

    $ scoot run
    INFO orders succeeded: replaced 2 groups in dw.demo.dst: deleted 1,000 rows, inserted 501 rows in <duration>
    exit 0
    the target holds 501 rows
