# A watermark added, changed and dropped: nothing stops, each reads every row once

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL, seq int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20', 1), (2, N'open', '2026-12-21', 2)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.2 s
    _scoot.targets: dw.demo.dst | merge | ["id"]

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
    ! orders    merge     dw.demo.dst  merge   unchanged   reads every row, then keeps a watermark on changed_at; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! orders
        one row for each id
        warning: no watermark is recorded for dw.demo.dst: this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: no watermark is recorded for dw.demo.dst: this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 563 ms; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq

    $ scoot run
    warning: the watermark is now seq (number) and was changed_at (datetime): this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 665 ms; the watermark on seq is 2
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"2","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 501 ms; the watermark on seq is 2
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"2","source":"src","reads":"demo.src"}

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads every row
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 281 ms
    _scoot.targets: dw.demo.dst | merge | ["id"]
    the target holds: 1-open, 2-open
