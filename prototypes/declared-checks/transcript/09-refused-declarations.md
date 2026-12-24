# What validate and plan refuse

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    allow_empty: true
    checks:
      - min_rows: 1
      - usual_rows: 50
        on_failure: stop
      - unique: []
      - min_rows: 5
        unique: [id]
      - not_null: [id]
        on_failure: ignore

    $ scoot validate
    pipelines/orders.yaml:7: min_rows: the pipeline also says allow_empty: true, and an empty extract cannot be both; take one out, or give the check on_failure: warn
    pipelines/orders.yaml:9: on_failure: usual_rows compares with past runs, which only ever warns; take on_failure out, or declare min_rows to stop a run
    pipelines/orders.yaml:10: unique: at least one column is needed
    pipelines/orders.yaml:12: checks: exactly one of min_rows, unique, not_null and usual_rows is needed, found min_rows and unique
    pipelines/orders.yaml:14: on_failure: "ignore" is not stop or warn
    5 problems in 3 files checked.
    Environment variables referenced: SCOOT_TEST_MSSQL_HOST, SCOOT_TEST_MSSQL_PASSWORD, SCOOT_TEST_MSSQL_PORT, SCOOT_TEST_MSSQL_USER
    exit 1

A column the extract lacks is found by plan, before anything is read.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    checks:
      - unique: [id, line_no]

    $ scoot plan
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    The state schema _scoot does not exist: the first run creates it, and until then no target is a managed target.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION   DEFINITION  NOTES
    x orders    full      dw.demo.dst  BLOCKED  -           invalid check
    
    Details (only pipelines marked ! or x)
    
    x orders   invalid_check: the checks of orders cannot be made: column line_no is not in the extract of demo.src; name columns of the extract
    
    Plan: 0 would run, 1 blocked, 0 skipped, 0 warnings.
    exit 1
