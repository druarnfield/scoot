# An Oracle source: every kind of column

pipelines/sales.yaml

    source: ora
    table: SCOOT_TEST.SRC
    target: demo.dst
    strategy: group_replace
    group_by: [REGION]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 898 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["C","D","F","N","R","REGION","T"],"groups":2,"target_rows":2}

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 1.2 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["C","D","F","N","R","REGION","T"],"groups":2,"target_rows":2}

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 1 row, inserted 1 row in 1.1 s; left 1 group unchanged (1 row)
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["C","D","F","N","R","REGION","T"],"groups":2,"target_rows":2}
