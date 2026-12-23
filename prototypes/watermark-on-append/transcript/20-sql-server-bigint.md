# SQL Server bigint

    sql> CREATE TABLE demo.src (id int NOT NULL, w bigint NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 9223372036854775806)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.3 s; the watermark on w is 9223372036854775806
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"9223372036854775806","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 488 ms; the watermark on w is 9223372036854775806
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"9223372036854775806","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2, 9223372036854775807)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 359 ms; the watermark on w is 9223372036854775807
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"9223372036854775807","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 372 ms; the watermark on w is 9223372036854775807
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"number","value":"9223372036854775807","source":"src","reads":"demo.src"}
    the target holds: 1, 2
