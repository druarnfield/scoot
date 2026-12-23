# A first run that extracts nothing

    sql> CREATE TABLE demo.src (id int NOT NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst empty in 3.0 s; the watermark on id is none yet
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":null,"source":"src","reads":"demo.src"}

The record is there with no value. Without it the next run would find a target with no watermark and stop.

    sql> INSERT INTO demo.src VALUES (1), (2)

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 465 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
    the target holds: 1, 2
