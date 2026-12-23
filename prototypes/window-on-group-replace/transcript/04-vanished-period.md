# A month inside the window vanishes from the source: kept, then removed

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
    succeeded: created dw.demo.dst with 4 rows in 415 ms; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

    sql> DELETE FROM demo.src WHERE month IN ('2026-05', '2026-07')

    $ scoot run
    warning: dw.demo.dst still holds 1 group with 1 row in the periods read that the source no longer has; group replace leaves them
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 363 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-05=1, 2026-06=1, 2026-07=1, 2026-08=1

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
      vanished: remove

    $ scoot run
    warning: removed from dw.demo.dst: 1 group with 1 row in the periods read that the source no longer has
    succeeded: replaced 2 groups in dw.demo.dst: deleted 3 rows, inserted 2 rows in 844 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

July is gone. May is before the window: nothing was read of it, so nothing is known.
    the target holds: 2026-05=1, 2026-06=1, 2026-08=1
