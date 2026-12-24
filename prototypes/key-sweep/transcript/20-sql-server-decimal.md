# SQL Server decimal(38,10)

    sql> CREATE TABLE demo.src (id int NOT NULL, w decimal(38,10) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 1234567890123456789012345678.0000000001), (3, 2234567890123456789012345678)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 444 ms; the watermark on w is 2234567890123456789012345678.0000000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"2234567890123456789012345678.0000000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 1234567890123456789012345678.0000000002)

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.0 s; the watermark on w is 2234567890123456789012345678.0000000000; the sweep compared 3 rows in 443 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 1000000000000000000000000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"2234567890123456789012345678.0000000000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 578 ms; the watermark on w is 2234567890123456789012345678.0000000000; the sweep compared 3 rows in 166 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"2234567890123456789012345678.0000000000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
