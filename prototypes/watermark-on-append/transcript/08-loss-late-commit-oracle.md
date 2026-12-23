# LOSS: a transaction that was open while the extract ran (Oracle)

Session A inserts row 2 and does not commit. Session B inserts row 3 and commits.

pipelines/orders.yaml

    source: ora
    table: SCOOT_TEST.ORDERS
    target: demo.dst
    strategy: append
    watermark: ID

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 740 ms; the watermark on ID is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"ID","family":"number","value":"3","source":"ora","reads":"SCOOT_TEST.ORDERS"}

Session A commits. Row 2 is below the watermark and is never loaded.

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 1.0 s; the watermark on ID is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"ID","family":"number","value":"3","source":"ora","reads":"SCOOT_TEST.ORDERS"}
    the target holds: 1, 3
