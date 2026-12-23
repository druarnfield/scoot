# Oracle DATE

pipelines/orders.yaml

    source: ora
    table: SCOOT_TEST.SRC
    target: demo.dst
    strategy: append
    watermark: W

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 718 ms; the watermark on W is 2026-12-22 10:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-22 10:00:00.000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 603 ms; the watermark on W is 2026-12-22 10:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-22 10:00:00.000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 471 ms; the watermark on W is 2026-12-22 10:00:01.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-22 10:00:01.000000","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 274 ms; the watermark on W is 2026-12-22 10:00:01.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"W","family":"datetime","value":"2026-12-22 10:00:01.000000","source":"ora","reads":"SCOOT_TEST.SRC"}
    the target holds: 1, 2
