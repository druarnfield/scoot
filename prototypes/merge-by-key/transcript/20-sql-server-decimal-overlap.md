# SQL Server decimal(38,10)

    sql> CREATE TABLE demo.src (id int NOT NULL, w decimal(38,10) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 1234567890123456789012345678.0000000001)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w
    overlap: 1

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 796 ms; the watermark on w is 1234567890123456789012345678.0000000001
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000001","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.0 s; the watermark on w is 1234567890123456789012345678.0000000001
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000001","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 1234567890123456789012345678.0000000002)

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.3 s; the watermark on w is 1234567890123456789012345678.0000000002
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000002","source":"src","reads":"demo.src"}
    the target holds: 1, 2
