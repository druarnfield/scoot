# Fingerprints added to a target, a new column, a damaged record, fingerprints taken out

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'north', 1, 10), (N'south', 2, 20)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 1.0 s

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      sales     group replace  dw.demo.dst  replace groups  unchanged   writes everything it reads: no fingerprints are recorded for the target
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 977 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":2,"target_rows":2}

    sql> ALTER TABLE demo.src ADD note nvarchar(10) NULL

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  replace groups  1 change    writes everything it reads: the columns changed (new: note)
    
    Details (only pipelines marked ! or x)
    
    ! sales   1 change in the definition of dw.demo.dst
        grouped by region
        + note  nvarchar(10)  added in place: existing rows hold NULL
        made by a run that extracts rows: an empty extract leaves the target as it is, and the change waits
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 818 ms; added column note nvarchar(10)
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","note","region"],"groups":2,"target_rows":2}

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 2.5 s
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","note","region"],"groups":2,"target_rows":2}

The record's format is set to 99 by hand.

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  replace groups  unchanged   writes everything it reads: the recorded fingerprints cannot be used: they are in format 99 and this engine reads formats up to 1; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! sales
        grouped by region
        warning: sales writes everything it reads this time: the recorded fingerprints cannot be used: they are in format 99 and this engine reads formats up to 1
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: sales writes everything it reads this time: the recorded fingerprints cannot be used: they are in format 99 and this engine reads formats up to 1
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 570 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","note","region"],"groups":2,"target_rows":2}

One row is deleted from _scoot.fingerprints by hand.

    $ scoot run
    warning: sales writes everything it reads this time: 1 fingerprints are there and the record says 2
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 527 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","note","region"],"groups":2,"target_rows":2}

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 270 ms

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 555 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","note","region"],"groups":2,"target_rows":2}
