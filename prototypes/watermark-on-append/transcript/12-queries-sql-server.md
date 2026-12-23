# SQL Server queries: read past a watermark as a derived table

    sql> CREATE TABLE demo.src (id int NOT NULL)

    sql> INSERT INTO demo.src VALUES (1), (2)

pipelines/orders.yaml

    source: src
    query: WITH q AS (SELECT id FROM demo.src) SELECT id FROM q
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    failed: source_metadata_failed: the columns of the query could not be read from the source src: Incorrect syntax near the keyword 'WITH'. (SQL Server error 156, state 1)
Incorrect syntax near the keyword 'with'. If this statement is a common table expression, an xmlnamespaces clause or a change tracking context clause, the previous statement must be terminated with a semicolon. (SQL Server error 319, state 1)
Incorrect syntax near ')'. (SQL Server error 102, state 1)
The batch could not be analyzed because of compile errors. (SQL Server error 11501, state 1)

pipelines/orders.yaml

    source: src
    query: SELECT id FROM demo.src ORDER BY id
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    failed: source_metadata_failed: the columns of the query could not be read from the source src: The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified. (SQL Server error 1033, state 1)
The batch could not be analyzed because of compile errors. (SQL Server error 11501, state 1)

pipelines/orders.yaml

    source: src
    query: SELECT id FROM demo.src -- a comment
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 561 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"query sha256:fcbacf0b834d"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 331 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"query sha256:fcbacf0b834d"}
