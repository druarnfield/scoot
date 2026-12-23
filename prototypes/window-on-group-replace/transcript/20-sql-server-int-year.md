# SQL Server smallint, counted by year

    sql> CREATE TABLE demo.src (id int NOT NULL, p smallint NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, 2023, 1), (2, 2024, 1), (3, 2025, 1), (4, 2026, 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [p]
    window: {column: p, period: year, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 717 ms; every period was read; the newest period loaded is 2026
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"year","written":"compact","newest":"2026-01-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET amount = 2

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 735 ms; read p from 2025 on; the newest period loaded is 2026
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"p","period":"year","written":"compact","newest":"2026-01-01","source":"src","reads":"demo.src"}
    the target holds: 1=1, 2=1, 3=2, 4=2
