# SQL Server datetime2(3)

    sql> CREATE TABLE demo.src (id int NOT NULL, w datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22T10:00:00.003')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 428 ms; the watermark on w is 2026-12-22 10:00:00.003000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.003000","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 2.0 s; the watermark on w is 2026-12-22 10:00:00.003000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.003000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, '2026-12-22T10:00:00.004')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 254 ms; the watermark on w is 2026-12-22 10:00:00.004000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.004000","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 134 ms; the watermark on w is 2026-12-22 10:00:00.004000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.004000","source":"src","reads":"demo.src"}
    the target holds: 1, 2
