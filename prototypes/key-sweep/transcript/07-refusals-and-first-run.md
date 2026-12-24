# Where a sweep is refused, and where it has nothing to do

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]

    $ scoot run --sweep
    failed: sweep_not_possible: a sweep is for a merge with a watermark, and orders declares no watermark, so every run reads every row already

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: changed_at

    $ scoot run --sweep
    failed: sweep_not_possible: a sweep is for a merge with a watermark, and orders is append

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day

A first run reads everything: there is nothing to compare, and no sweep is made.

    $ scoot run --sweep
    succeeded: created dw.demo.dst with 1 row in 261 ms; the watermark on changed_at is 2026-12-14 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-14 00:00:00.000000","source":"src","reads":"demo.src"}
