# An overlap counts back from the watermark, in the watermark's own unit; changing it stops nothing

    sql> CREATE TABLE demo.src (id int NOT NULL, seq bigint NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 100), (2, 200), (3, 1000)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq
    overlap: 100

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 1.1 s; the watermark on seq is 1000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1000","source":"src","reads":"demo.src"}

100 means values from 900 on, not 100 rows: one row is read again.

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 981 ms; the watermark on seq is 1000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (4, 150)

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 515 ms; the watermark on seq is 1000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1000","source":"src","reads":"demo.src"}

Row 4 was below the overlap. A longer overlap, once, brings it in.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq
    overlap: 900

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads seq from 100 on (the watermark 1000 less 900)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: merged 4 rows into dw.demo.dst: replaced 3 rows, added 1 row in 828 ms; the watermark on seq is 1000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3, 4

A length of time on a number is refused.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq
    overlap: 2 hours

    $ scoot run
    failed: invalid_watermark: the overlap of orders is 2 hours, and its watermark seq is a number: a number takes a number, a date a length of time, and a rowversion no overlap
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1000","source":"src","reads":"demo.src"}
