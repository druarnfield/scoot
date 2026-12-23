# The query is widened: a warning, and the row it brings in is not loaded until it changes

    sql> CREATE TABLE demo.src (id int NOT NULL, region nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'south', '2026-12-20'), (2, N'north', '2026-12-21')

pipelines/orders.yaml

    source: src
    query: SELECT id, region, changed_at FROM demo.src WHERE region = N'north'
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.7 s; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"query sha256:26c96b2c9c76"}

pipelines/orders.yaml

    source: src
    query: SELECT id, region, changed_at FROM demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
    ! orders    merge     dw.demo.dst  merge   unchanged   reads changed_at from 2026-12-21 00:00:00.000000 on; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! orders
        one row for each id
        warning: what orders reads has changed since its watermark was recorded (it read query sha256:26c96b2c9c76 from src); only rows whose changed_at is at or past 2026-12-21 00:00:00.000000 are read, so a row the change brings in below it is not loaded until it next changes
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: what orders reads has changed since its watermark was recorded (it read query sha256:26c96b2c9c76 from src); only rows whose changed_at is at or past 2026-12-21 00:00:00.000000 are read, so a row the change brings in below it is not loaded until it next changes
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.7 s; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"query sha256:d838a381a3b1"}
    the target holds: 2

    sql> UPDATE demo.src SET changed_at = '2026-12-22' WHERE id = 1

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 629 ms; the watermark on changed_at is 2026-12-22 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 00:00:00.000000","source":"src","reads":"query sha256:d838a381a3b1"}
    the target holds: 1, 2
