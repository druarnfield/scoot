# A run key beside a watermark

    sql> CREATE TABLE demo.src (id int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run --run-key 2026-12-23
    succeeded: created dw.demo.dst with 1 row in 1.5 s; the watermark on id is 1
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"1","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (2)

    $ scoot run --run-key 2026-12-23
    skipped: already succeeded in run 01a2a308-3109-7324-a0a6-6c3dc4b1cb24 at 2026-12-23T13:12:35Z under the run key "2026-12-23"
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"1","source":"src","reads":"demo.src"}

Skipped, although row 2 is waiting. Without the key the same retry loads it, once.

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 476 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
    the target holds: 1, 2
