# A string cannot carry a watermark

    sql> CREATE TABLE demo.src (id nvarchar(10) NOT NULL)

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    failed: invalid_watermark: the watermark of orders is the column id, which is nvarchar: a watermark is of a whole or exact number, a date, a date and time, or a rowversion
