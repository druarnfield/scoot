# LOSS: a row that arrives with the watermark's own value

    sql> CREATE TABLE demo.src (id int NOT NULL, day date NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22'), (2, '2026-12-23')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: day

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 249 ms; the watermark on day is 2026-12-23 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"day","family":"datetime","value":"2026-12-23 00:00:00.000000","source":"src","reads":"demo.src"}

Later on the 23rd another row of the 23rd arrives.

    sql> INSERT INTO demo.src VALUES (3, '2026-12-23'), (4, '2026-12-24')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 3.5 s; the watermark on day is 2026-12-24 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"day","family":"datetime","value":"2026-12-24 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 4
