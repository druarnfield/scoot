# Grouped finer than the period: a corrected region counts twice

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, region varchar(10) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-07', 'North', 10), ('2026-08', 'Nroth', 20), ('2026-08', 'South', 5)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, region]
    window:
      column: month
      period: month
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 570 ms; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

The mistyped region is corrected at the source. August is still 25 there.

    sql> UPDATE demo.src SET region = 'North' WHERE region = 'Nroth'

    $ scoot run
    warning: dw.demo.dst still holds 1 group with 1 row in the periods read that the source no longer has; group replace leaves them
    succeeded: replaced 3 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 687 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-07 North=10, 2026-08 North=20, 2026-08 Nroth=20, 2026-08 South=5

August is 45 in the target. With `vanished: remove`:

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, region]
    window:
      column: month
      period: month
      length: 3
      vanished: remove

    $ scoot run
    warning: removed from dw.demo.dst: 1 group with 1 row in the periods read that the source no longer has
    succeeded: replaced 3 groups in dw.demo.dst: deleted 4 rows, inserted 3 rows in 280 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-07 North=10, 2026-08 North=20, 2026-08 South=5
