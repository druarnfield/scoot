# The three that hurt append: a tie, a NULL and a date in the future

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at date NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20'), (2, N'open', NULL), (3, N'open', '2062-12-20')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

The watermark is the greatest value that is not in the future. Row 2 (NULL) and row 3 (2062) stay above it.

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 2.0 s; the watermark on changed_at is 2026-12-20 00:00:00.000000; 2 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

    sql> INSERT INTO demo.src VALUES (4, N'open', '2026-12-20')

    sql> UPDATE demo.src SET status = N'paid' WHERE id IN (2, 3)

    $ scoot run
    succeeded: merged 4 rows into dw.demo.dst: replaced 3 rows, added 1 row in 851 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000; 2 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

Row 4, a tie, is loaded, and so are the changes to 2 and 3.
    the target holds: 1-open, 2-paid, 3-paid, 4-open

    sql> INSERT INTO demo.src VALUES (5, N'open', '2026-12-21')

    $ scoot run
    succeeded: merged 5 rows into dw.demo.dst: replaced 4 rows, added 1 row in 470 ms; the watermark on changed_at is 2026-12-21 00:00:00.000000; 2 rows with no changed_at, or one in the future, will be read again on every run
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 00:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-open, 2-paid, 3-paid, 4-open, 5-open
