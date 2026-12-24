# SQL Server int

    sql> CREATE TABLE demo.src (id int NOT NULL, w int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, -5), (3, 1000)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 321 ms; the watermark on w is 1000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, -4)

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 827 ms; the watermark on w is 1000; the sweep compared 3 rows in 270 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 1004
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 579 ms; the watermark on w is 1000; the sweep compared 3 rows in 155 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
