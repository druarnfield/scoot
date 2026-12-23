# SQL Server int, counted by day

    sql> CREATE TABLE demo.src (id int NOT NULL, p int NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 20260226, 1), (2, 20260227, 1), (3, 20260228, 1), (4, 20260301, 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [p]
    window: {column: p, period: day, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 434 ms; every period was read; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"day","written":"compact","newest":"2026-03-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 1.9 s; read p from 2026-02-28 on; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"day","written":"compact","newest":"2026-03-01","source":"src","reads":"demo.src"}
    the target holds: 1=1, 2=1, 3=2, 4=2
