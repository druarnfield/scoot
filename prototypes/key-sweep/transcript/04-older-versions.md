# duplicate_keys: newest. A range must not bring back an old version

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14 09:00'), (1, N'paid', '2026-12-15 09:00'), (2, N'open', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day
    duplicate_keys: newest

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 229 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

The older version of row 1 is not a difference.

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 649 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 219 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

Row 3 arrives late with the very time of row 1's old version, so the range that fetches it reads that version too.

    sql> INSERT INTO demo.src VALUES (3, N'open', '2026-12-14 09:00')

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 638 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 4 rows in 261 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 135h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-paid, 2-open, 3-open
