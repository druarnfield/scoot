# SQL Server datetime2(7)

    sql> CREATE TABLE demo.src (id int NOT NULL, w datetime2(7) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-20T10:00:00.1234567')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w
    overlap: 1 hour

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 955 ms; the watermark on w is 2026-12-20 10:00:00.123456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 10:00:00.123456","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 903 ms; the watermark on w is 2026-12-20 10:00:00.123456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 10:00:00.123456","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, '2026-12-20T10:00:00.1234570')

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 968 ms; the watermark on w is 2026-12-20 10:00:00.123457
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"datetime","value":"2026-12-20 10:00:00.123457","source":"src","reads":"demo.src"}
    the target holds: 1, 2
