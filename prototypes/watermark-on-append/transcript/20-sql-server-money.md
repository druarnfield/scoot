# SQL Server money

    sql> CREATE TABLE demo.src (id int NOT NULL, w money NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 12.3456)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 713 ms; the watermark on w is 12.3456
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 441 ms; the watermark on w is 12.3456
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3456","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 12.3457)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 526 ms; the watermark on w is 12.3457
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3457","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 185 ms; the watermark on w is 12.3457
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"12.3457","source":"src","reads":"demo.src"}
    the target holds: 1, 2
