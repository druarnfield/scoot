# Row order, column order, duplicate rows, NULL beside text, a value the target rounds

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'a', 1, 10), (N'a', 1, 10), (N'b', 2, NULL), (N'c', 3, 30)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 1.0 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}

The rows are written again in another order, and the columns are moved.

    sql> DROP TABLE demo.src; CREATE TABLE demo.src (amount decimal(9,2) NULL, id int NOT NULL, region nvarchar(20) NULL)

    sql> INSERT INTO demo.src VALUES (30, 3, N'c'), (NULL, 2, N'b'), (10, 1, N'a'), (10, 1, N'a')

    $ scoot run
    succeeded: none of 3 groups changed, dw.demo.dst is unchanged in 940 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}

The two equal rows of a become two other equal rows. An XOR of the hashes would see no change.

    sql> UPDATE demo.src SET amount = 11 WHERE region = N'a'

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 2 rows, inserted 2 rows in 1.1 s; left 2 groups unchanged (2 rows)
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}

NULL becomes the text n, which is how NULL is written into the hash.

    sql> UPDATE demo.src SET region = N'n' WHERE region = N'c'

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 0 rows, inserted 1 row in 479 ms; left 2 groups unchanged (3 rows); 1 group the source no longer has stayed as they were
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":4,"target_rows":5}

    sql> UPDATE demo.src SET region = NULL WHERE region = N'n'

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 0 rows, inserted 1 row in 2.8 s; left 2 groups unchanged (3 rows); 2 groups the source no longer has stayed as they were
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":5,"target_rows":6}
