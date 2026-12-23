# SQL Server int

    sql> CREATE TABLE demo.src (id int NOT NULL, w int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, -5)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.5 s; the watermark on w is -5
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-5","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 524 ms; the watermark on w is -5
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-5","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, -4)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 328 ms; the watermark on w is -4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-4","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 491 ms; the watermark on w is -4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"-4","source":"src","reads":"demo.src"}
    the target holds: 1, 2
