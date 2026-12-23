# An overlap catches a transaction that was open while the extract ran (Oracle)

Session A inserts row 2 (09:50) and row 3 (07:00) and does not commit. Session B inserts row 4 (10:00) and commits.

pipelines/orders.yaml

    source: ora
    table: SCOOT_TEST.ORDERS
    target: demo.dst
    strategy: merge
    key: [ID]
    watermark: CHANGED_AT
    overlap: 2 hours

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 742 ms; the watermark on CHANGED_AT is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"CHANGED_AT","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"ora","reads":"SCOOT_TEST.ORDERS"}

Session A commits.

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads CHANGED_AT from 2026-12-20 08:00:00.000000 on (the watermark 2026-12-20 10:00:00.000000 less 2 hours)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: merged 3 rows into dw.demo.dst: replaced 2 rows, added 1 row in 829 ms; the watermark on CHANGED_AT is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"CHANGED_AT","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"ora","reads":"SCOOT_TEST.ORDERS"}

Row 2 was inside the two hours and is caught; rows 1 and 4 were read again and are there once. Row 3 is older than the overlap and is LOST in silence.
    the target holds: 1, 2, 4
