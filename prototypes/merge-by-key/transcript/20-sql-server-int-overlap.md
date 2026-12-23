# SQL Server int

    sql> CREATE TABLE demo.src (id int NOT NULL, w int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, -5)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w
    overlap: 1

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 478 ms; the watermark on w is -5
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-5","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.6 s; the watermark on w is -5
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-5","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, -4)

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.1 s; the watermark on w is -4
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-4","source":"src","reads":"demo.src"}
    the target holds: 1, 2
