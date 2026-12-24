# Oracle TIMESTAMP(9), read as a query

pipelines/orders.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC
    target: demo.dst
    strategy: merge
    key: [ID]
    watermark: W

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 494 ms; the watermark on W is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"ora","reads":"query sha256:3df7a39b162a"}

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 2.0 s; the watermark on W is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 974 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 230h0m
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"ora","reads":"query sha256:3df7a39b162a"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.1 s; the watermark on W is 2026-12-20 00:00:00.000000; the sweep compared 3 rows in 394 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"ora","reads":"query sha256:3df7a39b162a"}
    the target holds: a, b, c
