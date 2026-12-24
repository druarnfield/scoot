# A new clustered index with no group changed

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'a', 1, 10), (N'b', 2, 20)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 829 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":2}

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true
    clustered_index: [region]

    $ scoot run
    succeeded: replaced 0 groups in dw.demo.dst: deleted 0 rows, inserted 0 rows in 469 ms; added the clustered index on region; left 2 groups unchanged (2 rows)
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":2}
    the target holds: a/1/10.00, b/2/20.00

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 2.6 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":2}
