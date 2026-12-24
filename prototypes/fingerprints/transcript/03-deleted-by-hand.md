# Rows changed on the target by hand: what the row count catches and what it does not

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'north', 1, 10), (N'north', 2, 20), (N'south', 3, 30)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 1.1 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}

CAUGHT: a group deleted. Without the count it would never come back, as the source has not changed.

    sql> DELETE FROM demo.dst WHERE region = N'south'

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  replace groups  unchanged   writes everything it reads: the target holds 2 rows and held 3 when scoot last loaded it, so something else has written to it; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! sales
        grouped by region
        warning: sales writes everything it reads this time: the target holds 2 rows and held 3 when scoot last loaded it, so something else has written to it
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: sales writes everything it reads this time: the target holds 2 rows and held 3 when scoot last loaded it, so something else has written to it
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 887 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}
    the target holds: north/1/10.00, north/2/20.00, south/3/30.00

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 253 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}

LOSS: a value edited. The count is the same, so the edit stays until the group changes at the source.

    sql> UPDATE demo.dst SET amount = 999 WHERE id = 3

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 634 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}
    the target holds: north/1/10.00, north/2/20.00, south/3/999.00

LOSS: one row deleted and another added. The same.

    sql> DELETE FROM demo.dst WHERE id = 2; INSERT INTO demo.dst VALUES (N'east', 9, 90)

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 244 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}

When the source next changes north, the count of its rows is wrong and every group is written.

    sql> UPDATE demo.src SET amount = 12 WHERE id = 1

    $ scoot run
    warning: sales writes every group after all: the target held 1 rows of the groups that changed, and scoot had loaded 2
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 962 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":4}
    the target holds: east/9/90.00, north/1/12.00, north/2/20.00, south/3/30.00
