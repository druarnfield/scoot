# The row count beside past runs

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    checks:
      - usual_rows: 50

Three past runs are needed before there is anything to compare with.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (1000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 1,000 rows in <duration>
    exit 0

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (1010) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    INFO orders succeeded: replaced the 1,000 rows of dw.demo.dst with 1,010 rows in <duration>
    exit 0

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (990) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    INFO orders succeeded: replaced the 1,010 rows of dw.demo.dst with 990 rows in <duration>
    exit 0

    $ scoot status --run <run id>
    scoot status   project demo   environment test   1 pipeline
    Run <run id>   succeeded   started <time>   finished <time>
    No run key   selected every pipeline
    
    PIPELINE  OUTCOME    STARTED (UTC)        DURATION  ROWS IN
    orders    succeeded  <time>  <duration>    990
        check usual_rows: not made: not compared: too few past runs, or a full refresh
    exit 0

GAP, by decision: 3 rows of 1,000 only warns. The target is all but emptied, and the run succeeds.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (3) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    $ scoot run
    WARN orders declared check usual_rows: the extract has 3 rows, and by past runs 500 to 1,500 is usual
    INFO orders succeeded: replaced the 990 rows of dw.demo.dst with 3 rows in <duration>; warned by 1 declared check
    exit 0
    the target holds 3 rows

    $ scoot status
    scoot status   project demo   environment test   1 pipeline
    
    PIPELINE  OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
    orders    succeeded  <time>  <duration>     3        <time>
        check usual_rows: warned: the extract has 3 rows, and by past runs 500 to 1,500 is usual
    exit 0
