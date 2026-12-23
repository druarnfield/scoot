# Oracle NUMBER

pipelines/orders.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC
    target: demo.dst
    strategy: merge
    key: [ID]
    watermark: W
    overlap: 1

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 893 ms; the watermark on W is 12.5000000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.5000000000","source":"ora","reads":"query sha256:48aeceb07746"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 835 ms; the watermark on W is 12.5000000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.5000000000","source":"ora","reads":"query sha256:48aeceb07746"}

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 862 ms; the watermark on W is 12.6000000000
    _scoot.targets: dw.demo.dst | merge | ["ID"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.6000000000","source":"ora","reads":"query sha256:48aeceb07746"}
    the target holds: 1, 2
