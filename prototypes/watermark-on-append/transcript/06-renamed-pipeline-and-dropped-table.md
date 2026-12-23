# A renamed pipeline; a target dropped by hand

    sql> CREATE TABLE demo.src (id int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1), (2)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 2.5 s; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}

orders.yaml is renamed to sales_orders.yaml.

pipelines/sales_orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    sql> INSERT INTO demo.src VALUES (3)

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 706 ms; the watermark on id is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"3","source":"src","reads":"demo.src"}

    sql> DROP TABLE demo.dst

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 436 ms; the watermark on id is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"3","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3
