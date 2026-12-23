# SQL Server datetime

    sql> CREATE TABLE demo.src (id int NOT NULL, w datetime NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22T10:00:00.003')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 300 ms; the watermark on w is 2026-12-22 10:00:00.003333
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.003333","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 419 ms; the watermark on w is 2026-12-22 10:00:00.003333
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.003333","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, '2026-12-22T10:00:00.007')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 1.9 s; the watermark on w is 2026-12-22 10:00:00.006666
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.006666","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 210 ms; the watermark on w is 2026-12-22 10:00:00.006666
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-22 10:00:00.006666","source":"src","reads":"demo.src"}
    the target holds: 1, 2
