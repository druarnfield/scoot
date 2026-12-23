# The watermark moved to another column

    sql> CREATE TABLE demo.src (id int NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-01-01'), (2, '2026-01-02')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.6 s; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: changed_at

    $ scoot run
    failed: watermark_changed: the watermark of orders is changed_at (datetime), and the rows dw.demo.dst holds were loaded by id (number); run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
