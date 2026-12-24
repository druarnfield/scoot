# An append pipeline on a day with no new rows

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (5) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    checks:
      - min_rows: 1

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 5 rows in <duration>
    exit 0

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (0) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

The author has to know whether an empty extract is ordinary. Here it is, and the check stops the run.

    $ scoot run
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 0 rows, and at least 1 is asked for
    exit 1

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    checks:
      - min_rows: 1
        on_failure: warn

    $ scoot run
    WARN orders declared check min_rows: the extract has 0 rows, and at least 1 is asked for
    INFO orders succeeded: the extract is empty, dw.demo.dst is unchanged in <duration>; warned by 1 declared check
    exit 0
    the target holds 5 rows
