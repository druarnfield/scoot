# Two groups to scoot that are one to the target: North and north

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'North', 1, 10), (N'north', 2, 20), (N'south', 3, 30)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 926 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":3}

    $ scoot run
    succeeded: none of 3 groups changed, dw.demo.dst is unchanged in 1.1 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":3}

    sql> UPDATE demo.src SET amount = 21 WHERE id = 2

Only north changed. Deleting it on the target deletes North too, which would not be loaded again. The rows deleted are not the rows recorded, so the run undoes the delete and writes everything.

    $ scoot run
    warning: sales writes every group after all: the target held 2 rows of the groups that changed, and scoot had loaded 1
    succeeded: replaced 2 groups in dw.demo.dst: deleted 3 rows, inserted 3 rows in 1.1 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":3}
    the target holds: North/1/10.00, north/2/21.00, south/3/30.00
