# A watermark added to a plain append, dropped, and declared again

    sql> CREATE TABLE demo.src (id int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1), (2)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 860 ms

Added: the target exists and has no watermark, so the run stops.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION   DEFINITION  NOTES
    x orders    append    dw.demo.dst  BLOCKED  -           watermark missing
    
    Details (only pipelines marked ! or x)
    
    x orders   watermark_missing: orders declares the watermark id, and none is recorded for dw.demo.dst, so scoot cannot tell which rows it already holds; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    
    Plan: 0 would run, 1 blocked, 0 skipped, 0 warnings.

    $ scoot run
    failed: watermark_missing: orders declares the watermark id, and none is recorded for dw.demo.dst, so scoot cannot tell which rows it already holds; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 2 rows of dw.demo.dst and loaded 2 rows in 233 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}

Dropped: #248's rules say nothing stops this. The run reads the whole table and loads every row again.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    append    dw.demo.dst  insert  unchanged
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 254 ms
    the target holds: 1, 1, 2, 2

Declared again: the plain run removed the watermark, so this stops.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    failed: watermark_missing: orders declares the watermark id, and none is recorded for dw.demo.dst, so scoot cannot tell which rows it already holds; run with --full-refresh to replace the table, which discards the 4 rows it holds and loads the current extract
