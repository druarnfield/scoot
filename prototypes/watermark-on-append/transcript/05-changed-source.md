# The query is widened: the prototype warns and goes on

    sql> CREATE TABLE demo.src (id int NOT NULL, region nvarchar(10) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'north'), (2, N'south'), (3, N'north')

pipelines/orders.yaml

    source: src
    query: SELECT id, region FROM demo.src WHERE region = N'north'
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.6 s; the watermark on id is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"3","source":"src","reads":"query sha256:8b1eda5e6bc3"}

    sql> INSERT INTO demo.src VALUES (4, N'south')

pipelines/orders.yaml

    source: src
    query: SELECT id, region FROM demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
    ! orders    append    dw.demo.dst  insert  unchanged   reads id past 3; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! orders
        warning: what orders reads has changed since its watermark was recorded (it read query sha256:8b1eda5e6bc3 from src); only rows whose id is past the watermark are read, so a row the change brings in below it is never loaded
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: what orders reads has changed since its watermark was recorded (it read query sha256:8b1eda5e6bc3 from src); only rows whose id is past the watermark are read, so a row the change brings in below it is never loaded
    succeeded: inserted 1 row into dw.demo.dst in 228 ms; the watermark on id is 4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"4","source":"src","reads":"query sha256:13e2db641a02"}

Row 2 (south) is below the watermark. It is not loaded now or later.
    the target holds: 1, 3, 4
