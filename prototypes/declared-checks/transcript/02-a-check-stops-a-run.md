# Checks that pass, then one that stops the run and one that warns

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (1000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    checks:
      - min_rows: 500
      - unique: [id]
      - not_null: [id, customer]
        on_failure: warn

    $ scoot run
    INFO orders succeeded: created dw.demo.dst with 1,000 rows in <duration>
    exit 0
    the target holds 1000 rows

The source answers with 3 rows, one without a customer.

    sql> TRUNCATE TABLE demo.src; INSERT INTO demo.src (id, customer) SELECT TOP (3) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 7 FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b

    sql> UPDATE demo.src SET customer = NULL WHERE id = 2

    $ scoot run
    WARN orders declared check not_null (customer): 1 row holds NULL
    ERROR orders failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
    exit 1
    the target holds 1000 rows

    $ scoot status
    scoot status   project demo   environment test   1 pipeline
    
    PIPELINE  OUTCOME  STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
    orders    failed   <time>  <duration>    -        <time>
        declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
        check not_null (customer): warned: 1 row holds NULL
    exit 0

    $ scoot status --format json
    {"project":"demo","environment":"test","state_schema_exists":true,"run":null,"pipelines":[{"pipeline":"orders","target":"dw.demo.dst","outcome":"failed","run_id":"<run id>","started_at":"<time>","duration_ms":0,"rows_extracted":null,"rows_inserted":null,"rows_deleted":null,"groups_replaced":null,"error":{"code":"declared_check_failed","message":"the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for","sql_error_number":null},"checks":[{"check":"min_rows","columns":[],"on_failure":"stop","outcome":"failed","measured":3,"low":500,"high":null},{"check":"unique","columns":["id"],"on_failure":"stop","outcome":"passed","measured":0,"low":null,"high":0},{"check":"not_null","columns":["id"],"on_failure":"warn","outcome":"passed","measured":0,"low":null,"high":0},{"check":"not_null","columns":["customer"],"on_failure":"warn","outcome":"failed","measured":1,"low":null,"high":0}],"last_success_at":"<time>"}]}
    exit 0

    $ scoot status --run <run id>
    scoot status   project demo   environment test   1 pipeline
    Run <run id>   failed   started <time>   finished <time>
    No run key   selected every pipeline
    
    PIPELINE  OUTCOME  STARTED (UTC)        DURATION  ROWS IN
    orders    failed   <time>  <duration>    -
        declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for
        check min_rows: stopped the run: the extract has 3 rows, and at least 500 are asked for
        check unique (id): passed: no key is on more than one row
        check not_null (id): passed: no row holds NULL
        check not_null (customer): warned: 1 row holds NULL
    exit 0

The same failure as a JSON log, and what is recorded for the two runs so far.

    $ scoot run --log-format json
    {"time":"<time>","level":"warn","msg":"declared check not_null (customer): 1 row holds NULL","run_id":"<run id>","event":"log","pipeline":"orders"}
    {"time":"<time>","level":"error","msg":"failed: declared_check_failed: the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for","run_id":"<run id>","event":"pipeline_finished","pipeline":"orders","duration_ms":0,"outcome":"failed","error":{"code":"declared_check_failed","message":"the extract failed 1 check declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 500 are asked for","sql_error_number":null},"checks":[{"check":"min_rows","columns":[],"on_failure":"stop","outcome":"failed","measured":3,"low":500,"high":null},{"check":"unique","columns":["id"],"on_failure":"stop","outcome":"passed","measured":0,"low":null,"high":0},{"check":"not_null","columns":["id"],"on_failure":"warn","outcome":"passed","measured":0,"low":null,"high":0},{"check":"not_null","columns":["customer"],"on_failure":"warn","outcome":"failed","measured":1,"low":null,"high":0}]}
    exit 1
    _scoot.check_results: min_rows | NULL | stop | passed | 1000 | 500 | NULL
    _scoot.check_results: unique | ["id"] | stop | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["id"] | warn | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["customer"] | warn | passed | 0 | NULL | 0
    _scoot.check_results: min_rows | NULL | stop | failed | 3 | 500 | NULL
    _scoot.check_results: unique | ["id"] | stop | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["id"] | warn | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["customer"] | warn | failed | 1 | NULL | 0
    _scoot.check_results: min_rows | NULL | stop | failed | 3 | 500 | NULL
    _scoot.check_results: unique | ["id"] | stop | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["id"] | warn | passed | 0 | NULL | 0
    _scoot.check_results: not_null | ["customer"] | warn | failed | 1 | NULL | 0
