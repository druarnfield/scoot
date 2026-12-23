# SQL Server date

    sql> CREATE TABLE demo.src (id int NOT NULL, w date NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 2.8 s; the watermark on w is 2026-12-22 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 00:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 732 ms; the watermark on w is 2026-12-22 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, '2026-12-23')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 376 ms; the watermark on w is 2026-12-23 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-23 00:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 305 ms; the watermark on w is 2026-12-23 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-23 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1, 2
