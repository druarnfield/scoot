# The newest row is deleted at the source: the watermark steps back, and loses nothing

    sql> CREATE TABLE demo.src (id int NOT NULL, seq int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 90), (2, 100)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq
    overlap: 20

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 3.2 s; the watermark on seq is 100
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"100","source":"src","reads":"demo.src"}

    sql> DELETE FROM demo.src WHERE id = 2

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.3 s; the watermark on seq is 90
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"90","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (3, 95)

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.6 s; the watermark on seq is 95
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"95","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
