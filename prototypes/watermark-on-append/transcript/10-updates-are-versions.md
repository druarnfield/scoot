# An updated row, with a watermark on its change time

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-22 09:00'), (2, N'open', '2026-12-22 10:00')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: changed_at

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.6 s; the watermark on changed_at is 2026-12-22 10:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 10:00:00.000000","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET status = N'paid', changed_at = '2026-12-23 09:00' WHERE id = 1

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 816 ms; the watermark on changed_at is 2026-12-23 09:00:00.000000
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-23 09:00:00.000000","source":"src","reads":"demo.src"}

Append adds the new version beside the old one.
    the target holds: 1-open, 1-paid, 2-open
