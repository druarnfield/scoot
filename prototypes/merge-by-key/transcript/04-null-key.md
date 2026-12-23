# A NULL in the key

    sql> CREATE TABLE demo.src (id int NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20'), (NULL, N'open', '2026-12-21')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run
    failed: check_failed: 1 row of the extract with a NULL in the key (id): such a row names no row of dw.demo.dst to replace; give it a value, or leave it out in a query
