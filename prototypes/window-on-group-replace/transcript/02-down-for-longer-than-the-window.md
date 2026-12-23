# The pipeline is down for six months, twice its window

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-01', 1), ('2026-02', 1), ('2026-03', 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 549 ms; every period was read; the newest period loaded is 2026-03
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-03-01","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2026-04', 1), ('2026-05', 1), ('2026-06', 1), ('2026-07', 1), ('2026-08', 1), ('2026-09', 1)

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      measures  group replace  dw.demo.dst  replace groups  unchanged   reads month from 2026-01 on (3 back from 2026-03)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 9 groups in dw.demo.dst: deleted 3 rows, inserted 9 rows in 656 ms; read month from 2026-01 on; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}
    the target holds: 2026-01=1, 2026-02=1, 2026-03=1, 2026-04=1, 2026-05=1, 2026-06=1, 2026-07=1, 2026-08=1, 2026-09=1
