# LOSS: period: number, and a placeholder of 9999

    sql> CREATE TABLE demo.src (period_id int NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (310, 1), (311, 1), (312, 1), (9999, 0)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [period_id]
    window:
      column: period_id
      period: number
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 900 ms; every period was read; the newest period loaded is 9999
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"period_id","period":"number","written":"number","newest":"9999","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (313, 1)

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 1 row, inserted 1 row in 1.7 s; read period_id from 9997 on; the newest period loaded is 9999
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"period_id","period":"number","written":"number","newest":"9999","source":"src","reads":"demo.src"}

A plain number has no calendar to say it is still to come. Period 313 is never loaded, and every run succeeds.
    the target holds: 310, 311, 312, 9999
