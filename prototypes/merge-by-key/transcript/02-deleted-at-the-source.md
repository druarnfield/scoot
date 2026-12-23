# LEFT BEHIND: rows deleted at the source, and a key that was changed there

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-20'), (3, N'open', '2026-12-21')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 576 ms; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> DELETE FROM demo.src WHERE id = 1

    sql> UPDATE demo.src SET id = 20, changed_at = '2026-12-22' WHERE id = 2

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads changed_at from 2026-12-21 00:00:00.000000 on
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 727 ms; the watermark on changed_at is 2026-12-22 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 00:00:00.000000","source":"src","reads":"demo.src"}

The source has two rows, 3 and 20. The target keeps 1, which was deleted, and 2, which is now 20. Nothing in plan or run says so.
    the target holds: 1, 2, 20, 3

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 4 rows of dw.demo.dst and loaded 2 rows in 905 ms; the watermark on changed_at is 2026-12-22 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 20, 3
