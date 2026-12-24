# date becomes datetime2(3)

    sql> CREATE TABLE demo.src (v date NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-12-19')

    sql> INSERT INTO demo.src VALUES ('2026-12-20')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "datetime2(6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.8 s; the watermark on v is 2026-12-20 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v datetime2(3) NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 2.0 s; the watermark on v is 2026-12-20 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2026-12-20 00:00:00.001'), ('2026-12-25')

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 586 ms; the watermark on v is 2026-12-25 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-25 00:00:00.000000","source":"src","reads":"demo.src"}
