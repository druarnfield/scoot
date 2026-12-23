# First run, a restated month, a new month, a failed run, a full refresh

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-04', 1), ('2026-05', 1), ('2026-06', 1), ('2026-07', 1), ('2026-08', 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION        DEFINITION  NOTES
    ! measures  group replace  dw.demo.dst  CREATE TABLE  new         reads every period
    
    Details (only pipelines marked ! or x)
    
    ! measures   first run: creates the table dw.demo.dst
        grouped by month
        + month   char(7) COLLATE SQL_Latin1_General_CP1_CI_AS
        + amount  int
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: created dw.demo.dst with 5 rows in 421 ms; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

July is restated and September arrives.

    sql> UPDATE demo.src SET amount = 2 WHERE month = '2026-07'

    sql> INSERT INTO demo.src VALUES ('2026-09', 1)

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
      measures  group replace  dw.demo.dst  replace groups  unchanged   reads month from 2026-06 on (3 back from 2026-08)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

The run fails inside the control transaction, just before the commit.

    $ scoot run
    failed: apply_failed: could not record the pipeline run with the change to dw.demo.dst: the prototype broke the run at before_commit
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: replaced 4 groups in dw.demo.dst: deleted 3 rows, inserted 4 rows in 455 ms; read month from 2026-06 on; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}
    the target holds: 2026-04=1, 2026-05=1, 2026-06=1, 2026-07=2, 2026-08=1, 2026-09=1

Nothing is new. The window is read and replaced all the same.

    $ scoot run
    succeeded: replaced 3 groups in dw.demo.dst: deleted 3 rows, inserted 3 rows in 2.4 s; read month from 2026-07 on; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}

    $ scoot plan --full-refresh
    scoot plan   project demo   environment test   1 pipeline selected   --full-refresh
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION              DEFINITION  NOTES
    ! measures  group replace  dw.demo.dst  DISCARD AND RELOAD  unchanged   6 rows discarded; reads every period
    
    Details (only pipelines marked ! or x)
    
    ! measures   discards and reloads dw.demo.dst: its 6 rows are discarded
        grouped by month
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 6 rows of dw.demo.dst and loaded 6 rows in 1.5 s; every period was read; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}
