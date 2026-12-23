# LOSS: one mistyped date in the future

    sql> CREATE TABLE demo.src (id int NOT NULL, changed_at datetime2(0) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22'), (2, '2062-12-22')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 399 ms; the watermark on changed_at is 2062-12-22 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2062-12-22 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (3, '2026-12-23')

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 305 ms; the watermark on changed_at is 2062-12-22 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2062-12-22 00:00:00.000000","source":"src","reads":"demo.src"}

Every run now succeeds and loads nothing, until 2062. Correcting row 2 at the source changes nothing.
    the target holds: 1, 2
