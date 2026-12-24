# int becomes bigint

    sql> CREATE TABLE demo.src (v int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('1')

    sql> INSERT INTO demo.src VALUES ('2')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "decimal(18,6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.8 s; the watermark on v is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v bigint NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 953 ms; the watermark on v is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('3'), ('9')

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 513 ms; the watermark on v is 9
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"9","source":"src","reads":"demo.src"}
