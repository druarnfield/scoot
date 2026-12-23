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
    overlap: 1

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 521 ms; the watermark on w is 12.3456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 948 ms; the watermark on w is 12.3456
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 12.3457)

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 313 ms; the watermark on w is 12.3457
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3457","source":"src","reads":"demo.src"}
    the target holds: 1, 2
