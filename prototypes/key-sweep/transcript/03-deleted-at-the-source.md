# Rows the source no longer has are counted, and stay

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14'), (2, N'open', '2026-12-15'), (3, N'open', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 447 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> DELETE FROM demo.src WHERE id = 1

    sql> UPDATE demo.src SET id = 20 WHERE id = 2

    $ scoot run --sweep
    warning: dw.demo.dst holds 2 rows whose key the source no longer has: they were deleted or purged there, or their key was changed; they stay
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.1 s; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 2 rows in 348 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 120h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 20, 3
