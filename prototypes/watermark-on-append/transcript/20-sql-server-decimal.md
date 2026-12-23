# SQL Server decimal(38,10)

    sql> CREATE TABLE demo.src (id int NOT NULL, w decimal(38,10) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 1234567890123456789012345678.0000000001)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.5 s; the watermark on w is 1234567890123456789012345678.0000000001
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000001","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 490 ms; the watermark on w is 1234567890123456789012345678.0000000001
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000001","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 1234567890123456789012345678.0000000002)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 381 ms; the watermark on w is 1234567890123456789012345678.0000000002
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000002","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 453 ms; the watermark on w is 1234567890123456789012345678.0000000002
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"1234567890123456789012345678.0000000002","source":"src","reads":"demo.src"}
    the target holds: 1, 2
