# One fingerprint for a whole full extract

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'north', 1, 10), (N'south', 2, 20)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 901 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":2,"rows":2,"hash":"2ef01a0e50015a61e8da5169e73c5672"}

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION               DEFINITION  NOTES
      sales     full      dw.demo.dst  truncate and switch  unchanged   writes only if the extract differs from the last one loaded
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: the extract is the one last loaded (2 rows), dw.demo.dst is unchanged in 376 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":2,"rows":2,"hash":"2ef01a0e50015a61e8da5169e73c5672"}

    $ scoot status
    scoot status   project demo   environment test   1 pipeline
    
    PIPELINE  OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
    sales     succeeded  2026-12-24 00:28:09  333 ms    0        2026-12-24 00:28:09
        the table was unchanged and not written

    sql> UPDATE demo.src SET amount = 11 WHERE id = 1

    $ scoot run
    succeeded: replaced the 2 rows of dw.demo.dst with 2 rows in 601 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":2,"rows":2,"hash":"e4fde20b643f8565f2deef95c4fc7798"}

    sql> DELETE FROM demo.dst WHERE id = 1

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION               DEFINITION  NOTES
    ! sales     full      dw.demo.dst  truncate and switch  unchanged   writes everything it reads: the target holds 1 rows and held 2 when scoot last loaded it, so something else has written to it; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! sales
        warning: sales writes everything it reads this time: the target holds 1 rows and held 2 when scoot last loaded it, so something else has written to it
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: sales writes everything it reads this time: the target holds 1 rows and held 2 when scoot last loaded it, so something else has written to it
    succeeded: replaced the 1 row of dw.demo.dst with 2 rows in 285 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":2,"rows":2,"hash":"e4fde20b643f8565f2deef95c4fc7798"}
    the target holds: north/1/11.00, south/2/20.00

    sql> DELETE FROM demo.src

    $ scoot run
    failed: empty_extract: the extract is empty and sales is a full pipeline: set allow_empty: true if an empty target is right
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":2,"rows":2,"hash":"e4fde20b643f8565f2deef95c4fc7798"}

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: full
    fingerprints: true
    allow_empty: true

    $ scoot run
    succeeded: replaced the 2 rows of dw.demo.dst with 0 rows in 402 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":0,"hash":"00000000000000000000000000000000"}
    the target holds: 

    $ scoot run
    succeeded: the extract is the one last loaded (0 rows), dw.demo.dst is unchanged in 191 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":0,"target_rows":0,"hash":"00000000000000000000000000000000"}
