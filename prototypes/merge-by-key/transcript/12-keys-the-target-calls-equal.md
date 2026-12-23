# Two keys at the source, one to the target's collation

    sql> CREATE TABLE demo.src (code nvarchar(10) COLLATE Latin1_General_BIN2 NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (N'a1', N'open', '2026-12-20'), (N'A1', N'paid', '2026-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [code]
    watermark: changed_at

In one extract it is caught: the check runs on the server, in the target's collation.

    $ scoot run
    failed: check_failed: the extract has 2 rows with the same key (code) as another, 1 key in all, as dw compares them, and nothing says which is right

    sql> DELETE FROM demo.src WHERE status = N'paid'

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 1.6 s; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["code"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (N'A1', N'paid', '2026-12-21')

    sql> UPDATE demo.src SET changed_at = '2026-12-19' WHERE status = N'open'

In two extracts it is not. A1 replaces a1: a row is LOST in silence.

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.4 s; the watermark on changed_at is 2026-12-21 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["code"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: A1-paid
