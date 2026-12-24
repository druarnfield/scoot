# LOSS: a change that does not move the watermark column

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14'), (2, N'open', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 281 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET status = N'paid' WHERE id = 1

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 572 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 2 rows in 169 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-open, 2-open

A watermark column that moves back is seen: the sweep asks whether it differs, not whether it is later.

    sql> UPDATE demo.src SET status = N'void', changed_at = '2026-12-10' WHERE id = 1

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 650 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 2 rows in 237 ms: 0 missing, 1 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 240h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-void, 2-open
