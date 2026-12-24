# Several checks fail at once, scoot's own among them

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL, name nvarchar(20) NULL)

    sql> INSERT INTO demo.src VALUES (1, 7, N'short'), (1, NULL, N'longer than ten'), (2, 7, N'short')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    columns:
      name: {type: nvarchar(10)}
    checks:
      - min_rows: 100
      - unique: [id]
      - not_null: [customer]

    $ scoot run
    ERROR orders declared check unique (id): 1 key is on more than one row: 1 (2 rows)
    ERROR orders failed: check_failed: the extract does not fit dw.demo.dst, and nothing was written: column name is nvarchar(10), which holds at most 10 UTF-16 code units, and 1 row holds a longer value: 'longer than ten'; handle the values in the query; also, the extract failed 3 checks declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 100 are asked for; unique (id): 1 key is on more than one row; not_null (customer): 1 row holds NULL
    exit 1
    the target does not exist

The query mends the name. Now only the declared checks fail, and the code is theirs.

pipelines/orders.yaml

    source: src
    query: SELECT id, customer, LEFT(name, 10) AS name FROM demo.src
    target: demo.dst
    strategy: full
    columns:
      name: {type: nvarchar(10)}
    checks:
      - min_rows: 100
      - unique: [id]
      - not_null: [customer]

    $ scoot run
    ERROR orders declared check unique (id): 1 key is on more than one row: 1 (2 rows)
    ERROR orders failed: declared_check_failed: the extract failed 3 checks declared to stop the run, and nothing was written to dw.demo.dst: min_rows: the extract has 3 rows, and at least 100 are asked for; unique (id): 1 key is on more than one row; not_null (customer): 1 row holds NULL
    exit 1
