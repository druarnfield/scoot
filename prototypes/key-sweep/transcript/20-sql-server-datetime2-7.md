# SQL Server datetime2(7)

    sql> CREATE TABLE demo.src (id int NOT NULL, w datetime2(7) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-10T10:00:00.1234567'), (3, '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 291 ms; the watermark on w is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, '2026-12-10T10:00:00.1234579')

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 924 ms; the watermark on w is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 343 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 230h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.3 s; the watermark on w is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 604 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
