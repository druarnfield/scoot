# The extract gains a column: every row is read once, so no old row is left with NULL

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20'), (2, N'open', '2026-12-21')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.6 s; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ADD region nvarchar(10) NULL

    sql> UPDATE demo.src SET region = N'north'

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
    ! orders    merge     dw.demo.dst  merge   1 change    reads every row, then keeps a watermark on changed_at; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! orders   1 change in the definition of dw.demo.dst
        one row for each id
        + region  nvarchar(10)  added in place: existing rows hold NULL
        made by a run that extracts rows: an empty extract leaves the target as it is, and the change waits
        warning: the rows dw.demo.dst holds have no value in the new region: this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: the rows dw.demo.dst holds have no value in the new region: this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 781 ms; added column region nvarchar(10); the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-north, 2-north
