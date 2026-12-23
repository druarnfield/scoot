# Oracle NUMBER(10)

pipelines/orders.yaml

    source: ora
    table: SCOOT_TEST.SRC
    target: demo.dst
    strategy: append
    watermark: W

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 958 ms; the watermark on W is -5
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"-5","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 635 ms; the watermark on W is -5
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"-5","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 525 ms; the watermark on W is -4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"-4","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 308 ms; the watermark on W is -4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"number","value":"-4","source":"ora","reads":"SCOOT_TEST.SRC"}
    the target holds: 1, 2
