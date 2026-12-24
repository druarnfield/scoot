# datetime becomes datetime2(7)

    sql> CREATE TABLE demo.src (v datetime NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:00:00.000')

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:00:00.003')

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:00:00.007')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "datetime2(6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 2.9 s; the watermark on v is 2026-12-20 10:00:00.006666
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 10:00:00.006666","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v datetime2(7) NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 1.9 s; the watermark on v is 2026-12-20 10:00:00.006666
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 10:00:00.006666","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:00:00.0066700'), ('2026-12-25')

    $ scoot run
    succeeded: inserted 2 rows into dw.demo.dst in 431 ms; the watermark on v is 2026-12-25 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-25 00:00:00.000000","source":"src","reads":"demo.src"}
