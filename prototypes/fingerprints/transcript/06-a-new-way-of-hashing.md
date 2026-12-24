# An engine upgrade that hashes another way

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'north', 1, 10), (N'south', 2, 20), (N'west', 3, 30)

pipelines/sales.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [region]
    fingerprints: true

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 482 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":3}
    _scoot.fingerprints: group 04F6D2E1… | 1 rows | hash 9F749D44…
    _scoot.fingerprints: group 3CE6F1D4… | 1 rows | hash 301C22A7…
    _scoot.fingerprints: group AE74ACE0… | 1 rows | hash 8F7B7CCA…

    sql> UPDATE demo.src SET amount = 11 WHERE id = 1

    sql> DELETE FROM demo.src WHERE region = N'west'

The newer engine writes format 2. It compares by format 1, writes only north, and records format 2 for the groups it read.

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      sales     group replace  dw.demo.dst  replace groups  unchanged   writes only groups that differ from the 3 fingerprints recorded
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 1 row, inserted 1 row in 363 ms; left 1 group unchanged (1 row); 1 group the source no longer has stayed as they were
    _scoot.load_state: dw.demo.dst | fingerprints | format 2 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}
    _scoot.fingerprints: group 424BD780… | 1 rows | hash 0233A5B2…
    _scoot.fingerprints: group 7F33BFCA… | 1 rows | hash AB971681…

    $ scoot run
    succeeded: none of 2 groups changed, dw.demo.dst is unchanged in 234 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 2 | {"columns":["amount","id","region"],"groups":2,"target_rows":3}

West returns. Its fingerprint could not be carried over, so it counts as new; the target still holds its row, and the count of deleted rows has every group written.

    sql> INSERT INTO demo.src VALUES (N'west', 3, 30)

    $ scoot run
    warning: sales writes every group after all: the target held 1 rows of the groups that changed, and scoot had loaded 0
    succeeded: replaced 3 groups in dw.demo.dst: deleted 3 rows, inserted 3 rows in 435 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 2 | {"columns":["amount","id","region"],"groups":3,"target_rows":3}
    the target holds: north/1/11.00, south/2/20.00, west/3/30.00

The older engine meets format 2. (The schema version would refuse it first.)

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  replace groups  unchanged   writes everything it reads: the recorded fingerprints cannot be used: they are in format 2 and this engine reads formats up to 1; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! sales
        grouped by region
        warning: sales writes everything it reads this time: the recorded fingerprints cannot be used: they are in format 2 and this engine reads formats up to 1
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.
