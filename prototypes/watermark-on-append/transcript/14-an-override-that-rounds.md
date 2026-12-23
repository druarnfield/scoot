# A column override that rounds the watermark column

    sql> CREATE TABLE demo.src (id int NOT NULL, at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, '2026-12-22 10:00:00.700')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: at
    columns:
      at: {type: datetime2(0)}

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.5 s; the watermark on at is 2026-12-22 10:00:00.700000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"at","family":"datetime","value":"2026-12-22 10:00:00.700000","source":"src","reads":"demo.src"}
    the target holds: 2026-12-22 10:00:01

The target says 10:00:01 and the watermark 10:00:00.700. A watermark read back from the target would lose the next row.

    sql> INSERT INTO demo.src VALUES (2, '2026-12-22 10:00:00.900')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 679 ms; the watermark on at is 2026-12-22 10:00:00.900000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"at","family":"datetime","value":"2026-12-22 10:00:00.900000","source":"src","reads":"demo.src"}
    the target holds: 1, 2
