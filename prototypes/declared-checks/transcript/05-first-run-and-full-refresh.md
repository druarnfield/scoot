# A first run and a full refresh are held to the same checks

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (3) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    checks:
      - min_rows: 500

A first run that is stopped creates no table.

    $ scoot run
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
    exit 1
    the target does not exist

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (1000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 1,000 rows in <duration>
    exit 0

A full refresh while the source is short: the rows it would have discarded are still there.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (3) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run --full-refresh
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
    exit 1
    the target holds 1000 rows

A run that a check stopped did not succeed, so its run key does not skip the retry.

    $ scoot run --run-key 2026-12-24
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
    exit 1

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (600) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run --run-key 2026-12-24
    INFO orders succeeded: inserted 600 rows into dw.demo.dst in <duration>
    exit 0
    the target holds 1600 rows

    $ scoot run --run-key 2026-12-24
    INFO orders skipped: already succeeded in run <run id> at <time> under the run key "2026-12-24"
    exit 0
