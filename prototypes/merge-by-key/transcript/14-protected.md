# A protected pipeline whose watermark column changes

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL, seq int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20', 1)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    protected: true

    $ scoot run
    succeeded: created dw.demo.dst with 1 row in 981 ms; the watermark on changed_at is 2026-12-20 00:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 00:00:00.000000","source":"src","reads":"demo.src"}

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: seq
    protected: true

Under append this stays stopped until protection is removed. Here it carries on.

    $ scoot run
    warning: the watermark is now seq (number) and was changed_at (datetime): this run reads every row of the source and merges them, which loads none twice and leaves rows deleted at the source
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 1.6 s; the watermark on seq is 1
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"seq","family":"number","value":"1","source":"src","reads":"demo.src"}
