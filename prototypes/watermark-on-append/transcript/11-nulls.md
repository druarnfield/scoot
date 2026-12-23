# A NULL in the watermark column

    sql> CREATE TABLE demo.src (id int NULL)

    sql> INSERT INTO demo.src VALUES (1), (2)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 562 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (NULL), (3)

    $ scoot run
    failed: check_failed: 1 row of the extract with a NULL in id, the watermark column: no watermark is ever past a NULL, so such a row could not be loaded exactly once; give it a value, or leave it out in a query
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
    the target holds: 1, 2
