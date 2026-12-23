# Rows with no period, and values that are not one

    sql> CREATE TABLE demo.src (month varchar(7) NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-05', 1), ('2026-07', 1), ('2026-08', 1), (NULL, 1)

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
    succeeded: created dw.demo.dst with 4 rows in 1.0 s; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

Rows with no period are read on every run, so their group stays whole.

    sql> INSERT INTO demo.src VALUES (NULL, 2)

    $ scoot run
    succeeded: replaced 3 groups in dw.demo.dst: deleted 3 rows, inserted 4 rows in 2.1 s; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 2026-05=1, 2026-07=1, 2026-08=1, none=1, none=2

    sql> INSERT INTO demo.src VALUES ('Total', 3)

    $ scoot run
    failed: check_failed: month holds values that are not a month: 'Total' (1 row); the window cannot tell when to read them again
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}
