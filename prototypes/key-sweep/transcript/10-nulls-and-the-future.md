# Rows with no watermark, or one in the future, are read on every run and are no difference

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14'), (2, N'open', NULL), (3, N'open', '2062-12-20'), (4, N'open', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 231 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; 2 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 3 rows into dw.demo.dst: replaced 3 rows, added 0 rows in 889 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 4 rows in 256 ms: 0 missing, 0 different, read again in 0 ranges; 2 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

Row 1 loses its time: only the ordinary read sees it, as it does on every run.

    sql> UPDATE demo.src SET changed_at = NULL, status = N'paid' WHERE id = 1

    $ scoot run --sweep
    succeeded: merged 4 rows into dw.demo.dst: replaced 4 rows, added 0 rows in 506 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 4 rows in 238 ms: 0 missing, 0 different, read again in 0 ranges; 3 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-paid, 2-open, 3-open, 4-open
