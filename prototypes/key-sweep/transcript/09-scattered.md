# Many scattered late rows are read in at most 200 ranges

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src SELECT TOP (10000) n, N'open', DATEADD(minute, n, '2026-12-01') FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns a CROSS JOIN sys.all_columns b) AS x WHERE n % 20 <> 0 OR n > 9000

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 hour

    $ scoot run
    succeeded: created dw.demo.dst with 10,000 rows in 264 ms; the watermark on changed_at is 2026-12-08 06:10:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-08 06:10:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src SELECT TOP (450) 20 * n, N'late', DATEADD(minute, 20 * n, '2026-12-01') FROM (SELECT ROW_NUMBER() OVER (ORDER BY (SELECT 1)) AS n FROM sys.all_columns) AS x

    $ scoot run --sweep
    succeeded: merged 511 rows into dw.demo.dst: replaced 61 rows, added 450 rows in 1.3 s; the watermark on changed_at is 2026-12-08 06:10:00.000000; the sweep compared 10,450 rows in 466 ms: 450 missing, 0 different, read again in 1 range; 450 rows arrived below the watermark, the furthest by 173h50m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-08 06:10:00.000000","source":"src","reads":"demo.src"}

450 rows were missing, every twentieth. The nearest ranges are joined until there are few enough, so the rows between are read again, 9042 in all; only 511 are merged.

    $ scoot run --sweep
    succeeded: merged 61 rows into dw.demo.dst: replaced 61 rows, added 0 rows in 764 ms; the watermark on changed_at is 2026-12-08 06:10:00.000000; the sweep compared 10,450 rows in 429 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-08 06:10:00.000000","source":"src","reads":"demo.src"}
