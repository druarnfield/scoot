# The query is widened: a warning, and older periods stay as they were

    sql> CREATE TABLE demo.src (month nchar(7) NOT NULL, region nvarchar(10) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-05', 'North', 1), ('2026-05', 'South', 1), ('2026-07', 'North', 1), ('2026-08', 'North', 1), ('2026-08', 'South', 1)

pipelines/measures.yaml

    source: src
    query: SELECT * FROM demo.src WHERE region = 'North'
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 2.0 s; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"query sha256:afda1452e568"}

pipelines/measures.yaml

    source: src
    query: SELECT * FROM demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! measures  group replace  dw.demo.dst  replace groups  unchanged   reads month from 2026-06 on (3 back from 2026-08); 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! measures
        grouped by month
        warning: what measures reads has changed since its newest period was recorded (it read query sha256:afda1452e568 from src); only periods from 2026-06 on are read, so the change does not reach the periods before it
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: what measures reads has changed since its newest period was recorded (it read query sha256:afda1452e568 from src); only periods from 2026-06 on are read, so the change does not reach the periods before it
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 598 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"query sha256:e1ad2aa211f6"}

May has no South, and only a full refresh or a longer window brings it.
    the target holds: 2026-05 North, 2026-07 North, 2026-08 North, 2026-08 South
