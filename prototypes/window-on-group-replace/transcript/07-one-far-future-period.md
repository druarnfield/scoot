# One mistyped month, 2062-08

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-06', 1), ('2026-07', 1), ('2026-08', 1), ('2062-08', 1)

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
    succeeded: created dw.demo.dst with 4 rows in 599 ms; every period was read; the newest period loaded is 2026-08, not counting 1 period still to begin
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

The month still to begin is loaded and is not recorded as the newest. The window goes on working.

    sql> UPDATE demo.src SET amount = 2 WHERE month = '2026-08'

    $ scoot run
    succeeded: replaced 4 groups in dw.demo.dst: deleted 4 rows, inserted 4 rows in 490 ms; read month from 2026-06 on; the newest period loaded is 2026-08, not counting 1 period still to begin
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

Corrected at the source, it stays in the target unless vanished groups are removed.

    sql> DELETE FROM demo.src WHERE month = '2062-08'

    $ scoot run
    warning: dw.demo.dst still holds 1 group with 1 row in the periods read that the source no longer has; group replace leaves them
    succeeded: replaced 3 groups in dw.demo.dst: deleted 3 rows, inserted 3 rows in 396 ms; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-06=1, 2026-07=1, 2026-08=2, 2062-08=1
