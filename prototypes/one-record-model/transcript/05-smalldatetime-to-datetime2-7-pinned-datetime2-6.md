# smalldatetime becomes datetime2(7)

    sql> CREATE TABLE demo.src (v smalldatetime NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:01')

pipelines/p.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: v
    columns:
      v: {type: "datetime2(6)"}

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 2.1 s; the watermark on v is 2026-12-20 10:01:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 10:01:00.000000","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v datetime2(7) NOT NULL

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 912 ms; the watermark on v is 2026-12-20 10:01:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-20 10:01:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('2026-12-20 10:01:00.0000001'), ('2026-12-25')

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 594 ms; the watermark on v is 2026-12-25 00:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"datetime","value":"2026-12-25 00:00:00.000000","source":"src","reads":"demo.src"}
