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

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 2.1 s; the watermark on v is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2","source":"src","reads":"demo.src"}

    sql> ALTER TABLE demo.src ALTER COLUMN v bigint NOT NULL

    $ scoot run
    failed: definition_change_needs_full_refresh: the definition of dw.demo.dst changed in a way an append pipeline cannot apply in place: column v changed from int to bigint; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES ('3'), ('9')

    $ scoot run
    failed: definition_change_needs_full_refresh: the definition of dw.demo.dst changed in a way an append pipeline cannot apply in place: column v changed from int to bigint; run with --full-refresh to replace the table, which discards the 2 rows it holds and loads the current extract
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"v","family":"number","value":"2","source":"src","reads":"demo.src"}
