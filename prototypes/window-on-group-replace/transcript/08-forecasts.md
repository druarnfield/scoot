# Forecast months to the end of next year, beside the actuals

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-08', 1), ('2026-09', 1), ('2026-10', 1), ('2026-11', 1), ('2027-06', 1), ('2027-12', 1)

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
    succeeded: created dw.demo.dst with 6 rows in 388 ms; every period was read; the newest period loaded is 2026-11, not counting 2 periods still to begin
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-11-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2 WHERE month IN ('2026-10', '2027-06')

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      measures  group replace  dw.demo.dst  replace groups  unchanged   reads month from 2026-09 on (3 back from 2026-11)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 5 groups in dw.demo.dst: deleted 5 rows, inserted 5 rows in 413 ms; read month from 2026-09 on; the newest period loaded is 2026-11, not counting 2 periods still to begin
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-11-01","source":"src","reads":"demo.src"}

Counted from 2027-12 the window would hold forecasts alone, and October's restatement would be missed.
    the target holds: 2026-08=1, 2026-09=1, 2026-10=2, 2026-11=1, 2027-06=2, 2027-12=1
