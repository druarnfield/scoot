# Merge with no watermark: for a source that keeps only its recent rows

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 632 ms
    _scoot.targets: dw.demo.dst | merge | ["id"]

    sql> DELETE FROM demo.src WHERE id = 1

    sql> UPDATE demo.src SET status = N'paid' WHERE id = 2

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads every row
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

Row 1 was purged at the source and the target keeps it. A full pipeline would have dropped it.

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 884 ms
    _scoot.targets: dw.demo.dst | merge | ["id"]
    the target holds: 1-open, 2-paid
