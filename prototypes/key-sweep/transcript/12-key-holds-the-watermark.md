# The watermark is part of the key, so every version of a row is kept

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-10'), (1, N'paid', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id, changed_at]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 241 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id","changed_at"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (1, N'held', '2026-12-12')

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 891 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 211 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 192h0m
    _scoot.targets: dw.demo.dst | merge | ["id","changed_at"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 591 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 237 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id","changed_at"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-held, 1-open, 1-paid
