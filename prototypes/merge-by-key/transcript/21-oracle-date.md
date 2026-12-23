# Oracle DATE

pipelines/orders.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC
    target: demo.dst
    strategy: merge
    key: [ID]
    watermark: W
    overlap: 1 hour

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 685 ms; the watermark on W is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"ora","reads":"query sha256:bd4c650ce652"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.2 s; the watermark on W is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"ora","reads":"query sha256:bd4c650ce652"}

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 652 ms; the watermark on W is 2026-12-20 10:00:01.000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-20 10:00:01.000000","source":"ora","reads":"query sha256:bd4c650ce652"}
    the target holds: 1, 2
