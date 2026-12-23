# One extract holds a key twice

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20 09:00'), (1, N'paid', '2026-12-20 10:00'), (2, N'open', '2026-12-20 09:30')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

The default: the run fails, on a first run too, and the target is not touched.

    $ scoot run
    failed: check_failed: the extract has 2 rows with the same key (id) as another, 1 key in all, as dw compares them, and nothing says which is right

The other choice, for a source that is a log of changes: keep the row with the greatest watermark.

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    duplicate_keys: newest

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 644 ms; the watermark on changed_at is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-paid, 2-open

    sql> INSERT INTO demo.src VALUES (1, N'sent', '2026-12-20 11:00')

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 696 ms; the watermark on changed_at is 2026-12-20 11:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 11:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-sent, 2-open

Two newest rows: neither is the newest, so this fails whatever is declared.

    sql> INSERT INTO demo.src VALUES (2, N'paid', '2026-12-20 12:00'), (2, N'void', '2026-12-20 12:00')

    $ scoot run
    failed: check_failed: the extract has 2 rows with the same key (id) as another, 1 key in all, as dw compares them, and they have the same changed_at too, so none is the newest
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 11:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-sent, 2-open
