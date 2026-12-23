# A changed key stops the run

    sql> CREATE TABLE demo.src (id int NOT NULL, line int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 1, N'open', '2026-12-20'), (1, 2, N'open', '2026-12-21')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id, line]
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.4 s; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id","line"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}

The same key in another order and case is the same key.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [LINE, id]
    watermark: changed_at

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 976 ms; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["line","id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}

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
    
      PIPELINE  STRATEGY  TARGET                                     ACTION   DEFINITION  NOTES
    x orders    merge     dw.demo.dst  BLOCKED  -           key changed
    
    Details (only pipelines marked ! or x)
    
    x orders   key_changed: the key of orders is id, and the rows dw.demo.dst holds are one for each line, id; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    
    Plan: 0 would run, 1 blocked, 0 skipped, 0 warnings.

    $ scoot run
    failed: key_changed: the key of orders is id, and the rows dw.demo.dst holds are one for each line, id; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    _scoot.targets: dw.demo.dst | merge | ["line","id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}
