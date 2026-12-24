# Today, with no checks declared: a full pipeline whose source answers wrongly

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (1000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 1,000 rows in <duration>
    exit 0

The source answers with nothing. Scoot already stops this (`allow_empty` is false unless declared).

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (0) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    ERROR orders failed: empty_extract: the extract is empty and orders is a full pipeline: set allow_empty: true if an empty target is right
    exit 1
    the target holds 1000 rows

The source answers with 3 rows of 1,000. Nothing stops this.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (3) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    INFO orders succeeded: replaced the 1,000 rows of dw.demo.dst with 3 rows in <duration>
    exit 0
    the target holds 3 rows
