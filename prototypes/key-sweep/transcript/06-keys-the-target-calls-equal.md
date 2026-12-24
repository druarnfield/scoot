# Two keys at the source, one to the target's collation: ordinary runs lose a row, a sweep stops

    sql> CREATE TABLE demo.src (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (N'a1', N'open', '2026-12-14'), (N'b1', N'open', '2026-12-18')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [code]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 533 ms; the watermark on changed_at is 2026-12-18 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["code"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-18 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (N'A1', N'paid', '2026-12-20')

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 523 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["code"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: A1-paid, b1-open

    $ scoot run --sweep
    failed: check_failed: the extract has 2 rows with the same key (code) as another, 1 key in all, as dw compares them, and nothing says which is right
    _scoot.targets: dw.demo.dst | merge | ["code"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}
