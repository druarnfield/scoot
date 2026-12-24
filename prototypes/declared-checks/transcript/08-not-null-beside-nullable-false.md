# `not_null` beside the column override `nullable: false`, which is there today

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (5) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 5 rows in <duration>
    exit 0

On a target that exists, the override changes the target's definition, and an append pipeline needs a full refresh for that.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    columns:
      customer: {nullable: false}

    $ scoot run
    ERROR orders failed: definition_change_needs_full_refresh: the definition of dw.demo.dst changed in a way an append pipeline cannot apply in place: column customer changed from int to int NOT NULL; run with --full-refresh to replace the table, which discards the 5 rows it holds and loads the current extract
    exit 1

The declared check changes nothing in the target.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    checks:
      - not_null: [customer]

    $ scoot run
    INFO orders succeeded: inserted 5 rows into dw.demo.dst in <duration>
    exit 0

    sql> INSERT INTO demo.src VALUES (6, NULL)

    $ scoot run
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: not_null (customer): 1 row holds NULL
    exit 1
    the target holds 10 rows
