# Oracle NUMBER

pipelines/orders.yaml

    source: ora
    table: SCOOT_TEST.SRC
    target: demo.dst
    strategy: append
    watermark: W

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 704 ms; the watermark on W is 12.5000000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.5000000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 450 ms; the watermark on W is 12.5000000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.5000000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 313 ms; the watermark on W is 12.6000000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.6000000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 420 ms; the watermark on W is 12.6000000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"12.6000000000","source":"ora","reads":"SCOOT_TEST.SRC"}
    the target holds: 1, 2
