# Grouped by something that is not the period: refused, and what would happen if it were not

    sql> CREATE TABLE demo.src (month nchar(7) NOT NULL, region nvarchar(10) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-01', 'North', 1), ('2026-07', 'North', 7), ('2026-08', 'North', 8)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    window:
      column: month
      period: month
      length: 3

    $ scoot validate
    pipelines/measures.yaml:7: window: column: month is not one of the grouping columns (region), so a group could have rows both inside and outside the window, and replacing it would lose the rows outside: add month to group_by
    1 problem in 3 files checked.
    Environment variables referenced: SCOOT_TEST_MSSQL_HOST, SCOOT_TEST_MSSQL_PASSWORD, SCOOT_TEST_MSSQL_PORT, SCOOT_TEST_MSSQL_USER

What it would do, made with a filter written by hand under plain group replace:

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 635 ms

pipelines/measures.yaml

    source: src
    query: SELECT * FROM demo.src WHERE month >= '2026-06'
    target: demo.dst
    strategy: group_replace
    group_by: [region]

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 3 rows, inserted 2 rows in 471 ms

January is lost, and the run succeeded.
    the target holds: 2026-07 North, 2026-08 North
