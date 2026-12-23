# LOSS: fiscal periods with a thirteenth month

    sql> CREATE TABLE demo.src (period int NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (202511, 1), (202512, 1), (202513, 1), (202601, 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [period]
    window:
      column: period
      period: month
      length: 3

    $ scoot run
    failed: check_failed: period holds values that are not a month: '202513' (1 row); the window cannot tell when to read them again

The way round that suggests itself is period: number.

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [period]
    window:
      column: period
      period: number
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 521 ms; every period was read; the newest period loaded is 202601
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"period","period":"number","written":"number","newest":"202601","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2 WHERE period = 202513

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      measures  group replace  dw.demo.dst  replace groups  unchanged   reads period from 202599 on (3 back from 202601)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 1 row, inserted 1 row in 270 ms; read period from 202599 on; the newest period loaded is 202601
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"period","period":"number","written":"number","newest":"202601","source":"src","reads":"demo.src"}

202601 less 2 is 202599: the window of 3 holds one period, and the restated 202513 is missed.
    the target holds: 202511=1, 202512=1, 202513=1, 202601=1
