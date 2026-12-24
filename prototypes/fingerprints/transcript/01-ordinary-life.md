# First run, nothing changed, one group changed, a new group, a vanished one, a failed run, a full refresh

    sql> CREATE TABLE demo.src (region nvarchar(20) NULL, id int NOT NULL, amount decimal(9,2) NULL)

    sql> INSERT INTO demo.src VALUES (N'north', 1, 10), (N'north', 2, 20), (N'south', 3, 30), (NULL, 4, 40)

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
    
      PIPELINE  STRATEGY       TARGET                                     ACTION        DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  CREATE TABLE  new         writes everything and records fingerprints
    
    Details (only pipelines marked ! or x)
    
    ! sales   first run: creates the table dw.demo.dst
        grouped by region
        + region  nvarchar(20)
        + id      int
        + amount  decimal(9,2)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 435 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}
    _scoot.fingerprints: group 04F6D2E1… | 2 rows | hash E617B831…
    _scoot.fingerprints: group 7B8B965A… | 1 rows | hash 72D0B39F…
    _scoot.fingerprints: group AE74ACE0… | 1 rows | hash E26E8BE7…

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      sales     group replace  dw.demo.dst  replace groups  unchanged   writes only groups that differ from the 3 fingerprints recorded
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: none of 3 groups changed, dw.demo.dst is unchanged in 642 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}

    sql> UPDATE demo.src SET amount = 11 WHERE id = 1

    sql> INSERT INTO demo.src VALUES (N'west', 5, 50)

The run fails inside the control transaction. The target and its fingerprints stay as they were.

    $ scoot run
    failed: apply_failed: could not record the pipeline run with the change to dw.demo.dst: the prototype broke the run at before_commit
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":3,"target_rows":4}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 2.9 s; left 2 groups unchanged (2 rows)
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":4,"target_rows":5}

    $ scoot status
    scoot status   project demo   environment test   1 pipeline
    
    PIPELINE  OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
    sales     succeeded  2026-12-24 00:28:13  2.9 s     3        2026-12-24 00:28:16
        replaced 2 groups, left 2 unchanged (2 rows)

    sql> DELETE FROM demo.src WHERE region = N'south'

    $ scoot run
    succeeded: none of 3 groups changed, dw.demo.dst is unchanged in 511 ms; 1 group the source no longer has stayed as they were
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":4,"target_rows":5}

South comes back as it was: its fingerprint was kept, so nothing is written.

    sql> INSERT INTO demo.src VALUES (N'south', 3, 30)

    $ scoot run
    succeeded: none of 4 groups changed, dw.demo.dst is unchanged in 432 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":4,"target_rows":5}
    the target holds: north/1/11.00, north/2/20.00, NULL/4/40.00, south/3/30.00, west/5/50.00

    $ scoot plan --full-refresh
    scoot plan   project demo   environment test   1 pipeline selected   --full-refresh
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION              DEFINITION  NOTES
    ! sales     group replace  dw.demo.dst  DISCARD AND RELOAD  unchanged   5 rows discarded; writes everything and records fingerprints
    
    Details (only pipelines marked ! or x)
    
    ! sales   discards and reloads dw.demo.dst: its 5 rows are discarded
        grouped by region
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 5 rows of dw.demo.dst and loaded 5 rows in 621 ms
    _scoot.load_state: dw.demo.dst | fingerprints | format 1 | {"columns":["amount","id","region"],"groups":4,"target_rows":5}
