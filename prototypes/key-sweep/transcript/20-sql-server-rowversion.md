# SQL Server rowversion: a row the target lost is found again

    sql> CREATE TABLE demo.src (id int NOT NULL, w rowversion NOT NULL)

    sql> INSERT INTO demo.src (id) VALUES (1), (2), (3)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: w

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 307 ms; the watermark on w is 00000000000007D3
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D3","source":"src","reads":"demo.src"}

    sql> DELETE FROM demo.dst WHERE id = 1

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 813 ms; the watermark on w is 00000000000007D3; the sweep compared 3 rows in 311 ms: 1 missing, 0 different, read again in 1 range
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D3","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.7 s; the watermark on w is 00000000000007D3; the sweep compared 3 rows in 421 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"w","family":"rowversion","value":"00000000000007D3","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
