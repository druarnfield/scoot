# LOSS: a month before the window is restated

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-05', 1), ('2026-06', 1), ('2026-07', 1), ('2026-08', 1)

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
    succeeded: created dw.demo.dst with 4 rows in 523 ms; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 9 WHERE month = '2026-05'

    $ scoot run
    succeeded: replaced 3 groups in dw.demo.dst: deleted 3 rows, inserted 3 rows in 614 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-05=1, 2026-06=1, 2026-07=1, 2026-08=1

Nothing says so. A longer window for one run repairs it.

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 4

    $ scoot run
    succeeded: replaced 4 groups in dw.demo.dst: deleted 4 rows, inserted 4 rows in 332 ms; read month from 2026-05 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-05=9, 2026-06=1, 2026-07=1, 2026-08=1
