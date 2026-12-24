# Oracle NUMBER, read as a query

pipelines/orders.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC
    target: demo.dst
    strategy: merge
    key: [ID]
    watermark: W

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 459 ms; the watermark on W is 1000.0000000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"1000.0000000000","source":"ora","reads":"query sha256:d76bc4ddbad6"}

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 1.4 s; the watermark on W is 1000.0000000000; the sweep compared 3 rows in 477 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 987.4
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"1000.0000000000","source":"ora","reads":"query sha256:d76bc4ddbad6"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.0 s; the watermark on W is 1000.0000000000; the sweep compared 3 rows in 1.1 s: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"1000.0000000000","source":"ora","reads":"query sha256:d76bc4ddbad6"}
    the target holds: a, b, c
