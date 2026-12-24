# The target rounds the watermark and the key; the sweep still finds one row and then none

    sql> CREATE TABLE demo.src (id bigint NOT NULL, changed_at datetime2(6) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-10 09:00:00.600000'), (2, '2026-12-20 09:00:00.600000')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day
    columns:
      id: {type: int}
      changed_at: {type: datetime2(0)}

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 414 ms; the watermark on changed_at is 2026-12-20 09:00:00.600000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.600000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 968 ms; the watermark on changed_at is 2026-12-20 09:00:00.600000; the sweep compared 2 rows in 430 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.600000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (3, '2026-12-11 09:00:00.600000')

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 1 row, added 1 row in 527 ms; the watermark on changed_at is 2026-12-20 09:00:00.600000; the sweep compared 3 rows in 199 ms: 1 missing, 0 different, read again in 1 range; 1 row arrived below the watermark, the furthest by 216h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.600000","source":"src","reads":"demo.src"}

    $ scoot run --sweep
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 454 ms; the watermark on changed_at is 2026-12-20 09:00:00.600000; the sweep compared 3 rows in 193 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.600000","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
