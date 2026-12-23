# SQL Server money

    sql> CREATE TABLE demo.src (id int NOT NULL, w money NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 12.3456)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 565 ms; the watermark on w is 12.3456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.1 s; the watermark on w is 12.3456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 12.3457)

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 505 ms; the watermark on w is 12.3457
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3457","source":"src","reads":"demo.src"}
    the target holds: 1, 2
