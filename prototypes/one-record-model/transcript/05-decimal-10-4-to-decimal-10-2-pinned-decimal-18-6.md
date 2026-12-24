# decimal(10,4) becomes decimal(10,2)

    sql> CREATE TABLE demo.src (v decimal(10,4) NOT NULL)

    sql> INSERT INTO demo.src VALUES ('1.2549')

    sql> INSERT INTO demo.src VALUES ('2.2551')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "decimal(18,6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 3.0 s; the watermark on v is 2.2551
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2.2551","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v decimal(10,2) NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 1.7 s; the watermark on v is 2.2551
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2.2551","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2.27'), ('9')

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 484 ms; the watermark on v is 9.00
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"9.00","source":"src","reads":"demo.src"}
