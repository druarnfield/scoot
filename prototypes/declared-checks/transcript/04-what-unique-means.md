# What counts as the same key

    sql> CREATE TABLE demo.src (code nvarchar(10) NULL, at datetime2(3) NOT NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    checks:
      - unique: [code]
        on_failure: warn

Two NULLs are the same key, as in a unique index of SQL Server.

    sql> INSERT INTO demo.src VALUES (NULL, '2026-12-24'), (NULL, '2026-12-24')

    $ scoot run
    WARN orders declared check unique (code): 1 key is on more than one row: NULL (2 rows)
    INFO orders succeeded: created dw.demo.dst with 2 rows in <duration>; warned by 1 declared check
    exit 0

GAP: keys that differ only by case, or by a trailing space, pass. The target's collation says they are equal.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src VALUES (N'ab', '2026-12-24'), (N'AB', '2026-12-24'), (N'ab ', '2026-12-24')

    $ scoot run
    INFO orders succeeded: replaced the 2 rows of dw.demo.dst with 3 rows in <duration>
    exit 0
    SELECT COUNT(DISTINCT code) on the target says 1

An override that makes two decimals one is caught: scoot converts them before the checks.

pipelines/orders.yaml

    source: src
    query: SELECT CAST(v AS decimal(9,3)) AS v FROM (VALUES (1.001), (1.002)) AS a(v)
    target: demo.dst
    strategy: full
    columns:
      v: {type: 'decimal(9,2)'}
    checks:
      - unique: [v]

    $ scoot run
    ERROR orders declared check unique (v): 1 key is on more than one row: 1.00 (2 rows)
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: unique (v): 1 key is on more than one row
    exit 1

GAP: an override that makes two times one is not. They are rounded later, as the load is written.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src VALUES (N'a', '2026-12-24T10:00:00.100'), (N'a', '2026-12-24T10:00:00.200')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    columns:
      at: {type: datetime2(0)}
    checks:
      - unique: [at]

    $ scoot run
    INFO orders succeeded: replaced the table dw.demo.dst, which held 3 rows, with 2 rows in <duration>; its definition changed
    exit 0
    SELECT COUNT(DISTINCT at) on the target says 1
