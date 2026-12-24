# decimal(10,2) becomes decimal(12,4)

    sql> CREATE TABLE demo.src (v decimal(10,2) NOT NULL)

    sql> INSERT INTO demo.src VALUES ('1.25')

    sql> INSERT INTO demo.src VALUES ('2.25')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "decimal(18,6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 3.0 s; the watermark on v is 2.25
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2.25","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v decimal(12,4) NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 1.8 s; the watermark on v is 2.25
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2.25","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2.2501'), ('9')

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 403 ms; the watermark on v is 9.0000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"9.0000","source":"src","reads":"demo.src"}
