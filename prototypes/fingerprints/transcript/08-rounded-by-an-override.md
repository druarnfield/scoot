# A change smaller than the target's type is no change

    sql> CREATE TABLE demo.src (region nvarchar(20) NOT NULL, amount decimal(18,6) NOT NULL)

    sql> INSERT INTO demo.src VALUES (N'a', 1.000001)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true
    columns:
      amount: {type: "decimal(9,2)"}

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 970 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","region"],"groups":1,"target_rows":1}

    sql> UPDATE demo.src SET amount = 1.000002

    $ scoot run
    succeeded: none of 1 group changed, dw.demo.dst is unchanged in 1.1 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","region"],"groups":1,"target_rows":1}
