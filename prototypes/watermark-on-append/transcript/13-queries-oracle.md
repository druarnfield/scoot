# Oracle queries: a WITH and an ORDER BY both work

pipelines/orders.yaml

    source: ora
    query: WITH q AS (SELECT ID, AT, NOTE FROM SCOOT_TEST.ORDERS) SELECT * FROM q ORDER BY ID
    target: demo.dst
    strategy: append
    watermark: AT

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.1 s; the watermark on AT is 2026-12-22 10:00:00.123456
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"AT","family":"datetime","value":"2026-12-22 10:00:00.123456","source":"ora","reads":"query sha256:01e4f11fbcae"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 716 ms; the watermark on AT is 2026-12-22 10:00:00.123456
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"AT","family":"datetime","value":"2026-12-22 10:00:00.123456","source":"ora","reads":"query sha256:01e4f11fbcae"}

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 512 ms; the watermark on AT is 2026-12-22 10:00:00.123458
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"AT","family":"datetime","value":"2026-12-22 10:00:00.123458","source":"ora","reads":"query sha256:01e4f11fbcae"}
    the target holds: 1, 2
