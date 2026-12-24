# A query is widened: the sweep loads the old rows it brings in

    sql> CREATE TABLE demo.src (id int NOT NULL, region nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'south', '2026-12-10'), (2, N'north', '2026-12-20')

pipelines/orders.yaml

    source: src
    query: SELECT id, region, changed_at FROM demo.src WHERE region = N'north'
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 238 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"query sha256:d353259c97c5"}

pipelines/orders.yaml

    source: src
    query: SELECT id, region, changed_at FROM demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run --sweep
    warning: what orders reads has changed since its watermark was recorded (it read query sha256:d353259c97c5 from src); only rows whose changed_at is at or past 2026-12-20 00:00:00.000000 are read, so a row the change brings in below it is not loaded until it next changes
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 764 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; the sweep compared 2 rows in 200 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 240h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"query sha256:d71dca5aaba5"}
    the target holds: 1, 2
