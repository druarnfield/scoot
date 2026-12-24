# A source that is for good less than half the size it was

    sql> CREATE TABLE demo.src (id int NULL, customer int NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    checks:
      - usual_rows: 50

10 runs of 1,000 rows, then runs of 400. It warned on 6 runs in a row, and then 400 was the usual.
