# SQL Server rowversion

    sql> CREATE TABLE demo.src (id int NOT NULL, w rowversion NOT NULL)

    sql> INSERT INTO demo.src (id) VALUES (1)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 401 ms; the watermark on w is 00000000000007D1
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D1","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 418 ms; the watermark on w is 00000000000007D1
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D1","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src (id) VALUES (2)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 1.7 s; the watermark on w is 00000000000007D2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D2","source":"src","reads":"demo.src"}
    the target holds: 1, 2
