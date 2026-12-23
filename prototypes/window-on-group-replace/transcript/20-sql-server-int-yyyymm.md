# SQL Server int, counted by month

    sql> CREATE TABLE demo.src (id int NOT NULL, p int NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 202511, 1), (2, 202512, 1), (3, 202601, 1), (4, 202602, 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [p]
    window: {column: p, period: month, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 1.1 s; every period was read; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"month","written":"compact","newest":"2026-02-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 4.9 s; read p from 2026-01 on; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"month","written":"compact","newest":"2026-02-01","source":"src","reads":"demo.src"}
    the target holds: 1=1, 2=1, 3=2, 4=2
