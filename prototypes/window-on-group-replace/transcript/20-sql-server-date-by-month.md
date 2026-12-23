# SQL Server date, counted by month

    sql> CREATE TABLE demo.src (id int NOT NULL, p date NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2025-11-30', 1), (2, '2025-12-31', 1), (3, '2026-01-01', 1), (4, '2026-02-28', 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [p]
    window: {column: p, period: month, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 853 ms; every period was read; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"month","written":"date","newest":"2026-02-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 729 ms; read p from 2026-01 on; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"month","written":"date","newest":"2026-02-01","source":"src","reads":"demo.src"}
    the target holds: 1=1, 2=1, 3=2, 4=2
